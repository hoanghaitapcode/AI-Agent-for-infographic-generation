package mcp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"infocraft.local/api/internal/artifacts"
	"infocraft.local/api/internal/editing"
	"infocraft.local/api/internal/images"
	"infocraft.local/api/internal/platform/dbgen"
	"infocraft.local/api/internal/platform/identity"
)

// Preserve the stored prefix across retries. Legacy generate keys are trimmed.
const designKeyPrefix = " create:"

type createInput struct {
	Title          string   `json:"title" jsonschema:"Heading in the original language, up to 80 characters"`
	Content        []string `json:"content" jsonschema:"One to four editable points, up to 90 characters per point. Preserve numbers and units."`
	Layout         string   `json:"layout,omitempty" jsonschema:"Omit or use auto unless the user explicitly requests stacked or columns."`
	IdempotencyKey string   `json:"idempotencyKey" jsonschema:"Stable unique key for this request, up to 200 bytes"`
}

type createResult struct {
	jobResult
	ProjectID string `json:"projectId"`
	EditorURL string `json:"editorUrl"`
	Layout    string `json:"layout"`
	Planner   string `json:"planner"`
}

func (in *createInput) normalize() error {
	in.Title = strings.TrimSpace(in.Title)
	in.IdempotencyKey = strings.TrimSpace(in.IdempotencyKey)
	if in.Layout == "" {
		in.Layout = "auto"
	}
	if in.Layout != "auto" && in.Layout != "stacked" && in.Layout != "columns" {
		return errors.New("invalid_request: layout must be auto, stacked or columns.")
	}
	if in.IdempotencyKey == "" || len(in.IdempotencyKey) > 200 || strings.ContainsRune(in.IdempotencyKey, 0) {
		return errors.New("invalid_request: Supply a stable idempotencyKey of 1–200 bytes.")
	}
	if in.Title == "" || utf8.RuneCountInString(in.Title) > 80 || strings.ContainsAny(in.Title, "\x00\r\n\t") {
		return errors.New("invalid_request: Supply a single-line title of 1–80 characters.")
	}
	if len(in.Content) < 1 || len(in.Content) > 4 {
		return errors.New("invalid_request: Supply 1–4 content points.")
	}
	for i, line := range in.Content {
		line = strings.TrimSpace(line)
		if line == "" || utf8.RuneCountInString(line) > 90 || strings.ContainsAny(line, "\x00\r\n\t") {
			return errors.New("invalid_request: Each point must be a single line of 1–90 characters.")
		}
		in.Content[i] = line
	}
	return nil
}

func (s *service) create(ctx context.Context, _ *sdk.CallToolRequest, in createInput) (*sdk.CallToolResult, createResult, error) {
	owner, ok := identity.UserID(ctx)
	if !ok || !owner.Valid {
		return nil, createResult{}, errors.New("unauthenticated: An InfoCraft account is required.")
	}
	if err := in.normalize(); err != nil {
		return nil, createResult{}, err
	}
	request, err := s.reserveDesign(ctx, owner, in)
	if err != nil {
		return nil, createResult{}, toolError(err)
	}
	plan := rulesPlan(in)
	if len(request.DesignPlan) > 0 {
		if err := json.Unmarshal(request.DesignPlan, &plan); err != nil {
			return nil, createResult{}, toolError(err)
		}
	}
	job, err := s.dispatch(ctx, request, plan.prompt(in), BillingSelection{Source: "platform"})
	if err != nil {
		return nil, createResult{}, toolError(err)
	}
	link := s.webOrigin + "/projects/" + request.ProjectID.String() + "/artifacts/" + request.ArtifactID.String() + "?mode=layers"
	return nil, createResult{jobResult: result(job), ProjectID: request.ProjectID.String(), EditorURL: link, Layout: plan.Layout, Planner: plan.Source}, nil
}

func designFingerprint(in createInput) []byte {
	payload, _ := json.Marshal(in)
	sum := sha256.Sum256(payload)
	return sum[:]
}

func matchesDesign(request dbgen.McpRequest, in createInput, fingerprint []byte) bool {
	// Older requests normalized omitted layouts to stacked before hashing.
	if len(request.DesignPlan) == 0 && in.Layout == "auto" {
		in.Layout = "stacked"
		fingerprint = designFingerprint(in)
	}
	return bytes.Equal(request.Fingerprint, fingerprint)
}

func (s *service) reserveDesign(ctx context.Context, owner pgtype.UUID, in createInput) (dbgen.McpRequest, error) {
	fingerprint := designFingerprint(in)
	lookup := dbgen.GetMCPDesignRequestParams{OwnerID: owner, IdempotencyKey: designKeyPrefix + in.IdempotencyKey, TargetID: illustrationID}
	// Concurrent identical calls share one provider call on this server.
	value, err, _ := s.designs.Do(owner.String()+string(fingerprint), func() (any, error) {
		existing, err := s.queries.GetMCPDesignRequest(ctx, lookup)
		if err == nil {
			return existing, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		if s.images.ProviderMode() == "unavailable" {
			return nil, images.ErrProviderUnavailable
		}
		plan := s.planDesign(ctx, in)
		return s.saveDesign(ctx, lookup, fingerprint, plan.ordered(in), plan)
	})
	if err != nil {
		return dbgen.McpRequest{}, err
	}
	request := value.(dbgen.McpRequest)
	if !matchesDesign(request, in, fingerprint) {
		return dbgen.McpRequest{}, images.ErrIdempotencyConflict
	}
	return request, nil
}

func (s *service) saveDesign(ctx context.Context, lookup dbgen.GetMCPDesignRequestParams, fingerprint []byte, in createInput, plan designPlan) (dbgen.McpRequest, error) {
	var empty dbgen.McpRequest
	owner := lookup.OwnerID
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return empty, err
	}
	defer tx.Rollback(context.Background())
	q := s.queries.WithTx(tx)
	// No project exists yet. Serialize allocations for this owner across API replicas.
	user, err := q.LockUserForAuthentication(ctx, owner)
	if err != nil {
		return empty, err
	}
	if user.Status != "active" {
		return empty, pgx.ErrNoRows
	}
	// Another replica may have committed a different plan during the model call.
	existing, err := q.GetMCPDesignRequest(ctx, lookup)
	if err == nil {
		return existing, tx.Commit(ctx)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return empty, err
	}
	created, err := q.CreateProject(ctx, dbgen.CreateProjectParams{OwnerID: owner, Name: in.Title})
	if err != nil {
		return empty, err
	}
	prompt := strings.Join(in.Content, "\n")
	doc, err := artifacts.CreateTx(ctx, tx, created.ID, artifacts.Input{Name: &in.Title, Prompt: &prompt})
	if err != nil {
		return empty, err
	}
	saved, err := editing.NewService(tx).ForDocument(doc.Artifact.ID).CommitTx(ctx, tx, owner, created.ID, doc.Artifact.Revision,
		func(spec editing.Spec) (editing.Spec, error) {
			spec.Elements = designLayers(in)
			return spec, nil
		})
	if err != nil {
		return empty, err
	}
	spec, err := editing.Parse(saved)
	if err != nil {
		return empty, err
	}
	encodedPlan, err := json.Marshal(plan)
	if err != nil {
		return empty, err
	}
	request, err := q.CreateMCPRequest(ctx, dbgen.CreateMCPRequestParams{
		OwnerID: owner, ProjectID: created.ID, ArtifactID: doc.Artifact.ID, TargetID: illustrationID,
		BaseRevision: spec.Revision, IdempotencyKey: lookup.IdempotencyKey, Fingerprint: fingerprint, DesignPlan: encodedPlan,
	})
	if err != nil {
		return empty, err
	}
	return request, tx.Commit(ctx)
}
