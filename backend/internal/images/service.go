package images

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/platform/dbgen"
)

var (
	ErrAssetNotFound       = errors.New("asset not found")
	ErrJobNotFound         = errors.New("job not found")
	ErrProjectNotFound     = errors.New("project not found")
	ErrFileTooLarge        = errors.New("file exceeds 10 MiB limit")
	ErrInvalidMediaType    = errors.New("unsupported image format")
	ErrIdempotencyConflict = errors.New("idempotency key reused with different payload")
	ErrDocumentChanged     = errors.New("artifact document changed or target unavailable")
	ErrProviderUnavailable = errors.New("image generation provider is currently unavailable")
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

func uuidToString(u pgtype.UUID) string {
	if !u.Valid {
		return ""
	}
	src := u.Bytes
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		src[0:4], src[4:6], src[6:8], src[8:10], src[10:16])
}

// Asset record metadata.
type Asset struct {
	ID          string    `json:"assetId"`
	ProjectID   string    `json:"projectId"`
	ContentHash string    `json:"contentHash"`
	MIMEType    string    `json:"mimeType"`
	SizeBytes   int64     `json:"sizeBytes"`
	StoragePath string    `json:"storagePath"`
	Source      string    `json:"source"`
	Prompt      *string   `json:"prompt,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
}

// Job record metadata.
type Job struct {
	ID             string    `json:"jobId"`
	ProjectID      string    `json:"projectId"`
	DocumentID     string    `json:"artifactId,omitempty"`
	TargetID       string    `json:"targetId"`
	BaseRevision   int64     `json:"baseRevision"`
	IdempotencyKey string    `json:"idempotencyKey"`
	ProviderJobID  string    `json:"providerJobId"`
	ProviderMode   string    `json:"providerMode"` // "mock" | "real"
	Status         string    `json:"status"`       // "queued" | "running" | "succeeded" | "failed" | "cancelled"
	ResultAssetID  *string   `json:"resultAssetId,omitempty"`
	ErrorMessage   string    `json:"error,omitempty"`
	Prompt         string    `json:"prompt,omitempty"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

type Repository interface {
	CreateAsset(ctx context.Context, asset *Asset) error
	GetAssetByIDAndOwner(ctx context.Context, id string, ownerID string) (*Asset, error)
	GetAssetByID(ctx context.Context, id string) (*Asset, error)
	GetAssetByProjectAndHash(ctx context.Context, projectID string, contentHash string) (*Asset, error)
	CreateJob(ctx context.Context, job *Job) error
	SaveJob(ctx context.Context, job *Job) error
	GetJobByIDAndOwner(ctx context.Context, id string, ownerID string) (*Job, error)
	GetJobByID(ctx context.Context, id string) (*Job, error)
	GetJobByIdempotencyKey(ctx context.Context, projectID string, key string) (*Job, error)
	VerifyProjectOwner(ctx context.Context, projectID string, ownerID string) bool
}

// MemoryRepository là bộ lưu trữ in-memory cho Asset và Job (threadsafety với RWMutex).
type MemoryRepository struct {
	mu             sync.RWMutex
	assets         map[string]*Asset
	jobs           map[string]*Job
	jobsByIdempKey map[string]*Job
	projects       map[string]string
}

func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{
		assets:         make(map[string]*Asset),
		jobs:           make(map[string]*Job),
		jobsByIdempKey: make(map[string]*Job),
		projects:       make(map[string]string),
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

func (r *MemoryRepository) CreateJob(ctx context.Context, job *Job) error {
	return r.SaveJob(ctx, job)
}

func (r *MemoryRepository) SaveJob(ctx context.Context, job *Job) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.jobs[job.ID] = job
	if job.IdempotencyKey != "" {
		mapKey := job.ProjectID + ":" + job.IdempotencyKey
		r.jobsByIdempKey[mapKey] = job
	}
	return nil
}

func (r *MemoryRepository) GetJobByIDAndOwner(ctx context.Context, id string, ownerID string) (*Job, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	job, exists := r.jobs[id]
	if !exists {
		return nil, ErrJobNotFound
	}
	return job, nil
}

func (r *MemoryRepository) GetJobByID(ctx context.Context, id string) (*Job, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	job, exists := r.jobs[id]
	if !exists {
		return nil, ErrJobNotFound
	}
	return job, nil
}

func (r *MemoryRepository) GetJobByIdempotencyKey(ctx context.Context, projectID string, key string) (*Job, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	mapKey := projectID + ":" + key
	job, exists := r.jobsByIdempKey[mapKey]
	if !exists {
		return nil, ErrJobNotFound
	}
	return job, nil
}

func (r *MemoryRepository) SetProjectOwner(projectID string, ownerID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.projects[projectID] = ownerID
}

func (r *MemoryRepository) VerifyProjectOwner(ctx context.Context, projectID string, ownerID string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if len(r.projects) == 0 {
		return true
	}
	owner, exists := r.projects[projectID]
	if !exists {
		return false
	}
	if ownerID != "" && owner != ownerID {
		return false
	}
	return true
}

func (r *MemoryRepository) CreateProject(projectID string, ownerID string) {
	r.SetProjectOwner(projectID, ownerID)
}

func (r *MemoryRepository) AllJobs() []*Job {
	r.mu.RLock()
	defer r.mu.RUnlock()
	jobs := make([]*Job, 0, len(r.jobs))
	for _, j := range r.jobs {
		jobs = append(jobs, j)
	}
	return jobs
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
	source := asset.Source
	if source == "" {
		source = "upload"
	}
	_, err := r.queries.CreateAsset(ctx, dbgen.CreateAssetParams{
		ID:            assetUUID,
		ProjectID:     projUUID,
		StorageBucket: "assets",
		StoragePath:   asset.StoragePath,
		MimeType:      asset.MIMEType,
		SizeBytes:     asset.SizeBytes,
		ContentHash:   asset.ContentHash,
		Source:        source,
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

func (r *DBRepository) CreateJob(ctx context.Context, job *Job) error {
	var jobUUID, projUUID pgtype.UUID
	if err := jobUUID.Scan(job.ID); err != nil {
		return fmt.Errorf("invalid job UUID: %w", err)
	}
	if err := projUUID.Scan(job.ProjectID); err != nil {
		return fmt.Errorf("invalid project UUID: %w", err)
	}

	var docUUID pgtype.UUID
	if job.DocumentID != "" {
		if err := docUUID.Scan(job.DocumentID); err != nil {
			return err
		}
	} else {
		if err := r.db.QueryRow(ctx, `SELECT id FROM documents WHERE project_id=$1 ORDER BY created_at,id LIMIT 1`, projUUID).Scan(&docUUID); err != nil {
			return fmt.Errorf("failed to get document for project: %w", err)
		}
	}

	providerMode := job.ProviderMode
	if providerMode == "" {
		if strings.HasPrefix(job.ProviderJobID, "mock-") {
			providerMode = "mock"
		} else if job.ProviderJobID != "" {
			providerMode = "real"
		} else {
			providerMode = "mock"
		}
	}

	payloadMap := map[string]any{
		"targetId":     job.TargetID,
		"baseRevision": job.BaseRevision,
		"prompt":       job.Prompt,
		"providerMode": providerMode,
	}
	payloadBytes, _ := json.Marshal(payloadMap)

	providerJobID := pgtype.Text{}
	if job.ProviderJobID != "" {
		providerJobID = pgtype.Text{String: job.ProviderJobID, Valid: true}
	}

	kind := "generate_image"
	provider := providerMode
	if provider == "real" {
		provider = "gpti2"
	}

	_, err := r.queries.CreateJob(ctx, dbgen.CreateJobParams{
		ID:             jobUUID,
		ProjectID:      projUUID,
		DocumentID:     docUUID,
		Kind:           kind,
		Status:         job.Status,
		IdempotencyKey: job.IdempotencyKey,
		RequestPayload: payloadBytes,
		Provider:       provider,
		ProviderJobID:  providerJobID,
		TargetID:       job.TargetID,
		BaseRevision:   int32(job.BaseRevision),
	})
	return err
}

func (r *DBRepository) SaveJob(ctx context.Context, job *Job) error {
	var jobUUID pgtype.UUID
	if err := jobUUID.Scan(job.ID); err != nil {
		return fmt.Errorf("invalid job UUID: %w", err)
	}

	providerJobID := pgtype.Text{}
	if job.ProviderJobID != "" {
		providerJobID = pgtype.Text{String: job.ProviderJobID, Valid: true}
	}

	resultAssetID := pgtype.UUID{}
	if job.ResultAssetID != nil && *job.ResultAssetID != "" {
		_ = resultAssetID.Scan(*job.ResultAssetID)
	}

	errMsg := pgtype.Text{}
	if job.ErrorMessage != "" {
		errMsg = pgtype.Text{String: job.ErrorMessage, Valid: true}
	}

	_, err := r.queries.UpdateJobStatus(ctx, dbgen.UpdateJobStatusParams{
		ID:            jobUUID,
		Status:        job.Status,
		ProviderJobID: providerJobID,
		ResultAssetID: resultAssetID,
		ErrorMessage:  errMsg,
	})
	return err
}

func (r *DBRepository) GetJobByIDAndOwner(ctx context.Context, id string, ownerID string) (*Job, error) {
	var jobUUID, ownerUUID pgtype.UUID
	if err := jobUUID.Scan(id); err != nil {
		return nil, ErrJobNotFound
	}
	if err := ownerUUID.Scan(ownerID); err != nil {
		return nil, ErrJobNotFound
	}
	row, err := r.queries.GetJobByIDAndOwner(ctx, dbgen.GetJobByIDAndOwnerParams{
		ID:      jobUUID,
		OwnerID: ownerUUID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrJobNotFound
		}
		return nil, err
	}
	return mapDBJobToJob(row), nil
}

func (r *DBRepository) GetJobByID(ctx context.Context, id string) (*Job, error) {
	var jobUUID pgtype.UUID
	if err := jobUUID.Scan(id); err != nil {
		return nil, ErrJobNotFound
	}
	row, err := r.queries.GetJobByID(ctx, jobUUID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrJobNotFound
		}
		return nil, err
	}
	return mapDBJobToJob(row), nil
}

func (r *DBRepository) GetJobByIdempotencyKey(ctx context.Context, projectID string, key string) (*Job, error) {
	var projUUID pgtype.UUID
	if err := projUUID.Scan(projectID); err != nil {
		return nil, ErrJobNotFound
	}
	row, err := r.queries.GetJobByIdempotencyKey(ctx, dbgen.GetJobByIdempotencyKeyParams{
		ProjectID:      projUUID,
		IdempotencyKey: key,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrJobNotFound
		}
		return nil, err
	}
	return mapDBJobToJob(row), nil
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
	idStr := uuidToString(row.ID)
	projStr := uuidToString(row.ProjectID)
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

func mapDBJobToJob(row dbgen.Job) *Job {
	idStr := uuidToString(row.ID)
	projStr := uuidToString(row.ProjectID)

	var providerJobID string
	if row.ProviderJobID.Valid {
		providerJobID = row.ProviderJobID.String
	}

	var resultAssetID *string
	if row.ResultAssetID.Valid {
		s := uuidToString(row.ResultAssetID)
		if s != "" {
			resultAssetID = &s
		}
	}

	var errMsg string
	if row.ErrorMessage.Valid {
		errMsg = row.ErrorMessage.String
	}

	var promptStr string
	providerMode := row.Provider
	if providerMode == "gpti2" {
		providerMode = "real"
	}
	if len(row.RequestPayload) > 0 {
		var payload map[string]any
		if json.Unmarshal(row.RequestPayload, &payload) == nil {
			if p, ok := payload["prompt"].(string); ok {
				promptStr = p
			}
			if pm, ok := payload["providerMode"].(string); ok && pm != "" {
				providerMode = pm
			}
		}
	}
	if providerMode == "" {
		providerMode = "mock"
	}

	return &Job{
		ID:             idStr,
		ProjectID:      projStr,
		DocumentID:     uuidToString(row.DocumentID),
		TargetID:       row.TargetID,
		BaseRevision:   int64(row.BaseRevision),
		IdempotencyKey: row.IdempotencyKey,
		ProviderJobID:  providerJobID,
		ProviderMode:   providerMode,
		Status:         row.Status,
		ResultAssetID:  resultAssetID,
		ErrorMessage:   errMsg,
		Prompt:         promptStr,
		CreatedAt:      row.CreatedAt.Time,
		UpdatedAt:      row.UpdatedAt.Time,
	}
}

// Service chứa nghiệp vụ xử lý Asset và Job sinh ảnh.
type Service struct {
	store        AssetStore
	adapter      ImageAdapter
	repo         Repository
	enhancer     PromptEnhancer
	validator    *ImageValidator
	providerMode string
}

func (s *Service) SetProviderMode(mode string) {
	s.providerMode = mode
}

func (s *Service) ProviderMode() string {
	if s.providerMode != "" {
		return s.providerMode
	}
	if s.adapter == nil {
		return "unavailable"
	}
	return "mock"
}

func NewService(store AssetStore, adapter ImageAdapter, repo Repository) *Service {
	if repo == nil {
		repo = NewMemoryRepository()
	}
	mode := "mock"
	if adapter == nil {
		mode = "unavailable"
	}
	return &Service{
		store:        store,
		adapter:      adapter,
		repo:         repo,
		validator:    NewImageValidator(DefaultLimits()),
		providerMode: mode,
	}
}

func NewServiceWithLimits(store AssetStore, adapter ImageAdapter, repo Repository, limits ValidationLimits) *Service {
	svc := NewService(store, adapter, repo)
	svc.validator = NewImageValidator(limits)
	return svc
}

func (s *Service) Limits() ValidationLimits {
	if s.validator == nil {
		return DefaultLimits()
	}
	return s.validator.Limits()
}

func (s *Service) SetValidator(v *ImageValidator) {
	s.validator = v
}

func (s *Service) SetLimits(limits ValidationLimits) {
	s.validator = NewImageValidator(limits)
}

func (s *Service) SetEnhancer(enhancer PromptEnhancer) {
	s.enhancer = enhancer
}

func (s *Service) EnhancePrompt(ctx context.Context, rawPrompt string) (string, error) {
	if s.enhancer == nil {
		return "", ErrGeminiKeyMissing
	}
	return s.enhancer.Enhance(ctx, rawPrompt)
}

func (s *Service) UploadAsset(ctx context.Context, ownerID string, projectID string, data []byte, headerMime string, prompt *string) (*Asset, string, error) {
	return s.UploadAssetWithSource(ctx, ownerID, projectID, data, headerMime, prompt, "upload")
}

// UploadAssetWithSource lưu trữ file asset byte và metadata với source cụ thể ('upload' hoặc 'generated').
func (s *Service) UploadAssetWithSource(ctx context.Context, ownerID string, projectID string, data []byte, headerMime string, prompt *string, source string) (*Asset, string, error) {
	if projectID == "" {
		return nil, "", errors.New("projectId is required")
	}

	if ownerID != "" {
		if !s.repo.VerifyProjectOwner(ctx, projectID, ownerID) {
			return nil, "", ErrProjectNotFound
		}
	}

	if s.validator == nil {
		s.validator = NewImageValidator(DefaultLimits())
	}

	validated, err := s.validator.ValidateImage(ctx, data)
	if err != nil {
		return nil, "", err
	}

	// Deduplication check per project
	if existing, err := s.repo.GetAssetByProjectAndHash(ctx, projectID, validated.Hash); err == nil && existing != nil {
		return existing, s.store.URL(existing.StoragePath), nil
	}

	storagePath, err := s.store.Save(ctx, projectID, validated.Hash, validated.MIME, validated.Bytes)
	if err != nil {
		return nil, "", fmt.Errorf("failed to save asset to store: %w", err)
	}

	if source == "" {
		source = "upload"
	}

	assetID := newUUID()
	asset := &Asset{
		ID:          assetID,
		ProjectID:   projectID,
		ContentHash: validated.Hash,
		MIMEType:    validated.MIME,
		SizeBytes:   int64(len(validated.Bytes)),
		StoragePath: storagePath,
		Source:      source,
		Prompt:      prompt,
		CreatedAt:   time.Now().UTC(),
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
func (s *Service) GenerateImage(ctx context.Context, ownerID string, projectID string, targetID string, baseRevision int64, prompt, idempotencyKey string, artifactIDs ...string) (*Job, error) {
	if s.ProviderMode() == "unavailable" || s.adapter == nil {
		return nil, ErrProviderUnavailable
	}

	if projectID == "" {
		return nil, errors.New("projectId is required")
	}
	if targetID == "" {
		return nil, errors.New("targetId is required")
	}

	if ownerID != "" {
		if !s.repo.VerifyProjectOwner(ctx, projectID, ownerID) {
			return nil, ErrProjectNotFound
		}
	}
	artifactID := ""
	if len(artifactIDs) > 0 {
		artifactID = artifactIDs[0]
	}
	// Resolve artifact ownership before submitting any billable provider request.
	var artifactSpec []byte
	if artifactID != "" {
		resolver, ok := s.repo.(interface {
			ArtifactDocument(context.Context, string, string, string) ([]byte, error)
		})
		if !ok {
			return nil, ErrProjectNotFound
		}
		var err error
		artifactSpec, err = resolver.ArtifactDocument(ctx, projectID, ownerID, artifactID)
		if err != nil {
			return nil, ErrProjectNotFound
		}
	}

	if idempotencyKey != "" {
		if existing, err := s.repo.GetJobByIdempotencyKey(ctx, projectID, idempotencyKey); err == nil && existing != nil {
			if existing.DocumentID != artifactID && artifactID != "" || existing.TargetID != targetID || existing.BaseRevision != baseRevision || (existing.Prompt != "" && prompt != "" && existing.Prompt != prompt) {
				return nil, ErrIdempotencyConflict
			}
			return existing, nil
		}
	} else {
		idempotencyKey = newUUID()
	}
	if artifactID != "" {
		var doc struct {
			Revision int64 `json:"revision"`
			Elements []struct {
				ID    string `json:"id"`
				Kind  string `json:"kind"`
				Locks struct {
					Content bool `json:"content"`
				} `json:"locks"`
			} `json:"elements"`
		}
		if json.Unmarshal(artifactSpec, &doc) != nil || doc.Revision != baseRevision {
			return nil, ErrDocumentChanged
		}
		valid := false
		for _, el := range doc.Elements {
			if el.ID == targetID && el.Kind == "image" && !el.Locks.Content {
				valid = true
				break
			}
		}
		if !valid {
			return nil, ErrDocumentChanged
		}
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
		DocumentID:     artifactID,
		TargetID:       targetID,
		BaseRevision:   baseRevision,
		IdempotencyKey: idempotencyKey,
		ProviderJobID:  submitRes.ProviderJobID,
		ProviderMode:   s.ProviderMode(),
		Status:         status,
		Prompt:         prompt,
		CreatedAt:      time.Now(),
		UpdatedAt:      time.Now(),
	}

	if err := s.repo.CreateJob(ctx, job); err != nil {
		return nil, fmt.Errorf("failed to save job: %w", err)
	}

	return job, nil
}

// GetJobStatus kiểm tra trạng thái job và tự động poll adapter nếu queued/running.
func (s *Service) GetJobStatus(ctx context.Context, ownerID string, jobID string) (*Job, string, error) {
	var job *Job
	var err error
	if ownerID != "" {
		job, err = s.repo.GetJobByIDAndOwner(ctx, jobID, ownerID)
	} else {
		job, err = s.repo.GetJobByID(ctx, jobID)
	}
	if err != nil {
		return nil, "", ErrJobNotFound
	}

	log.Printf("[ImagesService] GetJobStatus: jobID=%s status=%s providerJobID=%q", job.ID, job.Status, job.ProviderJobID)

	if (job.Status == "queued" || job.Status == "running" || job.Status == "pending") && job.ProviderJobID != "" {
		pollRes, err := s.adapter.Poll(ctx, job.ProviderJobID)
		log.Printf("[ImagesService] adapter.Poll result: status=%s err=%v bytesLen=%d", pollRes.Status, err, len(pollRes.ImageBytes))
		if err == nil {
			if (pollRes.Status == "succeeded" || pollRes.Status == "done") && len(pollRes.ImageBytes) > 0 {
				prompt := "generated illustration"
				if job.Prompt != "" {
					prompt = job.Prompt
				}
				asset, _, err := s.UploadAssetWithSource(ctx, "", job.ProjectID, pollRes.ImageBytes, "image/png", &prompt, "generated")
				if err != nil {
					log.Printf("[ImagesService] Failed to validate/save generated asset: %v", err)
					job.Status = "failed"
					job.ErrorMessage = "provider output validation failed: " + err.Error()
					job.UpdatedAt = time.Now()
					if saveErr := s.repo.SaveJob(ctx, job); saveErr != nil {
						log.Printf("[ImagesService] Failed to update job status to failed: %v", saveErr)
					}
				} else {
					job.Status = "succeeded"
					job.ResultAssetID = &asset.ID
					job.UpdatedAt = time.Now()
					if saveErr := s.repo.SaveJob(ctx, job); saveErr != nil {
						log.Printf("[ImagesService] Failed to update job status to succeeded: %v", saveErr)
					}
				}
			} else if pollRes.Status == "failed" {
				job.Status = "failed"
				job.ErrorMessage = pollRes.Error
				job.UpdatedAt = time.Now()
				_ = s.repo.SaveJob(ctx, job)
			} else if pollRes.Status == "running" && job.Status != "running" {
				job.Status = "running"
				job.UpdatedAt = time.Now()
				_ = s.repo.SaveJob(ctx, job)
			} else if pollRes.Status == "cancelled" {
				job.Status = "cancelled"
				job.UpdatedAt = time.Now()
				_ = s.repo.SaveJob(ctx, job)
			}
		} else {
			log.Printf("[ImagesService] Poll error for job %s: %v", job.ProviderJobID, err)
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
