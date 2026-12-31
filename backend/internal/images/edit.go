package images

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"
	credits "infocraft.local/api/internal/billing"
	"infocraft.local/api/internal/images/imagebilling"
	"infocraft.local/api/internal/layouts"
	"infocraft.local/api/internal/platform/httpapi"
	"infocraft.local/api/internal/platform/identity"
)

const (
	JobKindGenerate    = "generate_image"
	JobKindEdit        = "edit_image"
	maxEditSourceBytes = 8 << 20
)

var errInvalidEdit = errors.New("invalid image edit request")

type EditImageParams struct {
	web        bool
	QuoteToken string
	layouts.Selection
	OwnerID         pgtype.UUID
	ProjectID       pgtype.UUID
	ArtifactID      pgtype.UUID
	SourceAssetID   pgtype.UUID
	SourceVersionID pgtype.UUID
	Region          *EditRegion
	Prompt          string
	IdempotencyKey  string
	ImageBilling    *imagebilling.Selection
}

type editImageRequest struct {
	QuoteToken string `json:"quoteToken"`
	layouts.Selection
	Region          *EditRegion     `json:"region"`
	SourceAssetID   string          `json:"sourceAssetId"`
	SourceVersionID string          `json:"sourceVersionId"`
	Prompt          string          `json:"prompt"`
	IdempotencyKey  string          `json:"idempotencyKey"`
	ImageBilling    json.RawMessage `json:"imageBilling"`
}

func (req editImageRequest) hasOneSource() bool {
	return (req.SourceAssetID == "") != (req.SourceVersionID == "")
}

func (req editImageRequest) params(owner, project, artifact pgtype.UUID) (EditImageParams, bool) {
	params := EditImageParams{
		web: true, OwnerID: owner, ProjectID: project, ArtifactID: artifact,
		Selection: req.Selection, Region: req.Region, Prompt: req.Prompt,
		IdempotencyKey: req.IdempotencyKey, QuoteToken: req.QuoteToken,
	}
	var ok bool
	if req.SourceAssetID != "" {
		ok = parseImageUUID(req.SourceAssetID, &params.SourceAssetID)
	} else {
		ok = parseImageUUID(req.SourceVersionID, &params.SourceVersionID)
	}
	return params, ok
}

func (p EditImageParams) validEdit() bool {
	return p.Region.valid() && strings.TrimSpace(p.Prompt) != "" && p.SourceAssetID.Valid != p.SourceVersionID.Valid
}

func (p EditImageParams) input(artifact string, billing imagebilling.Selection) NormalizedGenerationInput {
	return NormalizedGenerationInput{
		web: p.web, Kind: JobKindEdit, ArtifactID: artifact, billing: billing,
		Selection: p.Selection, Prompt: p.Prompt, editPayload: editPayload{Region: p.Region},
	}
}

// A quote cannot carry submission credentials, a previous token or a replay key.
func decodeEditQuote(data json.RawMessage, owner, project, artifact pgtype.UUID) (EditImageParams, bool) {
	const fields = "sourceAssetId sourceVersionId prompt layoutId variantId region"
	var req editImageRequest
	if !decodeImageQuote(data, &req, fields) || !req.hasOneSource() || !req.Accepts(req.Prompt) {
		return EditImageParams{}, false
	}
	params, ok := req.params(owner, project, artifact)
	return params, ok && params.validEdit()
}

func (h *Handler) EditImageHandler(w http.ResponseWriter, r *http.Request) {
	project, ok := httpapi.UUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	artifact, ok := httpapi.UUID(w, chi.URLParam(r, "artifactId"))
	if !ok {
		return
	}
	owner, ok := identity.UserID(r.Context())
	if !ok {
		httpapi.Error(w, http.StatusUnauthorized, "unauthorized", "Sign in to edit an image.")
		return
	}
	var req editImageRequest
	if !httpapi.Decode(w, r, &req) {
		return
	}
	if !req.hasOneSource() {
		httpapi.Error(w, http.StatusBadRequest, "invalid_request", "Provide exactly one image source.")
		return
	}
	if req.StyleID != "" || !req.Accepts(req.Prompt) {
		httpapi.Error(w, http.StatusBadRequest, "invalid_request", "Invalid layout selection or prompt longer than 10000 characters.")
		return
	}
	params, validSource := req.params(owner, project, artifact)
	if len(req.ImageBilling) > 0 {
		var billing imagebilling.Selection
		if err := json.Unmarshal(req.ImageBilling, &billing); err != nil {
			httpapi.Error(w, http.StatusBadRequest, "invalid_request", "Invalid image billing selection.")
			return
		}
		params.ImageBilling = &billing
	}
	if !validSource {
		httpapi.Error(w, http.StatusBadRequest, "invalid_request", "Invalid resource ID.")
		return
	}
	job, err := h.service.EditImage(r.Context(), params)
	switch {
	case err == nil:
		httpapi.JSON(w, http.StatusAccepted, jobResponse(job))
	case credits.WriteError(w, err):
		return
	case errors.Is(err, errInvalidEdit):
		httpapi.Error(w, http.StatusBadRequest, "invalid_request", "Check the prompt, selection and request key.")
	case errors.Is(err, imagebilling.ErrInvalidSelection):
		httpapi.Error(w, http.StatusBadRequest, "invalid_request", "Invalid image billing selection.")
	case errors.Is(err, ErrImageCredentialNotFound):
		httpapi.Error(w, http.StatusNotFound, "image_credential_not_found", "The selected image credential is unavailable.")
	case errors.Is(err, ErrProjectNotFound), errors.Is(err, ErrAssetNotFound):
		httpapi.Error(w, http.StatusNotFound, "not_found", "Artifact or source image not found.")
	case errors.Is(err, ErrInvalidMediaType):
		httpapi.Error(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Use a PNG or JPEG source image.")
	case errors.Is(err, ErrFileTooLarge):
		httpapi.Error(w, http.StatusRequestEntityTooLarge, "file_too_large", "The source image exceeds 8 MiB.")
	case errors.Is(err, ErrIdempotencyConflict):
		httpapi.Error(w, http.StatusConflict, "idempotency_conflict", "Idempotency key reused with different payload.")
	case errors.Is(err, ErrProviderUnavailable):
		httpapi.Error(w, http.StatusServiceUnavailable, "provider_unavailable", "Image editing is currently unavailable.")
	default:
		httpapi.ServiceError(w, r, err)
	}
}

func (region EditRegion) snapshot() *EditRegion {
	r := region
	r.Points = append([]RegionPoint(nil), r.Points...)
	r.Additional = append([]EditRegion(nil), r.Additional...)
	for i := range r.Additional {
		r.Additional[i].Points = append([]RegionPoint(nil), r.Additional[i].Points...)
	}
	if r.Composition != nil {
		c := *r.Composition
		c.AssetIDs = append([]string(nil), c.AssetIDs...)
		c.RegionNumbers = append([]int(nil), c.RegionNumbers...)
		r.Composition = &c
	}
	return &r
}

// The replay fingerprint describes the submitted IDs, before resolving a version to an asset.
func (params EditImageParams) reservationInput(key string, billing imagebilling.Selection) NormalizedGenerationInput {
	owner, project, artifact := params.OwnerID.String(), params.ProjectID.String(), params.ArtifactID.String()
	fields := []string{JobKindEdit, project, artifact, params.SourceAssetID.String(), params.SourceVersionID.String(), params.Prompt, string(billing.Source)}
	input := params.input(artifact, billing)
	input.IdempotencyKey = key
	if billing.Source == imagebilling.User {
		input.billingOwnerID = owner
		fields = append(fields, owner, string(billing.Provider), billing.CredentialID)
	}
	if params.LayoutID != "" {
		fields = append(fields, params.LayoutID, params.VariantID)
	}
	if params.Region != nil {
		input.Region = params.Region.snapshot()
		data, _ := json.Marshal(input.Region)
		fields = append(fields, "region", string(data))
	}
	raw, _ := json.Marshal(fields)
	fingerprint := sha256.Sum256(raw)
	// Keep the original platform fingerprint for in-flight edits.
	input.Fingerprint = hex.EncodeToString(fingerprint[:])
	if billing.Source == imagebilling.User {
		input.Fingerprint = generationFingerprintPrefix + input.Fingerprint
	}
	return input
}

// EditImage reserves a standalone edit. The source is fixed in the job so a
// later selection, document save, or worker restart cannot change it.
func (s *Service) EditImage(ctx context.Context, params EditImageParams) (*Job, error) {
	billing, err := imagebilling.Normalize(params.ImageBilling)
	if err != nil {
		return nil, err
	}
	metered := s.metered(params.web, billing)
	if params.QuoteToken != "" && !metered {
		return nil, credits.InvalidRequest
	}
	key := strings.TrimSpace(params.IdempotencyKey)
	if !params.validEdit() ||
		(params.IdempotencyKey != "" && (key == "" || len(params.IdempotencyKey) > 200)) {
		return nil, errInvalidEdit
	}
	if !params.OwnerID.Valid || !params.ProjectID.Valid || !params.ArtifactID.Valid {
		return nil, ErrProjectNotFound
	}
	if key == "" {
		key = newUUID()
	}
	owner, project, artifact := params.OwnerID.String(), params.ProjectID.String(), params.ArtifactID.String()
	if _, _, err := s.repo.ResolveProjectDocument(ctx, project, owner, artifact); err != nil {
		return nil, err
	}
	// Hash the public request before resolving the source or checking current
	// provider availability so an accepted edit can always be replayed.
	input := params.reservationInput(key, billing)
	if job, err := s.repo.GetJobByIdempotencyKey(ctx, project, key); err == nil {
		if job.isBYOK() && job.billingOwnerID != owner {
			return nil, ErrProjectNotFound
		}
		if !matchFingerprint(job, input) {
			return nil, ErrIdempotencyConflict
		}
		return job, s.attachImageVersion(ctx, job)
	} else if !errors.Is(err, ErrJobNotFound) {
		return nil, err
	}
	if metered && params.QuoteToken == "" {
		return nil, credits.QuoteRequired
	}
	s.mu.Lock()
	worker := s.worker
	s.mu.Unlock()
	provider := ProviderInfo{ProviderName: s.providerName(), ProviderMode: s.ProviderMode()}
	if billing.Source == imagebilling.User {
		if err := s.validateNewPersonalBilling(ctx, owner, billing, JobKindEdit); err != nil {
			return nil, err
		}
		provider = ProviderInfo{ProviderName: string(billing.Provider), ProviderMode: "real"}
	} else if !platformEditAvailable(worker, provider.ProviderMode) {
		return nil, ErrProviderUnavailable
	}
	if err := s.resolveEditSource(ctx, params, &input); err != nil {
		return nil, err
	}
	if metered {
		if err := s.approve(ctx, GenerationScope{OwnerID: owner, ProjectID: project}, &input, params.IdempotencyKey, params.QuoteToken, nil); err != nil {
			return nil, err
		}
	}
	result, err := s.repo.ReserveGeneration(ctx, GenerationScope{OwnerID: owner, ProjectID: project}, input, provider)
	if err != nil {
		return nil, err
	}
	if result.Created && worker != nil {
		worker.Notify()
	}
	return result.Job, s.attachImageVersion(ctx, result.Job)
}
