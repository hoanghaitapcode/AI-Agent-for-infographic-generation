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
	ErrorMessage    string    `json:"errorMessage,omitempty"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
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
		slog.Error("Primary AssetStore.Save failed, falling back to local FileStore", "err", err)
		fallbackStore := NewFileStore("./storage/assets", "/api/v1/assets/")
		storagePath, err = fallbackStore.Save(ctx, contentHash, mimeType, data)
		if err != nil {
			return nil, "", fmt.Errorf("failed to save asset to store: %w", err)
		}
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

	data, err := s.store.Load(ctx, asset.StoragePath)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to load asset bytes: %w", err)
	}

	return asset, data, nil
}

// GenerateImage chuẩn hóa prompt và tạo một job sinh ảnh minh họa.
func (s *Service) GenerateImage(ctx context.Context, projectID string, targetElementID, prompt, idempotencyKey string) (*Job, error) {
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
	if submitRes.Status == "done" && len(submitRes.ImageBytes) > 0 {
		asset, _, uploadErr := s.UploadAsset(ctx, submitRes.ImageBytes, "image/png", &projectID, &normalizedPrompt)
		if uploadErr == nil {
			job.ResultAssetID = &asset.ID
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
			if pollRes.Status == "done" && len(pollRes.ImageBytes) > 0 {
				prompt := "generated illustration"
				asset, _, uploadErr := s.UploadAsset(ctx, pollRes.ImageBytes, "image/png", job.DocumentID, &prompt)
				if uploadErr == nil {
					job.Status = "done"
					job.ResultAssetID = &asset.ID
					job.UpdatedAt = time.Now()
					_ = s.repo.SaveJob(job)
				} else {
					slog.Error("UploadAsset failed", "err", uploadErr, "jobID", jobID)
					job.Status = "failed"
					job.ErrorMessage = fmt.Sprintf("Lỗi lưu trữ ảnh: %v", uploadErr)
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

	var assetURL string
	if job.ResultAssetID != nil {
		if asset, err := s.repo.GetAsset(*job.ResultAssetID); err == nil {
			assetURL = s.store.URL(asset.StoragePath)
		}
	}

	return job, assetURL, nil
}
