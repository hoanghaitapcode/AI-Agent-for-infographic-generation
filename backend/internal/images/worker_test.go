package images

import (
	"context"
	"sync"
	"testing"
	"time"
)

type testAdapter struct {
	submitCalls int
	lastReq     *GenerateRequest
}

func (m *testAdapter) Submit(ctx context.Context, req GenerateRequest) (GenerateResult, error) {
	m.submitCalls++
	m.lastReq = &req
	return GenerateResult{
		ProviderJobID: "prov-" + req.IdempotencyKey,
		Status:        "running",
	}, nil
}

func (m *testAdapter) Poll(ctx context.Context, jobID string) (GenerateResult, error) {
	return GenerateResult{Status: "running"}, nil
}

// testWorkerRepo giả lập repository hỗ trợ worker interfaces để phục vụ unit test.
type testWorkerRepo struct {
	*MemoryRepository
	mu sync.Mutex
}

func newTestWorkerRepo() *testWorkerRepo {
	return &testWorkerRepo{
		MemoryRepository: NewMemoryRepository(),
	}
}

func (r *testWorkerRepo) RecoverStaleJobs(ctx context.Context, staleBefore time.Time) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var count int64
	for _, j := range r.jobs {
		if (j.Status == "queued" || j.Status == "running") && j.UpdatedAt.Before(staleBefore) {
			j.Status = "failed"
			j.ErrorMessage = "server restarted, job timed out"
			j.UpdatedAt = time.Now()
			count++
		}
	}
	return count, nil
}

func (r *testWorkerRepo) GetNextQueuedJob(ctx context.Context) (*Job, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var oldest *Job
	for _, j := range r.jobs {
		if j.Status == "queued" {
			if oldest == nil || j.CreatedAt.Before(oldest.CreatedAt) {
				oldest = j
			}
		}
	}
	return oldest, nil
}

func setupTestWorkerService(t *testing.T) (*Service, *testWorkerRepo, *testAdapter) {
	t.Helper()
	repo := newTestWorkerRepo()
	adapter := &testAdapter{}
	store := NewFileStore(t.TempDir(), "/api/v1/assets/")
	svc := NewService(store, adapter, repo)
	return svc, repo, adapter
}

func TestRecoverOnStartup_MarksStaleJobsFailed(t *testing.T) {
	ctx := context.Background()
	svc, repo, _ := setupTestWorkerService(t)

	// Tạo job queued cũ 15 phút
	staleJob := &Job{
		ID:             "job-stale-1",
		ProjectID:      "proj-1",
		Status:         "queued",
		Prompt:         "draw a cat",
		IdempotencyKey: "key-1",
		CreatedAt:      time.Now().Add(-15 * time.Minute),
		UpdatedAt:      time.Now().Add(-15 * time.Minute),
	}
	// Tạo job queued mới 2 phút (chưa stale)
	freshJob := &Job{
		ID:             "job-fresh-1",
		ProjectID:      "proj-1",
		Status:         "queued",
		Prompt:         "draw a dog",
		IdempotencyKey: "key-2",
		CreatedAt:      time.Now().Add(-2 * time.Minute),
		UpdatedAt:      time.Now().Add(-2 * time.Minute),
	}

	_ = repo.SaveJob(ctx, staleJob)
	_ = repo.SaveJob(ctx, freshJob)

	// Chạy RecoverOnStartup với threshold 10 phút
	svc.RecoverOnStartup(ctx, 10*time.Minute)

	// Verify staleJob chuyển sang failed
	j1, err := repo.GetJobByID(ctx, "job-stale-1")
	if err != nil {
		t.Fatalf("failed to get job: %v", err)
	}
	if j1.Status != "failed" {
		t.Errorf("expected job-stale-1 to be 'failed', got '%s'", j1.Status)
	}
	if j1.ErrorMessage != "server restarted, job timed out" {
		t.Errorf("unexpected error message: %s", j1.ErrorMessage)
	}

	// Verify freshJob vẫn là queued
	j2, err := repo.GetJobByID(ctx, "job-fresh-1")
	if err != nil {
		t.Fatalf("failed to get job: %v", err)
	}
	if j2.Status != "queued" {
		t.Errorf("expected job-fresh-1 to remain 'queued', got '%s'", j2.Status)
	}
}

func TestRecoverOnStartup_SkipsMemoryRepository(t *testing.T) {
	ctx := context.Background()
	memRepo := NewMemoryRepository()
	adapter := &testAdapter{}
	store := NewFileStore(t.TempDir(), "/api/v1/assets/")
	svc := NewService(store, adapter, memRepo)

	staleJob := &Job{
		ID:        "job-mem-skip-1",
		ProjectID: "proj-1",
		Status:    "queued",
		CreatedAt: time.Now().Add(-15 * time.Minute),
		UpdatedAt: time.Now().Add(-15 * time.Minute),
	}
	_ = memRepo.SaveJob(ctx, staleJob)

	// MemoryRepository không implement RecoverStaleJobs -> an toàn skip
	svc.RecoverOnStartup(ctx, 10*time.Minute)

	j, err := memRepo.GetJobByID(ctx, "job-mem-skip-1")
	if err != nil {
		t.Fatalf("failed to get job: %v", err)
	}
	if j.Status != "queued" {
		t.Errorf("expected MemoryRepository to skip recovery and remain 'queued', got '%s'", j.Status)
	}
}

func TestWorkerTick_TimeoutStaleJobs(t *testing.T) {
	ctx := context.Background()
	svc, repo, _ := setupTestWorkerService(t)

	// Tạo job running cũ 12 phút
	staleRunningJob := &Job{
		ID:             "job-running-1",
		ProjectID:      "proj-1",
		Status:         "running",
		ProviderJobID:  "prov-running-1",
		Prompt:         "draw a tree",
		IdempotencyKey: "key-running",
		CreatedAt:      time.Now().Add(-12 * time.Minute),
		UpdatedAt:      time.Now().Add(-12 * time.Minute),
	}
	_ = repo.SaveJob(ctx, staleRunningJob)

	cfg := WorkerConfig{
		TickInterval: 10 * time.Millisecond,
		StaleTimeout: 10 * time.Minute,
	}

	// Gọi workerTick trực tiếp
	svc.workerTick(ctx, cfg)

	j, err := repo.GetJobByID(ctx, "job-running-1")
	if err != nil {
		t.Fatalf("failed to get job: %v", err)
	}
	if j.Status != "failed" {
		t.Errorf("expected job-running-1 to be 'failed', got '%s'", j.Status)
	}
}

func TestWorkerTick_RetryOrphanedJob(t *testing.T) {
	ctx := context.Background()
	svc, repo, adapter := setupTestWorkerService(t)

	// Job queued KHÔNG có provider_job_id (orphaned)
	orphanedJob := &Job{
		ID:             "job-orphaned-1",
		ProjectID:      "proj-1",
		Status:         "queued",
		ProviderJobID:  "",
		Prompt:         "draw a cloud",
		IdempotencyKey: "key-orphaned",
		CreatedAt:      time.Now(),
		UpdatedAt:      time.Now(),
	}
	_ = repo.SaveJob(ctx, orphanedJob)

	cfg := WorkerConfig{
		TickInterval: 10 * time.Millisecond,
		StaleTimeout: 10 * time.Minute,
	}

	svc.workerTick(ctx, cfg)

	j, err := repo.GetJobByID(ctx, "job-orphaned-1")
	if err != nil {
		t.Fatalf("failed to get job: %v", err)
	}
	if j.Status != "running" {
		t.Errorf("expected orphaned job status to be 'running', got '%s'", j.Status)
	}
	if j.ProviderJobID != "prov-key-orphaned" {
		t.Errorf("expected orphaned job provider_job_id to be 'prov-key-orphaned', got '%s'", j.ProviderJobID)
	}
	if adapter.submitCalls != 1 {
		t.Errorf("expected 1 submit call, got %d", adapter.submitCalls)
	}
}

func TestWorkerTick_SkipsJobWithProviderID(t *testing.T) {
	ctx := context.Background()
	svc, repo, adapter := setupTestWorkerService(t)

	// Job queued ĐÃ có provider_job_id
	queuedJobWithID := &Job{
		ID:             "job-queued-prov-1",
		ProjectID:      "proj-1",
		Status:         "queued",
		ProviderJobID:  "existing-provider-id",
		Prompt:         "draw a sun",
		IdempotencyKey: "key-prov",
		CreatedAt:      time.Now(),
		UpdatedAt:      time.Now(),
	}
	_ = repo.SaveJob(ctx, queuedJobWithID)

	cfg := WorkerConfig{
		TickInterval: 10 * time.Millisecond,
		StaleTimeout: 10 * time.Minute,
	}

	svc.workerTick(ctx, cfg)

	j, err := repo.GetJobByID(ctx, "job-queued-prov-1")
	if err != nil {
		t.Fatalf("failed to get job: %v", err)
	}
	// Không bị re-submit, provider_job_id giữ nguyên
	if j.ProviderJobID != "existing-provider-id" {
		t.Errorf("expected provider_job_id to remain 'existing-provider-id', got '%s'", j.ProviderJobID)
	}
	if j.Status != "queued" {
		t.Errorf("expected status to remain 'queued', got '%s'", j.Status)
	}
	if adapter.submitCalls != 0 {
		t.Errorf("expected 0 submit calls, got %d", adapter.submitCalls)
	}
}

func TestStartWorker_GracefulShutdown(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	svc, _, _ := setupTestWorkerService(t)

	cfg := WorkerConfig{
		TickInterval: 20 * time.Millisecond,
		StaleTimeout: 10 * time.Minute,
	}

	svc.StartWorker(ctx, cfg)

	time.Sleep(50 * time.Millisecond)
	cancel() // Dừng worker
	time.Sleep(20 * time.Millisecond)
}
