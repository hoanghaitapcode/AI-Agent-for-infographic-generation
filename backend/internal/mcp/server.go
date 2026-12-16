package mcp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/sync/singleflight"

	"infocraft.local/api/internal/artifacts"
	"infocraft.local/api/internal/editing"
	"infocraft.local/api/internal/images"
	"infocraft.local/api/internal/platform/dbgen"
	"infocraft.local/api/internal/platform/identity"
)

const (
	Path        = "/api/mcp"
	AssetPrefix = Path + "/assets/"
)

var (
	errInvalidInput       = errors.New("invalid input")
	errBillingUnsupported = errors.New("personal image billing requires BYOK integration")
	errTargetUnavailable  = errors.New("artifact must have exactly one unlocked image frame")
)

type service struct {
	designs      singleflight.Group
	webOrigin    string
	pool         *pgxpool.Pool
	queries      *dbgen.Queries
	images       *images.Service
	integrations Integrations
}

// Integrations connects optional handoffs to the MCP service.
type Integrations struct {
	PlanJSON func(ctx context.Context, instruction, data string) (string, error)
	// VerifyBearer returns a zero UUID and nil for an invalid token, or an error if verification is unavailable.
	VerifyBearer     func(context.Context, string) (pgtype.UUID, error)
	GeneratePersonal func(context.Context, *images.Service, images.GenerateImageParams, BillingSelection) (*images.Job, error)
}

type BillingSelection struct {
	Source       string `json:"source"`
	Provider     string `json:"provider,omitempty"`
	CredentialID string `json:"credentialId,omitempty"`
}

type generateInput struct {
	Prompt         string            `json:"prompt"`
	ProjectID      string            `json:"projectId"`
	ArtifactID     string            `json:"artifactId,omitempty"`
	IdempotencyKey string            `json:"idempotencyKey"`
	ImageBilling   *BillingSelection `json:"imageBilling,omitempty"`
}

type jobInput struct {
	JobID string `json:"jobId"`
}

type jobResult struct {
	JobID          string  `json:"jobId"`
	ArtifactID     string  `json:"artifactId"`
	Status         string  `json:"status"`
	ExecutionPhase string  `json:"executionPhase,omitempty"`
	Retryable      bool    `json:"retryable"`
	ErrorCode      *string `json:"errorCode,omitempty"`
	ResultAssetID  *string `json:"resultAssetId,omitempty"`
	AssetPath      string  `json:"assetPath,omitempty"`
	VersionID      string  `json:"versionId,omitempty"`
}

func Handler(pool *pgxpool.Pool, imageService *images.Service, integrations Integrations, webOrigin string) http.Handler {
	s := &service{pool: pool, queries: dbgen.New(pool), images: imageService, integrations: integrations, webOrigin: webOrigin}
	server := sdk.NewServer(&sdk.Implementation{Name: "InfoCraft", Version: "1.0.0"}, nil)
	illustration := "The illustration uses platform billing and runs asynchronously."
	switch imageService.ProviderMode() {
	case "mock":
		illustration = "This server uses a free sample illustration asynchronously. No paid image provider is called."
	case "unavailable":
		illustration = "Image generation is currently unavailable. Only existing requests can be replayed."
	}
	if integrations.PlanJSON != nil {
		illustration += " Layout planning uses Gemini and may incur a separate text generation charge."
	}
	sdk.AddTool(server, &sdk.Tool{
		Name: "create_infographic",
		Description: "Use for a new editable infographic from chat. Creates a project automatically. " +
			"Preserve the user's language, numbers and units. Generate a unique idempotencyKey per design and reuse it on retries. " +
			"Return editorUrl unchanged as a clickable link and report the current illustration status. " +
			illustration,
	}, s.create)
	sdk.AddTool(server, &sdk.Tool{Name: "generate_infographic", Description: "Generate an image inside an existing InfoCraft project. Requires projectId. For a new editable project use create_infographic. Reuse idempotencyKey only for the same request."}, s.generate)
	sdk.AddTool(server, &sdk.Tool{Name: "get_infographic_job", Description: "Read the status of an infographic job and obtain its authenticated image download path."}, s.status)
	return sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return server }, &sdk.StreamableHTTPOptions{
		Stateless:    true,
		JSONResponse: true,
	})
}

func result(job *images.Job) jobResult {
	out := jobResult{
		JobID: job.ID, ArtifactID: job.DocumentID, Status: job.Status,
		ExecutionPhase: job.ExecutionPhase, Retryable: job.Retryable, ErrorCode: job.ErrorCode,
	}
	if job.Status == "succeeded" && job.ResultAssetID != nil {
		out.ResultAssetID = job.ResultAssetID
		out.AssetPath = AssetPrefix + *job.ResultAssetID
		out.VersionID = job.VersionID
	}
	return out
}

func toolError(err error) error {
	switch {
	case errors.Is(err, errInvalidInput):
		return errors.New("invalid_request: Supply valid IDs, a prompt of at most 2000 characters, and an idempotency key.")
	case errors.Is(err, errBillingUnsupported):
		return errors.New("billing_unsupported: Use platform billing until personal billing is available.")
	case errors.Is(err, errTargetUnavailable):
		return errors.New("target_unavailable: The artifact needs exactly one unlocked image frame.")
	case errors.Is(err, pgx.ErrNoRows), errors.Is(err, images.ErrProjectNotFound), errors.Is(err, images.ErrJobNotFound):
		return errors.New("not_found: The requested project, artifact or job is unavailable.")
	case errors.Is(err, images.ErrIdempotencyConflict):
		return errors.New("idempotency_conflict: This key was used for a different request.")
	case errors.Is(err, images.ErrDocumentChanged):
		return errors.New("revision_conflict: The image frame or document revision changed.")
	case errors.Is(err, images.ErrProviderUnavailable):
		return errors.New("provider_unavailable: Image generation is temporarily unavailable.")
	default:
		return errors.New("service_unavailable: InfoCraft could not complete the request. Retry using the same request key.")
	}
}

func (s *service) generate(ctx context.Context, _ *sdk.CallToolRequest, in generateInput) (*sdk.CallToolResult, jobResult, error) {
	owner, authenticated := identity.UserID(ctx)
	if !authenticated || !owner.Valid {
		return nil, jobResult{}, errors.New("unauthenticated: An InfoCraft account is required.")
	}
	job, err := s.start(ctx, owner, in)
	if err != nil {
		return nil, jobResult{}, toolError(err)
	}
	return nil, result(job), nil
}

func (s *service) status(ctx context.Context, _ *sdk.CallToolRequest, in jobInput) (*sdk.CallToolResult, jobResult, error) {
	owner, authenticated := identity.UserID(ctx)
	if !authenticated || !owner.Valid {
		return nil, jobResult{}, errors.New("unauthenticated: An InfoCraft account is required.")
	}
	var id pgtype.UUID
	if id.Scan(in.JobID) != nil || !id.Valid {
		return nil, jobResult{}, toolError(errInvalidInput)
	}
	job, _, err := s.images.GetJobStatus(ctx, owner.String(), id.String())
	if err != nil {
		return nil, jobResult{}, toolError(err)
	}
	out := result(job)
	if out.AssetPath != "" {
		asset, data, readErr := s.images.GetAssetData(ctx, owner.String(), *out.ResultAssetID)
		if readErr == nil && len(data) <= 1024*1024 {
			return &sdk.CallToolResult{Content: []sdk.Content{
				&sdk.TextContent{Text: "The image is ready. Full download path: " + out.AssetPath},
				&sdk.ImageContent{Data: data, MIMEType: asset.MIMEType},
			}}, out, nil
		}
	}
	return nil, out, nil
}

func (s *service) start(ctx context.Context, owner pgtype.UUID, in generateInput) (*images.Job, error) {
	var project, artifact pgtype.UUID
	in.Prompt = strings.TrimSpace(in.Prompt)
	in.IdempotencyKey = strings.TrimSpace(in.IdempotencyKey)
	if project.Scan(in.ProjectID) != nil || !project.Valid ||
		(in.ArtifactID != "" && (artifact.Scan(in.ArtifactID) != nil || !artifact.Valid)) ||
		in.Prompt == "" || utf8.RuneCountInString(in.Prompt) > 2000 ||
		in.IdempotencyKey == "" || len(in.IdempotencyKey) > 200 ||
		strings.ContainsRune(in.Prompt, 0) || strings.ContainsRune(in.IdempotencyKey, 0) {
		return nil, errInvalidInput
	}
	selection := BillingSelection{Source: "platform"}
	if in.ImageBilling != nil {
		selection = *in.ImageBilling
	}
	if selection.Source == "user" {
		if s.integrations.GeneratePersonal == nil {
			return nil, errBillingUnsupported
		}
		var credential pgtype.UUID
		if credential.Scan(selection.CredentialID) != nil || !credential.Valid {
			return nil, errInvalidInput
		}
		switch selection.Provider {
		case "openai", "gpti2", "gemini":
		default:
			return nil, errInvalidInput
		}
		selection.CredentialID = credential.String()
	} else if selection.Source != "platform" || selection.Provider != "" || selection.CredentialID != "" {
		return nil, errInvalidInput
	}
	fields := []string{in.Prompt, artifact.String(), selection.Source}
	if selection.Source == "user" {
		fields = append(fields, selection.Provider, selection.CredentialID)
	}
	payload, _ := json.Marshal(fields)
	fingerprint := sha256.Sum256(payload)
	request, err := s.reserve(ctx, owner, project, artifact, in, selection.Source == "platform", fingerprint[:])
	if err != nil {
		return nil, err
	}

	return s.dispatch(ctx, request, in.Prompt, selection)
}

func (s *service) dispatch(ctx context.Context, request dbgen.McpRequest, prompt string, selection BillingSelection) (*images.Job, error) {
	owner, project := request.OwnerID, request.ProjectID
	key := "mcp:" + request.ID.String()
	jobID, err := s.queries.GetMCPJobID(ctx, dbgen.GetMCPJobIDParams{
		ID: project, OwnerID: owner, IdempotencyKey: key, DocumentID: request.ArtifactID,
	})
	if err == nil {
		job, _, err := s.images.GetJobStatus(ctx, owner.String(), jobID.String())
		return job, err
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}

	// The allocation above is committed before reserving the image job. Both a
	// concurrent request and a retry after a crash use the same image job key.
	params := images.GenerateImageParams{OwnerID: owner.String(), ProjectID: project.String(), ArtifactID: request.ArtifactID.String(),
		TargetID: request.TargetID, BaseRevision: int64(request.BaseRevision), Prompt: prompt, IdempotencyKey: key}
	if request.TargetID == illustrationID && strings.HasPrefix(request.IdempotencyKey, designKeyPrefix) {
		// Match the 40:17 illustration frame in designLayers.
		params.Size = "1280x544"
		params.IllustrationOnly = true
	}
	if selection.Source == "user" {
		return s.integrations.GeneratePersonal(ctx, s.images, params, selection)
	}
	return s.images.GenerateImageAdvanced(ctx, params)
}

func (s *service) reserve(ctx context.Context, owner, project, artifact pgtype.UUID, in generateInput, platform bool, fingerprint []byte) (dbgen.McpRequest, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return dbgen.McpRequest{}, err
	}
	defer tx.Rollback(context.Background())
	q := s.queries.WithTx(tx)
	if _, err := q.LockProjectByIDAndOwner(ctx, dbgen.LockProjectByIDAndOwnerParams{ID: project, OwnerID: owner}); err != nil {
		return dbgen.McpRequest{}, err
	}
	existing, err := q.GetMCPRequest(ctx, dbgen.GetMCPRequestParams{OwnerID: owner, ProjectID: project, IdempotencyKey: in.IdempotencyKey})
	if err == nil {
		if !bytes.Equal(existing.Fingerprint, fingerprint) {
			return dbgen.McpRequest{}, images.ErrIdempotencyConflict
		}
		return existing, tx.Commit(ctx)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return dbgen.McpRequest{}, err
	}
	if platform && s.images.ProviderMode() == "unavailable" {
		return dbgen.McpRequest{}, images.ErrProviderUnavailable
	}

	target, revision, err := prepareTarget(ctx, tx, owner, project, artifact, in.Prompt)
	if err != nil {
		return dbgen.McpRequest{}, err
	}
	request, err := q.CreateMCPRequest(ctx, dbgen.CreateMCPRequestParams{
		OwnerID: owner, ProjectID: project, ArtifactID: target.artifact, TargetID: target.frame,
		BaseRevision: revision, IdempotencyKey: in.IdempotencyKey, Fingerprint: fingerprint,
	})
	if err != nil {
		return dbgen.McpRequest{}, err
	}
	return request, tx.Commit(ctx)
}

type imageTarget struct {
	artifact pgtype.UUID
	frame    string
}

func prepareTarget(ctx context.Context, tx pgx.Tx, owner, project, artifact pgtype.UUID, prompt string) (imageTarget, int32, error) {
	if artifact.Valid {
		doc, err := artifacts.NewService(tx).Get(ctx, owner, project, artifact)
		if err != nil {
			return imageTarget{}, 0, err
		}
		spec, err := editing.Parse(doc.Document)
		if err != nil {
			return imageTarget{}, 0, err
		}
		var targetID string
		for _, element := range spec.Elements {
			locks, _ := element["locks"].(map[string]any)
			if element["kind"] == "image" && locks["content"] != true {
				if targetID != "" {
					return imageTarget{}, 0, errTargetUnavailable
				}
				targetID, _ = element["id"].(string)
			}
		}
		if targetID == "" {
			return imageTarget{}, 0, errTargetUnavailable
		}
		return imageTarget{artifact, targetID}, doc.Artifact.Revision, nil
	}

	doc, err := artifacts.CreateTx(ctx, tx, project, artifacts.Input{Prompt: &prompt})
	if err != nil {
		return imageTarget{}, 0, err
	}
	target := imageTarget{doc.Artifact.ID, "mcp-image"}
	saved, err := editing.NewService(tx).ForDocument(target.artifact).CommitTx(ctx, tx, owner, project, doc.Artifact.Revision,
		func(spec editing.Spec) (editing.Spec, error) {
			spec.Elements = append(spec.Elements, map[string]any{
				"id": target.frame, "kind": "image", "assetId": nil, "fit": "contain", "altText": "Infographic",
				"frame": map[string]any{"x": 0, "y": 0, "width": spec.Canvas["width"], "height": spec.Canvas["height"]},
				"locks": map[string]any{"position": false, "size": false, "content": false},
			})
			return spec, nil
		})
	if err != nil {
		return imageTarget{}, 0, err
	}
	spec, err := editing.Parse(saved)
	return target, spec.Revision, err
}
