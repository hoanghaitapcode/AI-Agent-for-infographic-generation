package images

import (
	"errors"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"
	"infocraft.local/api/internal/platform/httpapi"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

// UploadAssetHandler (POST /api/v1/assets/upload)
func (h *Handler) UploadAssetHandler(w http.ResponseWriter, r *http.Request) {
	// Parse multipart form (max 10MB)
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		httpapi.Error(w, http.StatusBadRequest, "invalid_request", "Failed to parse multipart form.")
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

	mimeType := header.Header.Get("Content-Type")
	if mimeType == "" {
		mimeType = http.DetectContentType(fileBytes)
	}

	var promptPtr *string
	if prompt := r.FormValue("prompt"); prompt != "" {
		promptPtr = &prompt
	}

	asset, url, err := h.service.UploadAsset(r.Context(), fileBytes, mimeType, projUUID.String(), promptPtr)
	if err != nil {
		httpapi.ServiceError(w, r, err)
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

	asset, data, err := h.service.GetAssetData(r.Context(), assetUUID.String())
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

	job, err := h.service.GenerateImage(r.Context(), projUUID.String(), targetID, req.BaseRevision, req.Prompt, req.IdempotencyKey)
	if err != nil {
		httpapi.ServiceError(w, r, err)
		return
	}

	httpapi.JSON(w, http.StatusAccepted, map[string]any{
		"jobId":         job.ID,
		"status":        job.Status,
		"projectId":     job.ProjectID,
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

	job, assetURL, err := h.service.GetJobStatus(r.Context(), jobUUID.String())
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
