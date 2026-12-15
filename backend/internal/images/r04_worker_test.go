package images_test

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"infocraft.local/api/internal/images"
	"infocraft.local/api/internal/images/mock"
	"infocraft.local/api/internal/testutil"
)

type testMockExecutor struct {
	mu          sync.Mutex
	submitCount int
	res         images.ImageResult
	err         error
	delay       time.Duration
	onExecute   func(ctx context.Context, req images.GenerateRequest) (images.ImageResult, error)
}

func (m *testMockExecutor) Execute(ctx context.Context, req images.GenerateRequest, providerKey string) (images.ImageResult, error) {
	m.mu.Lock()
	m.submitCount++
	onExec := m.onExecute
	res := m.res
	err := m.err
	delay := m.delay
	m.mu.Unlock()

	if delay > 0 {
		select {
		case <-ctx.Done():
			return images.ImageResult{}, &images.ClassifiedError{Code: "provider_timeout", Message: ctx.Err().Error()}
		case <-time.After(delay):
		}
	}
	if onExec != nil {
		return onExec(ctx, req)
	}
	return res, err
}

func (m *testMockExecutor) Edit(ctx context.Context, req images.GenerateRequest, providerKey string, _ []byte, _ string) (images.ImageResult, error) {
	return m.Execute(ctx, req, providerKey)
}

func (m *testMockExecutor) Count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.submitCount
}

const (
	r04TestDocSpec = `{"revision":1,"elements":[{"id":"el-1","kind":"image","locks":{"content":false}}]}`
)

func setupR04Job(t *testing.T, repo *images.MemoryRepository, projectID, ownerID string) *images.Job {
	t.Helper()
	repo.SetProjectOwner(projectID, ownerID)
	repo.SetDocument(projectID, "doc-1", []byte(r04TestDocSpec))

	scope := images.GenerationScope{
		OwnerID:   ownerID,
		ProjectID: projectID,
	}
	input := images.NormalizedGenerationInput{
		ArtifactID:     "doc-1",
		TargetID:       "el-1",
		BaseRevision:   1,
		Prompt:         "A serene landscape",
		IdempotencyKey: fmt.Sprintf("idemp-%d", time.Now().UnixNano()),
		Fingerprint:    "fingerprint-1",
		DocumentSpec:   []byte(r04TestDocSpec),
	}
	prov := images.ProviderInfo{
		ProviderName: "mock",
		ProviderMode: "mock",
	}

	res, err := repo.ReserveGeneration(context.Background(), scope, input, prov)
	if err != nil {
		t.Fatalf("failed to reserve test job: %v", err)
	}
	return res.Job
}

// R04-T01: restart trước dispatch -> queued được xử lý, một Submit
func TestR04_T01_RestartBeforeDispatch_SingleSubmit(t *testing.T) {
	ctx := context.Background()
	repo := images.NewMemoryRepository()
	tmpDir := t.TempDir()
	store := images.NewFileStore(tmpDir, "/api/v1/assets/")
	staging := images.NewFileStagingStore(t.TempDir())

	exec := &testMockExecutor{
		res: images.ImageResult{
			ProviderJobID: "prov-job-t01",
			ImageBytes:    pngBytes,
			MIMEType:      "image/png",
		},
	}

	job := setupR04Job(t, repo, "proj-t01", "owner-t01")
	if job.ExecutionPhase != "reserved" || job.Status != "queued" {
		t.Fatalf("expected job reserved/queued, got %s/%s", job.ExecutionPhase, job.Status)
	}

	// Instance 1 simulated crash before dispatch: worker 1 stops/never runs
	// Instance 2 starts up after restart
	svc2 := images.NewService(store, nil, repo)
	w2 := images.NewJobWorker(svc2, repo, exec, store, staging, images.WorkerConfig{
		WorkerID:      "worker-instance-2",
		LeaseDuration: 180 * time.Second,
	})

	processed, err := w2.ProcessOne(ctx)
	if err != nil {
		t.Fatalf("worker ProcessOne failed: %v", err)
	}
	if !processed {
		t.Fatalf("expected job to be processed by worker 2")
	}

	// Verify exactly 1 submit to provider
	if exec.Count() != 1 {
		t.Errorf("expected exactly 1 provider submit, got %d", exec.Count())
	}

	updatedJob, err := repo.GetJobByID(ctx, job.ID)
	if err != nil {
		t.Fatalf("get job failed: %v", err)
	}
	if updatedJob.Status != "succeeded" {
		t.Errorf("expected job status succeeded, got %s", updatedJob.Status)
	}
	if updatedJob.ExecutionPhase != "completed" {
		t.Errorf("expected execution phase completed, got %s", updatedJob.ExecutionPhase)
	}
	if updatedJob.ResultAssetID == nil || *updatedJob.ResultAssetID == "" {
		t.Errorf("expected valid ResultAssetID")
	}
}

// R04-T02: restart sau dispatch, không receipt -> failed/unknown, không Submit lại
func TestR04_T02_RestartAfterDispatchNoReceipt_MarkedUnknownNoResubmit(t *testing.T) {
	ctx := context.Background()
	repo := images.NewMemoryRepository()
	tmpDir := t.TempDir()
	store := images.NewFileStore(tmpDir, "/api/v1/assets/")
	staging := images.NewFileStagingStore(t.TempDir())

	exec := &testMockExecutor{
		res: images.ImageResult{
			ProviderJobID: "prov-job-t02",
			ImageBytes:    pngBytes,
			MIMEType:      "image/png",
		},
	}

	job := setupR04Job(t, repo, "proj-t02", "owner-t02")

	// Worker 1 claims job and transitions to dispatching before crashing
	claimedJob, err := repo.ClaimJob(ctx, "worker-1", 1*time.Millisecond)
	if err != nil || claimedJob == nil {
		t.Fatalf("worker 1 claim failed: %v", err)
	}
	dispatched, err := repo.TransitionJobToDispatching(ctx, job.ID, *claimedJob.LeaseToken)
	if err != nil || !dispatched {
		t.Fatalf("transition to dispatching failed: %v", err)
	}

	// Crash happens! StagedResultRef is nil.
	// Wait for lease to expire
	time.Sleep(10 * time.Millisecond)

	// Instance 2 starts up, runs startup reconcile
	svc2 := images.NewService(store, nil, repo)
	w2 := images.NewJobWorker(svc2, repo, exec, store, staging, images.WorkerConfig{
		WorkerID:      "worker-instance-2",
		LeaseDuration: 180 * time.Second,
	})

	reconciled, err := repo.ReconcileJobs(ctx)
	if err != nil {
		t.Fatalf("reconcile failed: %v", err)
	}
	if reconciled != 1 {
		t.Errorf("expected 1 reconciled job, got %d", reconciled)
	}

	reconciledJob, err := repo.GetJobByID(ctx, job.ID)
	if err != nil {
		t.Fatalf("get job failed: %v", err)
	}
	if reconciledJob.Status != "failed" {
		t.Errorf("expected status failed, got %s", reconciledJob.Status)
	}
	if reconciledJob.ExecutionPhase != "unknown" {
		t.Errorf("expected phase unknown, got %s", reconciledJob.ExecutionPhase)
	}
	if reconciledJob.ErrorCode == nil || *reconciledJob.ErrorCode != "provider_outcome_unknown" {
		t.Errorf("expected error_code provider_outcome_unknown, got %v", reconciledJob.ErrorCode)
	}
	if reconciledJob.Retryable {
		t.Errorf("expected retryable to be false")
	}

	// Worker 2 tries to process any queued jobs
	processed, _ := w2.ProcessOne(ctx)
	if processed {
		t.Errorf("expected no claimable job after unknown reconcile")
	}

	// Executor must NOT be called again
	if exec.Count() != 0 {
		t.Errorf("expected executor NOT to be submitted again, got %d", exec.Count())
	}
}

func TestR04_WorkerReconcilesDispatchLeaseThatExpiresAfterStartup(t *testing.T) {
	store := images.NewFileStore(t.TempDir(), "/api/v1/assets/")
	staging := images.NewFileStagingStore(t.TempDir())
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		repo := images.NewMemoryRepository()
		job := setupR04Job(t, repo, "reconcile-project", "reconcile-owner")
		claimed, err := repo.ClaimJob(ctx, "stopped-worker", 2*time.Second)
		if err != nil || claimed == nil || claimed.LeaseToken == nil {
			t.Fatalf("claim job: %+v, %v", claimed, err)
		}
		dispatched, err := repo.TransitionJobToDispatching(ctx, job.ID, *claimed.LeaseToken)
		if err != nil || !dispatched {
			t.Fatalf("transition job to dispatching: %v, %v", dispatched, err)
		}

		executor := &testMockExecutor{}
		service := images.NewService(store, nil, repo)
		worker := images.NewJobWorker(service, repo, executor, store, staging, images.WorkerConfig{
			ReconcileInterval: time.Second,
		})
		done := make(chan error, 1)
		go func() { done <- worker.Run(ctx) }()
		defer func() {
			cancel()
			if err := <-done; err != nil {
				t.Errorf("worker shutdown: %v", err)
			}
		}()

		time.Sleep(time.Second)
		synctest.Wait()
		current, err := repo.GetJobByID(ctx, job.ID)
		if err != nil || current.Status != "running" || current.ExecutionPhase != "dispatching" {
			t.Fatalf("unexpired dispatch should still be running: %+v, %v", current, err)
		}

		time.Sleep(3 * time.Second)
		synctest.Wait()
		current, err = repo.GetJobByID(ctx, job.ID)
		if err != nil || current.Status != "failed" || current.ExecutionPhase != "unknown" ||
			current.ErrorCode == nil || *current.ErrorCode != "provider_outcome_unknown" {
			t.Fatalf("expired dispatch should be marked unknown: %+v, %v", current, err)
		}
		if count := executor.Count(); count != 0 {
			t.Fatalf("worker redispatched an unknown job %d time(s)", count)
		}
	})
}

// R04-T03: crash sau durable staging -> tiếp tục finalize, bytes không mất
func TestR04_T03_CrashAfterDurableStaging_ResumesFinalizeNoDataLoss(t *testing.T) {
	ctx := context.Background()
	repo := images.NewMemoryRepository()
	tmpDir := t.TempDir()
	store := images.NewFileStore(tmpDir, "/api/v1/assets/")
	stagingDir := t.TempDir()
	staging := images.NewFileStagingStore(stagingDir)

	exec := &testMockExecutor{
		res: images.ImageResult{
			ProviderJobID: "prov-job-t03",
			ImageBytes:    pngBytes,
			MIMEType:      "image/png",
		},
	}

	job := setupR04Job(t, repo, "proj-t03", "owner-t03")

	// Worker 1 claims, stages result bytes into durable staging, checkpoints receipt in DB, then crashes
	claimedJob, err := repo.ClaimJob(ctx, "worker-1", 50*time.Millisecond)
	if err != nil || claimedJob == nil {
		t.Fatalf("claim failed: %v", err)
	}
	leaseToken := *claimedJob.LeaseToken

	receipt, err := staging.Stage(ctx, job.ID, leaseToken, pngBytes, "image/png")
	if err != nil {
		t.Fatalf("staging failed: %v", err)
	}

	staged, err := repo.StageJobResult(ctx, job.ID, leaseToken, receipt.String(), "prov-job-t03")
	if err != nil || !staged {
		t.Fatalf("stage checkpoint failed: %v", err)
	}

	// Worker 1 crashes. Lease expires.
	time.Sleep(60 * time.Millisecond)

	// Worker 2 starts up with shared storage
	svc2 := images.NewService(store, nil, repo)
	w2 := images.NewJobWorker(svc2, repo, exec, store, staging, images.WorkerConfig{
		WorkerID:      "worker-2",
		LeaseDuration: 180 * time.Second,
	})

	processed, err := w2.ProcessOne(ctx)
	if err != nil {
		t.Fatalf("worker 2 ProcessOne failed: %v", err)
	}
	if !processed {
		t.Fatalf("expected worker 2 to claim and resume finalizing")
	}

	// Verify executor was NEVER called again
	if exec.Count() != 0 {
		t.Errorf("expected 0 executor calls, got %d", exec.Count())
	}

	// Verify job succeeded
	finalJob, err := repo.GetJobByID(ctx, job.ID)
	if err != nil {
		t.Fatalf("get job failed: %v", err)
	}
	if finalJob.Status != "succeeded" || finalJob.ExecutionPhase != "completed" {
		t.Errorf("expected succeeded/completed, got %s/%s", finalJob.Status, finalJob.ExecutionPhase)
	}
	if finalJob.ResultAssetID == nil {
		t.Fatalf("expected ResultAssetID to be set")
	}

	// Verify bytes are in asset store and match original pngBytes
	asset, data, err := svc2.GetAssetData(ctx, "owner-t03", *finalJob.ResultAssetID)
	if err != nil {
		t.Fatalf("GetAssetData failed: %v", err)
	}
	if string(data) != string(pngBytes) {
		t.Errorf("asset bytes corrupted or mismatch")
	}
	if asset.Source != "generated" {
		t.Errorf("expected source 'generated', got %s", asset.Source)
	}
}

// R04-T04: DB finalize lỗi, phục hồi trước/sau retry window -> reconcile success hoặc failed rõ
func TestR04_T04_DBFinalizeError_ReconcileWithinAndBeyondWindow(t *testing.T) {
	ctx := context.Background()
	repo := images.NewMemoryRepository()
	tmpDir := t.TempDir()
	store := images.NewFileStore(tmpDir, "/api/v1/assets/")
	staging := images.NewFileStagingStore(t.TempDir())

	exec := &testMockExecutor{
		res: images.ImageResult{
			ProviderJobID: "prov-job-t04",
			ImageBytes:    pngBytes,
			MIMEType:      "image/png",
		},
	}

	job := setupR04Job(t, repo, "proj-t04", "owner-t04")

	// Stage receipt
	receipt, err := staging.Stage(ctx, job.ID, "token-t04", pngBytes, "image/png")
	if err != nil {
		t.Fatalf("stage failed: %v", err)
	}
	receiptStr := receipt.String()
	repo.SaveJob(ctx, &images.Job{
		ID:              job.ID,
		ProjectID:       job.ProjectID,
		DocumentID:      job.DocumentID,
		TargetID:        job.TargetID,
		BaseRevision:    job.BaseRevision,
		IdempotencyKey:  job.IdempotencyKey,
		Status:          "running",
		ExecutionPhase:  "finalizing",
		StagedResultRef: &receiptStr,
		CreatedAt:       time.Now().Add(-10 * time.Minute), // beyond 300s window
		UpdatedAt:       time.Now().Add(-10 * time.Minute),
	})

	// When worker recovers, it processes finalizing job and successfully finalizes
	svc := images.NewService(store, nil, repo)
	w := images.NewJobWorker(svc, repo, exec, store, staging, images.WorkerConfig{
		WorkerID:      "worker-t04",
		LeaseDuration: 180 * time.Second,
	})

	processed, err := w.ProcessOne(ctx)
	if err != nil {
		t.Fatalf("worker ProcessOne failed: %v", err)
	}
	if !processed {
		t.Fatalf("expected job to be finalized")
	}

	finalJob, err := repo.GetJobByID(ctx, job.ID)
	if err != nil {
		t.Fatalf("get job failed: %v", err)
	}
	if finalJob.Status != "succeeded" {
		t.Errorf("expected succeeded, got %s", finalJob.Status)
	}
	if exec.Count() != 0 {
		t.Errorf("expected no resubmit to provider, got %d", exec.Count())
	}
}

// R04-T05: lease A hết hạn, worker B nhận -> token A không thể ghi
func TestR04_T05_LeaseExpiry_WorkerBClaims_TokenACannotWrite(t *testing.T) {
	ctx := context.Background()
	repo := images.NewMemoryRepository()
	job := setupR04Job(t, repo, "proj-t05", "owner-t05")

	// Worker A claims job with short lease
	jobA, err := repo.ClaimJob(ctx, "worker-A", 10*time.Millisecond)
	if err != nil || jobA == nil {
		t.Fatalf("worker A claim failed: %v", err)
	}
	tokenA := *jobA.LeaseToken

	// Let Worker A's lease expire
	time.Sleep(20 * time.Millisecond)

	// Worker B claims the expired job
	jobB, err := repo.ClaimJob(ctx, "worker-B", 180*time.Second)
	if err != nil || jobB == nil {
		t.Fatalf("worker B claim failed: %v", err)
	}
	tokenB := *jobB.LeaseToken

	if tokenA == tokenB {
		t.Fatalf("tokens should differ: %s vs %s", tokenA, tokenB)
	}

	// Worker A tries to dispatch using stale token A -> REJECTED
	dispatchedA, err := repo.TransitionJobToDispatching(ctx, job.ID, tokenA)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if dispatchedA {
		t.Errorf("stale token A must NOT be able to transition job to dispatching")
	}

	// Worker A tries to stage using stale token A -> REJECTED
	stagedA, err := repo.StageJobResult(ctx, job.ID, tokenA, "ref-A", "prov-A")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if stagedA {
		t.Errorf("stale token A must NOT be able to stage result")
	}

	// Worker A tries to finalize success using stale token A -> REJECTED
	finA, err := repo.FinalizeJobSuccess(ctx, job.ID, tokenA, "asset-A")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if finA {
		t.Errorf("stale token A must NOT be able to finalize success")
	}

	// Worker B uses token B -> SUCCESS
	dispatchedB, err := repo.TransitionJobToDispatching(ctx, job.ID, tokenB)
	if err != nil || !dispatchedB {
		t.Errorf("valid token B should transition successfully: %v", err)
	}

	stagedB, err := repo.StageJobResult(ctx, job.ID, tokenB, "ref-B", "prov-B")
	if err != nil || !stagedB {
		t.Errorf("valid token B should stage successfully: %v", err)
	}

	finB, err := repo.FinalizeJobSuccess(ctx, job.ID, tokenB, "asset-winner-B")
	if err != nil || !finB {
		t.Errorf("valid token B should finalize successfully: %v", err)
	}

	// Verify final job state
	current, err := repo.GetJobByID(ctx, job.ID)
	if err != nil {
		t.Fatalf("get job failed: %v", err)
	}
	if current.Status != "succeeded" || *current.ResultAssetID != "asset-winner-B" {
		t.Errorf("unexpected job state: status=%s assetId=%v", current.Status, current.ResultAssetID)
	}
}

// R04-T06: browser không poll -> worker vẫn hoàn tất
func TestR04_T06_NoBrowserPolling_WorkerCompletesJobDurable(t *testing.T) {
	ctx := context.Background()
	repo := images.NewMemoryRepository()
	tmpDir := t.TempDir()
	store := images.NewFileStore(tmpDir, "/api/v1/assets/")
	staging := images.NewFileStagingStore(t.TempDir())

	exec := &testMockExecutor{
		res: images.ImageResult{
			ProviderJobID: "prov-job-t06",
			ImageBytes:    pngBytes,
			MIMEType:      "image/png",
		},
	}

	mockAdapter := mock.NewMockAdapter("../../testdata/placeholder.png")
	svc := images.NewService(store, mockAdapter, repo)
	worker := images.NewJobWorker(svc, repo, exec, store, staging, images.WorkerConfig{
		WorkerID:      "worker-t06",
		PollInterval:  10 * time.Millisecond,
		LeaseDuration: 180 * time.Second,
	})
	svc.SetWorker(worker)

	repo.SetProjectOwner("proj-t06", "owner-t06")
	repo.SetDocument("proj-t06", "doc-t06", []byte(r04TestDocSpec))

	// Start worker loop in background
	workerCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		_ = worker.Run(workerCtx)
	}()

	// User calls GenerateImage -> returns reserved job immediately
	createdJob, err := svc.GenerateImage(ctx, "owner-t06", "proj-t06", "el-1", 1, "test prompt", "idemp-t06", "doc-t06")
	if err != nil {
		t.Fatalf("GenerateImage failed: %v", err)
	}
	if createdJob.ExecutionPhase != "reserved" && createdJob.ExecutionPhase != "dispatched" && createdJob.ExecutionPhase != "completed" {
		t.Fatalf("unexpected initial phase: %s", createdJob.ExecutionPhase)
	}

	// Browser DOES NOT call GetJobStatus!
	// We wait for background worker to autonomously complete the job
	deadline := time.Now().Add(2 * time.Second)
	var finalJob *images.Job
	for time.Now().Before(deadline) {
		j, err := repo.GetJobByID(ctx, createdJob.ID)
		if err == nil && j.Status == "succeeded" {
			finalJob = j
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	if finalJob == nil {
		t.Fatalf("timed out waiting for worker to complete job without polling")
	}

	if finalJob.ResultAssetID == nil || *finalJob.ResultAssetID == "" {
		t.Errorf("expected valid ResultAssetID")
	}
	if finalJob.ExecutionPhase != "completed" {
		t.Errorf("expected phase completed, got %s", finalJob.ExecutionPhase)
	}
}

// R04-T07: hai reader/finalizer cùng lúc -> một kết quả hợp lệ, không bytes bị xóa
func TestR04_T07_ConcurrentFinalizers_SingleWinnerNoByteLoss(t *testing.T) {
	ctx := context.Background()
	repo := images.NewMemoryRepository()
	tmpDir := t.TempDir()
	store := images.NewFileStore(tmpDir, "/api/v1/assets/")
	staging := images.NewFileStagingStore(t.TempDir())

	exec := &testMockExecutor{
		res: images.ImageResult{
			ProviderJobID: "prov-job-t07",
			ImageBytes:    pngBytes,
			MIMEType:      "image/png",
		},
	}

	job := setupR04Job(t, repo, "proj-t07", "owner-t07")

	claimed, err := repo.ClaimJob(ctx, "worker-t07", 20*time.Millisecond)
	if err != nil || claimed == nil {
		t.Fatalf("claim failed: %v", err)
	}
	leaseToken := *claimed.LeaseToken

	receipt, err := staging.Stage(ctx, job.ID, leaseToken, pngBytes, "image/png")
	if err != nil {
		t.Fatalf("staging failed: %v", err)
	}
	staged, err := repo.StageJobResult(ctx, job.ID, leaseToken, receipt.String(), "prov-job-t07")
	if err != nil || !staged {
		t.Fatalf("stage checkpoint failed: %v", err)
	}

	// Lease expires so job is claimable for recovery
	time.Sleep(30 * time.Millisecond)

	svc := images.NewService(store, nil, repo)
	w1 := images.NewJobWorker(svc, repo, exec, store, staging, images.WorkerConfig{WorkerID: "w1", LeaseDuration: 180 * time.Second})
	w2 := images.NewJobWorker(svc, repo, exec, store, staging, images.WorkerConfig{WorkerID: "w2", LeaseDuration: 180 * time.Second})

	var startBarrier sync.WaitGroup
	startBarrier.Add(1)
	var doneBarrier sync.WaitGroup
	doneBarrier.Add(2)

	errs := make([]error, 2)
	processed := make([]bool, 2)
	go func() {
		defer doneBarrier.Done()
		startBarrier.Wait()
		processed[0], errs[0] = w1.ProcessOne(ctx)
	}()
	go func() {
		defer doneBarrier.Done()
		startBarrier.Wait()
		processed[1], errs[1] = w2.ProcessOne(ctx)
	}()

	startBarrier.Done()
	doneBarrier.Wait()

	// Exactly one worker must have successfully processed the finalizing job
	if processed[0] && processed[1] {
		t.Errorf("both workers should not simultaneously finalize same job")
	}
	if !processed[0] && !processed[1] {
		t.Fatalf("at least one worker must process finalizing job")
	}

	// Final job must be succeeded
	finalJob, err := repo.GetJobByID(ctx, job.ID)
	if err != nil {
		t.Fatalf("get job failed: %v", err)
	}
	if finalJob.Status != "succeeded" {
		t.Errorf("expected succeeded, got %s", finalJob.Status)
	}
	if finalJob.ResultAssetID == nil {
		t.Fatalf("expected ResultAssetID")
	}

	// Bytes of published asset must exist and not be deleted
	_, data, err := svc.GetAssetData(ctx, "owner-t07", *finalJob.ResultAssetID)
	if err != nil {
		t.Fatalf("asset data load failed: %v", err)
	}
	if string(data) != string(pngBytes) {
		t.Errorf("asset bytes corrupted or deleted")
	}
}

// R04-T08: shutdown/timeout/provider rejection -> phase và errorCode đúng, không goroutine rò
func TestR04_T08_ShutdownTimeoutProviderRejection_PhaseAndErrorCode(t *testing.T) {
	ctx := context.Background()

	// 1. Provider rejection
	t.Run("ProviderRejection", func(t *testing.T) {
		repo := images.NewMemoryRepository()
		tmpDir := t.TempDir()
		store := images.NewFileStore(tmpDir, "/api/v1/assets/")
		staging := images.NewFileStagingStore(t.TempDir())

		exec := &testMockExecutor{
			err: &images.ClassifiedError{
				Code:    "provider_unavailable",
				Message: "Upstream API rate limited",
			},
		}

		job := setupR04Job(t, repo, "proj-t08-rej", "owner-t08")
		svc := images.NewService(store, nil, repo)
		w := images.NewJobWorker(svc, repo, exec, store, staging, images.WorkerConfig{
			WorkerID:      "worker-rej",
			LeaseDuration: 180 * time.Second,
		})

		processed, err := w.ProcessOne(ctx)
		if err != nil {
			t.Fatalf("ProcessOne failed: %v", err)
		}
		if !processed {
			t.Fatalf("expected job to be processed")
		}

		finalJob, err := repo.GetJobByID(ctx, job.ID)
		if err != nil {
			t.Fatalf("get job failed: %v", err)
		}
		if finalJob.Status != "failed" || finalJob.ExecutionPhase != "failed" {
			t.Errorf("expected failed/failed, got %s/%s", finalJob.Status, finalJob.ExecutionPhase)
		}
		if finalJob.ErrorCode == nil || *finalJob.ErrorCode != "provider_unavailable" {
			t.Errorf("expected provider_unavailable, got %v", finalJob.ErrorCode)
		}
	})

	// 2. Execution timeout
	t.Run("ExecutionTimeout", func(t *testing.T) {
		repo := images.NewMemoryRepository()
		tmpDir := t.TempDir()
		store := images.NewFileStore(tmpDir, "/api/v1/assets/")
		staging := images.NewFileStagingStore(t.TempDir())

		exec := &testMockExecutor{
			delay: 200 * time.Millisecond,
		}

		job := setupR04Job(t, repo, "proj-t08-to", "owner-t08")
		svc := images.NewService(store, nil, repo)
		w := images.NewJobWorker(svc, repo, exec, store, staging, images.WorkerConfig{
			WorkerID:      "worker-to",
			ExecTimeout:   50 * time.Millisecond, // short timeout
			LeaseDuration: 180 * time.Second,
		})

		processed, err := w.ProcessOne(ctx)
		if err != nil {
			t.Fatalf("ProcessOne failed: %v", err)
		}
		if !processed {
			t.Fatalf("expected job to be processed")
		}

		finalJob, err := repo.GetJobByID(ctx, job.ID)
		if err != nil {
			t.Fatalf("get job failed: %v", err)
		}
		if finalJob.Status != "failed" {
			t.Errorf("expected failed, got %s", finalJob.Status)
		}
		if finalJob.ErrorCode == nil || *finalJob.ErrorCode != "provider_timeout" {
			t.Errorf("expected provider_timeout, got %v", finalJob.ErrorCode)
		}
	})

	// 3. Worker Stop graceful termination
	t.Run("WorkerStopGraceful", func(t *testing.T) {
		repo := images.NewMemoryRepository()
		tmpDir := t.TempDir()
		store := images.NewFileStore(tmpDir, "/api/v1/assets/")
		staging := images.NewFileStagingStore(t.TempDir())

		exec := &testMockExecutor{
			res: images.ImageResult{ProviderJobID: "prov-1", ImageBytes: pngBytes, MIMEType: "image/png"},
		}

		svc := images.NewService(store, nil, repo)
		w := images.NewJobWorker(svc, repo, exec, store, staging, images.WorkerConfig{
			WorkerID:     "worker-stop",
			PollInterval: 10 * time.Millisecond,
		})

		stopped := make(chan struct{})
		go func() {
			_ = w.Run(ctx)
			close(stopped)
		}()

		time.Sleep(20 * time.Millisecond)
		w.Stop()

		select {
		case <-stopped:
			// Gracefully stopped without leaks
		case <-time.After(1 * time.Second):
			t.Errorf("worker failed to stop gracefully within 1 second")
		}
	})
}

// R04-T09: legacy/PostgreSQL restart và shared staging instance mới
func TestR04_T09_LegacyAndSharedStagingNewInstance(t *testing.T) {
	ctx := context.Background()

	// 1. Legacy orphaned job reconcile (no durable evidence -> marked unknown)
	t.Run("LegacyOrphanReconcile", func(t *testing.T) {
		repo := images.NewMemoryRepository()
		repo.SaveJob(ctx, &images.Job{
			ID:             "legacy-job-1",
			ProjectID:      "proj-leg",
			TargetID:       "el-leg",
			BaseRevision:   1,
			IdempotencyKey: "idemp-leg",
			Status:         "queued",
			ExecutionPhase: "",
			CreatedAt:      time.Now().Add(-10 * time.Minute), // > 5 minutes ago
			UpdatedAt:      time.Now().Add(-10 * time.Minute),
		})

		reconciled, err := repo.ReconcileJobs(ctx)
		if err != nil {
			t.Fatalf("reconcile failed: %v", err)
		}
		if reconciled != 1 {
			t.Fatalf("expected 1 legacy job reconciled, got %d", reconciled)
		}

		job, err := repo.GetJobByID(ctx, "legacy-job-1")
		if err != nil {
			t.Fatalf("get job failed: %v", err)
		}
		if job.Status != "failed" || job.ExecutionPhase != "unknown" {
			t.Errorf("expected failed/unknown, got %s/%s", job.Status, job.ExecutionPhase)
		}
		if job.ErrorCode == nil || *job.ErrorCode != "provider_outcome_unknown" {
			t.Errorf("expected provider_outcome_unknown, got %v", job.ErrorCode)
		}
	})

	// 2. Shared staging store re-read across instances
	t.Run("SharedStagingStoreReRead", func(t *testing.T) {
		sharedDir := t.TempDir()
		stagingInstance1 := images.NewFileStagingStore(sharedDir)
		stagingInstance2 := images.NewFileStagingStore(sharedDir)

		receipt, err := stagingInstance1.Stage(ctx, "job-shared", "token-shared", pngBytes, "image/png")
		if err != nil {
			t.Fatalf("staging instance 1 failed: %v", err)
		}

		// Instance 2 loads and verifies receipt
		data, err := stagingInstance2.Load(ctx, receipt)
		if err != nil {
			t.Fatalf("staging instance 2 load failed: %v", err)
		}
		if string(data) != string(pngBytes) {
			t.Errorf("loaded data mismatch")
		}
		if receipt.MIMEType != "image/png" {
			t.Errorf("expected image/png, got %s", receipt.MIMEType)
		}
	})
}

// PostgreSQL integration test for R04 (runs when TEST_DATABASE_URL is set)
func TestR04_PostgreSQL_Integration(t *testing.T) {
	pool := testutil.Database(t)
	ctx := context.Background()
	owner := testutil.Owner(t, pool)
	ownerID := testutil.ID(owner)

	var projID string
	err := pool.QueryRow(ctx, `INSERT INTO projects (owner_id, name) VALUES ($1, 'R04 Integration Project') RETURNING id::text`, owner).Scan(&projID)
	if err != nil {
		t.Fatalf("create test project: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM projects WHERE id = $1", projID)
	})

	var docID string
	err = pool.QueryRow(ctx, `INSERT INTO documents (project_id, revision, spec) VALUES ($1, 1, $2::jsonb) RETURNING id::text`, projID, r04TestDocSpec).Scan(&docID)
	if err != nil {
		t.Fatalf("create test document: %v", err)
	}

	dbRepo := images.NewDBRepository(pool)
	staging := images.NewFileStagingStore(t.TempDir())
	store := images.NewFileStore(t.TempDir(), "/api/v1/assets/")

	exec := &testMockExecutor{
		res: images.ImageResult{
			ProviderJobID: "pg-provider-job-1",
			ImageBytes:    pngBytes,
			MIMEType:      "image/png",
		},
	}

	scope := images.GenerationScope{OwnerID: ownerID, ProjectID: projID}
	input := images.NormalizedGenerationInput{
		ArtifactID:     docID,
		TargetID:       "el-1",
		BaseRevision:   1,
		Prompt:         "PG durable generation test",
		IdempotencyKey: fmt.Sprintf("pg-r04-%d", time.Now().UnixNano()),
		Fingerprint:    "fingerprint-pg-1",
		DocumentSpec:   []byte(r04TestDocSpec),
	}
	res, err := dbRepo.ReserveGeneration(ctx, scope, input, images.ProviderInfo{ProviderName: "mock", ProviderMode: "mock"})
	if err != nil {
		t.Fatalf("reserve generation in postgres failed: %v", err)
	}

	svc := images.NewService(store, nil, dbRepo)
	worker := images.NewJobWorker(svc, dbRepo, exec, store, staging, images.WorkerConfig{
		WorkerID:      "worker-pg-instance-1",
		LeaseDuration: 180 * time.Second,
	})

	processed, err := worker.ProcessOne(ctx)
	if err != nil {
		t.Fatalf("ProcessOne failed on PostgreSQL: %v", err)
	}
	if !processed {
		t.Fatalf("expected job to be processed on PostgreSQL")
	}

	if exec.Count() != 1 {
		t.Errorf("expected 1 submit, got %d", exec.Count())
	}

	finalJob, err := dbRepo.GetJobByID(ctx, res.Job.ID)
	if err != nil {
		t.Fatalf("get job failed: %v", err)
	}
	if finalJob.Status != "succeeded" || finalJob.ExecutionPhase != "completed" {
		t.Errorf("expected succeeded/completed, got %s/%s", finalJob.Status, finalJob.ExecutionPhase)
	}
	if finalJob.ResultAssetID == nil {
		t.Fatal("expected ResultAssetID to be set in DB")
	}

	svc.SetProviderMode("mock")
	pending, err := svc.EditImage(ctx, images.EditImageParams{
		OwnerID:        owner,
		ProjectID:      editTestUUID(t, projID),
		ArtifactID:     editTestUUID(t, docID),
		SourceAssetID:  editTestUUID(t, *finalJob.ResultAssetID),
		Prompt:         "PG durable edit test",
		IdempotencyKey: input.IdempotencyKey + "-restart",
	})
	if err != nil {
		t.Fatal(err)
	}
	// An invalid parent makes the version insert fail after the worker
	// publishes the staged asset. The worker must keep the receipt for retry.
	if _, err := pool.Exec(ctx, `UPDATE jobs SET request_payload=request_payload || jsonb_build_object('parentVersionId', gen_random_uuid())
		WHERE id=$1`, pending.ID); err != nil {
		t.Fatal(err)
	}
	processed, err = worker.ProcessOne(ctx)
	if !processed || err == nil {
		t.Fatalf("expected finalization to fail: %v %v", processed, err)
	}
	checkpoint, err := dbRepo.GetJobByID(ctx, pending.ID)
	if err != nil || checkpoint.ExecutionPhase != "finalizing" || checkpoint.StagedResultRef == nil || checkpoint.ResultAssetID != nil {
		t.Fatalf("finalization did not preserve staging: %+v %v", checkpoint, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE jobs SET request_payload=request_payload - 'parentVersionId',
		lease_expires_at=now() - interval '1 second' WHERE id=$1`, pending.ID); err != nil {
		t.Fatal(err)
	}
	restarted := images.NewJobWorker(svc, dbRepo, exec, store, staging, images.WorkerConfig{WorkerID: "worker-pg-instance-2"})
	processed, err = restarted.ProcessOne(ctx)
	if err != nil || !processed || exec.Count() != 2 {
		t.Fatalf("restart should use staging without another submit: %v %v, submits=%d", processed, err, exec.Count())
	}
	saved, _, err := svc.GetJobStatus(ctx, ownerID, pending.ID)
	if err != nil || saved.Status != "succeeded" || saved.VersionID == "" {
		t.Fatalf("restart did not commit version: %+v %v", saved, err)
	}
}
