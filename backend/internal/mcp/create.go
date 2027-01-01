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
	"infocraft.local/api/internal/layouts"
	"infocraft.local/api/internal/platform/dbgen"
	"infocraft.local/api/internal/platform/identity"
)

const (
	layoutAuto      = "auto"
	layoutColumns   = "columns"
	layoutStacked   = "stacked"
	outputEditor    = "editor"
	outputPNG       = "png"
	modeUnavailable = "unavailable"
)

// Preserve the stored prefix across retries. Legacy generate keys are trimmed.
const designKeyPrefix = " create:"

type createInput struct {
	Title            string   `json:"title" jsonschema:"Heading in the original language, up to 80 characters"`
	Content          []string `json:"content" jsonschema:"One to four points to display, up to 90 characters per point. Preserve numbers and units."`
	Layout           string   `json:"layout,omitempty" jsonschema:"Confirmed layout ID from suggest_infographic_layouts. For PNG use a catalog ID such as comic-strip; for Editor use stacked or columns."`
	IdempotencyKey   string   `json:"idempotencyKey" jsonschema:"Stable unique key for this request, up to 200 bytes"`
	Output           string   `json:"output,omitempty" jsonschema:"User-selected mode: png for a whole image drawn by the provider, including all text, or editor for an editable canvas with text layers. Supply a selected layout with either option."`
	UserOutputChoice string   `json:"userOutputChoice,omitempty" jsonschema:"For a new interactive design, quote the output option the user selected when asked PNG (1) or Canvas Editor (2). A layout selection alone does not confirm output."`
	Prompt           string   `json:"prompt,omitempty" jsonschema:"Optional visual instructions for png mode, up to 600 characters. Preserve the user's preferences for style, images and colors."`
	VariantID        string   `json:"variantId,omitempty" jsonschema:"Confirmed catalog variant ID, when applicable to the selected PNG layout."`
}

type createResult struct {
	jobResult
	EditorURL string `json:"editorUrl,omitempty"`
	Layout    string `json:"layout"`
	VariantID string `json:"variantId,omitempty"`
	Planner   string `json:"planner"`
	Output    string `json:"output,omitempty"`
}

func (in *createInput) normalizeDesign() error {
	in.Title = strings.TrimSpace(in.Title)
	if in.Layout == "" {
		in.Layout = layoutAuto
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

func (in *createInput) normalize() error {
	if err := in.normalizeDesign(); err != nil {
		return err
	}
	in.IdempotencyKey = strings.TrimSpace(in.IdempotencyKey)
	if in.IdempotencyKey == "" || len(in.IdempotencyKey) > 200 || strings.ContainsRune(in.IdempotencyKey, 0) {
		return errors.New("invalid_request: Supply a stable idempotencyKey of 1–200 bytes.")
	}
	in.Prompt = strings.TrimSpace(in.Prompt)
	if in.Prompt != "" && (in.Output != outputPNG || utf8.RuneCountInString(in.Prompt) > 600 || strings.ContainsRune(in.Prompt, 0)) {
		return errors.New("invalid_request: Optional visual instructions are supported for PNG only, up to 600 characters.")
	}
	switch in.Output {
	case "", outputEditor:
		if in.VariantID != "" || (in.Layout != layoutAuto && in.Layout != layoutStacked && in.Layout != layoutColumns) {
			return errors.New("invalid_request: Canvas Editor layouts are stacked or columns.")
		}
	case outputPNG:
		if !validPNGLayout(in.Layout, in.VariantID) {
			return errors.New("invalid_request: Select a PNG layout and optional matching variant from suggest_infographic_layouts.")
		}
	default:
		return errors.New("invalid_request: output must be png or editor.")
	}
	if in.Output != "" && (in.Layout == layoutAuto || (in.Layout == layoutColumns && len(in.Content) == 1)) {
		return errors.New("invalid_request: Choose an available layout from suggest_infographic_layouts before creating the infographic.")
	}
	return nil
}

func validPNGLayout(id, variantID string) bool {
	switch id {
	case "", layoutAuto:
		return false
	case layoutStacked, layoutColumns:
		return variantID == ""
	default:
		return (layouts.Selection{LayoutID: id, VariantID: variantID}).Valid()
	}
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
	params := images.GenerateImageParams{Prompt: plan.prompt(in), Selection: plan.catalogSelection()}
	if plan.Output != outputPNG {
		params.Size = "1280x544"
		params.IllustrationOnly = true
	}
	job, err := s.dispatch(ctx, request, params, BillingSelection{Source: billingPlatform})
	if err != nil {
		return nil, createResult{}, toolError(err)
	}
	link := ""
	if plan.Output != outputPNG {
		link = s.webOrigin + "/projects/" + request.ProjectID.String() + "/artifacts/" + request.ArtifactID.String() + "?mode=layers"
	}
	return nil, createResult{jobResult: result(job), EditorURL: link, Layout: plan.Layout, VariantID: plan.VariantID, Planner: plan.Source, Output: in.Output}, nil
}

func designFingerprint(in createInput) []byte {
	// Confirmation is conversational metadata; retries may phrase it differently.
	in.UserOutputChoice = ""
	// Older clients omitted output for the layered Editor flow.
	if in.Output == outputEditor {
		in.Output = ""
	}
	payload, _ := json.Marshal(in)
	sum := sha256.Sum256(payload)
	return sum[:]
}

func matchesDesign(request dbgen.McpRequest, in createInput, fingerprint []byte) bool {
	// Older requests normalized omitted layouts to stacked before hashing.
	if len(request.DesignPlan) == 0 && in.Layout == layoutAuto {
		in.Layout = layoutStacked
		fingerprint = designFingerprint(in)
	}
	return bytes.Equal(request.Fingerprint, fingerprint)
}

func (s *service) reserveDesign(ctx context.Context, owner pgtype.UUID, in createInput) (dbgen.McpRequest, error) {
	fingerprint := designFingerprint(in)
	lookup := dbgen.GetMCPDesignRequestParams{OwnerID: owner, IdempotencyKey: designKeyPrefix + in.IdempotencyKey, TargetID: illustrationID}
	existing, err := s.queries.GetMCPDesignRequest(ctx, lookup)
	if err == nil {
		if !matchesDesign(existing, in, fingerprint) {
			return dbgen.McpRequest{}, images.ErrIdempotencyConflict
		}
		return existing, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return dbgen.McpRequest{}, err
	}
	if in.Output != "" && !confirmsOutput(in.Output, in.UserOutputChoice) {
		return dbgen.McpRequest{}, errOutputChoice
	}
	// Concurrent identical calls share one provider call on this server.
	value, err, _ := s.designs.Do(owner.String()+string(fingerprint), func() (any, error) {
		if s.images.ProviderMode() == modeUnavailable {
			return nil, images.ErrProviderUnavailable
		}
		plan := rulesPlan(in)
		if in.Output == "" {
			plan = s.planDesign(ctx, in)
		} else if in.Output == outputPNG {
			plan.Output = in.Output
			plan.VariantID = in.VariantID
		}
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
	if plan.Output == outputPNG {
		prompt = plan.prompt(in)
	}
	doc, err := artifacts.CreateTx(ctx, tx, created.ID, artifacts.Input{Name: &in.Title, Prompt: &prompt, Selection: plan.catalogSelection()})
	if err != nil {
		return empty, err
	}
	saved, err := editing.NewService(tx).ForDocument(doc.Artifact.ID).CommitTx(ctx, tx, owner, created.ID, doc.Artifact.Revision,
		func(spec editing.Spec) (editing.Spec, error) {
			if plan.Output == outputPNG {
				width, height := int(spec.Canvas[keyWidth].(float64)), int(spec.Canvas[keyHeight].(float64))
				spec.Elements = []map[string]any{designImageLayer(in.Title, 0, 0, width, height)}
			} else {
				spec.Elements = designLayers(in)
			}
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
