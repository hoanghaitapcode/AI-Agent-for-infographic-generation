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

type createInput struct {
	Title          string   `json:"title" jsonschema:"Heading in the original language, up to 80 characters"`
	Content        []string `json:"content" jsonschema:"One to four editable points, up to 90 characters per point. Preserve numbers and units."`
	Layout         string   `json:"layout,omitempty" jsonschema:"stacked (default) or columns"`
	IdempotencyKey string   `json:"idempotencyKey" jsonschema:"Stable unique key for this request, up to 200 bytes"`
}

type createResult struct {
	jobResult
	ProjectID string `json:"projectId"`
	EditorURL string `json:"editorUrl"`
}

func (in *createInput) normalize() error {
	in.Title = strings.TrimSpace(in.Title)
	in.IdempotencyKey = strings.TrimSpace(in.IdempotencyKey)
	if in.Layout == "" {
		in.Layout = "stacked"
	}
	if in.Layout != "stacked" && in.Layout != "columns" {
		return errors.New("invalid_request: layout must be stacked or columns.")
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
	prompt := "Create one wide editorial illustration on a light background. No typography, letters, numbers, labels, or watermarks. The following lines are subject matter only:\n" + in.Title + "\n" + strings.Join(in.Content, "\n")
	job, err := s.dispatch(ctx, request, prompt, BillingSelection{Source: "platform"})
	if err != nil {
		return nil, createResult{}, toolError(err)
	}
	link := s.webOrigin + "/projects/" + request.ProjectID.String() + "/artifacts/" + request.ArtifactID.String() + "?mode=layers"
	return nil, createResult{jobResult: result(job), ProjectID: request.ProjectID.String(), EditorURL: link}, nil
}

func (s *service) reserveDesign(ctx context.Context, owner pgtype.UUID, in createInput) (dbgen.McpRequest, error) {
	var empty dbgen.McpRequest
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
	payload, _ := json.Marshal(in)
	fingerprint := sha256.Sum256(payload)
	// The legacy generate tool trims its keys. A leading space keeps the two namespaces disjoint.
	key := " create:" + in.IdempotencyKey
	var project pgtype.UUID
	err = tx.QueryRow(ctx, `SELECT project_id FROM public.mcp_requests
 WHERE owner_id=$1 AND idempotency_key=$2 AND target_id=$3`, owner, key, illustrationID).Scan(&project)
	if err == nil {
		existing, err := q.GetMCPRequest(ctx, dbgen.GetMCPRequestParams{OwnerID: owner, ProjectID: project, IdempotencyKey: key})
		if err != nil {
			return empty, err
		}
		if !bytes.Equal(existing.Fingerprint, fingerprint[:]) {
			return empty, images.ErrIdempotencyConflict
		}
		return existing, tx.Commit(ctx)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return empty, err
	}
	if s.images.ProviderMode() == "unavailable" {
		return empty, images.ErrProviderUnavailable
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
	request, err := q.CreateMCPRequest(ctx, dbgen.CreateMCPRequestParams{
		OwnerID: owner, ProjectID: created.ID, ArtifactID: doc.Artifact.ID, TargetID: illustrationID,
		BaseRevision: spec.Revision, IdempotencyKey: key, Fingerprint: fingerprint[:],
	})
	if err != nil {
		return empty, err
	}
	return request, tx.Commit(ctx)
}
