package images

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	credits "infocraft.local/api/internal/billing"
	"infocraft.local/api/internal/images/imagebilling"
	"infocraft.local/api/internal/layouts"
	"infocraft.local/api/internal/platform/dbgen"
	"infocraft.local/api/internal/promptpipeline"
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

	ErrInvalidIdempotencyKey = errors.New("invalid idempotency key")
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
	CreditCharge *credits.Charge `json:"creditCharge,omitempty"`
	paid         *paidExecution
	layouts.Selection
	ID                 string      `json:"jobId"`
	ProjectID          string      `json:"projectId"`
	DocumentID         string      `json:"artifactId,omitempty"`
	Kind               string      `json:"kind"`
	TargetID           string      `json:"targetId,omitempty"`
	BaseRevision       int64       `json:"baseRevision,omitempty"`
	Region             *EditRegion `json:"region,omitempty"`
	SourceAssetID      string      `json:"sourceAssetId,omitempty"`
	SourceVersionID    string      `json:"sourceVersionId,omitempty"`
	IdempotencyKey     string      `json:"idempotencyKey"`
	ProviderJobID      string      `json:"providerJobId"`
	ProviderMode       string      `json:"providerMode"` // "mock" | "real"
	Status             string      `json:"status"`       // "queued" | "running" | "succeeded" | "failed" | "cancelled"
	ResultAssetID      *string     `json:"resultAssetId,omitempty"`
	VersionID          string      `json:"versionId,omitempty"`
	ErrorMessage       string      `json:"error,omitempty"`
	Prompt             string      `json:"prompt,omitempty"`
	CreatedAt          time.Time   `json:"createdAt"`
	UpdatedAt          time.Time   `json:"updatedAt"`
	RequestFingerprint string      `json:"requestFingerprint,omitempty"`
	ExecutionPhase     string      `json:"executionPhase,omitempty"`
	ProviderRequestKey string      `json:"providerRequestKey,omitempty"`
	LeaseToken         *string     `json:"leaseToken,omitempty"`
	LeaseExpiresAt     *time.Time  `json:"leaseExpiresAt,omitempty"`
	DispatchedAt       *time.Time  `json:"dispatchedAt,omitempty"`
	StagedResultRef    *string     `json:"stagedResultRef,omitempty"`
	ErrorCode          *string     `json:"errorCode,omitempty"`
	Retryable          bool        `json:"retryable,omitempty"`
	Size               string      `json:"size,omitempty"`
	Quality            string      `json:"quality,omitempty"`
	IllustrationOnly   bool        `json:"-"`

	billing        imagebilling.Selection // intentionally not serialized to API clients
	billingOwnerID string
	billingInvalid bool
	design         *generationDesign
}

func (j *Job) addSelection(data map[string]any) {
	if j.StyleID != "" {
		data["styleId"] = j.StyleID
	}
	if j.LayoutID != "" {
		data["layoutId"] = j.LayoutID
	}
	if j.VariantID != "" {
		data["variantId"] = j.VariantID
	}
}

type CommitOutcome string

const (
	CommitOutcomeKnown   CommitOutcome = "known"
	CommitOutcomeUnknown CommitOutcome = "unknown"
)

type PublishResult struct {
	Asset         *Asset
	Reused        bool
	CommitOutcome CommitOutcome
}

type GenerationScope struct {
	OwnerID   string
	ProjectID string
}

type NormalizedGenerationInput struct {
	editBounds image.Rectangle
	web        bool
	approval   *credits.Approval
	page       *credits.Page
	paid       *paidExecution
	layouts.Selection
	Kind             string
	ArtifactID       string
	TargetID         string
	BaseRevision     int64
	Region           *EditRegion
	SourceAssetID    string
	SourceVersionID  string
	Prompt           string
	IdempotencyKey   string
	Fingerprint      string
	DocumentSpec     []byte
	Size             string
	Quality          string
	IllustrationOnly bool

	billing           imagebilling.Selection
	billingOwnerID    string
	legacyFingerprint string
	design            *generationDesign
}

type GenerateImageParams struct {
	web            bool
	QuoteToken     string
	AnalysisID     string
	BatchPage      *credits.Page
	stylesDisabled bool
	layouts.Selection
	OwnerID          string
	ProjectID        string
	TargetID         string
	BaseRevision     int64
	Prompt           string
	IdempotencyKey   string
	ArtifactID       string
	Size             string
	Quality          string
	IllustrationOnly bool
	ImageBilling     *imagebilling.Selection
	DesignLocale     string
	OutputLanguage   string
	ApprovedDesign   *promptpipeline.PromptDesign
}

type ProviderInfo struct {
	ProviderName string
	ProviderMode string
}

type ReservationResult struct {
	Job     *Job
	Created bool
}

type Repository interface {
	CreateAsset(ctx context.Context, asset *Asset) error
	GetAssetByIDAndOwner(ctx context.Context, id string, ownerID string) (*Asset, error)
	GetAssetByID(ctx context.Context, id string) (*Asset, error)
	GetAssetByProjectAndHash(ctx context.Context, projectID string, contentHash string) (*Asset, error)
	PublishCandidate(ctx context.Context, ownerID string, projectID string, candidate *Asset) (*PublishResult, error)
	CreateJob(ctx context.Context, job *Job) error
	SaveJob(ctx context.Context, job *Job) error
	GetJobByIDAndOwner(ctx context.Context, id string, ownerID string) (*Job, error)
	GetJobByID(ctx context.Context, id string) (*Job, error)
	GetJobByIdempotencyKey(ctx context.Context, projectID string, key string) (*Job, error)
	VerifyProjectOwner(ctx context.Context, projectID string, ownerID string) bool
	ReserveGeneration(ctx context.Context, scope GenerationScope, input NormalizedGenerationInput, provider ProviderInfo) (*ReservationResult, error)
	ClaimDispatch(ctx context.Context, jobID string, expectedPhase string) (bool, error)
	UpdateJobAfterSubmit(ctx context.Context, jobID string, status string, providerJobID string, phase string, errMsg string) error
	ResolveProjectDocument(ctx context.Context, projectID string, ownerID string, artifactID string) (string, []byte, error)
	ClaimJob(ctx context.Context, workerID string, leaseDuration time.Duration) (*Job, error)
	RenewJobLease(ctx context.Context, jobID string, leaseToken string, leaseDuration time.Duration) (bool, error)
	TransitionJobToDispatching(ctx context.Context, jobID string, leaseToken string) (bool, error)
	SaveEditID(ctx context.Context, jobID, leaseToken, providerID string) error
	StageJobResult(ctx context.Context, jobID string, leaseToken string, stagedRef string, providerJobID string) (bool, error)
	FinalizeJobSuccess(ctx context.Context, jobID string, leaseToken string, resultAssetID string) (bool, error)
	FinalizeJobFailure(ctx context.Context, jobID string, leaseToken string, errorCode string, errorMessage string) (bool, error)
	ReconcileJobs(ctx context.Context) (int, error)
}

// MemoryRepository là bộ lưu trữ in-memory cho Asset và Job (threadsafety với RWMutex).
type MemoryRepository struct {
	mu             sync.RWMutex
	assets         map[string]*Asset
	jobs           map[string]*Job
	jobsByIdempKey map[string]*Job
	projects       map[string]string
	documents      map[string]map[string][]byte
}

func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{
		assets:         make(map[string]*Asset),
		jobs:           make(map[string]*Job),
		jobsByIdempKey: make(map[string]*Job),
		projects:       make(map[string]string),
		documents:      make(map[string]map[string][]byte),
	}
}

func (r *MemoryRepository) CreateAsset(ctx context.Context, asset *Asset) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.assets[asset.ID] = asset
	return nil
}

func (r *MemoryRepository) PublishCandidate(ctx context.Context, ownerID string, projectID string, candidate *Asset) (*PublishResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if !r.verifyProjectOwnerLocked(projectID, ownerID) {
		return nil, ErrProjectNotFound
	}

	// Deterministic lookup: sort by created_at, id
	var winner *Asset
	for _, a := range r.assets {
		if a.ProjectID == projectID && a.ContentHash == candidate.ContentHash {
			if winner == nil || a.CreatedAt.Before(winner.CreatedAt) || (a.CreatedAt.Equal(winner.CreatedAt) && a.ID < winner.ID) {
				winner = a
			}
		}
	}

	if winner != nil {
		return &PublishResult{
			Asset:         winner,
			Reused:        true,
			CommitOutcome: CommitOutcomeKnown,
		}, nil
	}

	r.assets[candidate.ID] = candidate
	return &PublishResult{
		Asset:         candidate,
		Reused:        false,
		CommitOutcome: CommitOutcomeKnown,
	}, nil
}

func (r *MemoryRepository) GetAssetByIDAndOwner(ctx context.Context, id string, ownerID string) (*Asset, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	asset, exists := r.assets[id]
	if !exists || !r.verifyProjectOwnerLocked(asset.ProjectID, ownerID) {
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
	if !exists || !r.verifyProjectOwnerLocked(job.ProjectID, ownerID) {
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

func (r *MemoryRepository) verifyProjectOwnerLocked(projectID string, ownerID string) bool {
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

func (r *MemoryRepository) VerifyProjectOwner(ctx context.Context, projectID string, ownerID string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.verifyProjectOwnerLocked(projectID, ownerID)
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

func (r *MemoryRepository) SetDocument(projectID, documentID string, spec []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.documents[projectID] == nil {
		r.documents[projectID] = make(map[string][]byte)
	}
	r.documents[projectID][documentID] = spec
}

func (r *MemoryRepository) ResolveProjectDocument(ctx context.Context, projectID string, ownerID string, artifactID string) (string, []byte, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if !r.verifyProjectOwnerLocked(projectID, ownerID) {
		return "", nil, ErrProjectNotFound
	}
	docs := r.documents[projectID]
	if len(docs) == 0 {
		if artifactID != "" {
			return artifactID, nil, nil
		}
		return "doc-" + projectID, nil, nil
	}
	if artifactID != "" {
		spec, exists := docs[artifactID]
		if !exists {
			return "", nil, ErrProjectNotFound
		}
		return artifactID, spec, nil
	}
	for id, spec := range docs {
		return id, spec, nil
	}
	return "doc-" + projectID, nil, nil
}

func (r *MemoryRepository) ArtifactDocument(ctx context.Context, projectID, ownerID, artifactID string) ([]byte, error) {
	_, spec, err := r.ResolveProjectDocument(ctx, projectID, ownerID, artifactID)
	return spec, err
}

func (r *MemoryRepository) ReserveGeneration(ctx context.Context, scope GenerationScope, input NormalizedGenerationInput, provider ProviderInfo) (*ReservationResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if !r.verifyProjectOwnerLocked(scope.ProjectID, scope.OwnerID) {
		return nil, ErrProjectNotFound
	}

	key := scope.ProjectID + ":" + input.IdempotencyKey
	if existing, exists := r.jobsByIdempKey[key]; exists {
		if matchFingerprint(existing, input) {
			return &ReservationResult{
				Job:     existing,
				Created: false,
			}, nil
		}
		return nil, ErrIdempotencyConflict
	}

	if input.Kind != JobKindEdit && len(input.DocumentSpec) > 0 {
		if err := validateTargetElementInSpec(input.DocumentSpec, input.TargetID, input.BaseRevision); err != nil {
			return nil, err
		}
	}

	jobID := newUUID()
	provReqKey := "req-" + jobID
	kind := input.Kind
	if kind == "" {
		kind = JobKindGenerate
	}

	job := &Job{
		ID:                 jobID,
		ProjectID:          scope.ProjectID,
		DocumentID:         input.ArtifactID,
		Kind:               kind,
		TargetID:           input.TargetID,
		BaseRevision:       input.BaseRevision,
		Region:             input.Region,
		SourceAssetID:      input.SourceAssetID,
		SourceVersionID:    input.SourceVersionID,
		IdempotencyKey:     input.IdempotencyKey,
		ProviderJobID:      "",
		ProviderMode:       provider.ProviderMode,
		Status:             "queued",
		Selection:          input.Selection,
		Prompt:             input.Prompt,
		Size:               input.Size,
		Quality:            input.Quality,
		IllustrationOnly:   input.IllustrationOnly,
		CreatedAt:          time.Now(),
		UpdatedAt:          time.Now(),
		RequestFingerprint: input.Fingerprint,
		ExecutionPhase:     "reserved",
		ProviderRequestKey: provReqKey,
		billing:            input.billing,
		billingOwnerID:     input.billingOwnerID,
		design:             input.design,
	}

	r.jobs[job.ID] = job
	r.jobsByIdempKey[key] = job

	return &ReservationResult{
		Job:     job,
		Created: true,
	}, nil
}

func (r *MemoryRepository) ClaimDispatch(ctx context.Context, jobID string, expectedPhase string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	job, exists := r.jobs[jobID]
	if !exists {
		return false, ErrJobNotFound
	}
	if job.ExecutionPhase != expectedPhase {
		return false, nil
	}
	job.ExecutionPhase = "dispatching"
	job.UpdatedAt = time.Now()
	return true, nil
}

func (r *MemoryRepository) UpdateJobAfterSubmit(ctx context.Context, jobID string, status string, providerJobID string, phase string, errMsg string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	job, exists := r.jobs[jobID]
	if !exists {
		return ErrJobNotFound
	}
	if status != "" {
		job.Status = status
	}
	if providerJobID != "" {
		job.ProviderJobID = providerJobID
	}
	if phase != "" {
		job.ExecutionPhase = phase
	}
	if errMsg != "" {
		job.ErrorMessage = errMsg
	}
	job.UpdatedAt = time.Now()
	return nil
}

func (r *MemoryRepository) ClaimJob(ctx context.Context, workerID string, leaseDuration time.Duration) (*Job, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	now := time.Now()
	for _, job := range r.jobs {
		if job.Status == "succeeded" || job.Status == "failed" || job.Status == "cancelled" {
			continue
		}
		claimable := false
		if (job.ExecutionPhase == "reserved" || job.ExecutionPhase == "edit_polling") && (job.LeaseExpiresAt == nil || job.LeaseExpiresAt.Before(now)) {
			claimable = true
		} else if job.ExecutionPhase == "finalizing" && job.StagedResultRef != nil && *job.StagedResultRef != "" && (job.LeaseExpiresAt == nil || job.LeaseExpiresAt.Before(now)) {
			claimable = true
		}

		if claimable {
			token := workerID
			exp := now.Add(leaseDuration)
			job.LeaseToken = &token
			job.LeaseExpiresAt = &exp
			job.UpdatedAt = now
			return job, nil
		}
	}
	return nil, nil
}

func (r *MemoryRepository) RenewJobLease(ctx context.Context, jobID string, leaseToken string, leaseDuration time.Duration) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	job, exists := r.jobs[jobID]
	if !exists {
		return false, nil
	}
	now := time.Now()
	if job.LeaseToken == nil || *job.LeaseToken != leaseToken {
		return false, nil
	}
	if job.LeaseExpiresAt != nil && job.LeaseExpiresAt.Before(now) {
		return false, nil
	}
	exp := now.Add(leaseDuration)
	job.LeaseExpiresAt = &exp
	job.UpdatedAt = now
	return true, nil
}

func (r *MemoryRepository) TransitionJobToDispatching(ctx context.Context, jobID string, leaseToken string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	job, exists := r.jobs[jobID]
	if !exists {
		return false, nil
	}
	now := time.Now()
	if job.LeaseToken == nil || *job.LeaseToken != leaseToken {
		return false, nil
	}
	if job.ExecutionPhase != "reserved" {
		return false, nil
	}
	if job.LeaseExpiresAt != nil && job.LeaseExpiresAt.Before(now) {
		return false, nil
	}
	job.ExecutionPhase = "dispatching"
	job.Status = "running"
	job.DispatchedAt = &now
	job.UpdatedAt = now
	return true, nil
}

func (r *MemoryRepository) SaveEditID(ctx context.Context, id, token, providerID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	j := r.jobs[id]
	if j == nil || j.Kind != JobKindEdit || (j.ExecutionPhase != "dispatching" && !(j.ExecutionPhase == "edit_polling" && j.ProviderJobID == providerID)) || j.LeaseToken == nil ||
		*j.LeaseToken != token || j.LeaseExpiresAt == nil || !j.LeaseExpiresAt.After(time.Now()) || providerID == "" {
		return errors.New("edit checkpoint rejected")
	}
	j.ProviderJobID, j.ExecutionPhase, j.UpdatedAt = providerID, "edit_polling", time.Now()
	return nil
}

func (r *DBRepository) SaveEditID(ctx context.Context, id, token, providerID string) error {
	tag, err := r.db.Exec(ctx, `UPDATE jobs SET provider_job_id=$3, execution_phase='edit_polling', updated_at=statement_timestamp()
		WHERE id=$1 AND lease_token=$2 AND lease_expires_at > statement_timestamp()
		AND kind='edit_image' AND status='running' AND $3 <> ''
		AND (execution_phase='dispatching' OR (execution_phase='edit_polling' AND provider_job_id=$3))`, id, token, providerID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return errors.New("edit checkpoint rejected")
	}
	return nil
}

func (r *MemoryRepository) StageJobResult(ctx context.Context, jobID string, leaseToken string, stagedRef string, providerJobID string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	job, exists := r.jobs[jobID]
	if !exists {
		return false, nil
	}
	now := time.Now()
	if job.LeaseToken == nil || *job.LeaseToken != leaseToken {
		return false, nil
	}
	if job.LeaseExpiresAt != nil && job.LeaseExpiresAt.Before(now) {
		return false, nil
	}
	job.ExecutionPhase = "finalizing"
	ref := stagedRef
	job.StagedResultRef = &ref
	if providerJobID != "" {
		job.ProviderJobID = providerJobID
	}
	job.UpdatedAt = now
	return true, nil
}

func (r *MemoryRepository) FinalizeJobSuccess(ctx context.Context, jobID string, leaseToken string, resultAssetID string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	job, exists := r.jobs[jobID]
	if !exists {
		return false, nil
	}
	now := time.Now()
	if job.LeaseToken == nil || *job.LeaseToken != leaseToken {
		return false, nil
	}
	if job.LeaseExpiresAt != nil && job.LeaseExpiresAt.Before(now) {
		return false, nil
	}
	job.Status = "succeeded"
	job.ExecutionPhase = "completed"
	resID := resultAssetID
	job.ResultAssetID = &resID
	job.ErrorMessage = ""
	job.ErrorCode = nil
	job.UpdatedAt = now
	return true, nil
}

func (r *MemoryRepository) FinalizeJobFailure(ctx context.Context, jobID string, leaseToken string, errorCode string, errorMessage string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	job, exists := r.jobs[jobID]
	if !exists {
		return false, nil
	}
	now := time.Now()
	if job.LeaseToken == nil || *job.LeaseToken != leaseToken {
		return false, nil
	}
	if job.LeaseExpiresAt != nil && job.LeaseExpiresAt.Before(now) {
		return false, nil
	}
	job.Status = "failed"
	job.ExecutionPhase = "failed"
	code := errorCode
	job.ErrorCode = &code
	job.ErrorMessage = errorMessage
	job.Retryable = errorCode == "design_analysis_unavailable"
	job.UpdatedAt = now
	return true, nil
}

func (r *MemoryRepository) ReconcileJobs(ctx context.Context) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	now := time.Now()
	reconciled := 0
	for _, job := range r.jobs {
		if job.Status == "succeeded" || job.Status == "failed" || job.Status == "cancelled" {
			continue
		}
		if job.ExecutionPhase == "dispatching" && (job.StagedResultRef == nil || *job.StagedResultRef == "") && (job.LeaseExpiresAt != nil && job.LeaseExpiresAt.Before(now)) {
			job.Status = "failed"
			job.ExecutionPhase = "unknown"
			code := "provider_outcome_unknown"
			job.ErrorCode = &code
			job.ErrorMessage = "Provider outcome uncertain after lease expiry or restart; manual review required."
			job.UpdatedAt = now
			reconciled++
		} else if job.ExecutionPhase == "legacy_unknown" || (job.Status == "queued" && job.ExecutionPhase == "" && job.CreatedAt.Before(now.Add(-5*time.Minute))) {
			job.Status = "failed"
			job.ExecutionPhase = "unknown"
			code := "provider_outcome_unknown"
			job.ErrorCode = &code
			job.ErrorMessage = "Legacy job without durable evidence marked unknown after reconcile."
			job.UpdatedAt = now
			reconciled++
		}
	}
	return reconciled, nil
}

func computeRequestFingerprint(projectID, documentID, targetID string, baseRevision int64, prompt string) string {
	raw := fmt.Sprintf("%s:%s:%s:%d:%s", projectID, documentID, targetID, baseRevision, prompt)
	hash := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(hash[:])
}

func matchFingerprint(existing *Job, input NormalizedGenerationInput) bool {
	// Idempotency keys are project-wide, so fence the operation before using
	// either fingerprint format. Blank kind is legacy platform generation.
	switch input.Kind {
	case JobKindEdit:
		if existing.Kind != JobKindEdit {
			return false
		}
	case "", JobKindGenerate:
		if existing.Kind != "" && existing.Kind != JobKindGenerate {
			return false
		}
	default:
		return false
	}
	if existing.Selection != input.Selection {
		return false
	}
	if existing.isBYOK() {
		if existing.billingInvalid || input.billing.Source != imagebilling.User || input.billing != existing.billing ||
			input.billingOwnerID == "" || input.billingOwnerID != existing.billingOwnerID ||
			!strings.HasPrefix(existing.RequestFingerprint, generationFingerprintPrefix) {
			return false
		}
	} else if input.billing.Source == imagebilling.User || input.billingOwnerID != "" {
		return false
	}
	if input.Kind == JobKindEdit {
		return input.Fingerprint != "" && existing.RequestFingerprint == input.Fingerprint
	}
	if strings.HasPrefix(existing.RequestFingerprint, generationFingerprintPrefix) {
		return existing.RequestFingerprint == input.Fingerprint
	}

	if input.design != nil {
		return false
	}
	if strings.HasPrefix(input.Fingerprint, generationFingerprintPrefix) {
		// Old platform rows did not hash image options. Compare stored values
		// as well, and use their original hash rather than treating them as v2.
		if existing.Size != input.Size || existing.Quality != input.Quality || existing.IllustrationOnly != input.IllustrationOnly {
			return false
		}
		if existing.RequestFingerprint != "" {
			return existing.RequestFingerprint == input.legacyFingerprint
		}
	}
	if existing.RequestFingerprint != "" && input.Fingerprint != "" && !strings.HasPrefix(input.Fingerprint, generationFingerprintPrefix) {
		return existing.RequestFingerprint == input.Fingerprint
	}
	if existing.DocumentID != input.ArtifactID && input.ArtifactID != "" && existing.DocumentID != "" {
		return false
	}
	if existing.TargetID != input.TargetID {
		return false
	}
	if existing.BaseRevision != input.BaseRevision {
		return false
	}
	if existing.Prompt != "" && input.Prompt != "" && existing.Prompt != input.Prompt {
		return false
	}
	return true
}

func validateTargetElementInSpec(specBytes []byte, targetID string, baseRevision int64) error {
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
	if err := json.Unmarshal(specBytes, &doc); err != nil {
		return ErrDocumentChanged
	}
	if doc.Revision != baseRevision {
		return ErrDocumentChanged
	}
	valid := false
	for _, el := range doc.Elements {
		if el.ID == targetID && el.Kind == "image" && !el.Locks.Content {
			valid = true
			break
		}
	}
	if !valid {
		return ErrDocumentChanged
	}
	return nil
}

// DB là interface kết nối DB hỗ trợ cả Queries lẫn Transaction.
type DB interface {
	dbgen.DBTX
	Begin(context.Context) (pgx.Tx, error)
}

// DBRepository quản lý metadata qua PostgreSQL.
type DBRepository struct {
	wallet *credits.Service
	// OnJobSuccess runs in the same transaction as the worker's terminal write.
	OnJobSuccess func(context.Context, pgx.Tx, dbgen.Job) error
	queries      *dbgen.Queries
	db           DB
}

func NewDBRepository(db DB) *DBRepository {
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

func (r *DBRepository) PublishCandidate(ctx context.Context, ownerID string, projectID string, candidate *Asset) (*PublishResult, error) {
	var projUUID pgtype.UUID
	if err := projUUID.Scan(projectID); err != nil {
		return nil, fmt.Errorf("invalid project UUID: %w", err)
	}

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(context.Background())

	q := r.queries.WithTx(tx)

	if ownerID != "" {
		var ownerUUID pgtype.UUID
		if err := ownerUUID.Scan(ownerID); err != nil {
			return nil, ErrProjectNotFound
		}
		if _, err := q.LockProjectByIDAndOwner(ctx, dbgen.LockProjectByIDAndOwnerParams{
			ID:      projUUID,
			OwnerID: ownerUUID,
		}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, ErrProjectNotFound
			}
			return nil, err
		}
	} else {
		if _, err := q.LockProjectByID(ctx, projUUID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, ErrProjectNotFound
			}
			return nil, err
		}
	}

	winnerRow, err := q.GetAssetByProjectAndHash(ctx, dbgen.GetAssetByProjectAndHashParams{
		ProjectID:   projUUID,
		ContentHash: candidate.ContentHash,
	})
	if err == nil {
		_ = tx.Commit(ctx)
		return &PublishResult{
			Asset:         mapDBAssetToAsset(winnerRow),
			Reused:        true,
			CommitOutcome: CommitOutcomeKnown,
		}, nil
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("failed to query existing asset in tx: %w", err)
	}

	var assetUUID pgtype.UUID
	if err := assetUUID.Scan(candidate.ID); err != nil {
		return nil, fmt.Errorf("invalid candidate asset UUID: %w", err)
	}
	prompt := pgtype.Text{}
	if candidate.Prompt != nil {
		prompt = pgtype.Text{String: *candidate.Prompt, Valid: true}
	}
	source := candidate.Source
	if source == "" {
		source = "upload"
	}

	createdRow, err := q.CreateAsset(ctx, dbgen.CreateAssetParams{
		ID:            assetUUID,
		ProjectID:     projUUID,
		StorageBucket: "assets",
		StoragePath:   candidate.StoragePath,
		MimeType:      candidate.MIMEType,
		SizeBytes:     candidate.SizeBytes,
		ContentHash:   candidate.ContentHash,
		Source:        source,
		Prompt:        prompt,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to insert candidate asset: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return &PublishResult{
			Asset:         candidate,
			Reused:        false,
			CommitOutcome: CommitOutcomeUnknown,
		}, err
	}

	return &PublishResult{
		Asset:         mapDBAssetToAsset(createdRow),
		Reused:        false,
		CommitOutcome: CommitOutcomeKnown,
	}, nil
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

	providerJobID := pgtype.Text{}
	if job.ProviderJobID != "" {
		providerJobID = pgtype.Text{String: job.ProviderJobID, Valid: true}
	}

	kind := job.Kind
	if kind == "" {
		kind = JobKindGenerate
	}
	payloadMap := map[string]any{"prompt": job.Prompt, "providerMode": providerMode}
	job.addSelection(payloadMap)
	if kind == JobKindEdit {
		if job.Region != nil {
			payloadMap["region"] = job.Region
		}
		if job.Region != nil && job.Region.Composition != nil {
			payloadMap["referenceSourceAssetId"] = job.SourceAssetID
		} else {
			payloadMap["sourceAssetId"] = job.SourceAssetID
		}
		if job.SourceVersionID != "" {
			payloadMap["parentVersionId"] = job.SourceVersionID
		}
	} else {
		payloadMap["targetId"] = job.TargetID
		payloadMap["baseRevision"] = job.BaseRevision
	}
	if job.Size != "" {
		payloadMap["size"] = job.Size
	}
	if job.IllustrationOnly {
		payloadMap["illustrationOnly"] = true
	}
	if job.Quality != "" {
		payloadMap["quality"] = job.Quality
	}
	if job.isBYOK() {
		if (kind != JobKindGenerate && kind != JobKindEdit) || job.billingInvalid || job.billing.Source != imagebilling.User || job.billingOwnerID == "" {
			return ErrProviderUnavailable
		}
		payloadMap["imageBilling"] = job.billing
		payloadMap["imageBillingOwnerId"] = job.billingOwnerID
	}
	payloadBytes, _ := json.Marshal(payloadMap)
	provider := providerMode
	if provider == "real" {
		provider = "gpti2"
	}
	if job.isBYOK() {
		provider = privateProviderPrefix + string(job.billing.Provider)
	}

	phase := job.ExecutionPhase
	if phase == "" {
		phase = "completed"
	}
	provReqKey := job.ProviderRequestKey
	if provReqKey == "" {
		provReqKey = "req-" + job.ID
	}
	reqFingerprint := pgtype.Text{}
	if job.RequestFingerprint != "" {
		reqFingerprint = pgtype.Text{String: job.RequestFingerprint, Valid: true}
	}

	_, err := r.queries.CreateJob(ctx, dbgen.CreateJobParams{
		ID:                 jobUUID,
		ProjectID:          projUUID,
		DocumentID:         docUUID,
		Kind:               kind,
		Status:             job.Status,
		IdempotencyKey:     job.IdempotencyKey,
		RequestPayload:     payloadBytes,
		Provider:           provider,
		ProviderJobID:      providerJobID,
		TargetID:           pgtype.Text{String: job.TargetID, Valid: kind != JobKindEdit},
		BaseRevision:       pgtype.Int4{Int32: int32(job.BaseRevision), Valid: kind != JobKindEdit},
		RequestFingerprint: reqFingerprint,
		ExecutionPhase:     phase,
		ProviderRequestKey: pgtype.Text{String: provReqKey, Valid: true},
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

func (r *DBRepository) ResolveProjectDocument(ctx context.Context, projectID string, ownerID string, artifactID string) (string, []byte, error) {
	var projUUID pgtype.UUID
	if err := projUUID.Scan(projectID); err != nil {
		return "", nil, fmt.Errorf("invalid project UUID: %w", err)
	}

	if ownerID != "" {
		var ownerUUID pgtype.UUID
		if err := ownerUUID.Scan(ownerID); err != nil {
			return "", nil, ErrProjectNotFound
		}
		if !r.VerifyProjectOwner(ctx, projectID, ownerID) {
			return "", nil, ErrProjectNotFound
		}
	}

	if artifactID != "" {
		var docUUID pgtype.UUID
		if err := docUUID.Scan(artifactID); err != nil {
			return "", nil, ErrProjectNotFound
		}
		var spec []byte
		var query string
		var args []any
		if ownerID != "" {
			query = `SELECT d.spec FROM documents d JOIN projects p ON p.id = d.project_id WHERE d.id = $1 AND d.project_id = $2 AND p.owner_id = $3`
			args = []any{docUUID, projUUID, ownerID}
		} else {
			query = `SELECT spec FROM documents WHERE id = $1 AND project_id = $2`
			args = []any{docUUID, projUUID}
		}
		err := r.db.QueryRow(ctx, query, args...).Scan(&spec)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return "", nil, ErrProjectNotFound
			}
			return "", nil, err
		}
		return artifactID, spec, nil
	}

	// Legacy request: resolve first document
	var docID pgtype.UUID
	var spec []byte
	err := r.db.QueryRow(ctx, `SELECT id, spec FROM documents WHERE project_id = $1 ORDER BY created_at ASC, id ASC LIMIT 1`, projUUID).Scan(&docID, &spec)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", nil, ErrProjectNotFound
		}
		return "", nil, err
	}
	return uuidToString(docID), spec, nil
}

func isJobIdempotencyViolation(err error) bool {
	// 00001_init.sql defines UNIQUE (project_id, idempotency_key) on jobs.
	const uniqueViolation = "23505"
	const jobIdempotencyConstraint = "jobs_project_id_idempotency_key_key"
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == uniqueViolation && pgErr.ConstraintName == jobIdempotencyConstraint
}

func (r *DBRepository) ReserveGeneration(ctx context.Context, scope GenerationScope, input NormalizedGenerationInput, provider ProviderInfo) (*ReservationResult, error) {
	var projUUID pgtype.UUID
	if err := projUUID.Scan(scope.ProjectID); err != nil {
		return nil, fmt.Errorf("invalid project UUID: %w", err)
	}

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(context.Background())

	q := r.queries.WithTx(tx)

	if scope.OwnerID != "" {
		var ownerUUID pgtype.UUID
		if err := ownerUUID.Scan(scope.OwnerID); err != nil {
			return nil, ErrProjectNotFound
		}
		if _, err := q.LockProjectByIDAndOwner(ctx, dbgen.LockProjectByIDAndOwnerParams{
			ID:      projUUID,
			OwnerID: ownerUUID,
		}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, ErrProjectNotFound
			}
			return nil, err
		}
	} else {
		if _, err := q.LockProjectByID(ctx, projUUID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, ErrProjectNotFound
			}
			return nil, err
		}
	}

	existingRow, err := q.GetJobByIdempotencyKey(ctx, dbgen.GetJobByIdempotencyKeyParams{
		ProjectID:      projUUID,
		IdempotencyKey: input.IdempotencyKey,
	})
	if err == nil {
		existing := mapDBJobToJob(existingRow)
		if matchFingerprint(existing, input) {
			_ = tx.Commit(ctx)
			return &ReservationResult{Job: existing, Created: false}, nil
		}
		return nil, ErrIdempotencyConflict
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("failed to check existing idempotency key: %w", err)
	}

	var docUUID pgtype.UUID
	if err := docUUID.Scan(input.ArtifactID); err != nil {
		return nil, fmt.Errorf("invalid document UUID: %w", err)
	}

	docRow, err := q.LockDocumentByID(ctx, dbgen.LockDocumentByIDParams{
		ID:        docUUID,
		ProjectID: projUUID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrProjectNotFound
		}
		return nil, fmt.Errorf("failed to lock document: %w", err)
	}

	if input.Kind != JobKindEdit {
		if int64(docRow.Revision) != input.BaseRevision {
			return nil, ErrDocumentChanged
		}
		if len(docRow.Spec) > 0 {
			if err := validateTargetElementInSpec(docRow.Spec, input.TargetID, input.BaseRevision); err != nil {
				return nil, err
			}
		}
	}

	jobID := newUUID()
	var jobUUID pgtype.UUID
	_ = jobUUID.Scan(jobID)

	providerName := provider.ProviderName
	if providerName == "" {
		providerName = "mock"
	}
	if provider.ProviderMode == "real" {
		providerName = "gpti2"
	}
	if input.billing.Source == imagebilling.User {
		providerName = privateProviderPrefix + string(input.billing.Provider)
	}

	kind := input.Kind
	if kind == "" {
		kind = JobKindGenerate
	}
	payloadMap := map[string]any{"prompt": input.Prompt, "providerMode": provider.ProviderMode}
	if input.design != nil {
		payloadMap["generationDesign"] = input.design
	}
	if input.StyleID != "" {
		payloadMap["styleId"] = input.StyleID
	}
	if input.LayoutID != "" {
		payloadMap["layoutId"] = input.LayoutID
		payloadMap["variantId"] = input.VariantID
	}
	if kind == JobKindEdit {
		if input.Region != nil {
			payloadMap["region"] = input.Region
		}
		if input.Region != nil && input.Region.Composition != nil {
			payloadMap["referenceSourceAssetId"] = input.SourceAssetID
		} else {
			payloadMap["sourceAssetId"] = input.SourceAssetID
		}
		if input.SourceVersionID != "" {
			payloadMap["parentVersionId"] = input.SourceVersionID
		}
	} else {
		payloadMap["targetId"] = input.TargetID
		payloadMap["baseRevision"] = input.BaseRevision
	}
	if input.Size != "" {
		payloadMap["size"] = input.Size
	}
	if input.IllustrationOnly {
		payloadMap["illustrationOnly"] = true
	}
	if input.Quality != "" {
		payloadMap["quality"] = input.Quality
	}
	if input.billing.Source == imagebilling.User {
		payloadMap["imageBilling"] = input.billing
		payloadMap["imageBillingOwnerId"] = input.billingOwnerID
	}
	if input.web && r.wallet.Enabled() && provider.ProviderMode == "real" && input.billing.Source != imagebilling.User {
		if input.paid == nil || input.paid.Owner != scope.OwnerID || (input.approval == nil) == (input.page == nil) {
			return nil, credits.QuoteRequired
		}
		payloadMap["creditExecution"] = input.paid
	} else if input.paid != nil {
		return nil, credits.Unavailable
	}
	payloadBytes, _ := json.Marshal(payloadMap)

	provReqKey := "req-" + jobID

	createdRow, err := q.CreateJob(ctx, dbgen.CreateJobParams{
		ID:                 jobUUID,
		ProjectID:          projUUID,
		DocumentID:         docUUID,
		Kind:               kind,
		Status:             "queued",
		IdempotencyKey:     input.IdempotencyKey,
		RequestPayload:     payloadBytes,
		Provider:           providerName,
		ProviderJobID:      pgtype.Text{Valid: false},
		TargetID:           pgtype.Text{String: input.TargetID, Valid: kind != JobKindEdit},
		BaseRevision:       pgtype.Int4{Int32: int32(input.BaseRevision), Valid: kind != JobKindEdit},
		RequestFingerprint: pgtype.Text{String: input.Fingerprint, Valid: true},
		ExecutionPhase:     "reserved",
		ProviderRequestKey: pgtype.Text{String: provReqKey, Valid: true},
	})
	if err != nil {
		if isJobIdempotencyViolation(err) {
			_ = tx.Rollback(context.Background())
			if exRow, qErr := r.queries.GetJobByIdempotencyKey(ctx, dbgen.GetJobByIdempotencyKeyParams{
				ProjectID:      projUUID,
				IdempotencyKey: input.IdempotencyKey,
			}); qErr == nil {
				existing := mapDBJobToJob(exRow)
				if matchFingerprint(existing, input) {
					return &ReservationResult{Job: existing, Created: false}, nil
				}
				return nil, ErrIdempotencyConflict
			}
		}
		return nil, fmt.Errorf("failed to reserve job: %w", err)
	}

	job := mapDBJobToJob(createdRow)
	if input.paid != nil {
		job.CreditCharge, err = r.wallet.Hold(ctx, tx, scope.OwnerID, scope.ProjectID, input.ArtifactID, jobID, input.approval, input.page)
		if err != nil {
			return nil, err
		}
		if job.CreditCharge == nil || job.paid == nil {
			return nil, credits.Unavailable
		}
	}
	// During a rolling upgrade legacy workers share this queue. A capability
	// marker lets only reference-aware workers acquire the initial lease.
	// ClaimJobForWorker replaces it atomically with the usual unique token.
	if input.Region != nil && input.Region.Composition != nil {
		if _, err := tx.Exec(ctx, `UPDATE jobs SET lease_token='references:pending', lease_expires_at=statement_timestamp()+interval '15 minutes' WHERE id=$1 AND execution_phase='reserved'`, jobUUID); err != nil {
			return nil, fmt.Errorf("reserve reference edit: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("failed to commit reservation: %w", err)
	}
	return &ReservationResult{Job: job, Created: true}, nil
}

func (r *DBRepository) ClaimDispatch(ctx context.Context, jobID string, expectedPhase string) (bool, error) {
	var jobUUID pgtype.UUID
	if err := jobUUID.Scan(jobID); err != nil {
		return false, fmt.Errorf("invalid job UUID: %w", err)
	}

	_, err := r.queries.ClaimJobDispatch(ctx, dbgen.ClaimJobDispatchParams{
		ID:             jobUUID,
		ExecutionPhase: expectedPhase,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (r *DBRepository) UpdateJobAfterSubmit(ctx context.Context, jobID string, status string, providerJobID string, phase string, errMsg string) error {
	var jobUUID pgtype.UUID
	if err := jobUUID.Scan(jobID); err != nil {
		return fmt.Errorf("invalid job UUID: %w", err)
	}
	pJobID := pgtype.Text{}
	if providerJobID != "" {
		pJobID = pgtype.Text{String: providerJobID, Valid: true}
	}
	eMsg := pgtype.Text{}
	if errMsg != "" {
		eMsg = pgtype.Text{String: errMsg, Valid: true}
	}
	_, err := r.queries.UpdateJobAfterSubmit(ctx, dbgen.UpdateJobAfterSubmitParams{
		ID:             jobUUID,
		Status:         status,
		ProviderJobID:  pJobID,
		ExecutionPhase: phase,
		ErrorMessage:   eMsg,
	})
	return err
}

func (r *DBRepository) ClaimJob(ctx context.Context, workerID string, leaseDuration time.Duration) (*Job, error) {
	leaseToken := fmt.Sprintf("%s:%s", workerID, newUUID())
	secs := fmt.Sprintf("%d", int(leaseDuration.Seconds()))
	row, err := r.queries.ClaimJobForWorker(ctx, dbgen.ClaimJobForWorkerParams{
		LeaseToken: pgtype.Text{String: leaseToken, Valid: true},
		Column2:    pgtype.Text{String: secs, Valid: true},
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return mapDBJobToJob(row), nil
}

func (r *DBRepository) RenewJobLease(ctx context.Context, jobID string, leaseToken string, leaseDuration time.Duration) (bool, error) {
	var jobUUID pgtype.UUID
	if err := jobUUID.Scan(jobID); err != nil {
		return false, fmt.Errorf("invalid job UUID: %w", err)
	}
	secs := fmt.Sprintf("%d", int(leaseDuration.Seconds()))
	_, err := r.queries.RenewJobLease(ctx, dbgen.RenewJobLeaseParams{
		ID:         jobUUID,
		LeaseToken: pgtype.Text{String: leaseToken, Valid: true},
		Column3:    pgtype.Text{String: secs, Valid: true},
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (r *DBRepository) TransitionJobToDispatching(ctx context.Context, jobID string, leaseToken string) (bool, error) {
	var jobUUID pgtype.UUID
	if err := jobUUID.Scan(jobID); err != nil {
		return false, fmt.Errorf("invalid job UUID: %w", err)
	}
	_, err := r.queries.TransitionJobToDispatching(ctx, dbgen.TransitionJobToDispatchingParams{
		ID:         jobUUID,
		LeaseToken: pgtype.Text{String: leaseToken, Valid: true},
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (r *DBRepository) StageJobResult(ctx context.Context, jobID string, leaseToken string, stagedRef string, providerJobID string) (bool, error) {
	var jobUUID pgtype.UUID
	if err := jobUUID.Scan(jobID); err != nil {
		return false, fmt.Errorf("invalid job UUID: %w", err)
	}
	pJobID := pgtype.Text{}
	if providerJobID != "" {
		pJobID = pgtype.Text{String: providerJobID, Valid: true}
	}
	_, err := r.queries.StageJobResult(ctx, dbgen.StageJobResultParams{
		ID:              jobUUID,
		LeaseToken:      pgtype.Text{String: leaseToken, Valid: true},
		StagedResultRef: pgtype.Text{String: stagedRef, Valid: true},
		ProviderJobID:   pJobID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (r *DBRepository) FinalizeJobSuccess(ctx context.Context, jobID string, leaseToken string, resultAssetID string) (bool, error) {
	var jobUUID, assetUUID pgtype.UUID
	if err := jobUUID.Scan(jobID); err != nil {
		return false, fmt.Errorf("invalid job UUID: %w", err)
	}
	if err := assetUUID.Scan(resultAssetID); err != nil {
		return false, fmt.Errorf("invalid asset UUID: %w", err)
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(context.Background())
	job, err := r.queries.WithTx(tx).FinalizeJobSuccess(ctx, dbgen.FinalizeJobSuccessParams{
		ID:            jobUUID,
		LeaseToken:    pgtype.Text{String: leaseToken, Valid: true},
		ResultAssetID: assetUUID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	if r.OnJobSuccess != nil {
		if err := r.OnJobSuccess(ctx, tx, job); err != nil {
			return false, err
		}
	}
	if err := r.finishPaid(ctx, tx, job, true); err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return true, nil
}

func (r *DBRepository) FinalizeJobFailure(ctx context.Context, jobID string, leaseToken string, errorCode string, errorMessage string) (bool, error) {
	return r.finalizeFailure(ctx, jobID, leaseToken, errorCode, errorMessage, nil)
}

func (r *DBRepository) finalizeFailure(ctx context.Context, jobID, leaseToken, errorCode, errorMessage string, result *ImageResult) (bool, error) {
	var jobUUID pgtype.UUID
	if err := jobUUID.Scan(jobID); err != nil {
		return false, fmt.Errorf("invalid job UUID: %w", err)
	}
	eCode := pgtype.Text{}
	if errorCode != "" {
		eCode = pgtype.Text{String: errorCode, Valid: true}
	}
	eMsg := pgtype.Text{}
	if errorMessage != "" {
		eMsg = pgtype.Text{String: errorMessage, Valid: true}
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(context.Background())
	job, err := r.queries.WithTx(tx).FinalizeJobFailure(ctx, dbgen.FinalizeJobFailureParams{
		ID:           jobUUID,
		LeaseToken:   pgtype.Text{String: leaseToken, Valid: true},
		ErrorCode:    eCode,
		ErrorMessage: eMsg,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	if result != nil && result.FinalPriceVND != nil {
		// Even undeliverable output may have cost the platform money.
		if err := r.wallet.Stage(ctx, tx, jobID, result.ActualProviderJobID, result.SubmittedPriceVND, result.FinalPriceVND, result.ProviderModel); err != nil {
			return false, err
		}
	}
	if err := r.finishPaid(ctx, tx, job, false); err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return true, nil
}

func (r *DBRepository) ReconcileJobs(ctx context.Context) (int, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(context.Background())
	q := r.queries.WithTx(tx)
	reconciled := 0
	r1, err := q.ReconcileExpiredDispatchingJobs(ctx)
	if err != nil {
		return 0, fmt.Errorf("failed to reconcile expired dispatching jobs: %w", err)
	}
	reconciled += len(r1)

	r2, err := q.ReconcileLegacyOrphanedJobs(ctx)
	if err != nil {
		return 0, fmt.Errorf("failed to reconcile legacy orphaned jobs: %w", err)
	}
	reconciled += len(r2)
	if r.wallet.Enabled() {
		if err := r.wallet.ReleaseFailed(ctx, tx); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return reconciled, nil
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

	var selection layouts.Selection
	var illustrationOnly bool
	var promptStr, sizeStr, qualityStr, billingOwnerID string
	var region *EditRegion
	var sourceAssetID, sourceVersionID string
	var paid *paidExecution
	var design *generationDesign
	var billing imagebilling.Selection
	privateProvider := strings.HasPrefix(row.Provider, privateProviderPrefix)
	billingInvalid := privateProvider
	providerMode := row.Provider
	if providerMode == "gpti2" || privateProvider {
		providerMode = "real"
	}
	if len(row.RequestPayload) > 0 {
		var payload struct {
			layouts.Selection
			Paid             *paidExecution  `json:"creditExecution"`
			Prompt           string          `json:"prompt"`
			Size             string          `json:"size"`
			Quality          string          `json:"quality"`
			IllustrationOnly bool            `json:"illustrationOnly"`
			ProviderMode     string          `json:"providerMode"`
			Billing          json.RawMessage `json:"imageBilling"`
			BillingOwner     string          `json:"imageBillingOwnerId"`
			ReferenceSource  string          `json:"referenceSourceAssetId"`
			SourceAsset      string          `json:"sourceAssetId"`
			Region           *EditRegion     `json:"region"`
			ParentVersion    string          `json:"parentVersionId"`
			Design           json.RawMessage `json:"generationDesign"`
		}
		if json.Unmarshal(row.RequestPayload, &payload) == nil {
			paid = payload.Paid
			selection = payload.Selection
			illustrationOnly = payload.IllustrationOnly
			if len(payload.Design) > 0 {
				design = &generationDesign{}
				if json.Unmarshal(payload.Design, design) != nil {
					design = &generationDesign{}
				}
			}
			promptStr, sizeStr, qualityStr = payload.Prompt, payload.Size, payload.Quality
			if payload.ProviderMode != "" && !privateProvider {
				providerMode = payload.ProviderMode
			}
			if row.Kind == JobKindEdit {
				region = payload.Region
				sourceAssetID, sourceVersionID = payload.SourceAsset, payload.ParentVersion
				// Older workers cannot use the base alone for a paid multi-image job.
				if region != nil && region.Composition != nil && payload.ReferenceSource != "" {
					sourceAssetID = payload.ReferenceSource
				}
			}
			if len(payload.Billing) != 0 || payload.BillingOwner != "" {
				billingOwnerID = payload.BillingOwner
				billingInvalid = true
				if (row.Kind == "" || row.Kind == JobKindGenerate || row.Kind == JobKindEdit) &&
					json.Unmarshal(payload.Billing, &billing) == nil && billing.Source == imagebilling.User &&
					billingOwnerID != "" && row.Provider == privateProviderPrefix+string(billing.Provider) {
					billingInvalid = false
				}
			}
		}
	}
	if providerMode == "" {
		providerMode = "mock"
	}

	var reqFingerprint string
	if row.RequestFingerprint.Valid {
		reqFingerprint = row.RequestFingerprint.String
	}
	var provReqKey string
	if row.ProviderRequestKey.Valid {
		provReqKey = row.ProviderRequestKey.String
	}

	var leaseToken *string
	if row.LeaseToken.Valid {
		leaseToken = &row.LeaseToken.String
	}
	var leaseExpiresAt *time.Time
	if row.LeaseExpiresAt.Valid {
		leaseExpiresAt = &row.LeaseExpiresAt.Time
	}
	var dispatchedAt *time.Time
	if row.DispatchedAt.Valid {
		dispatchedAt = &row.DispatchedAt.Time
	}
	var stagedRef *string
	if row.StagedResultRef.Valid {
		stagedRef = &row.StagedResultRef.String
	}
	var errorCode *string
	if row.ErrorCode.Valid {
		errorCode = &row.ErrorCode.String
	}

	// Retryable: false if unknown outcome or persistence failed or lease expired
	retryable := false
	if errorCode != nil {
		switch *errorCode {
		case "provider_unavailable", "rate_limit_exceeded", "server_draining", "provider_timeout", "too_many_jobs", "design_analysis_unavailable":
			retryable = true
		}
	}

	return &Job{
		ID:                 idStr,
		paid:               paid,
		ProjectID:          projStr,
		DocumentID:         uuidToString(row.DocumentID),
		Kind:               row.Kind,
		TargetID:           row.TargetID.String,
		BaseRevision:       int64(row.BaseRevision.Int32),
		SourceAssetID:      sourceAssetID,
		Region:             region,
		SourceVersionID:    sourceVersionID,
		IdempotencyKey:     row.IdempotencyKey,
		ProviderJobID:      providerJobID,
		ProviderMode:       providerMode,
		Status:             row.Status,
		ResultAssetID:      resultAssetID,
		ErrorMessage:       errMsg,
		Selection:          selection,
		Prompt:             promptStr,
		Size:               sizeStr,
		Quality:            qualityStr,
		IllustrationOnly:   illustrationOnly,
		CreatedAt:          row.CreatedAt.Time,
		UpdatedAt:          row.UpdatedAt.Time,
		RequestFingerprint: reqFingerprint,
		ExecutionPhase:     row.ExecutionPhase,
		ProviderRequestKey: provReqKey,
		LeaseToken:         leaseToken,
		LeaseExpiresAt:     leaseExpiresAt,
		DispatchedAt:       dispatchedAt,
		StagedResultRef:    stagedRef,
		ErrorCode:          errorCode,
		Retryable:          retryable,
		billing:            billing,
		billingOwnerID:     billingOwnerID,
		billingInvalid:     billingInvalid,
		design:             design,
	}
}

// ReconciliationRecord lưu vết các attempt mồ côi hoặc lỗi cleanup để đối soát ngoại tuyến.
type ReconciliationRecord struct {
	AttemptID   string    `json:"attemptId"`
	StoragePath string    `json:"storagePath"`
	ProjectID   string    `json:"projectId"`
	Reason      string    `json:"reason"`
	Timestamp   time.Time `json:"timestamp"`
}

// Service chứa nghiệp vụ xử lý Asset và Job sinh ảnh.
type Service struct {
	wallet                *credits.Service
	store                 AssetStore
	adapter               ImageAdapter
	repo                  Repository
	enhancer              PromptEnhancer
	designCache           *promptpipeline.DesignCache
	validator             *ImageValidator
	providerMode          string
	worker                *JobWorker
	imageBilling          imageBillingConfig
	mu                    sync.Mutex
	reconciliationRecords []ReconciliationRecord
}

func (s *Service) SetWorker(w *JobWorker) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.worker = w
}

func (s *Service) Worker() *JobWorker {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.worker
}

func (s *Service) recordReconciliation(rec ReconciliationRecord) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reconciliationRecords = append(s.reconciliationRecords, rec)
	log.Printf("[ImagesService] Reconciliation record: attemptId=%s path=%s reason=%s", rec.AttemptID, rec.StoragePath, rec.Reason)
}

func (s *Service) ReconciliationRecords() []ReconciliationRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	copied := make([]ReconciliationRecord, len(s.reconciliationRecords))
	copy(copied, s.reconciliationRecords)
	return copied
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

func (s *Service) Repository() Repository {
	return s.repo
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

	// 1. Fast dedup lookup per project. Lỗi DB phải dừng, không coi là cache miss!
	existing, err := s.repo.GetAssetByProjectAndHash(ctx, projectID, validated.Hash)
	if err == nil && existing != nil {
		return existing, s.store.URL(existing.StoragePath), nil
	} else if err != nil && !errors.Is(err, ErrAssetNotFound) {
		return nil, "", fmt.Errorf("failed to query existing asset: %w", err)
	}

	// 2. Upload candidate riêng ngoài transaction với attemptId duy nhất
	attemptID := newUUID()
	ownedObj, err := s.store.CreateCandidate(ctx, projectID, validated.Hash, validated.MIME, validated.Bytes, attemptID)
	if err != nil {
		return nil, "", fmt.Errorf("failed to save asset candidate to store: %w", err)
	}

	if source == "" {
		source = "upload"
	}

	candidateAsset := &Asset{
		ID:          newUUID(),
		ProjectID:   projectID,
		ContentHash: validated.Hash,
		MIMEType:    validated.MIME,
		SizeBytes:   int64(len(validated.Bytes)),
		StoragePath: ownedObj.StoragePath,
		Source:      source,
		Prompt:      prompt,
		CreatedAt:   time.Now().UTC(),
	}

	// 3. Publish candidate qua transaction ngắn có project row lock
	pubRes, pubErr := s.repo.PublishCandidate(ctx, ownerID, projectID, candidateAsset)
	if pubErr == nil && pubRes != nil && pubRes.CommitOutcome == CommitOutcomeKnown {
		if pubRes.Reused {
			// Loser: trả winner và chỉ dọn candidate riêng, không bao giờ xóa winner path
			if delErr := s.store.DeleteOwned(ctx, ownedObj); delErr != nil {
				s.recordReconciliation(ReconciliationRecord{
					AttemptID:   attemptID,
					StoragePath: ownedObj.StoragePath,
					ProjectID:   projectID,
					Reason:      fmt.Sprintf("cleanup loser candidate failed: %v", delErr),
					Timestamp:   time.Now().UTC(),
				})
			}
			return pubRes.Asset, s.store.URL(pubRes.Asset.StoragePath), nil
		}
		// Winner mới: candidate trở thành published object
		return pubRes.Asset, s.store.URL(pubRes.Asset.StoragePath), nil
	}

	// 4. Xử lý lỗi publish hoặc kết quả commit chưa rõ
	if errors.Is(pubErr, ErrProjectNotFound) {
		_ = s.store.DeleteOwned(context.Background(), ownedObj)
		return nil, "", ErrProjectNotFound
	}

	// Commit/network outcome chưa rõ: re-query bằng candidate asset ID bằng bounded recovery context
	recoveryCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	persisted, checkErr := s.repo.GetAssetByID(recoveryCtx, candidateAsset.ID)
	if checkErr == nil && persisted != nil {
		// Có reference trong DB -> giữ lại object, trả asset thành công
		return persisted, s.store.URL(persisted.StoragePath), nil
	}

	if checkErr != nil && errors.Is(checkErr, ErrAssetNotFound) {
		// Chắc chắn không có trong DB -> có thể DeleteOwned
		_ = s.store.DeleteOwned(recoveryCtx, ownedObj)
		return nil, "", fmt.Errorf("failed to save asset metadata: %w", pubErr)
	}

	// DB vẫn lỗi: giữ object, ghi reconciliation record với attemptId; không đoán bừa "insert failed" rồi xóa
	s.recordReconciliation(ReconciliationRecord{
		AttemptID:   attemptID,
		StoragePath: ownedObj.StoragePath,
		ProjectID:   projectID,
		Reason:      fmt.Sprintf("commit uncertain, db check error: %v", checkErr),
		Timestamp:   time.Now().UTC(),
	})

	return nil, "", fmt.Errorf("failed to save asset metadata: %w", pubErr)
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

func (s *Service) providerName() string {
	mode := s.ProviderMode()
	if mode == "real" {
		return "gpti2"
	}
	if mode == "" {
		return "mock"
	}
	return mode
}

// GenerateImage tạo một job sinh ảnh minh họa theo R03 (Reservation + CAS Claim Dispatch).
func (s *Service) GenerateImage(ctx context.Context, ownerID string, projectID string, targetID string, baseRevision int64, prompt, idempotencyKey string, artifactIDs ...string) (*Job, error) {
	artifactID := ""
	if len(artifactIDs) > 0 {
		artifactID = artifactIDs[0]
	}
	return s.GenerateImageAdvanced(ctx, GenerateImageParams{
		OwnerID:        ownerID,
		ProjectID:      projectID,
		TargetID:       targetID,
		BaseRevision:   baseRevision,
		Prompt:         prompt,
		IdempotencyKey: idempotencyKey,
		ArtifactID:     artifactID,
	})
}

// GenerateImageAdvanced tạo job sinh ảnh minh họa có hỗ trợ kích thước (size) và chất lượng (quality).
func (s *Service) GenerateImageAdvanced(ctx context.Context, params GenerateImageParams) (*Job, error) {
	billing, err := imagebilling.Normalize(params.ImageBilling)
	if err != nil {
		return nil, err
	}
	web := params.web || params.BatchPage != nil
	metered := s.metered(web, billing)
	if params.QuoteToken != "" && !metered {
		return nil, credits.InvalidRequest
	}
	if billing.Source == imagebilling.User && params.OwnerID == "" {
		return nil, ErrProjectNotFound
	}

	if params.ProjectID == "" {
		return nil, errors.New("projectId is required")
	}
	if params.TargetID == "" {
		return nil, errors.New("targetId is required")
	}

	idempotencyKey := params.IdempotencyKey
	if idempotencyKey != "" {
		trimmed := strings.TrimSpace(idempotencyKey)
		if trimmed == "" || len(idempotencyKey) > 200 {
			return nil, ErrInvalidIdempotencyKey
		}
		idempotencyKey = trimmed
	} else {
		idempotencyKey = newUUID()
	}

	if params.OwnerID != "" {
		if !s.repo.VerifyProjectOwner(ctx, params.ProjectID, params.OwnerID) {
			return nil, ErrProjectNotFound
		}
	}

	artifactID := params.ArtifactID

	// 1. Resolve concrete document UUID and verify artifact ownership
	var docSpec []byte
	resolvedDocID := artifactID
	if artifactID != "" {
		if resolver, ok := s.repo.(interface {
			ArtifactDocument(context.Context, string, string, string) ([]byte, error)
		}); ok {
			var err error
			docSpec, err = resolver.ArtifactDocument(ctx, params.ProjectID, params.OwnerID, artifactID)
			if err != nil {
				return nil, ErrProjectNotFound
			}
		} else {
			var err error
			resolvedDocID, docSpec, err = s.repo.ResolveProjectDocument(ctx, params.ProjectID, params.OwnerID, artifactID)
			if err != nil {
				return nil, err
			}
		}
	} else {
		var err error
		resolvedDocID, docSpec, err = s.repo.ResolveProjectDocument(ctx, params.ProjectID, params.OwnerID, "")
		if err != nil {
			return nil, err
		}
	}

	// 2. Freeze the normalized options and billing identity, but no key.
	scope := GenerationScope{OwnerID: params.OwnerID, ProjectID: params.ProjectID}
	if !metered {
		// Historical unmetered job fingerprints omit the analysis ID.
		params.AnalysisID = ""
	}
	input := generationInput(params, resolvedDocID, billing)
	input.web = web
	input.IdempotencyKey, input.DocumentSpec = idempotencyKey, docSpec

	// 3. Replay precedes live availability, current revision and revocation
	// checks. A retry never becomes a new provider call.
	if existing, err := s.repo.GetJobByIdempotencyKey(ctx, params.ProjectID, idempotencyKey); err == nil && existing != nil {
		if existing.isBYOK() && existing.billingOwnerID != params.OwnerID {
			return nil, ErrProjectNotFound
		}
		if matchFingerprint(existing, input) {
			return existing, s.attachImageVersion(ctx, existing)
		}
		return nil, ErrIdempotencyConflict
	} else if err != nil && !errors.Is(err, ErrJobNotFound) {
		return nil, fmt.Errorf("failed to lookup job by idempotency key: %w", err)
	}

	// 4. Validate current document and selected billing only for new jobs.
	if metered && params.BatchPage == nil && params.QuoteToken == "" {
		return nil, credits.QuoteRequired
	}
	if params.StyleID != "" && (params.stylesDisabled || !layouts.ValidStyle(params.StyleID)) {
		return nil, ErrProviderUnavailable
	}
	if len(docSpec) > 0 {
		if err := validateTargetElementInSpec(docSpec, params.TargetID, params.BaseRevision); err != nil {
			return nil, err
		}
	}
	if err := s.validateNewBilling(ctx, params.OwnerID, billing); err != nil {
		return nil, err
	}

	if input.design != nil {
		if params.OwnerID == "" {
			return nil, ErrProjectNotFound
		}
		if input.design.Approved == nil {
			if err := promptpipeline.ValidateInput(promptpipeline.NormalizeInput(promptpipeline.Input{Prompt: params.Prompt, Locale: input.design.Locale, OutputLanguage: input.design.Language})); err != nil {
				return nil, err
			}
		}
	}

	if metered {
		if err := s.approve(ctx, scope, &input, params.IdempotencyKey, params.QuoteToken, params.BatchPage); err != nil {
			return nil, err
		}
	}

	// 5. Reserve generation in an atomic short transaction.
	providerInfo := ProviderInfo{
		ProviderName: s.providerName(),
		ProviderMode: s.ProviderMode(),
	}
	if billing.Source == imagebilling.User {
		providerInfo = ProviderInfo{ProviderName: string(billing.Provider), ProviderMode: "real"}
	}

	res, err := s.repo.ReserveGeneration(ctx, scope, input, providerInfo)
	if err != nil {
		return nil, err
	}

	if !res.Created {
		return res.Job, s.attachImageVersion(ctx, res.Job)
	}

	job := res.Job

	// If background JobWorker is registered, notify worker to pick it up and return reserved job immediately!
	// This decouples HTTP handler from external provider calls, making it durable across restarts.
	s.mu.Lock()
	w := s.worker
	s.mu.Unlock()
	if w != nil {
		w.Notify()
		return job, nil
	}

	// A worker can disappear after reservation during shutdown. Preserve the
	// reserved private job for a later worker; never use the platform adapter.
	if job.paid != nil || job.isBYOK() || billing.Source == imagebilling.User {
		return job, nil
	}

	request, prepareErr := prepareImageRequest(ctx, s, job)
	if prepareErr != nil {
		var failure *ClassifiedError
		if !errors.As(prepareErr, &failure) {
			return job, prepareErr
		}
		if err := s.repo.UpdateJobAfterSubmit(ctx, job.ID, "failed", "", "failed", failure.Message); err != nil {
			return job, err
		}
		job.Status, job.ExecutionPhase, job.ErrorMessage = "failed", "failed", failure.Message
		return job, nil
	}

	// Legacy synchronous execution path (kept for backwards-compatibility when worker is not started)
	// 6. Claim dispatch CAS: reserved -> dispatching
	claimed, claimErr := s.repo.ClaimDispatch(ctx, job.ID, "reserved")
	if claimErr != nil {
		return job, fmt.Errorf("failed to claim job dispatch: %w", claimErr)
	}
	if !claimed {
		return job, nil
	}

	// 7. Submit to external adapter using derived provider request key
	submitRes, submitErr := s.adapter.Submit(ctx, request)
	if submitErr != nil {
		_ = s.repo.UpdateJobAfterSubmit(ctx, job.ID, "failed", "", "failed", submitErr.Error())
		job.Status = "failed"
		job.ExecutionPhase = "failed"
		job.ErrorMessage = submitErr.Error()
		return nil, fmt.Errorf("failed to submit image generation job: %w", submitErr)
	}

	status := submitRes.Status
	job.ProviderJobID = submitRes.ProviderJobID
	if status == "succeeded" || status == "done" {
		if len(submitRes.ImageBytes) > 0 || job.ProviderJobID == "" {
			if err := s.completeInlineJob(ctx, job, submitRes.ImageBytes); err != nil {
				return nil, err
			}
			return job, s.attachImageVersion(ctx, job)
		}
		status = "queued"
	}
	if status == "" || status == "pending" {
		status = "queued"
	}
	if err := s.repo.UpdateJobAfterSubmit(ctx, job.ID, status, job.ProviderJobID, "dispatched", ""); err != nil {
		return nil, err
	}
	job.Status = status
	job.ExecutionPhase = "dispatched"

	return job, nil
}

func (s *Service) completeInlineJob(ctx context.Context, job *Job, data []byte) error {
	prompt := job.Prompt
	asset, _, err := s.UploadAssetWithSource(ctx, "", job.ProjectID, data, "", &prompt, "generated")
	job.UpdatedAt = time.Now()
	if err != nil {
		job.Status, job.ExecutionPhase = "failed", "failed"
		job.ErrorMessage = "provider output validation failed: " + err.Error()
	} else {
		job.Status, job.ExecutionPhase = "succeeded", "completed"
		job.ResultAssetID = &asset.ID
	}
	return s.repo.SaveJob(ctx, job)
}

// GetJobStatus kiểm tra trạng thái job. Khi worker hoạt động, chỉ đọc trạng thái committed từ repository.
func (s *Service) GetJobStatus(ctx context.Context, ownerID string, jobID string) (*Job, string, error) {
	var job *Job
	var err error
	if ownerID != "" {
		job, err = s.repo.GetJobByIDAndOwner(ctx, jobID, ownerID)
	} else {
		job, err = s.repo.GetJobByID(ctx, jobID)
	}
	if err != nil {
		if errors.Is(err, ErrJobNotFound) {
			return nil, "", ErrJobNotFound
		}
		return nil, "", fmt.Errorf("failed to query job status: %w", err)
	}

	if !job.isBYOK() && job.paid == nil {
		log.Printf("[ImagesService] GetJobStatus: jobID=%s status=%s phase=%s providerJobID=%q", job.ID, job.Status, job.ExecutionPhase, job.ProviderJobID)
	}

	s.mu.Lock()
	hasWorker := (s.worker != nil)
	s.mu.Unlock()

	// If background JobWorker is managing execution, do NOT run inline polling. Worker manages durability.
	if (job.Kind == "" || job.Kind == JobKindGenerate) && job.paid == nil && !hasWorker && !job.isBYOK() && s.adapter != nil &&
		(job.Status == "queued" || job.Status == "running" || job.Status == "pending") && job.ProviderJobID != "" {
		pollRes, err := s.adapter.Poll(ctx, job.ProviderJobID)
		log.Printf("[ImagesService] adapter.Poll result: status=%s err=%v bytesLen=%d", pollRes.Status, err, len(pollRes.ImageBytes))
		if err == nil {
			if pollRes.Status == "succeeded" || pollRes.Status == "done" {
				if err := s.completeInlineJob(ctx, job, pollRes.ImageBytes); err != nil {
					return nil, "", fmt.Errorf("failed to commit image job outcome: %w", err)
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
	if err := s.attachImageVersion(ctx, job); err != nil {
		return nil, "", err
	}
	if job.ResultAssetID != nil {
		if asset, err := s.repo.GetAssetByID(ctx, *job.ResultAssetID); err == nil {
			assetURL = s.store.URL(asset.StoragePath)
		}
	}

	return job, assetURL, nil
}
