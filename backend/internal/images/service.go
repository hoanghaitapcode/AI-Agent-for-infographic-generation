package images

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var (
	ErrAssetNotFound = errors.New("asset not found")
	ErrJobNotFound   = errors.New("job not found")
)

// Asset record metadata.
type Asset struct {
	ID          string    `json:"id"`
	ProjectID   *string   `json:"projectId,omitempty"`
	ContentHash string    `json:"contentHash"`
	MIMEType    string    `json:"mimeType"`
	SizeBytes   int64     `json:"sizeBytes"`
	StoragePath string    `json:"storagePath"`
	Prompt      *string   `json:"prompt,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
}

// Job record metadata.
type Job struct {
	ID              string    `json:"id"`
	DocumentID      *string   `json:"documentId,omitempty"`
	TargetElementID *string   `json:"targetElementId,omitempty"`
	IdempotencyKey  string    `json:"idempotencyKey"`
	ProviderJobID   string    `json:"providerJobId"`
	Status          string    `json:"status"` // "pending" | "done" | "failed"
	ResultAssetID   *string   `json:"resultAssetId,omitempty"`
	ResultAssetIDs  []string  `json:"resultAssetIds,omitempty"` // Danh sách các ảnh khi N >= 1
	AssetURL        string    `json:"assetUrl,omitempty"`
	AssetURLs       []string  `json:"assetUrls,omitempty"`
	ErrorMessage    string    `json:"errorMessage,omitempty"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

// GenerateOptions cấu hình các tham số tạo ảnh cho model GPTi2.
type GenerateOptions struct {
	Model      string `json:"model,omitempty"`
	Size       string `json:"size,omitempty"`
	Quality    string `json:"quality,omitempty"`
	Background string `json:"background,omitempty"`
	N          int    `json:"n,omitempty"`
}

// MemoryRepository là bộ lưu trữ in-memory cho Asset và Job (threadsafety với RWMutex).
type MemoryRepository struct {
	mu            sync.RWMutex
	assets        map[string]*Asset
	jobs          map[string]*Job
	jobsByIdempKey map[string]*Job
}

func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{
		assets:        make(map[string]*Asset),
		jobs:          make(map[string]*Job),
		jobsByIdempKey: make(map[string]*Job),
	}
}

func (r *MemoryRepository) SaveAsset(asset *Asset) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.assets[asset.ID] = asset
	if asset.ContentHash != "" {
		r.assets[asset.ContentHash] = asset
	}
	if asset.StoragePath != "" {
		r.assets[asset.StoragePath] = asset
		r.assets[filepath.Base(asset.StoragePath)] = asset
	}
	return nil
}

func (r *MemoryRepository) GetAsset(id string) (*Asset, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	asset, exists := r.assets[id]
	if !exists {
		baseWithoutExt := strings.TrimSuffix(id, filepath.Ext(id))
		asset, exists = r.assets[baseWithoutExt]
	}
	if !exists {
		return nil, ErrAssetNotFound
	}
	return asset, nil
}

func (r *MemoryRepository) SaveJob(job *Job) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.jobs[job.ID] = job
	if job.IdempotencyKey != "" {
		r.jobsByIdempKey[job.IdempotencyKey] = job
	}
	return nil
}

func (r *MemoryRepository) GetJob(id string) (*Job, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	job, exists := r.jobs[id]
	if !exists {
		return nil, ErrJobNotFound
	}
	return job, nil
}

func (r *MemoryRepository) GetJobByIdempotencyKey(key string) (*Job, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	job, exists := r.jobsByIdempKey[key]
	if !exists {
		return nil, ErrJobNotFound
	}
	return job, nil
}

// Service chứa nghiệp vụ xử lý Asset và Job sinh ảnh.
type Service struct {
	store   AssetStore
	adapter ImageAdapter
	repo    *MemoryRepository
}

func NewService(store AssetStore, adapter ImageAdapter, repo *MemoryRepository) *Service {
	if repo == nil {
		repo = NewMemoryRepository()
	}
	return &Service{
		store:   store,
		adapter: adapter,
		repo:    repo,
	}
}

// UploadAsset lưu trữ file asset byte và metadata.
func (s *Service) UploadAsset(ctx context.Context, data []byte, mimeType string, projectID *string, prompt *string) (*Asset, string, error) {
	if mimeType == "" {
		mimeType = http.DetectContentType(data)
	}

	hashBytes := sha256.Sum256(data)
	contentHash := hex.EncodeToString(hashBytes[:])

	storagePath, err := s.store.Save(ctx, contentHash, mimeType, data)
	currentStore := s.store
	if err != nil {
		slog.Error("Primary AssetStore.Save failed after retries, falling back to local FileStore", "err", err)
		fallbackStore := NewFileStore("./storage/assets", "/api/v1/assets/")
		filename, saveErr := fallbackStore.Save(ctx, contentHash, mimeType, data)
		if saveErr != nil {
			return nil, "", fmt.Errorf("failed to save asset to store: %w", saveErr)
		}
		// Đảm bảo storagePath bắt đầu bằng /api/v1/assets/ để client truy cập trực tiếp từ backend
		storagePath = "/api/v1/assets/" + filename
		currentStore = fallbackStore
	}

	assetID := fmt.Sprintf("asset-%s", contentHash[:16])

	// Nếu asset đã tồn tại trong repo, trả về trực tiếp
	if existing, err := s.repo.GetAsset(assetID); err == nil {
		return existing, currentStore.URL(existing.StoragePath), nil
	}

	asset := &Asset{
		ID:          assetID,
		ProjectID:   projectID,
		ContentHash: contentHash,
		MIMEType:    mimeType,
		SizeBytes:   int64(len(data)),
		StoragePath: storagePath,
		Prompt:      prompt,
		CreatedAt:   time.Now(),
	}

	if err := s.repo.SaveAsset(asset); err != nil {
		return nil, "", fmt.Errorf("failed to save asset metadata: %w", err)
	}

	return asset, currentStore.URL(storagePath), nil
}

// GetAsset Data trả về byte của asset.
func (s *Service) GetAssetData(ctx context.Context, id string) (*Asset, []byte, error) {
	asset, err := s.repo.GetAsset(id)
	if err != nil {
		return nil, nil, err
	}

	// Nếu asset là file lưu cục bộ (/api/v1/assets/filename.png)
	if strings.HasPrefix(asset.StoragePath, "/api/v1/assets/") {
		filename := strings.TrimPrefix(asset.StoragePath, "/api/v1/assets/")
		localStore := NewFileStore("./storage/assets", "/api/v1/assets/")
		data, err := localStore.Load(ctx, filename)
		if err == nil {
			return asset, data, nil
		}
	}

	data, err := s.store.Load(ctx, asset.StoragePath)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to load asset bytes: %w", err)
	}

	return asset, data, nil
}

// GenerateImage chuẩn hóa prompt và tạo một job sinh ảnh minh họa.
func (s *Service) GenerateImage(ctx context.Context, projectID string, targetElementID, prompt, idempotencyKey string, options ...GenerateOptions) (*Job, error) {
	var opts GenerateOptions
	if len(options) > 0 {
		opts = options[0]
	}

	normalizedPrompt, err := NormalizePrompt(prompt)
	if err != nil {
		return nil, fmt.Errorf("invalid prompt: %w", err)
	}

	if idempotencyKey != "" {
		if existing, err := s.repo.GetJobByIdempotencyKey(idempotencyKey); err == nil {
			return existing, nil
		}
	} else {
		idempotencyKey = fmt.Sprintf("idemp-%d", time.Now().UnixNano())
	}

	submitRes, err := s.adapter.Submit(ctx, GenerateRequest{
		Prompt:         normalizedPrompt,
		Model:          opts.Model,
		Size:           opts.Size,
		Quality:        opts.Quality,
		Background:     opts.Background,
		N:              opts.N,
		IdempotencyKey: idempotencyKey,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to submit image generation job: %w", err)
	}

	jobID := fmt.Sprintf("job-%s-%d", idempotencyKey, time.Now().UnixMilli())
	job := &Job{
		ID:              jobID,
		DocumentID:      &projectID,
		TargetElementID: &targetElementID,
		IdempotencyKey:  idempotencyKey,
		ProviderJobID:   submitRes.ProviderJobID,
		Status:          submitRes.Status,
		ErrorMessage:    submitRes.Error,
		CreatedAt:       time.Now(),
		UpdatedAt:       time.Now(),
	}

	// Nếu adapter hoàn thành ngay lập tức (sync 200 OK)
	if submitRes.Status == "done" {
		imagesToSave := submitRes.ImagesBytes
		if len(imagesToSave) == 0 && len(submitRes.ImageBytes) > 0 {
			imagesToSave = [][]byte{submitRes.ImageBytes}
		}

		for _, imgBytes := range imagesToSave {
			asset, _, uploadErr := s.UploadAsset(ctx, imgBytes, "image/png", &projectID, &normalizedPrompt)
			if uploadErr == nil {
				if job.ResultAssetID == nil {
					job.ResultAssetID = &asset.ID
				}
				job.ResultAssetIDs = append(job.ResultAssetIDs, asset.ID)
			} else {
				slog.Error("UploadAsset failed on sync generate", "err", uploadErr)
			}
		}
	}

	if err := s.repo.SaveJob(job); err != nil {
		return nil, fmt.Errorf("failed to save job: %w", err)
	}

	return job, nil
}

// GetJobStatus kiểm tra trạng thái job và tự động poll adapter nếu pending.
func (s *Service) GetJobStatus(ctx context.Context, jobID string) (*Job, string, error) {
	job, err := s.repo.GetJob(jobID)
	if err != nil {
		return nil, "", err
	}

	if job.Status == "pending" && job.ProviderJobID != "" {
		pollRes, err := s.adapter.Poll(ctx, job.ProviderJobID)
		if err != nil {
			slog.Error("adapter.Poll error", "err", err, "jobID", jobID)
		} else {
			if pollRes.Status == "done" {
				imagesToSave := pollRes.ImagesBytes
				if len(imagesToSave) == 0 && len(pollRes.ImageBytes) > 0 {
					imagesToSave = [][]byte{pollRes.ImageBytes}
				}

				prompt := "generated illustration"
				var savedAssetIDs []string

				for _, imgBytes := range imagesToSave {
					asset, _, uploadErr := s.UploadAsset(ctx, imgBytes, "image/png", job.DocumentID, &prompt)
					if uploadErr == nil {
						savedAssetIDs = append(savedAssetIDs, asset.ID)
					} else {
						slog.Error("UploadAsset failed for polled image", "err", uploadErr, "jobID", jobID)
					}
				}

				if len(savedAssetIDs) > 0 {
					job.Status = "done"
					job.ResultAssetID = &savedAssetIDs[0]
					job.ResultAssetIDs = savedAssetIDs
					job.UpdatedAt = time.Now()
					_ = s.repo.SaveJob(job)
				} else {
					slog.Error("UploadAsset failed for all polled images", "jobID", jobID)
					job.Status = "failed"
					job.ErrorMessage = "Lỗi lưu trữ ảnh được sinh"
					job.UpdatedAt = time.Now()
					_ = s.repo.SaveJob(job)
				}
			} else if pollRes.Status == "failed" {
				job.Status = "failed"
				job.ErrorMessage = pollRes.Error
				job.UpdatedAt = time.Now()
				_ = s.repo.SaveJob(job)
			}
		}
	}

	var assetURLs []string
	for _, aID := range job.ResultAssetIDs {
		if asset, err := s.repo.GetAsset(aID); err == nil {
			var u string
			if strings.HasPrefix(asset.StoragePath, "/api/v1/assets/") {
				u = asset.StoragePath
			} else {
				u = s.store.URL(asset.StoragePath)
			}
			assetURLs = append(assetURLs, u)
		}
	}
	job.AssetURLs = assetURLs

	var assetURL string
	if job.ResultAssetID != nil {
		if asset, err := s.repo.GetAsset(*job.ResultAssetID); err == nil {
			if strings.HasPrefix(asset.StoragePath, "/api/v1/assets/") {
				assetURL = asset.StoragePath
			} else {
				assetURL = s.store.URL(asset.StoragePath)
			}
		}
	} else if len(assetURLs) > 0 {
		assetURL = assetURLs[0]
	}
	job.AssetURL = assetURL

	return job, assetURL, nil
}
