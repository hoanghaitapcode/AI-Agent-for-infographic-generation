package images

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/platform/dbgen"
)

var (
	ErrAssetNotFound    = errors.New("asset not found")
	ErrJobNotFound      = errors.New("job not found")
	ErrProjectNotFound  = errors.New("project not found")
	ErrFileTooLarge     = errors.New("file exceeds 10 MiB limit")
	ErrInvalidMediaType = errors.New("unsupported image format")
)

func newUUID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%08x-%04x-4%03x-%04x-%012x", time.Now().UnixNano(), 0, 0, 0, 0)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// Asset record metadata.
type Asset struct {
	ID          string    `json:"assetId"`
	ProjectID   string    `json:"projectId"`
	ContentHash string    `json:"contentHash"`
	MIMEType    string    `json:"mimeType"`
	SizeBytes   int64     `json:"sizeBytes"`
	StoragePath string    `json:"storagePath"`
	Prompt      *string   `json:"prompt,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
}

// Job record metadata.
type Job struct {
	ID              string    `json:"jobId"`
	ProjectID       string    `json:"projectId"`
	TargetID        string    `json:"targetId"`
	BaseRevision    int64     `json:"baseRevision"`
	IdempotencyKey  string    `json:"idempotencyKey"`
	ProviderJobID   string    `json:"providerJobId"`
	Status          string    `json:"status"` // "queued" | "running" | "succeeded" | "failed" | "cancelled"
	ResultAssetID   *string   `json:"resultAssetId,omitempty"`
	ErrorMessage    string    `json:"error,omitempty"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

type Repository interface {
	CreateAsset(ctx context.Context, asset *Asset) error
	GetAssetByIDAndOwner(ctx context.Context, id string, ownerID string) (*Asset, error)
	GetAssetByID(ctx context.Context, id string) (*Asset, error)
	GetAssetByProjectAndHash(ctx context.Context, projectID string, contentHash string) (*Asset, error)
	SaveJob(ctx context.Context, job *Job) error
	GetJob(ctx context.Context, id string) (*Job, error)
	GetJobByIdempotencyKey(ctx context.Context, key string) (*Job, error)
	VerifyProjectOwner(ctx context.Context, projectID string, ownerID string) bool
}

// MemoryRepository là bộ lưu trữ in-memory cho Asset và Job (threadsafety với RWMutex).
type MemoryRepository struct {
	mu             sync.RWMutex
	assets         map[string]*Asset
	jobs           map[string]*Job
	jobsByIdempKey map[string]*Job
}

func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{
		assets:         make(map[string]*Asset),
		jobs:           make(map[string]*Job),
		jobsByIdempKey: make(map[string]*Job),
	}
}

func (r *MemoryRepository) CreateAsset(ctx context.Context, asset *Asset) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.assets[asset.ID] = asset
	return nil
}

func (r *MemoryRepository) GetAssetByIDAndOwner(ctx context.Context, id string, ownerID string) (*Asset, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	asset, exists := r.assets[id]
	if !exists {
		return nil, ErrAssetNotFound
	}
	return asset, nil
}

func (r *MemoryRepository) GetAssetByID(ctx context.Context, id string) (*Asset, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	asset, exists := r.assets[id]
	if !exists {
		return nil, ErrAssetNotFound
	}
	return asset, nil
}

func (r *MemoryRepository) GetAssetByProjectAndHash(ctx context.Context, projectID string, contentHash string) (*Asset, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, a := range r.assets {
		if a.ProjectID == projectID && a.ContentHash == contentHash {
			return a, nil
		}
	}
	return nil, ErrAssetNotFound
}

func (r *MemoryRepository) SaveJob(ctx context.Context, job *Job) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.jobs[job.ID] = job
	if job.IdempotencyKey != "" {
		r.jobsByIdempKey[job.IdempotencyKey] = job
	}
	return nil
}

func (r *MemoryRepository) GetJob(ctx context.Context, id string) (*Job, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	job, exists := r.jobs[id]
	if !exists {
		return nil, ErrJobNotFound
	}
	return job, nil
}

func (r *MemoryRepository) GetJobByIdempotencyKey(ctx context.Context, key string) (*Job, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	job, exists := r.jobsByIdempKey[key]
	if !exists {
		return nil, ErrJobNotFound
	}
	return job, nil
}

func (r *MemoryRepository) VerifyProjectOwner(ctx context.Context, projectID string, ownerID string) bool {
	return true
}

// DBRepository quản lý metadata qua PostgreSQL.
type DBRepository struct {
	queries *dbgen.Queries
	db      dbgen.DBTX
}

func NewDBRepository(db dbgen.DBTX) *DBRepository {
	return &DBRepository{
		queries: dbgen.New(db),
		db:      db,
	}
}

func (r *DBRepository) CreateAsset(ctx context.Context, asset *Asset) error {
	var assetUUID, projUUID pgtype.UUID
	if err := assetUUID.Scan(asset.ID); err != nil {
		return fmt.Errorf("invalid asset UUID: %w", err)
	}
	if err := projUUID.Scan(asset.ProjectID); err != nil {
		return fmt.Errorf("invalid project UUID: %w", err)
	}
	prompt := pgtype.Text{}
	if asset.Prompt != nil {
		prompt = pgtype.Text{String: *asset.Prompt, Valid: true}
	}
	_, err := r.queries.CreateAsset(ctx, dbgen.CreateAssetParams{
		ID:            assetUUID,
		ProjectID:     projUUID,
		StorageBucket: "assets",
		StoragePath:   asset.StoragePath,
		MimeType:      asset.MIMEType,
		SizeBytes:     asset.SizeBytes,
		ContentHash:   asset.ContentHash,
		Source:        "upload",
		Prompt:        prompt,
	})
	return err
}

func (r *DBRepository) GetAssetByIDAndOwner(ctx context.Context, id string, ownerID string) (*Asset, error) {
	var assetUUID, ownerUUID pgtype.UUID
	if err := assetUUID.Scan(id); err != nil {
		return nil, ErrAssetNotFound
	}
	if err := ownerUUID.Scan(ownerID); err != nil {
		return nil, ErrAssetNotFound
	}
	row, err := r.queries.GetAssetByIDAndOwner(ctx, dbgen.GetAssetByIDAndOwnerParams{
		ID:      assetUUID,
		OwnerID: ownerUUID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrAssetNotFound
		}
		return nil, err
	}
	return mapDBAssetToAsset(row), nil
}

func (r *DBRepository) GetAssetByID(ctx context.Context, id string) (*Asset, error) {
	var assetUUID pgtype.UUID
	if err := assetUUID.Scan(id); err != nil {
		return nil, ErrAssetNotFound
	}
	row, err := r.queries.GetAssetByID(ctx, assetUUID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrAssetNotFound
		}
		return nil, err
	}
	return mapDBAssetToAsset(row), nil
}

func (r *DBRepository) GetAssetByProjectAndHash(ctx context.Context, projectID string, contentHash string) (*Asset, error) {
	var projUUID pgtype.UUID
	if err := projUUID.Scan(projectID); err != nil {
		return nil, ErrAssetNotFound
	}
	row, err := r.queries.GetAssetByProjectAndHash(ctx, dbgen.GetAssetByProjectAndHashParams{
		ProjectID:   projUUID,
		ContentHash: contentHash,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrAssetNotFound
		}
		return nil, err
	}
	return mapDBAssetToAsset(row), nil
}

func (r *DBRepository) SaveJob(ctx context.Context, job *Job) error {
	return nil
}

func (r *DBRepository) GetJob(ctx context.Context, id string) (*Job, error) {
	return nil, ErrJobNotFound
}

func (r *DBRepository) GetJobByIdempotencyKey(ctx context.Context, key string) (*Job, error) {
	return nil, ErrJobNotFound
}

func (r *DBRepository) VerifyProjectOwner(ctx context.Context, projectID string, ownerID string) bool {
	var projUUID, ownerUUID pgtype.UUID
	if projUUID.Scan(projectID) != nil || ownerUUID.Scan(ownerID) != nil {
		return false
	}
	_, err := r.queries.GetProjectByIDAndOwner(ctx, dbgen.GetProjectByIDAndOwnerParams{
		ID:      projUUID,
		OwnerID: ownerUUID,
	})
	return err == nil
}

func mapDBAssetToAsset(row dbgen.Asset) *Asset {
	var prompt *string
	if row.Prompt.Valid {
		prompt = &row.Prompt.String
	}
	var idStr, projStr string
	_ = row.ID.Scan(&idStr)
	_ = row.ProjectID.Scan(&projStr)
	return &Asset{
		ID:          idStr,
		ProjectID:   projStr,
		ContentHash: row.ContentHash,
		MIMEType:    row.MimeType,
		SizeBytes:   row.SizeBytes,
		StoragePath: row.StoragePath,
		Prompt:      prompt,
		CreatedAt:   row.CreatedAt.Time,
	}
}

// Service chứa nghiệp vụ xử lý Asset và Job sinh ảnh.
type Service struct {
	store   AssetStore
	adapter ImageAdapter
	repo    Repository
}

func NewService(store AssetStore, adapter ImageAdapter, repo Repository) *Service {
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
func (s *Service) UploadAsset(ctx context.Context, ownerID string, projectID string, data []byte, headerMime string, prompt *string) (*Asset, string, error) {
	if projectID == "" {
		return nil, "", errors.New("projectId is required")
	}

	if ownerID != "" {
		if !s.repo.VerifyProjectOwner(ctx, projectID, ownerID) {
			return nil, "", ErrProjectNotFound
		}
	}

	// 10 MiB limit check
	if len(data) > 10*1024*1024 {
		return nil, "", ErrFileTooLarge
	}

	// Strict image MIME validation (PNG & JPEG only)
	detectedMime := http.DetectContentType(data)
	finalMime := detectedMime
	if !isSupportedImageMIME(detectedMime) && !isSupportedImageMIME(headerMime) {
		return nil, "", ErrInvalidMediaType
	}
	if isSupportedImageMIME(detectedMime) {
		finalMime = detectedMime
	} else {
		finalMime = headerMime
	}

	hashBytes := sha256.Sum256(data)
	contentHash := hex.EncodeToString(hashBytes[:])

	// Deduplication check per project
	if existing, err := s.repo.GetAssetByProjectAndHash(ctx, projectID, contentHash); err == nil && existing != nil {
		return existing, s.store.URL(existing.StoragePath), nil
	}

	storagePath, err := s.store.Save(ctx, projectID, contentHash, finalMime, data)
	if err != nil {
		return nil, "", fmt.Errorf("failed to save asset to store: %w", err)
	}

	assetID := newUUID()
	asset := &Asset{
		ID:          assetID,
		ProjectID:   projectID,
		ContentHash: contentHash,
		MIMEType:    finalMime,
		SizeBytes:   int64(len(data)),
		StoragePath: storagePath,
		Prompt:      prompt,
		CreatedAt:   time.Now(),
	}

	if err := s.repo.CreateAsset(ctx, asset); err != nil {
		// Clean up stored file if DB insert fails
		_ = s.store.Delete(ctx, storagePath)
		return nil, "", fmt.Errorf("failed to save asset metadata: %w", err)
	}

	return asset, s.store.URL(storagePath), nil
}

func isSupportedImageMIME(mime string) bool {
	clean := strings.ToLower(strings.TrimSpace(mime))
	return clean == "image/png" || clean == "image/jpeg" || clean == "image/jpg"
}

// GetAssetData trả về byte của asset.
func (s *Service) GetAssetData(ctx context.Context, ownerID string, id string) (*Asset, []byte, error) {
	var asset *Asset
	var err error

	if ownerID != "" {
		asset, err = s.repo.GetAssetByIDAndOwner(ctx, id, ownerID)
	} else {
		asset, err = s.repo.GetAssetByID(ctx, id)
	}
	if err != nil {
		return nil, nil, ErrAssetNotFound
	}

	data, err := s.store.Load(ctx, asset.StoragePath)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to load asset bytes: %w", err)
	}

	return asset, data, nil
}

// GenerateImage tạo một job sinh ảnh minh họa.
func (s *Service) GenerateImage(ctx context.Context, projectID string, targetID string, baseRevision int64, prompt, idempotencyKey string) (*Job, error) {
	if projectID == "" {
		return nil, errors.New("projectId is required")
	}
	if targetID == "" {
		return nil, errors.New("targetId is required")
	}

	if idempotencyKey != "" {
		if existing, err := s.repo.GetJobByIdempotencyKey(ctx, idempotencyKey); err == nil {
			return existing, nil
		}
	} else {
		idempotencyKey = newUUID()
	}

	submitRes, err := s.adapter.Submit(ctx, GenerateRequest{
		Prompt:         prompt,
		IdempotencyKey: idempotencyKey,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to submit image generation job: %w", err)
	}

	status := submitRes.Status
	if status == "" || status == "pending" {
		status = "queued"
	}

	jobID := newUUID()
	job := &Job{
		ID:             jobID,
		ProjectID:      projectID,
		TargetID:       targetID,
		BaseRevision:   baseRevision,
		IdempotencyKey: idempotencyKey,
		ProviderJobID:  submitRes.ProviderJobID,
		Status:         status,
		CreatedAt:      time.Now(),
		UpdatedAt:      time.Now(),
	}

	if err := s.repo.SaveJob(ctx, job); err != nil {
		return nil, fmt.Errorf("failed to save job: %w", err)
	}

	return job, nil
}

// GetJobStatus kiểm tra trạng thái job và tự động poll adapter nếu queued/running.
func (s *Service) GetJobStatus(ctx context.Context, jobID string) (*Job, string, error) {
	job, err := s.repo.GetJob(ctx, jobID)
	if err != nil {
		return nil, "", err
	}

	if (job.Status == "queued" || job.Status == "running" || job.Status == "pending") && job.ProviderJobID != "" {
		pollRes, err := s.adapter.Poll(ctx, job.ProviderJobID)
		if err == nil {
			if (pollRes.Status == "succeeded" || pollRes.Status == "done") && len(pollRes.ImageBytes) > 0 {
				prompt := "generated illustration"
				asset, _, err := s.UploadAsset(ctx, "", job.ProjectID, pollRes.ImageBytes, "image/png", &prompt)
				if err == nil {
					job.Status = "succeeded"
					job.ResultAssetID = &asset.ID
					job.UpdatedAt = time.Now()
					_ = s.repo.SaveJob(ctx, job)
				}
			} else if pollRes.Status == "failed" {
				job.Status = "failed"
				job.ErrorMessage = pollRes.Error
				job.UpdatedAt = time.Now()
				_ = s.repo.SaveJob(ctx, job)
			} else if pollRes.Status == "cancelled" {
				job.Status = "cancelled"
				job.UpdatedAt = time.Now()
				_ = s.repo.SaveJob(ctx, job)
			}
		}
	}

	var assetURL string
	if job.ResultAssetID != nil {
		if asset, err := s.repo.GetAssetByID(ctx, *job.ResultAssetID); err == nil {
			assetURL = s.store.URL(asset.StoragePath)
		}
	}

	return job, assetURL, nil
}
