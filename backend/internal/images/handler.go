package images

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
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
		http.Error(w, fmt.Sprintf(`{"error":"failed to parse form: %v"}`, err), http.StatusBadRequest)
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "missing 'file' field in multipart body"})
		return
	}
	defer file.Close()

	fileBytes, err := io.ReadAll(file)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "failed to read file bytes"})
		return
	}

	mimeType := header.Header.Get("Content-Type")
	if mimeType == "" {
		mimeType = http.DetectContentType(fileBytes)
	}

	var projectIDPtr *string
	if proj := r.FormValue("project_id"); proj != "" {
		projectIDPtr = &proj
	}

	var promptPtr *string
	if prompt := r.FormValue("prompt"); prompt != "" {
		promptPtr = &prompt
	}

	asset, url, err := h.service.UploadAsset(r.Context(), fileBytes, mimeType, projectIDPtr, promptPtr)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"assetId":   asset.ID,
		"url":       url,
		"mimeType":  asset.MIMEType,
		"sizeBytes": asset.SizeBytes,
		"createdAt": asset.CreatedAt,
	})
}

// GetAssetHandler (GET /api/v1/assets/{id})
func (h *Handler) GetAssetHandler(w http.ResponseWriter, r *http.Request) {
	assetID := chi.URLParam(r, "id")
	if assetID == "" {
		// Fallback nếu lấy từ path
		parts := strings.Split(r.URL.Path, "/")
		assetID = parts[len(parts)-1]
	}

	asset, data, err := h.service.GetAssetData(r.Context(), assetID)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		if errors.Is(err, ErrAssetNotFound) {
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "asset not found"})
		} else {
			w.WriteHeader(http.StatusInternalServerError)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		}
		return
	}

	w.Header().Set("Content-Type", asset.MIMEType)
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(data)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

type GenerateImageReq struct {
	TargetElementID string `json:"targetElementId"`
	Prompt          string `json:"prompt"`
	IdempotencyKey  string `json:"idempotencyKey"`
	Model           string `json:"model,omitempty"`
	Size            string `json:"size,omitempty"`
	Quality         string `json:"quality,omitempty"`
	Background      string `json:"background,omitempty"`
	N               int    `json:"n,omitempty"`
}

// GenerateImageHandler (POST /api/v1/projects/{id}/images/generate)
func (h *Handler) GenerateImageHandler(w http.ResponseWriter, r *http.Request) {
	projectID := chi.URLParam(r, "id")
	if projectID == "" {
		projectID = "default-project"
	}

	var req GenerateImageReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid json body"})
		return
	}

	job, err := h.service.GenerateImage(r.Context(), projectID, req.TargetElementID, req.Prompt, req.IdempotencyKey, GenerateOptions{
		Model:      req.Model,
		Size:       req.Size,
		Quality:    req.Quality,
		Background: req.Background,
		N:          req.N,
	})
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"jobId":         job.ID,
		"status":        job.Status,
		"providerJobId": job.ProviderJobID,
	})
}

// GetJobHandler (GET /api/v1/jobs/{jobId})
func (h *Handler) GetJobHandler(w http.ResponseWriter, r *http.Request) {
	jobID := chi.URLParam(r, "jobId")
	if jobID == "" {
		parts := strings.Split(r.URL.Path, "/")
		jobID = parts[len(parts)-1]
	}

	job, assetURL, err := h.service.GetJobStatus(r.Context(), jobID)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		if errors.Is(err, ErrJobNotFound) {
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "job not found"})
		} else {
			w.WriteHeader(http.StatusInternalServerError)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		}
		return
	}

	resp := map[string]any{
		"jobId":     job.ID,
		"status":    job.Status,
		"createdAt": job.CreatedAt,
		"updatedAt": job.UpdatedAt,
	}

	if job.ResultAssetID != nil {
		resp["resultAssetId"] = *job.ResultAssetID
		resp["assetUrl"] = assetURL
	}
	if len(job.ResultAssetIDs) > 0 {
		resp["resultAssetIds"] = job.ResultAssetIDs
	}
	if len(job.AssetURLs) > 0 {
		resp["assetUrls"] = job.AssetURLs
		if resp["assetUrl"] == nil || resp["assetUrl"] == "" {
			resp["assetUrl"] = job.AssetURLs[0]
		}
	}
	if job.ErrorMessage != "" {
		resp["error"] = job.ErrorMessage
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(resp)
}
