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
	billingPlatform = "platform"
	billingUser     = "user"
	providerGemini  = "gemini"
	plannerRules    = "rules"
)

const (
	Path        = "/api/mcp"
	AssetPrefix = Path + "/assets/"
)

var (
	errOutputChoice       = errors.New("output_choice_required: Ask whether the user wants (1) a finished PNG or (2) Canvas Editor, then wait for their answer.")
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
	ProjectID      string  `json:"projectId"`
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
	const creationFlow = "For each NEW design, first establish the user's output choice for this design. A request such as 'tạo ảnh', 'tạo infographic', or 'create an image' leaves the output undecided. Never inherit the choice from another design. If undecided, call suggest_infographic_layouts without output, relay its question and wait for the user's reply before discussing layouts or creating. If the user explicitly selected an output, pass output and quote the selected option in userOutputChoice. This step does not apply to edits of existing images. "
	server := sdk.NewServer(&sdk.Implementation{Name: "InfoCraft", Version: "1.0.0"}, &sdk.ServerOptions{Instructions: creationFlow})
	imageGeneration := "Image generation uses platform billing and runs asynchronously."
	switch imageService.ProviderMode() {
	case "mock":
		imageGeneration = "This server uses a free sample image asynchronously. No paid image provider is called."
	case modeUnavailable:
		imageGeneration = "Image generation is currently unavailable. Only existing requests can be replayed."
	}
	if integrations.PlanJSON != nil {
		imageGeneration += " Layout planning uses Gemini and may incur a separate text generation charge."
	}
	suggestionDescription := creationFlow +
		"If the result contains question, ask it and stop until the user answers. After receiving layouts, ask the user to choose a layout before creating. " +
		"If output is omitted, this tool returns output choices only. PNG uses the Studio layout catalog. Canvas Editor supports stacked or columns. List all availableLayouts only when requested. " +
		"Pass the original infographic request in prompt for context. Set preferredLayout only for an arrangement the user explicitly requested. " +
		"Use the confirmed layout ID and its variantId, if present, in create_infographic. Preserve the title and content. This does not start an image job."
	if integrations.PlanJSON != nil {
		suggestionDescription += " Layout suggestions may call Gemini."
	}
	sdk.AddTool(server, &sdk.Tool{Name: "suggest_infographic_layouts", Description: suggestionDescription}, s.suggest)
	sdk.AddTool(server, &sdk.Tool{
		Name: "create_infographic",
		Description: "Create a new infographic after suggest_infographic_layouts and the user's choices. Creates a new project. Use edit_infographic when the user asks to revise an existing image. " +
			"Preserve the user's language, numbers and units. Generate a unique idempotencyKey per design and reuse it on retries. " +
			"For interactive requests supply layout, output and userOutputChoice from the user's separate output choice. A timeline or other layout choice alone is insufficient. For editor, use stacked or columns and return editorUrl unchanged. " +
			"If a job fails, report that job's status. Only start a new design or change output when the user requests it. " +
			"For png, use the selected Studio layout ID and variantId when applicable. The provider draws the entire design including text. Pass visual instructions in prompt and deliver the result with get_infographic_png. " +
			imageGeneration,
	}, s.create)
	editDescription := "Edit an existing image using its source version and the user's changes. Adds an image version in the same artifact. " +
		"For an attached image, first call match_infographic_version. Omit unknown project and artifact IDs. Only proceed automatically on matched, using all three IDs it returns. If the file bytes or digest are inaccessible, ask which version to use. " +
		"For a reference in chat without an attachment, reuse the current projectId and artifactId and the last delivered image's versionId, " +
		"or use list_infographic_versions if the user chooses a different version. Ask which image to edit when the source is ambiguous. " +
		"Use get_infographic_png with the edit jobId to deliver the edited image. For Canvas Editor, this edits the illustration layer's image."
	if imageService.ProviderMode() == "mock" {
		editDescription += " This server uses a free sample image, with no paid provider call."
	} else {
		editDescription += " Uses platform image billing."
	}
	sdk.AddTool(server, &sdk.Tool{Name: "edit_infographic", Description: editDescription}, s.edit)
	sdk.AddTool(server, &sdk.Tool{Name: "match_infographic_version", Description: "Identify an attached image before editing. In a new chat with only a file, omit projectId and artifactId to search the signed-in user's projects. Include known IDs to narrow the search. Pass original file bytes in base64 or the SHA-256 computed on the file. On matched, call edit_infographic with the returned projectId, artifactId and sourceVersionId. On ambiguous, present matching projects, artifacts and version numbers and wait for the user's choice. If hasMore, offer to narrow the search. On no_match, ask for the original file or a design link and version. Never guess a version or create a replacement project."}, s.matchVersion)
	sdk.AddTool(server, &sdk.Tool{Name: "list_infographic_versions", Description: "List an existing artifact's image versions from newest to oldest. Use versionId to edit that version, or return the existing image via its assetPath when the user wants to view an older version."}, s.listVersions)
	sdk.AddTool(server, &sdk.Tool{Name: "generate_infographic", Description: "Generate an image inside an existing InfoCraft project. Requires projectId. For a new editable project use create_infographic. Reuse idempotencyKey only for the same request."}, s.generate)
	sdk.AddTool(server, &sdk.Tool{Name: "get_infographic_job", Description: "Read job status and obtain the provider image and versionId. For Canvas Editor this is the illustration. Use get_infographic_png to download a created design or edited image as PNG."}, s.status)
	sdk.AddTool(server, &sdk.Tool{Name: "get_infographic_png", Description: "Check status for a design created with create_infographic or an image edited with edit_infographic. On success return the PNG and versionId. Retain projectId, artifactId and versionId for future edits. While queued or running, report progress and check later."}, s.png)
	return sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return server }, &sdk.StreamableHTTPOptions{
		Stateless:    true,
		JSONResponse: true,
	})
}

func result(job *images.Job) jobResult {
	out := jobResult{
		JobID: job.ID, ProjectID: job.ProjectID, ArtifactID: job.DocumentID, Status: job.Status,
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
	case errors.Is(err, errOutputChoice):
		return errOutputChoice
	case errors.Is(err, errInvalidInput):
		return errors.New("invalid_request: Supply valid IDs, a prompt of at most 2000 characters, and an idempotency key.")
	case errors.Is(err, errBillingUnsupported):
		return errors.New("billing_unsupported: Use platform billing until personal billing is available.")
	case errors.Is(err, errTargetUnavailable):
		return errors.New("target_unavailable: The artifact needs exactly one unlocked image frame.")
	case errors.Is(err, pgx.ErrNoRows), errors.Is(err, images.ErrProjectNotFound), errors.Is(err, images.ErrJobNotFound), errors.Is(err, images.ErrAssetNotFound):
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
	selection := BillingSelection{Source: billingPlatform}
	if in.ImageBilling != nil {
		selection = *in.ImageBilling
	}
	if selection.Source == billingUser {
		if s.integrations.GeneratePersonal == nil {
			return nil, errBillingUnsupported
		}
		var credential pgtype.UUID
		if credential.Scan(selection.CredentialID) != nil || !credential.Valid {
			return nil, errInvalidInput
		}
		switch selection.Provider {
		case "openai", "gpti2", providerGemini:
		default:
			return nil, errInvalidInput
		}
		selection.CredentialID = credential.String()
	} else if selection.Source != billingPlatform || selection.Provider != "" || selection.CredentialID != "" {
		return nil, errInvalidInput
	}
	fields := []string{in.Prompt, artifact.String(), selection.Source}
	if selection.Source == billingUser {
		fields = append(fields, selection.Provider, selection.CredentialID)
	}
	payload, _ := json.Marshal(fields)
	fingerprint := sha256.Sum256(payload)
	request, err := s.reserve(ctx, owner, project, artifact, in, selection.Source == billingPlatform, fingerprint[:])
	if err != nil {
		return nil, err
	}

	return s.dispatch(ctx, request, images.GenerateImageParams{Prompt: in.Prompt}, selection)
}

func (s *service) dispatch(ctx context.Context, request dbgen.McpRequest, params images.GenerateImageParams, selection BillingSelection) (*images.Job, error) {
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
	params.OwnerID, params.ProjectID, params.ArtifactID = owner.String(), project.String(), request.ArtifactID.String()
	params.TargetID, params.BaseRevision, params.IdempotencyKey = request.TargetID, int64(request.BaseRevision), key
	if selection.Source == billingUser {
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
	if platform && s.images.ProviderMode() == modeUnavailable {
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
			if element[layerKind] == kindImage && locks[lockContent] != true {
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
				"id": target.frame, layerKind: kindImage, "assetId": nil, "fit": "contain", "altText": "Infographic",
				layerFrame: map[string]any{"x": 0, "y": 0, "width": spec.Canvas["width"], "height": spec.Canvas["height"]},
				"locks":    map[string]any{"position": false, "size": false, lockContent: false},
			})
			return spec, nil
		})
	if err != nil {
		return imageTarget{}, 0, err
	}
	spec, err := editing.Parse(saved)
	return target, spec.Revision, err
}
