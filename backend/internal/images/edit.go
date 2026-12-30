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
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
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
	layouts.Selection
	Region          *EditRegion     `json:"region"`
	SourceAssetID   string          `json:"sourceAssetId"`
	SourceVersionID string          `json:"sourceVersionId"`
	Prompt          string          `json:"prompt"`
	IdempotencyKey  string          `json:"idempotencyKey"`
	ImageBilling    json.RawMessage `json:"imageBilling"`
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
	if (req.SourceAssetID == "") == (req.SourceVersionID == "") {
		httpapi.Error(w, http.StatusBadRequest, "invalid_request", "Provide exactly one image source.")
		return
	}
	if req.StyleID != "" || !req.Accepts(req.Prompt) {
		httpapi.Error(w, http.StatusBadRequest, "invalid_request", "Invalid layout selection or prompt longer than 10000 characters.")
		return
	}
	params := EditImageParams{Selection: req.Selection, Region: req.Region, OwnerID: owner, ProjectID: project, ArtifactID: artifact, Prompt: req.Prompt, IdempotencyKey: req.IdempotencyKey}
	if len(req.ImageBilling) > 0 {
		var billing imagebilling.Selection
		if err := json.Unmarshal(req.ImageBilling, &billing); err != nil {
			httpapi.Error(w, http.StatusBadRequest, "invalid_request", "Invalid image billing selection.")
			return
		}
		params.ImageBilling = &billing
	}
	if req.SourceAssetID != "" {
		params.SourceAssetID, ok = httpapi.UUID(w, req.SourceAssetID)
	} else {
		params.SourceVersionID, ok = httpapi.UUID(w, req.SourceVersionID)
	}
	if !ok {
		return
	}
	job, err := h.service.EditImage(r.Context(), params)
	switch {
	case err == nil:
		httpapi.JSON(w, http.StatusAccepted, jobResponse(job))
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

// EditImage reserves a standalone edit. The source is fixed in the job so a
// later selection, document save, or worker restart cannot change it.
func (s *Service) EditImage(ctx context.Context, params EditImageParams) (*Job, error) {
	billing, err := imagebilling.Normalize(params.ImageBilling)
	if err != nil {
		return nil, err
	}
	key := strings.TrimSpace(params.IdempotencyKey)
	if !params.Region.valid() || strings.TrimSpace(params.Prompt) == "" || (params.SourceAssetID.Valid == params.SourceVersionID.Valid) ||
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
	fields := []string{JobKindEdit, project, artifact, params.SourceAssetID.String(), params.SourceVersionID.String(), params.Prompt, string(billing.Source)}
	input := NormalizedGenerationInput{Selection: params.Selection, Kind: JobKindEdit, ArtifactID: artifact, IdempotencyKey: key, Prompt: params.Prompt, billing: billing}
	if billing.Source == imagebilling.User {
		input.billingOwnerID = owner
		fields = append(fields, owner, string(billing.Provider), billing.CredentialID)
	}
	if params.LayoutID != "" {
		fields = append(fields, params.LayoutID, params.VariantID)
	}
	if params.Region != nil {
		r := *params.Region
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
		input.Region = &r
		data, _ := json.Marshal(r)
		fields = append(fields, "region", string(data))
	}
	raw, _ := json.Marshal(fields)
	fingerprint := sha256.Sum256(raw)
	// Keep the original platform fingerprint for in-flight edits.
	input.Fingerprint = hex.EncodeToString(fingerprint[:])
	if billing.Source == imagebilling.User {
		input.Fingerprint = generationFingerprintPrefix + input.Fingerprint
	}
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
	input.SourceAssetID = params.SourceAssetID.String()
	if params.SourceVersionID.Valid {
		version, err := s.ResolveSourceVersion(ctx, params.OwnerID, params.ProjectID, params.ArtifactID, params.SourceVersionID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrAssetNotFound
		}
		if err != nil {
			return nil, err
		}
		input.SourceAssetID, input.SourceVersionID = version.AssetID, version.VersionID
	}
	asset, err := s.repo.GetAssetByIDAndOwner(ctx, input.SourceAssetID, owner)
	if err != nil {
		return nil, err
	}
	if asset.ProjectID != project {
		return nil, ErrAssetNotFound
	}
	if !isSupportedImageMIME(asset.MIMEType) {
		return nil, ErrInvalidMediaType
	}
	if asset.SizeBytes > maxEditSourceBytes {
		return nil, ErrFileTooLarge
	}
	if input.Region != nil && input.Region.Composition != nil {
		for _, id := range input.Region.Composition.AssetIDs {
			ref, err := s.repo.GetAssetByIDAndOwner(ctx, id, owner)
			if err != nil {
				return nil, err
			}
			if ref.ProjectID != project {
				return nil, ErrAssetNotFound
			}
			if !isSupportedImageMIME(ref.MIMEType) {
				return nil, ErrInvalidMediaType
			}
			if ref.SizeBytes > maxEditSourceBytes {
				return nil, ErrFileTooLarge
			}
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
