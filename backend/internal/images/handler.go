package images

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"syscall"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"
	credits "infocraft.local/api/internal/billing"
	"infocraft.local/api/internal/images/imagebilling"
	"infocraft.local/api/internal/layouts"
	"infocraft.local/api/internal/platform/httpapi"
	"infocraft.local/api/internal/platform/identity"
	"infocraft.local/api/internal/promptpipeline"
)

type Handler struct {
	studio        studioContent
	DisableStyles bool
	EditDefaults  *EditDefaults
	service       *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func ownerIDFromContext(r *http.Request) string {
	if uid, ok := identity.UserID(r.Context()); ok {
		return uid.String()
	}
	return ""
}

// UploadAssetHandler (POST /api/v1/assets/upload)
func (h *Handler) UploadAssetHandler(w http.ResponseWriter, r *http.Request) {
	limits := h.service.Limits()

	// Hard reader/body limit trước parse multipart
	r.Body = http.MaxBytesReader(w, r.Body, limits.MaxBodyBytes)

	mr, err := r.MultipartReader()
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			httpapi.Error(w, http.StatusRequestEntityTooLarge, "payload_too_large", "Request body exceeds limit.")
			return
		}
		httpapi.Error(w, http.StatusBadRequest, "invalid_request", "Expected multipart/form-data request.")
		return
	}

	var (
		projectIDVal      string
		hasProjectID      bool
		projectIDAliasVal string
		hasProjectIDAlias bool
		promptVal         string
		hasPrompt         bool
		fileBytes         []byte
		fileCount         int
		totalMetadataSize int64
	)

	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			var maxErr *http.MaxBytesError
			if errors.As(err, &maxErr) {
				httpapi.Error(w, http.StatusRequestEntityTooLarge, "payload_too_large", "Request body exceeds limit.")
				return
			}
			httpapi.Error(w, http.StatusBadRequest, "invalid_request", "Malformed multipart request.")
			return
		}

		formName := part.FormName()
		fileName := part.FileName()

		if formName == "file" || fileName != "" {
			if formName != "file" {
				_ = part.Close()
				httpapi.Error(w, http.StatusBadRequest, "invalid_request", "Unexpected file field name: "+formName)
				return
			}
			fileCount++
			if fileCount > 1 {
				_ = part.Close()
				httpapi.Error(w, http.StatusBadRequest, "invalid_request", "Multiple files are not allowed.")
				return
			}

			// Đọc tối đa fileLimit+1 để phân biệt đúng bằng và vượt limit
			lr := io.LimitReader(part, limits.MaxFileBytes+1)
			data, readErr := io.ReadAll(lr)
			_ = part.Close()
			if readErr != nil {
				var maxErr *http.MaxBytesError
				if errors.As(readErr, &maxErr) {
					httpapi.Error(w, http.StatusRequestEntityTooLarge, "payload_too_large", "Request body exceeds limit.")
					return
				}
				httpapi.Error(w, http.StatusBadRequest, "invalid_request", "Failed to read file part.")
				return
			}
			if int64(len(data)) > limits.MaxFileBytes {
				httpapi.Error(w, http.StatusRequestEntityTooLarge, "payload_too_large", "File exceeds maximum allowed size.")
				return
			}
			fileBytes = data
			continue
		}

		// Non-file metadata fields
		switch formName {
		case "projectId":
			hasProjectID = true
		case "project_id":
			hasProjectIDAlias = true
		case "prompt":
			hasPrompt = true
		default:
			_ = part.Close()
			httpapi.Error(w, http.StatusBadRequest, "invalid_request", "Unknown field: "+formName)
			return
		}

		totalMetadataSize += int64(len(formName))
		if totalMetadataSize > limits.MaxMetadataBytes {
			_ = part.Close()
			httpapi.Error(w, http.StatusRequestEntityTooLarge, "payload_too_large", "Metadata exceeds allowed limit.")
			return
		}

		remaining := limits.MaxMetadataBytes - totalMetadataSize + 1
		valBytes, readErr := io.ReadAll(io.LimitReader(part, remaining))
		_ = part.Close()
		if readErr != nil {
			var maxErr *http.MaxBytesError
			if errors.As(readErr, &maxErr) {
				httpapi.Error(w, http.StatusRequestEntityTooLarge, "payload_too_large", "Request body exceeds limit.")
				return
			}
			httpapi.Error(w, http.StatusBadRequest, "invalid_request", "Failed to read form field.")
			return
		}
		totalMetadataSize += int64(len(valBytes))
		if totalMetadataSize > limits.MaxMetadataBytes {
			httpapi.Error(w, http.StatusRequestEntityTooLarge, "payload_too_large", "Metadata exceeds allowed limit.")
			return
		}

		switch formName {
		case "projectId":
			projectIDVal = string(valBytes)
		case "project_id":
			projectIDAliasVal = string(valBytes)
		case "prompt":
			promptVal = string(valBytes)
		}
	}

	if fileCount == 0 {
		httpapi.Error(w, http.StatusBadRequest, "missing_file", "Missing 'file' field in multipart body.")
		return
	}

	// Hai project fields khác nhau trả 400
	if hasProjectID && hasProjectIDAlias && projectIDVal != projectIDAliasVal {
		httpapi.Error(w, http.StatusBadRequest, "invalid_request", "Conflicting projectId and project_id fields.")
		return
	}

	finalProjectID := projectIDVal
	if finalProjectID == "" {
		finalProjectID = projectIDAliasVal
	}
	if finalProjectID == "" {
		httpapi.Error(w, http.StatusBadRequest, "invalid_request", "projectId is required.")
		return
	}

	projUUID, ok := httpapi.UUID(w, finalProjectID)
	if !ok {
		return
	}

	var promptPtr *string
	if hasPrompt {
		// Optional upload caption.
		if utf8.RuneCountInString(promptVal) > layouts.MaxPromptChars {
			httpapi.Error(w, http.StatusBadRequest, "invalid_request", "Prompt exceeds maximum allowed length of 10000 characters.")
			return
		}
		promptPtr = &promptVal
	}

	ownerID := ownerIDFromContext(r)
	asset, url, err := h.service.UploadAsset(r.Context(), ownerID, projUUID.String(), fileBytes, "", promptPtr)
	if err != nil {
		if errors.Is(err, ErrProjectNotFound) {
			httpapi.Error(w, http.StatusNotFound, "not_found", "Project not found.")
		} else if errors.Is(err, ErrFileTooLarge) {
			httpapi.Error(w, http.StatusRequestEntityTooLarge, "payload_too_large", "File exceeds maximum allowed size.")
		} else if errors.Is(err, ErrInvalidMediaType) {
			httpapi.Error(w, http.StatusUnprocessableEntity, "invalid_media_type", "Unsupported image format. Only PNG and JPEG are allowed.")
		} else if errors.Is(err, ErrInvalidImage) {
			httpapi.Error(w, http.StatusUnprocessableEntity, "invalid_image", "Corrupt or truncated image data.")
		} else if errors.Is(err, ErrImageDimensionsExceeded) {
			httpapi.Error(w, http.StatusUnprocessableEntity, "image_dimensions_exceeded", "Image dimensions exceed allowed limits.")
		} else if errors.Is(err, ErrDependencyUnavailable) {
			httpapi.Error(w, http.StatusServiceUnavailable, "dependency_unavailable", "Image decoding capacity reached, please retry.")
		} else if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return
		} else {
			httpapi.ServiceError(w, r, err)
		}
		return
	}

	httpapi.JSON(w, http.StatusCreated, map[string]any{
		"assetId":   asset.ID,
		"projectId": asset.ProjectID,
		"url":       url,
		"mimeType":  asset.MIMEType,
		"sizeBytes": asset.SizeBytes,
		"createdAt": asset.CreatedAt,
	})
}

// GetAssetHandler (GET /api/v1/assets/{id})
func (h *Handler) GetAssetHandler(w http.ResponseWriter, r *http.Request) {
	assetIDStr := chi.URLParam(r, "id")
	assetUUID, ok := httpapi.UUID(w, assetIDStr)
	if !ok {
		return
	}

	ownerID := ownerIDFromContext(r)
	asset, data, err := h.service.GetAssetData(r.Context(), ownerID, assetUUID.String())
	if err != nil {
		if errors.Is(err, ErrAssetNotFound) {
			httpapi.Error(w, http.StatusNotFound, "not_found", "Asset not found.")
		} else {
			httpapi.ServiceError(w, r, err)
		}
		return
	}

	w.Header().Set("Content-Type", asset.MIMEType)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

type GenerateImageReq struct {
	QuoteToken     string `json:"quoteToken,omitempty"`
	ContentMode    string `json:"contentMode,omitempty"`
	ContentVersion int64  `json:"contentVersion,omitempty"`
	layouts.Selection
	TargetID        string          `json:"targetId"`
	TargetElementID string          `json:"targetElementId"`
	BaseRevision    int64           `json:"baseRevision"`
	Prompt          string          `json:"prompt"`
	IdempotencyKey  string          `json:"idempotencyKey"`
	ArtifactID      string          `json:"artifactId,omitempty"`
	Size            string          `json:"size,omitempty"`
	Quality         string          `json:"quality,omitempty"`
	ImageBilling    json.RawMessage `json:"imageBilling,omitempty"`
	Locale          string          `json:"locale,omitempty"`
	OutputLanguage  string          `json:"outputLanguage,omitempty"`
	AnalysisID      string          `json:"analysisId,omitempty"`
}

// Quotes accept only generation options, never submission credentials or replay keys.
const generateQuoteFields = "targetId baseRevision prompt size quality styleId layoutId variantId locale outputLanguage analysisId contentMode contentVersion"

func (req *GenerateImageReq) normalizeAnalysis() bool {
	if req.AnalysisID == "" {
		return true
	}
	var id pgtype.UUID
	if !parseImageUUID(req.AnalysisID, &id) {
		return false
	}
	if req.Locale == "" {
		req.Locale = "en"
	}
	return true
}

func (req GenerateImageReq) params(scope GenerationScope, artifact string) GenerateImageParams {
	return GenerateImageParams{
		OwnerID: scope.OwnerID, ProjectID: scope.ProjectID, ArtifactID: artifact,
		TargetID: req.TargetID, BaseRevision: req.BaseRevision, Prompt: req.Prompt,
		Selection: req.Selection, Size: req.Size, Quality: req.Quality,
		DesignLocale: req.Locale, OutputLanguage: req.OutputLanguage, AnalysisID: req.AnalysisID,
	}
}

// GenerateImageHandler (POST /api/v1/projects/{id}/images/generate)
func (h *Handler) GenerateImageHandler(w http.ResponseWriter, r *http.Request) {
	projIDStr := chi.URLParam(r, "id")
	projUUID, ok := httpapi.UUID(w, projIDStr)
	if !ok {
		return
	}

	var req GenerateImageReq
	if !httpapi.Decode(w, r, &req) {
		return
	}
	if !req.Accepts(req.Prompt) {
		httpapi.Error(w, http.StatusBadRequest, "invalid_request", "Invalid style or layout selection or prompt longer than 10000 characters.")
		return
	}
	if !req.normalizeAnalysis() {
		httpapi.Error(w, http.StatusBadRequest, "invalid_request", "Invalid resource ID.")
		return
	}
	var billing *imagebilling.Selection
	if len(req.ImageBilling) != 0 {
		var selected imagebilling.Selection
		if err := json.Unmarshal(req.ImageBilling, &selected); err != nil {
			httpapi.Error(w, http.StatusBadRequest, "invalid_request", "Invalid imageBilling selection.")
			return
		}
		billing = &selected
	}

	if req.TargetID != "" && req.TargetElementID != "" && req.TargetID != req.TargetElementID {
		httpapi.Error(w, http.StatusBadRequest, "invalid_request", "Conflicting targetId and targetElementId.")
		return
	}

	if req.TargetID == "" {
		req.TargetID = req.TargetElementID
	}
	if req.TargetID == "" {
		httpapi.Error(w, http.StatusBadRequest, "invalid_request", "targetId is required.")
		return
	}

	if _, valid := normalizeIdempotencyKey(req.IdempotencyKey); !valid {
		httpapi.Error(w, http.StatusBadRequest, "invalid_request", "Invalid idempotencyKey.")
		return
	}

	ownerID := ownerIDFromContext(r)
	artifactID := ""
	if value := chi.URLParam(r, "artifactId"); value != "" {
		id, ok := httpapi.UUID(w, value)
		if !ok {
			return
		}
		artifactID = id.String()
	}
	if req.ArtifactID != "" {
		id, ok := httpapi.UUID(w, req.ArtifactID)
		if !ok {
			return
		}
		if artifactID != "" && artifactID != id.String() {
			httpapi.Error(w, http.StatusBadRequest, "invalid_request", "Conflicting artifactId.")
			return
		}
		artifactID = id.String()
	}
	scope := GenerationScope{OwnerID: ownerID, ProjectID: projUUID.String()}
	params := req.params(scope, artifactID)
	params.web = true
	params.stylesDisabled = h.DisableStyles
	params.QuoteToken = req.QuoteToken
	params.IdempotencyKey = req.IdempotencyKey
	params.ImageBilling = billing
	if req.ContentMode != "" || req.ContentVersion != 0 {
		var err error
		params.ApprovedDesign, err = h.prepareSubmission(r.Context(), contentScope{ownerID, scope.ProjectID, artifactID}, req, billing)
		if err != nil {
			credits.WriteError(w, err)
			return
		}
	}
	job, err := h.service.GenerateImageAdvanced(r.Context(), params)
	if err != nil {
		if credits.WriteError(w, err) {
			return
		}
		if errors.Is(err, promptpipeline.ErrInvalidInput) {
			httpapi.Error(w, http.StatusBadRequest, "design_content_invalid", "Provide meaningful content for the infographic.")
		} else if errors.Is(err, imagebilling.ErrInvalidSelection) {
			httpapi.Error(w, http.StatusBadRequest, "invalid_request", "Invalid imageBilling selection.")
		} else if errors.Is(err, ErrImageCredentialNotFound) {
			httpapi.Error(w, http.StatusNotFound, "image_credential_not_found", "The selected image credential is unavailable.")
		} else if errors.Is(err, ErrProviderUnavailable) {
			httpapi.Error(w, http.StatusServiceUnavailable, "provider_unavailable", "The selected image generation provider is currently unavailable.")
		} else if errors.Is(err, ErrIdempotencyConflict) {
			httpapi.Error(w, http.StatusConflict, "idempotency_conflict", "Idempotency key reused with different payload.")
		} else if errors.Is(err, ErrProjectNotFound) {
			httpapi.Error(w, http.StatusNotFound, "not_found", "Project not found.")
		} else if errors.Is(err, ErrDocumentChanged) {
			httpapi.Error(w, http.StatusConflict, "revision_conflict", err.Error())
		} else if errors.Is(err, ErrInvalidIdempotencyKey) {
			httpapi.Error(w, http.StatusBadRequest, "invalid_request", "Invalid idempotencyKey.")
		} else if generationDependencyUnavailable(err) {
			httpapi.Error(w, http.StatusServiceUnavailable, "dependency_unavailable", "Underlying service unavailable.")
		} else {
			httpapi.ServiceError(w, r, err)
		}
		return
	}

	resp := map[string]any{
		"jobId":          job.ID,
		"kind":           job.Kind,
		"status":         job.Status,
		"projectId":      job.ProjectID,
		"artifactId":     job.DocumentID,
		"targetId":       job.TargetID,
		"baseRevision":   job.BaseRevision,
		"providerJobId":  job.ProviderJobID,
		"providerMode":   job.ProviderMode,
		"idempotencyKey": job.IdempotencyKey,
	}
	if job.CreditCharge != nil {
		resp["creditCharge"] = job.CreditCharge
	}
	if job.ResultAssetID != nil {
		resp["resultAssetId"] = *job.ResultAssetID
	}
	if job.VersionID != "" {
		resp["versionId"] = job.VersionID
	}
	httpapi.JSON(w, http.StatusAccepted, resp)
}

func generationDependencyUnavailable(err error) bool {
	if errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, ErrDependencyUnavailable) || errors.Is(err, promptpipeline.ErrAnalysisUnavailable) {
		return true
	}
	var failure *ClassifiedError
	return errors.As(err, &failure) && failure.Code == "provider_unavailable"
}

// GetJobHandler (GET /api/v1/jobs/{jobId})
func (h *Handler) GetJobHandler(w http.ResponseWriter, r *http.Request) {
	jobIDStr := chi.URLParam(r, "jobId")
	jobUUID, ok := httpapi.UUID(w, jobIDStr)
	if !ok {
		return
	}

	ownerID := ownerIDFromContext(r)
	job, assetURL, err := h.service.GetJobStatus(r.Context(), ownerID, jobUUID.String())
	if err != nil {
		if errors.Is(err, ErrJobNotFound) {
			httpapi.Error(w, http.StatusNotFound, "not_found", "Job not found.")
		} else {
			httpapi.Error(w, http.StatusServiceUnavailable, "service_unavailable", "Unable to read committed job state.")
		}
		return
	}

	resp := jobResponse(job)
	if job.ResultAssetID != nil {
		resp["assetUrl"] = assetURL
	}
	httpapi.JSON(w, http.StatusOK, resp)
}

func jobResponse(job *Job) map[string]any {
	resp := map[string]any{
		"jobId":          job.ID,
		"kind":           job.Kind,
		"status":         job.Status,
		"projectId":      job.ProjectID,
		"artifactId":     job.DocumentID,
		"idempotencyKey": job.IdempotencyKey,
		"providerMode":   job.ProviderMode,
		"executionPhase": job.ExecutionPhase,
		"retryable":      job.Retryable,
		"createdAt":      job.CreatedAt,
		"updatedAt":      job.UpdatedAt,
	}
	if job.CreditCharge != nil {
		resp["creditCharge"] = job.CreditCharge
	}
	if job.Kind == JobKindEdit {
		if job.Region != nil {
			resp["region"] = job.Region
		}
		resp["sourceAssetId"] = job.SourceAssetID
		if job.SourceVersionID != "" {
			resp["sourceVersionId"] = job.SourceVersionID
		}
	} else {
		resp["targetId"] = job.TargetID
		resp["baseRevision"] = job.BaseRevision
	}

	if job.ResultAssetID != nil {
		resp["resultAssetId"] = *job.ResultAssetID
	}
	if job.VersionID != "" {
		resp["versionId"] = job.VersionID
	}
	if job.ErrorMessage != "" {
		resp["error"] = job.ErrorMessage
	}
	if job.ErrorCode != nil && *job.ErrorCode != "" {
		resp["errorCode"] = *job.ErrorCode
	}

	if job.design != nil && job.design.Approved != nil && job.design.Approved.StudioPrompt != "" {
		resp["compiledPrompt"] = job.design.Approved.StudioPrompt
		if job.Status == "succeeded" && job.ResultAssetID != nil && job.Kind != JobKindEdit {
			if copy := transcript(job.design.Approved); copy != nil {
				resp["approvedCopy"] = copy
			}
		}
	}
	return resp
}

type CapabilitiesResponse struct {
	Billing         *credits.Capabilities `json:"billing,omitempty"`
	ProviderMode    string                `json:"providerMode"`
	ImageGeneration ImageCapability       `json:"imageGeneration"`
	ImageEdit       ImageCapability       `json:"imageEdit"`
}

type EditDefaults struct {
	Size    string `json:"size"`
	Quality string `json:"quality"`
}

type ImageCapability struct {
	Defaults      *EditDefaults           `json:"defaults,omitempty"`
	Styles        []layouts.Style         `json:"styles,omitempty"`
	Layouts       []layouts.Option        `json:"layouts,omitempty"`
	Available     bool                    `json:"available"`
	ProviderMode  string                  `json:"providerMode"`
	BYOKProviders []imagebilling.Provider `json:"byokProviders,omitempty"`
}

// CapabilitiesHandler (GET /api/v1/capabilities)
func (h *Handler) CapabilitiesHandler(w http.ResponseWriter, r *http.Request) {
	mode := h.service.ProviderMode()
	available := mode != "unavailable"

	w.Header().Set("Cache-Control", "no-store")
	var styles []layouts.Style
	if !h.DisableStyles {
		styles = layouts.Styles()
	}
	httpapi.JSON(w, http.StatusOK, CapabilitiesResponse{
		Billing:      h.service.wallet.Capabilities(),
		ProviderMode: mode,
		ImageGeneration: ImageCapability{
			Styles:        styles,
			Layouts:       layouts.Options(),
			Available:     available,
			ProviderMode:  mode,
			BYOKProviders: h.service.ImageBillingProviders(),
		},
		ImageEdit: ImageCapability{

			Defaults:      h.EditDefaults,
			Available:     h.service.PlatformEditAvailable(),
			ProviderMode:  mode,
			BYOKProviders: h.service.ImageEditBillingProviders(),
		},
	})
}

// LatestArtifactJobHandler restores a generation result without relying on browser storage.
func (h *Handler) LatestArtifactJobHandler(w http.ResponseWriter, r *http.Request) {
	project, ok := httpapi.UUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	artifact, ok := httpapi.UUID(w, chi.URLParam(r, "artifactId"))
	if !ok {
		return
	}
	kind := r.URL.Query().Get("kind")
	if kind == "" {
		kind = JobKindGenerate
	}
	if kind != JobKindGenerate && kind != JobKindEdit {
		httpapi.Error(w, http.StatusBadRequest, "invalid_request", "Unknown image job kind.")
		return
	}
	job, err := h.service.latestArtifactJob(r.Context(), project.String(), ownerIDFromContext(r), artifact.String(), kind)
	if err != nil {
		if errors.Is(err, ErrProjectNotFound) {
			httpapi.Error(w, 404, "not_found", "Artifact not found.")
		} else {
			httpapi.Error(w, http.StatusServiceUnavailable, "service_unavailable", "Unable to read committed job state.")
		}
		return
	}
	if job != nil && kind == JobKindEdit {
		resp := jobResponse(job)
		resp["prompt"] = job.Prompt
		job.addSelection(resp)
		httpapi.JSON(w, http.StatusOK, map[string]any{"job": resp})
		return
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"job": job})
}

type EnhancePromptReq struct {
	Prompt string `json:"prompt"`
}

// EnhancePromptHandler (POST /api/v1/projects/{id}/images/enhance-prompt)
func (h *Handler) EnhancePromptHandler(w http.ResponseWriter, r *http.Request) {
	projIDStr := chi.URLParam(r, "id")
	projUUID, ok := httpapi.UUID(w, projIDStr)
	if !ok {
		return
	}

	ownerID := ownerIDFromContext(r)
	if ownerID != "" {
		if !h.service.repo.VerifyProjectOwner(r.Context(), projUUID.String(), ownerID) {
			httpapi.Error(w, http.StatusNotFound, "not_found", "Project not found.")
			return
		}
	}

	var req EnhancePromptReq
	if !httpapi.Decode(w, r, &req) {
		return
	}

	if strings.TrimSpace(req.Prompt) == "" {
		httpapi.Error(w, http.StatusBadRequest, "invalid_prompt", "Prompt không được để trống.")
		return
	}

	//Validate prompt length at backend
	if utf8.RuneCountInString(req.Prompt) > layouts.MaxPromptChars {
		httpapi.Error(w, http.StatusBadRequest, "prompt_too_long", "Prompt vượt quá 10000 ký tự.")
		return
	}

	enhanced, err := h.service.EnhancePrompt(r.Context(), req.Prompt)
	if err != nil {
		if errors.Is(err, ErrGeminiKeyMissing) {
			httpapi.Error(w, http.StatusBadRequest, "gemini_not_configured", "Tính năng cải thiện prompt chưa được cấu hình.")
			return
		}
		httpapi.Error(w, http.StatusInternalServerError, "enhance_failed", "Không thể cải thiện prompt lúc này. Vui lòng thử lại.")
		return
	}

	if utf8.RuneCountInString(enhanced) > layouts.MaxPromptChars {
		httpapi.Error(w, http.StatusBadGateway, "enhance_failed", "Enhanced prompt exceeds 10000 characters.")
		return
	}
	httpapi.JSON(w, http.StatusOK, map[string]string{
		"originalPrompt": req.Prompt,
		"enhancedPrompt": enhanced,
	})
}
