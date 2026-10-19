package images

import (
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"infocraft.local/api/internal/platform/httpapi"
	"infocraft.local/api/internal/platform/identity"
)

type Handler struct {
	service *Service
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
	// Parse multipart form (max 10MB)
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		httpapi.Error(w, http.StatusRequestEntityTooLarge, "payload_too_large", "File exceeds 10 MiB limit.")
		return
	}

	projStr := r.FormValue("projectId")
	if projStr == "" {
		projStr = r.FormValue("project_id")
	}

	projUUID, ok := httpapi.UUID(w, projStr)
	if !ok {
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		httpapi.Error(w, http.StatusBadRequest, "missing_file", "Missing 'file' field in multipart body.")
		return
	}
	defer file.Close()

	fileBytes, err := io.ReadAll(file)
	if err != nil {
		httpapi.Error(w, http.StatusInternalServerError, "read_error", "Failed to read uploaded file content.")
		return
	}

	headerMime := header.Header.Get("Content-Type")

	var promptPtr *string
	if prompt := r.FormValue("prompt"); prompt != "" {
		promptPtr = &prompt
	}

	ownerID := ownerIDFromContext(r)
	asset, url, err := h.service.UploadAsset(r.Context(), ownerID, projUUID.String(), fileBytes, headerMime, promptPtr)
	if err != nil {
		if errors.Is(err, ErrProjectNotFound) {
			httpapi.Error(w, http.StatusNotFound, "not_found", "Project not found.")
		} else if errors.Is(err, ErrFileTooLarge) {
			httpapi.Error(w, http.StatusRequestEntityTooLarge, "payload_too_large", "File exceeds maximum allowed size of 10 MiB.")
		} else if errors.Is(err, ErrInvalidMediaType) {
			httpapi.Error(w, http.StatusUnprocessableEntity, "invalid_media_type", "Unsupported image format. Only PNG and JPEG are allowed.")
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
	TargetID        string `json:"targetId"`
	TargetElementID string `json:"targetElementId"`
	BaseRevision    int64  `json:"baseRevision"`
	Prompt          string `json:"prompt"`
	IdempotencyKey  string `json:"idempotencyKey"`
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

	targetID := req.TargetID
	if targetID == "" {
		targetID = req.TargetElementID
	}
	if targetID == "" {
		httpapi.Error(w, http.StatusBadRequest, "invalid_request", "targetId is required.")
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
	job, err := h.service.GenerateImage(r.Context(), ownerID, projUUID.String(), targetID, req.BaseRevision, req.Prompt, req.IdempotencyKey, artifactID)
	if err != nil {
		if errors.Is(err, ErrIdempotencyConflict) {
			httpapi.Error(w, http.StatusConflict, "idempotency_conflict", "Idempotency key reused with different payload.")
		} else if errors.Is(err, ErrProjectNotFound) {
			httpapi.Error(w, http.StatusNotFound, "not_found", "Project not found.")
		} else if errors.Is(err, ErrDocumentChanged) {
			httpapi.Error(w, http.StatusConflict, "revision_conflict", err.Error())
		} else {
			httpapi.ServiceError(w, r, err)
		}
		return
	}

	httpapi.JSON(w, http.StatusAccepted, map[string]any{
		"jobId":         job.ID,
		"status":        job.Status,
		"projectId":     job.ProjectID,
		"artifactId":    job.DocumentID,
		"targetId":      job.TargetID,
		"baseRevision":  job.BaseRevision,
		"providerJobId": job.ProviderJobID,
	})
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
			httpapi.ServiceError(w, r, err)
		}
		return
	}

	resp := map[string]any{
		"jobId":        job.ID,
		"status":       job.Status,
		"projectId":    job.ProjectID,
		"artifactId":   job.DocumentID,
		"targetId":     job.TargetID,
		"baseRevision": job.BaseRevision,
		"createdAt":    job.CreatedAt,
		"updatedAt":    job.UpdatedAt,
	}

	if job.ResultAssetID != nil {
		resp["resultAssetId"] = *job.ResultAssetID
		resp["assetUrl"] = assetURL
	}
	if job.ErrorMessage != "" {
		resp["error"] = job.ErrorMessage
	}

	httpapi.JSON(w, http.StatusOK, resp)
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
	job, err := h.service.LatestArtifactJob(r.Context(), project.String(), ownerIDFromContext(r), artifact.String())
	if err != nil {
		if errors.Is(err, ErrProjectNotFound) {
			httpapi.Error(w, 404, "not_found", "Artifact not found.")
		} else {
			httpapi.ServiceError(w, r, err)
		}
		return
	}
	httpapi.JSON(w, 200, map[string]any{"job": job})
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

	enhanced, err := h.service.EnhancePrompt(r.Context(), req.Prompt)
	if err != nil {
		if errors.Is(err, ErrGeminiKeyMissing) {
			httpapi.Error(w, http.StatusBadRequest, "gemini_not_configured", "GEMINI_API_KEY chưa được cấu hình trong backend/.env.")
			return
		}
		httpapi.Error(w, http.StatusInternalServerError, "enhance_failed", err.Error())
		return
	}

	httpapi.JSON(w, http.StatusOK, map[string]string{
		"originalPrompt": req.Prompt,
		"enhancedPrompt": enhanced,
	})
}
