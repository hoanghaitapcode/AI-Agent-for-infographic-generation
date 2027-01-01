package images_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"infocraft.local/api/internal/images"
	"infocraft.local/api/internal/testutil"
)

type countingSubmitAdapter struct {
	mu          sync.Mutex
	submissions []images.GenerateRequest
	failSubmit  error
}

func (a *countingSubmitAdapter) Submit(_ context.Context, req images.GenerateRequest) (images.GenerateResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.failSubmit != nil {
		return images.GenerateResult{}, a.failSubmit
	}
	a.submissions = append(a.submissions, req)
	return images.GenerateResult{
		ProviderJobID: fmt.Sprintf("prov-job-%d", len(a.submissions)),
		Status:        "queued",
	}, nil
}

func (a *countingSubmitAdapter) Poll(_ context.Context, _ string) (images.GenerateResult, error) {
	return images.GenerateResult{Status: "queued"}, nil
}

func (a *countingSubmitAdapter) Count() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.submissions)
}

func (a *countingSubmitAdapter) Submissions() []images.GenerateRequest {
	a.mu.Lock()
	defer a.mu.Unlock()
	copied := make([]images.GenerateRequest, len(a.submissions))
	copy(copied, a.submissions)
	return copied
}

const r03TestDocSpec = `{"revision":1,"elements":[{"id":"img-target","kind":"image","locks":{"content":false}}]}`

func setupR03TestService(t *testing.T) (*images.Service, *countingSubmitAdapter, *images.MemoryRepository) {
	t.Helper()
	repo := images.NewMemoryRepository()
	adapter := &countingSubmitAdapter{}
	store := images.NewFileStore(t.TempDir(), "/api/v1/assets/")
	svc := images.NewService(store, adapter, repo)
	return svc, adapter, repo
}

// R03-T01: hai concurrent same key/payload -> một reservation, một Submit, cùng jobId
func TestR03_T01_ConcurrentSameKeyPayloadOneSubmitSameJob(t *testing.T) {
	svc, adapter, repo := setupR03TestService(t)
	ctx := context.Background()

	const ownerID = "owner-r03-t01"
	const projectID = "proj-r03-t01"
	const artifactID = "art-r03-t01"
	const idempKey = "concurrent-key-1"

	repo.SetProjectOwner(projectID, ownerID)
	repo.SetDocument(projectID, artifactID, []byte(r03TestDocSpec))

	const concurrency = 2
	type genResult struct {
		job *images.Job
		err error
	}
	results := make([]genResult, concurrency)

	var startBarrier sync.WaitGroup
	startBarrier.Add(1)
	var doneBarrier sync.WaitGroup
	doneBarrier.Add(concurrency)

	for i := 0; i < concurrency; i++ {
		idx := i
		go func() {
			defer doneBarrier.Done()
			startBarrier.Wait()
			job, err := svc.GenerateImage(ctx, ownerID, projectID, "img-target", 1, "test prompt", idempKey, artifactID)
			results[idx] = genResult{job: job, err: err}
		}()
	}

	startBarrier.Done()
	doneBarrier.Wait()

	for i, res := range results {
		if res.err != nil {
			t.Fatalf("goroutine %d failed: %v", i, res.err)
		}
		if res.job == nil {
			t.Fatalf("goroutine %d returned nil job", i)
		}
	}

	// Cả 2 request phải trả về cùng một jobId
	if results[0].job.ID != results[1].job.ID {
		t.Errorf("expected same job ID, got %s and %s", results[0].job.ID, results[1].job.ID)
	}

	// External provider Submit CHỈ ĐƯỢC GỌI ĐÚNG 1 LẦN
	if adapter.Count() != 1 {
		t.Errorf("expected exactly 1 provider submit call, got %d", adapter.Count())
	}
}

// R03-T02: key cũ đổi prompt/target/revision/artifact -> 409, không Submit
func TestR03_T02_KeyReusedWithDifferentPayloadReturns409NoSubmit(t *testing.T) {
	svc, adapter, repo := setupR03TestService(t)
	ctx := context.Background()

	const ownerID = "owner-r03-t02"
	const projectID = "proj-r03-t02"
	const artifactID1 = "art-r03-t02-1"
	const artifactID2 = "art-r03-t02-2"
	const idempKey = "conflict-key-1"

	repo.SetProjectOwner(projectID, ownerID)
	repo.SetDocument(projectID, artifactID1, []byte(r03TestDocSpec))
	repo.SetDocument(projectID, artifactID2, []byte(r03TestDocSpec))

	// Initial valid job
	job1, err := svc.GenerateImage(ctx, ownerID, projectID, "img-target", 1, "prompt original", idempKey, artifactID1)
	if err != nil {
		t.Fatalf("initial GenerateImage failed: %v", err)
	}
	if job1 == nil {
		t.Fatal("expected non-nil job1")
	}

	if adapter.Count() != 1 {
		t.Fatalf("expected 1 submit, got %d", adapter.Count())
	}

	// 1. Khác prompt
	_, errPrompt := svc.GenerateImage(ctx, ownerID, projectID, "img-target", 1, "different prompt", idempKey, artifactID1)
	if !errors.Is(errPrompt, images.ErrIdempotencyConflict) {
		t.Errorf("expected ErrIdempotencyConflict for prompt mismatch, got: %v", errPrompt)
	}

	// 2. Khác targetId
	_, errTarget := svc.GenerateImage(ctx, ownerID, projectID, "other-target", 1, "prompt original", idempKey, artifactID1)
	if !errors.Is(errTarget, images.ErrIdempotencyConflict) {
		t.Errorf("expected ErrIdempotencyConflict for targetId mismatch, got: %v", errTarget)
	}

	// 3. Khác baseRevision
	_, errRev := svc.GenerateImage(ctx, ownerID, projectID, "img-target", 2, "prompt original", idempKey, artifactID1)
	if !errors.Is(errRev, images.ErrIdempotencyConflict) {
		t.Errorf("expected ErrIdempotencyConflict for baseRevision mismatch, got: %v", errRev)
	}

	// 4. Khác artifactId
	_, errArt := svc.GenerateImage(ctx, ownerID, projectID, "img-target", 1, "prompt original", idempKey, artifactID2)
	if !errors.Is(errArt, images.ErrIdempotencyConflict) {
		t.Errorf("expected ErrIdempotencyConflict for artifactId mismatch, got: %v", errArt)
	}

	// External Submit KHÔNG ĐƯỢC GỌI THÊM BẤT KỲ LẦN NÀO
	if adapter.Count() != 1 {
		t.Errorf("expected still exactly 1 provider submit call after conflicts, got %d", adapter.Count())
	}
}

// R03-T03: same raw key, hai project -> independent jobs/provider keys
func TestR03_T03_SameRawKeyTwoProjectsIndependentJobsAndProviderKeys(t *testing.T) {
	svc, adapter, repo := setupR03TestService(t)
	ctx := context.Background()

	const ownerA = "owner-A"
	const projA = "proj-A"
	const artA = "art-A"

	const ownerB = "owner-B"
	const projB = "proj-B"
	const artB = "art-B"

	const sharedRawKey = "shared-client-idempotency-key"

	repo.SetProjectOwner(projA, ownerA)
	repo.SetDocument(projA, artA, []byte(r03TestDocSpec))

	repo.SetProjectOwner(projB, ownerB)
	repo.SetDocument(projB, artB, []byte(r03TestDocSpec))

	jobA, errA := svc.GenerateImage(ctx, ownerA, projA, "img-target", 1, "prompt A", sharedRawKey, artA)
	if errA != nil {
		t.Fatalf("jobA failed: %v", errA)
	}

	jobB, errB := svc.GenerateImage(ctx, ownerB, projB, "img-target", 1, "prompt B", sharedRawKey, artB)
	if errB != nil {
		t.Fatalf("jobB failed: %v", errB)
	}

	// Jobs must have independent IDs
	if jobA.ID == jobB.ID {
		t.Errorf("expected independent job IDs across projects, got same %s", jobA.ID)
	}

	// Provider request keys must be independent
	if jobA.ProviderRequestKey == "" || jobB.ProviderRequestKey == "" {
		t.Errorf("providerRequestKey must be non-empty")
	}
	if jobA.ProviderRequestKey == jobB.ProviderRequestKey {
		t.Errorf("expected independent providerRequestKey across projects, got same %s", jobA.ProviderRequestKey)
	}

	// External calls must both be dispatched with independent keys
	subs := adapter.Submissions()
	if len(subs) != 2 {
		t.Fatalf("expected 2 submissions, got %d", len(subs))
	}
	if subs[0].IdempotencyKey == subs[1].IdempotencyKey {
		t.Errorf("expected different idempotency keys sent to provider, got same %s", subs[0].IdempotencyKey)
	}
}

// R03-T04: DB lookup/reserve/claim lỗi -> 0 external calls
func TestR03_T04_DBFailureBlocksProviderCalls(t *testing.T) {
	failingRepo := &failingDBRepo{
		MemoryRepository: images.NewMemoryRepository(),
		errToReturn:      errors.New("db connection refused: 503 service unavailable"),
	}
	adapter := &countingSubmitAdapter{}
	store := images.NewFileStore(t.TempDir(), "/api/v1/assets/")
	svc := images.NewService(store, adapter, failingRepo)
	ctx := context.Background()

	const ownerID = "owner-r03-t04"
	const projectID = "proj-r03-t04"
	const artID = "art-r03-t04"
	failingRepo.SetProjectOwner(projectID, ownerID)
	failingRepo.SetDocument(projectID, artID, []byte(r03TestDocSpec))

	// 1. Fail during ReserveGeneration
	failingRepo.failPhase = "reserve"
	_, errReserve := svc.GenerateImage(ctx, ownerID, projectID, "img-target", 1, "prompt", "key-fail-1", artID)
	if errReserve == nil {
		t.Fatal("expected error on reserve failure")
	}
	if adapter.Count() != 0 {
		t.Errorf("expected 0 submit calls when reserve fails, got %d", adapter.Count())
	}

	// 2. Fail during ClaimDispatch
	failingRepo.failPhase = "claim"
	_, errClaim := svc.GenerateImage(ctx, ownerID, projectID, "img-target", 1, "prompt", "key-fail-2", artID)
	if errClaim == nil {
		t.Fatal("expected error on claim failure")
	}
	if adapter.Count() != 0 {
		t.Errorf("expected 0 submit calls when claim fails, got %d", adapter.Count())
	}
}

type failingDBRepo struct {
	*images.MemoryRepository
	failPhase   string
	errToReturn error
}

func (f *failingDBRepo) ReserveGeneration(ctx context.Context, scope images.GenerationScope, input images.NormalizedGenerationInput, provider images.ProviderInfo) (*images.ReservationResult, error) {
	if f.failPhase == "reserve" {
		return nil, f.errToReturn
	}
	return f.MemoryRepository.ReserveGeneration(ctx, scope, input, provider)
}

func (f *failingDBRepo) ClaimDispatch(ctx context.Context, jobID string, expectedPhase string) (bool, error) {
	if f.failPhase == "claim" {
		return false, f.errToReturn
	}
	return f.MemoryRepository.ClaimDispatch(ctx, jobID, expectedPhase)
}

// R03-T05: response POST mất rồi retry -> replay jobId, không đổi payload
func TestR03_T05_LostResponseRetryReplaysJobIdWithoutChangingPayload(t *testing.T) {
	svc, adapter, repo := setupR03TestService(t)
	ctx := context.Background()

	const ownerID = "owner-r03-t05"
	const projectID = "proj-r03-t05"
	const artID = "art-r03-t05"
	const idempKey = "retry-key-1"

	repo.SetProjectOwner(projectID, ownerID)
	repo.SetDocument(projectID, artID, []byte(r03TestDocSpec))

	job1, err1 := svc.GenerateImage(ctx, ownerID, projectID, "img-target", 1, "original prompt", idempKey, artID)
	if err1 != nil {
		t.Fatalf("initial request failed: %v", err1)
	}

	// Simulate client retrying exact same request
	job2, err2 := svc.GenerateImage(ctx, ownerID, projectID, "img-target", 1, "original prompt", idempKey, artID)
	if err2 != nil {
		t.Fatalf("retry request failed: %v", err2)
	}

	if job1.ID != job2.ID {
		t.Errorf("expected identical job ID on replay, got %s and %s", job1.ID, job2.ID)
	}
	if job2.Prompt != "original prompt" {
		t.Errorf("payload corrupted on replay")
	}
	if adapter.Count() != 1 {
		t.Errorf("provider was called %d times; expected exactly 1 call", adapter.Count())
	}
}

// R03-T06: job cũ succeeded, document đã tăng rev -> same request replay, không reject stale base
func TestR03_T06_SucceededJobReplayDoesNotRejectStaleBaseRevision(t *testing.T) {
	svc, adapter, repo := setupR03TestService(t)
	ctx := context.Background()

	const ownerID = "owner-r03-t06"
	const projectID = "proj-r03-t06"
	const artID = "art-r03-t06"
	const idempKey = "stale-base-replay-key"

	repo.SetProjectOwner(projectID, ownerID)
	repo.SetDocument(projectID, artID, []byte(r03TestDocSpec))

	// Job is created when doc revision was 1
	job1, err := svc.GenerateImage(ctx, ownerID, projectID, "img-target", 1, "prompt", idempKey, artID)
	if err != nil {
		t.Fatalf("initial GenerateImage failed: %v", err)
	}

	// Simulate job succeeded
	job1.Status = "succeeded"
	_ = repo.SaveJob(ctx, job1)

	// Document revision now advances to 2
	const updatedDocSpec = `{"revision":2,"elements":[{"id":"img-target","kind":"image","locks":{"content":false}}]}`
	repo.SetDocument(projectID, artID, []byte(updatedDocSpec))

	// Client replays the original request (which had baseRevision = 1)
	replayJob, errReplay := svc.GenerateImage(ctx, ownerID, projectID, "img-target", 1, "prompt", idempKey, artID)
	if errReplay != nil {
		t.Fatalf("replay of completed job must succeed without rejecting stale baseRevision, got error: %v", errReplay)
	}
	if replayJob.ID != job1.ID {
		t.Errorf("expected original job ID %s, got %s", job1.ID, replayJob.ID)
	}
	if adapter.Count() != 1 {
		t.Errorf("expected no additional submit calls, got %d", adapter.Count())
	}
}

// R03-T07: legacy/artifact sai owner -> không leak job, không call
func TestR03_T07_WrongOwnerRejects404NoLeakNoCall(t *testing.T) {
	svc, adapter, repo := setupR03TestService(t)
	ctx := context.Background()

	const realOwner = "real-owner"
	const attacker = "attacker-user"
	const projectID = "proj-r03-t07"
	const artID = "art-r03-t07"

	repo.SetProjectOwner(projectID, realOwner)
	repo.SetDocument(projectID, artID, []byte(r03TestDocSpec))

	// Attacker tries to generate in realOwner's project
	job, err := svc.GenerateImage(ctx, attacker, projectID, "img-target", 1, "attack prompt", "attacker-key", artID)
	if !errors.Is(err, images.ErrProjectNotFound) || job != nil {
		t.Fatalf("expected ErrProjectNotFound, got job=%v err=%v", job, err)
	}

	// Verify no job was created in repo
	if _, err := repo.GetJobByIdempotencyKey(ctx, projectID, "attacker-key"); !errors.Is(err, images.ErrJobNotFound) {
		t.Errorf("expected no job persisted for unauthorized request")
	}

	// Verify 0 provider calls
	if adapter.Count() != 0 {
		t.Errorf("expected 0 provider calls, got %d", adapter.Count())
	}
}

// R03-T08: key omit/invalid; alias target conflict -> response key hoặc 400 đúng S4
func TestR03_T08_KeyOmitInvalidAndTargetAliasConflict(t *testing.T) {
	svc, _, repo := setupR03TestService(t)
	const ownerID = "owner-r03-t08"
	const projectID = "11111111-1111-1111-1111-111111111111"
	const artID = "22222222-2222-2222-2222-222222222222"

	repo.SetProjectOwner(projectID, ownerID)
	repo.SetDocument(projectID, artID, []byte(r03TestDocSpec))

	handler := images.NewHandler(svc)
	router := chi.NewRouter()
	router.Post("/api/v1/projects/{id}/artifacts/{artifactId}/images/generate", handler.GenerateImageHandler)

	post := func(body map[string]any) *httptest.ResponseRecorder {
		b, _ := json.Marshal(body)
		req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/projects/%s/artifacts/%s/images/generate", projectID, artID), bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req)
		return rr
	}

	// 1. Key omitted: server generates key and returns it in 202 response
	rr1 := post(map[string]any{
		"targetId":     "img-target",
		"baseRevision": 1,
		"prompt":       "omitted key prompt",
	})
	if rr1.Code != http.StatusAccepted {
		t.Fatalf("expected 202 Accepted for omitted key, got %d: %s", rr1.Code, rr1.Body.String())
	}
	var resp1 map[string]any
	_ = json.Unmarshal(rr1.Body.Bytes(), &resp1)
	if key, ok := resp1["idempotencyKey"].(string); !ok || key == "" {
		t.Errorf("expected generated idempotencyKey returned in response, got %v", resp1["idempotencyKey"])
	}

	// 2. Key invalid: whitespace only -> 400
	rr2 := post(map[string]any{
		"targetId":       "img-target",
		"baseRevision":   1,
		"prompt":         "prompt",
		"idempotencyKey": "   ",
	})
	if rr2.Code != http.StatusBadRequest {
		t.Errorf("expected 400 Bad Request for whitespace idempotencyKey, got %d: %s", rr2.Code, rr2.Body.String())
	}

	// 3. Key invalid: length > 200 -> 400
	longKey := strings.Repeat("x", 201)
	rr3 := post(map[string]any{
		"targetId":       "img-target",
		"baseRevision":   1,
		"prompt":         "prompt",
		"idempotencyKey": longKey,
	})
	if rr3.Code != http.StatusBadRequest {
		t.Errorf("expected 400 Bad Request for key > 200 chars, got %d: %s", rr3.Code, rr3.Body.String())
	}

	// 4. Target alias conflict: targetId != targetElementId -> 400
	rr4 := post(map[string]any{
		"targetId":        "target-a",
		"targetElementId": "target-b",
		"baseRevision":    1,
		"prompt":          "prompt",
		"idempotencyKey":  "valid-key-1",
	})
	if rr4.Code != http.StatusBadRequest {
		t.Errorf("expected 400 Bad Request for conflicting targetId and targetElementId, got %d: %s", rr4.Code, rr4.Body.String())
	}
}

// R03-T09: PostgreSQL hai processes -> unique + CAS bảo vệ thực
func TestR03_T09_PostgreSQLTwoInstancesUniqueAndCAS(t *testing.T) {
	pool := testutil.Database(t)
	ctx := context.Background()
	owner := testutil.Owner(t, pool)
	ownerID := testutil.ID(owner)

	// Create test project and document
	var projID string
	err := pool.QueryRow(ctx, `INSERT INTO projects (owner_id, name) VALUES ($1, 'R03 Concurrency Project') RETURNING id::text`, owner).Scan(&projID)
	if err != nil {
		t.Fatalf("create test project: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM projects WHERE id = $1", projID)
	})

	var docID string
	err = pool.QueryRow(ctx, `INSERT INTO documents (project_id, revision, spec) VALUES ($1, 1, $2::jsonb) RETURNING id::text`, projID, r03TestDocSpec).Scan(&docID)
	if err != nil {
		t.Fatalf("create test document: %v", err)
	}

	adapter := &countingSubmitAdapter{}
	store := images.NewFileStore(t.TempDir(), "/api/v1/assets/")

	// Two separate service instances using same DB
	svcInstance1 := images.NewService(store, adapter, images.NewDBRepository(pool))
	svcInstance2 := images.NewService(store, adapter, images.NewDBRepository(pool))

	const sharedKey = "pg-two-process-r03-key"

	type genResult struct {
		job *images.Job
		err error
	}
	results := make([]genResult, 2)

	var startBarrier sync.WaitGroup
	startBarrier.Add(1)
	var doneBarrier sync.WaitGroup
	doneBarrier.Add(2)

	go func() {
		defer doneBarrier.Done()
		startBarrier.Wait()
		job, err := svcInstance1.GenerateImage(ctx, ownerID, projID, "img-target", 1, "prompt concurrent", sharedKey, docID)
		results[0] = genResult{job: job, err: err}
	}()

	go func() {
		defer doneBarrier.Done()
		startBarrier.Wait()
		job, err := svcInstance2.GenerateImage(ctx, ownerID, projID, "img-target", 1, "prompt concurrent", sharedKey, docID)
		results[1] = genResult{job: job, err: err}
	}()

	startBarrier.Done()
	doneBarrier.Wait()

	if results[0].err != nil {
		t.Fatalf("instance 1 failed: %v", results[0].err)
	}
	if results[1].err != nil {
		t.Fatalf("instance 2 failed: %v", results[1].err)
	}

	// Must return exact same job ID
	if results[0].job.ID != results[1].job.ID {
		t.Errorf("expected same job ID across instances, got %s and %s", results[0].job.ID, results[1].job.ID)
	}

	// Verify exactly 1 job row in PostgreSQL
	var count int
	err = pool.QueryRow(ctx, "SELECT count(*) FROM jobs WHERE project_id = $1 AND idempotency_key = $2", projID, sharedKey).Scan(&count)
	if err != nil {
		t.Fatalf("count jobs: %v", err)
	}
	if count != 1 {
		t.Errorf("expected exactly 1 job row in database, got %d", count)
	}

	// External Submit must be called EXACTLY ONCE
	if adapter.Count() != 1 {
		t.Errorf("expected exactly 1 provider submit call across instances, got %d", adapter.Count())
	}

	t.Run("only a duplicate idempotency key permits replay after insert failure", func(t *testing.T) {
		scope := images.GenerationScope{ProjectID: projID, OwnerID: ownerID}
		input := images.NormalizedGenerationInput{
			ArtifactID: docID, TargetID: "img-target", BaseRevision: 1, Prompt: "prompt concurrent",
			IdempotencyKey: sharedKey, Fingerprint: results[0].job.RequestFingerprint,
		}
		db := &insertCollisionDB{DB: pool}
		repo := images.NewDBRepository(db)
		provider := images.ProviderInfo{ProviderName: "mock", ProviderMode: "mock"}
		replay, err := repo.ReserveGeneration(ctx, scope, input, provider)
		if err != nil || replay.Created || replay.Job.ID != results[0].job.ID {
			t.Fatalf("expected existing job after duplicate insert, got %+v, %v", replay, err)
		}
		input.Fingerprint = "different-payload"
		if _, err := repo.ReserveGeneration(ctx, scope, input, provider); !errors.Is(err, images.ErrIdempotencyConflict) {
			t.Fatalf("expected conflicting payload, got %v", err)
		}
		for _, cause := range []error{
			&pgconn.PgError{Code: "23505", TableName: "jobs", ConstraintName: "jobs_pkey"},
			&pgconn.PgError{Code: "23514", TableName: "jobs", ConstraintName: "jobs_project_id_idempotency_key_key"},
			errors.New("unrelated failure mentioning unique and 23505"),
		} {
			db.insertErr = cause
			if _, err := repo.ReserveGeneration(ctx, scope, input, provider); !errors.Is(err, cause) {
				t.Fatalf("expected original insert error %v, got %v", cause, err)
			}
		}
	})
}

// Hide the winner from the transactional lookup to exercise the insert race.
// PostgreSQL still enforces the real unique constraint and serves the replay.
type insertCollisionDB struct {
	images.DB
	insertErr error
}

func (db *insertCollisionDB) Begin(ctx context.Context) (pgx.Tx, error) {
	tx, err := db.DB.Begin(ctx)
	if err != nil {
		return nil, err
	}
	return insertCollisionTx{tx, db.insertErr}, nil
}

type insertCollisionTx struct {
	pgx.Tx
	insertErr error
}

type collisionRow struct{ err error }

func (r collisionRow) Scan(...any) error { return r.err }

func (tx insertCollisionTx) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if strings.HasPrefix(sql, "-- name: GetJobByIdempotencyKey ") {
		return collisionRow{pgx.ErrNoRows}
	}
	if tx.insertErr != nil && strings.HasPrefix(sql, "-- name: CreateJob ") {
		return collisionRow{tx.insertErr}
	}
	return tx.Tx.QueryRow(ctx, sql, args...)
}
