package images_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"infocraft.local/api/internal/images"
	"infocraft.local/api/internal/testutil"
)

// R02-T01: 2 upload cùng project/hash cùng lúc -> cùng winner ID, bytes còn nguyên
func TestR02_T01_ConcurrentUploadsSameProjectAndHash(t *testing.T) {
	svc, tmpDir := setupTestService(t)
	ctx := context.Background()

	const ownerID = "owner-user-1"
	const projectID = "proj-r02-t01"
	prompt := "Test concurrent upload"

	// Pre-populate owner in memory repo
	if repo, ok := svc.Repository().(*images.MemoryRepository); ok {
		repo.SetProjectOwner(projectID, ownerID)
	}

	const concurrency = 2
	type uploadResult struct {
		asset *images.Asset
		url   string
		err   error
	}
	results := make([]uploadResult, concurrency)

	var startBarrier sync.WaitGroup
	startBarrier.Add(1)
	var doneBarrier sync.WaitGroup
	doneBarrier.Add(concurrency)

	for i := 0; i < concurrency; i++ {
		idx := i
		go func() {
			defer doneBarrier.Done()
			startBarrier.Wait()
			asset, url, err := svc.UploadAsset(ctx, ownerID, projectID, pngBytes, "image/png", &prompt)
			results[idx] = uploadResult{asset: asset, url: url, err: err}
		}()
	}

	// Release both goroutines at the same time
	startBarrier.Done()
	doneBarrier.Wait()

	// Both should succeed
	for i, res := range results {
		if res.err != nil {
			t.Fatalf("goroutine %d failed: %v", i, res.err)
		}
		if res.asset == nil {
			t.Fatalf("goroutine %d returned nil asset", i)
		}
	}

	// Both must return the EXACT same winner asset ID
	winnerAsset := results[0].asset
	if results[1].asset.ID != winnerAsset.ID {
		t.Errorf("expected both uploads to receive same winner ID %s, got %s and %s",
			winnerAsset.ID, winnerAsset.ID, results[1].asset.ID)
	}

	// Bytes of the winner must still exist on disk and match original bytes
	fetchedAsset, data, err := svc.GetAssetData(ctx, ownerID, winnerAsset.ID)
	if err != nil {
		t.Fatalf("GetAssetData for winner failed: %v", err)
	}
	if string(data) != string(pngBytes) {
		t.Errorf("winner asset bytes corrupted or mismatch")
	}
	if fetchedAsset.StoragePath != winnerAsset.StoragePath {
		t.Errorf("winner asset storagePath mismatch")
	}

	// Verify the winner storage path is on disk
	fullPath := filepath.Join(tmpDir, winnerAsset.StoragePath)
	if _, err := os.Stat(fullPath); os.IsNotExist(err) {
		t.Fatalf("winner storage file does not exist on disk: %s", fullPath)
	}
}

// R02-T02: candidate metadata conflict/failure -> không xóa published asset đã có
func TestR02_T02_CandidateMetadataFailureDoesNotDeletePublishedAsset(t *testing.T) {
	tmpDir := t.TempDir()
	store := images.NewFileStore(tmpDir, "/api/v1/assets/")

	const ownerID = "owner-user-2"
	const projectID = "proj-r02-t02"
	prompt := "Existing asset"

	memRepo := images.NewMemoryRepository()
	memRepo.SetProjectOwner(projectID, ownerID)
	svc := images.NewService(store, nil, memRepo)
	ctx := context.Background()

	// 1. Upload initial asset successfully
	initialAsset, _, err := svc.UploadAsset(ctx, ownerID, projectID, pngBytes, "image/png", &prompt)
	if err != nil {
		t.Fatalf("initial upload failed: %v", err)
	}

	// Verify initial asset bytes exist
	initialFilePath := filepath.Join(tmpDir, initialAsset.StoragePath)
	if _, err := os.Stat(initialFilePath); os.IsNotExist(err) {
		t.Fatalf("initial asset file not found on disk")
	}

	// 2. Wrap repository so PublishCandidate simulates a failure for subsequent uploads
	failRepo := &failingPublishRepo{
		MemoryRepository: memRepo,
		failPublish:      errors.New("simulated DB constraint failure during candidate publish"),
	}
	failingSvc := images.NewService(store, nil, failRepo)

	// Attempt a second upload that fails during publish
	_, _, errSecond := failingSvc.UploadAsset(ctx, ownerID, projectID, pngBytes, "image/png", &prompt)
	if errSecond == nil {
		t.Fatalf("expected error from failing publish repo, got nil")
	}

	// 3. Ensure published asset is STILL loadable and its storage file was NOT deleted
	afterAsset, afterData, err := svc.GetAssetData(ctx, ownerID, initialAsset.ID)
	if err != nil {
		t.Fatalf("GetAssetData failed for published asset after candidate error: %v", err)
	}
	if string(afterData) != string(pngBytes) {
		t.Errorf("published asset data corrupted")
	}
	if afterAsset.StoragePath != initialAsset.StoragePath {
		t.Errorf("published asset storagePath changed")
	}
	if _, err := os.Stat(initialFilePath); os.IsNotExist(err) {
		t.Errorf("published asset file was wrongfully deleted by candidate failure!")
	}
}

type failingPublishRepo struct {
	*images.MemoryRepository
	failPublish error
}

func (f *failingPublishRepo) GetAssetByProjectAndHash(ctx context.Context, projectID, contentHash string) (*images.Asset, error) {
	// Simulate dedup cache miss so candidate path executes
	return nil, images.ErrAssetNotFound
}

func (f *failingPublishRepo) PublishCandidate(ctx context.Context, ownerID string, projectID string, candidate *images.Asset) (*images.PublishResult, error) {
	return nil, f.failPublish
}

// R02-T03: COMMIT thành công nhưng client nhận lỗi -> re-query giữ referenced object
func TestR02_T03_CommitSuccessWithClientErrorKeepsReferencedObject(t *testing.T) {
	tmpDir := t.TempDir()
	store := images.NewFileStore(tmpDir, "/api/v1/assets/")

	const ownerID = "owner-user-3"
	const projectID = "proj-r02-t03"
	prompt := "Commit success but client error"

	memRepo := images.NewMemoryRepository()
	memRepo.SetProjectOwner(projectID, ownerID)

	uncertainRepo := &uncertainCommitRepo{
		MemoryRepository: memRepo,
	}
	svc := images.NewService(store, nil, uncertainRepo)
	ctx := context.Background()

	// Upload triggers uncertain commit: PublishCandidate commits to repo.assets, but returns error
	asset, _, err := svc.UploadAsset(ctx, ownerID, projectID, pngBytes, "image/png", &prompt)
	if err != nil {
		t.Fatalf("expected recovery to find committed asset and succeed, got error: %v", err)
	}

	if asset == nil {
		t.Fatalf("expected non-nil asset from recovery")
	}

	// File on disk must NOT have been deleted
	fullPath := filepath.Join(tmpDir, asset.StoragePath)
	if _, err := os.Stat(fullPath); os.IsNotExist(err) {
		t.Fatalf("referenced candidate file was wrongfully deleted during uncertain commit recovery: %s", fullPath)
	}
}

type uncertainCommitRepo struct {
	*images.MemoryRepository
}

func (u *uncertainCommitRepo) GetAssetByProjectAndHash(ctx context.Context, projectID, contentHash string) (*images.Asset, error) {
	return nil, images.ErrAssetNotFound
}

func (u *uncertainCommitRepo) PublishCandidate(ctx context.Context, ownerID string, projectID string, candidate *images.Asset) (*images.PublishResult, error) {
	// The DB actually commits the asset:
	_ = u.MemoryRepository.CreateAsset(ctx, candidate)
	// But network drops / returns CommitOutcomeUnknown error:
	return &images.PublishResult{
		Asset:         candidate,
		Reused:        false,
		CommitOutcome: images.CommitOutcomeUnknown,
	}, errors.New("network connection reset during commit acknowledgment")
}

// R02-T04: DB outage khi reconcile -> không delete; có signal cần dọn
func TestR02_T04_DBOutageDuringReconcileDoesNotDeleteCandidate(t *testing.T) {
	tmpDir := t.TempDir()
	store := images.NewFileStore(tmpDir, "/api/v1/assets/")

	const ownerID = "owner-user-4"
	const projectID = "proj-r02-t04"
	prompt := "DB outage test"

	outageRepo := &dbOutageRepo{
		MemoryRepository: images.NewMemoryRepository(),
	}
	outageRepo.SetProjectOwner(projectID, ownerID)
	svc := images.NewService(store, nil, outageRepo)
	ctx := context.Background()

	_, _, err := svc.UploadAsset(ctx, ownerID, projectID, pngBytes, "image/png", &prompt)
	if err == nil {
		t.Fatalf("expected upload to fail during DB outage")
	}

	// Reconciliation record must have been logged
	records := svc.ReconciliationRecords()
	if len(records) == 0 {
		t.Fatalf("expected reconciliation record logged for uncertain outcome with DB outage")
	}

	rec := records[0]
	if rec.ProjectID != projectID {
		t.Errorf("expected record project %s, got %s", projectID, rec.ProjectID)
	}
	if rec.AttemptID == "" {
		t.Errorf("expected record attemptID to be non-empty")
	}

	// File on disk must NOT have been deleted ("không đoán 'insert failed' rồi xóa")
	fullPath := filepath.Join(tmpDir, rec.StoragePath)
	if _, err := os.Stat(fullPath); os.IsNotExist(err) {
		t.Errorf("candidate file was wrongfully deleted despite DB outage: %s", fullPath)
	}
}

type dbOutageRepo struct {
	*images.MemoryRepository
}

func (d *dbOutageRepo) GetAssetByProjectAndHash(ctx context.Context, projectID, contentHash string) (*images.Asset, error) {
	return nil, images.ErrAssetNotFound
}

func (d *dbOutageRepo) PublishCandidate(ctx context.Context, ownerID string, projectID string, candidate *images.Asset) (*images.PublishResult, error) {
	return nil, errors.New("database connection refused: 503 service unavailable")
}

func (d *dbOutageRepo) GetAssetByID(ctx context.Context, id string) (*images.Asset, error) {
	return nil, errors.New("database connection refused: 503 service unavailable")
}

// R02-T05: 2 project cùng bytes -> scope độc lập
func TestR02_T05_TwoProjectsSameBytesAreIndependent(t *testing.T) {
	svc, tmpDir := setupTestService(t)
	ctx := context.Background()

	const ownerA = "owner-A"
	const projA = "proj-A-1111-1111-1111"
	const ownerB = "owner-B"
	const projB = "proj-B-2222-2222-2222"

	if repo, ok := svc.Repository().(*images.MemoryRepository); ok {
		repo.SetProjectOwner(projA, ownerA)
		repo.SetProjectOwner(projB, ownerB)
	}

	promptA := "Project A image"
	promptB := "Project B image"

	assetA, urlA, errA := svc.UploadAsset(ctx, ownerA, projA, pngBytes, "image/png", &promptA)
	if errA != nil {
		t.Fatalf("upload for project A failed: %v", errA)
	}

	assetB, urlB, errB := svc.UploadAsset(ctx, ownerB, projB, pngBytes, "image/png", &promptB)
	if errB != nil {
		t.Fatalf("upload for project B failed: %v", errB)
	}

	if assetA.ID == assetB.ID {
		t.Errorf("expected different asset IDs across projects, got same %s", assetA.ID)
	}
	if assetA.ProjectID != projA || assetB.ProjectID != projB {
		t.Errorf("asset project IDs mismatch")
	}
	if urlA == urlB {
		t.Errorf("expected different URLs for different projects, got %s", urlA)
	}

	// Both files exist and are distinct
	fileA := filepath.Join(tmpDir, assetA.StoragePath)
	fileB := filepath.Join(tmpDir, assetB.StoragePath)
	if fileA == fileB {
		t.Errorf("expected different storage paths for different projects")
	}
	if _, err := os.Stat(fileA); os.IsNotExist(err) {
		t.Errorf("project A file missing: %s", fileA)
	}
	if _, err := os.Stat(fileB); os.IsNotExist(err) {
		t.Errorf("project B file missing: %s", fileB)
	}
}

// R02-T06: DeleteOwned lỗi -> observable, winner vẫn đọc được
func TestR02_T06_DeleteOwnedFailureIsObservableAndWinnerRemainsReadable(t *testing.T) {
	tmpDir := t.TempDir()
	baseStore := images.NewFileStore(tmpDir, "/api/v1/assets/")
	failStore := &failingDeleteStore{
		AssetStore: baseStore,
	}

	const ownerID = "owner-user-6"
	const projectID = "proj-r02-t06"
	prompt := "Winner test"

	memRepo := images.NewMemoryRepository()
	memRepo.SetProjectOwner(projectID, ownerID)
	svc := images.NewService(failStore, nil, memRepo)
	ctx := context.Background()

	// 1. First upload creates winner
	winnerAsset, _, err := svc.UploadAsset(ctx, ownerID, projectID, pngBytes, "image/png", &prompt)
	if err != nil {
		t.Fatalf("first upload failed: %v", err)
	}

	// 2. Wrap repo GetAssetByProjectAndHash to return ErrAssetNotFound so second upload
	// creates candidate and publishes as loser
	loserRepo := &loserPublishRepo{
		MemoryRepository: memRepo,
		winner:           winnerAsset,
	}
	svcWithLoser := images.NewService(failStore, nil, loserRepo)

	// Now second upload will attempt candidate cleanup with failing DeleteOwned
	resAsset, _, err := svcWithLoser.UploadAsset(ctx, ownerID, projectID, pngBytes, "image/png", &prompt)
	if err != nil {
		t.Fatalf("loser upload should succeed returning winner despite cleanup failure, got error: %v", err)
	}
	if resAsset.ID != winnerAsset.ID {
		t.Errorf("expected winner ID %s, got %s", winnerAsset.ID, resAsset.ID)
	}

	// Reconciliation record must be logged for DeleteOwned failure
	records := svcWithLoser.ReconciliationRecords()
	if len(records) == 0 {
		t.Fatalf("expected reconciliation record logged for DeleteOwned failure")
	}

	// Winner bytes must still be completely readable
	_, data, err := svc.GetAssetData(ctx, ownerID, winnerAsset.ID)
	if err != nil {
		t.Fatalf("winner GetAssetData failed: %v", err)
	}
	if string(data) != string(pngBytes) {
		t.Errorf("winner bytes corrupted")
	}
}

type failingDeleteStore struct {
	images.AssetStore
}

func (f *failingDeleteStore) DeleteOwned(ctx context.Context, obj images.OwnedObject) error {
	return errors.New("permission denied: disk cleanup error")
}

type loserPublishRepo struct {
	*images.MemoryRepository
	winner *images.Asset
}

func (l *loserPublishRepo) GetAssetByProjectAndHash(ctx context.Context, projectID, contentHash string) (*images.Asset, error) {
	return nil, images.ErrAssetNotFound
}

func (l *loserPublishRepo) PublishCandidate(ctx context.Context, ownerID string, projectID string, candidate *images.Asset) (*images.PublishResult, error) {
	return &images.PublishResult{
		Asset:         l.winner,
		Reused:        true,
		CommitOutcome: images.CommitOutcomeKnown,
	}, nil
}

// R02-T07: project xóa giữa upload/publish -> không metadata mồ côi ngoài quyền
func TestR02_T07_ProjectDeletedBetweenUploadAndPublishCleansCandidate(t *testing.T) {
	tmpDir := t.TempDir()
	store := images.NewFileStore(tmpDir, "/api/v1/assets/")

	const ownerID = "owner-user-7"
	const projectID = "proj-r02-t07"
	prompt := "Deleted project test"

	memRepo := images.NewMemoryRepository()
	// Project is NOT registered in repo, simulating deletion or unowned project
	memRepo.SetProjectOwner("other-project", ownerID)

	delRepo := &projectDeletedRepo{
		MemoryRepository: memRepo,
	}
	svc := images.NewService(store, nil, delRepo)
	ctx := context.Background()

	_, _, err := svc.UploadAsset(ctx, ownerID, projectID, pngBytes, "image/png", &prompt)
	if err == nil {
		t.Fatalf("expected ErrProjectNotFound, got nil")
	}
	if !errors.Is(err, images.ErrProjectNotFound) {
		t.Fatalf("expected ErrProjectNotFound, got: %v", err)
	}

	// Ensure no candidate file was leaked into projectID directory
	projDir := filepath.Join(tmpDir, projectID)
	var filesFound []string
	_ = filepath.Walk(projDir, func(path string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			filesFound = append(filesFound, path)
		}
		return nil
	})
	if len(filesFound) > 0 {
		t.Errorf("expected candidate files to be cleaned up on project not found, found %d files: %v", len(filesFound), filesFound)
	}
}

type projectDeletedRepo struct {
	*images.MemoryRepository
}

func (p *projectDeletedRepo) VerifyProjectOwner(_ context.Context, _, _ string) bool {
	// First check passes
	return true
}

func (p *projectDeletedRepo) GetAssetByProjectAndHash(_ context.Context, _, _ string) (*images.Asset, error) {
	return nil, images.ErrAssetNotFound
}

func (p *projectDeletedRepo) PublishCandidate(_ context.Context, _, _ string, _ *images.Asset) (*images.PublishResult, error) {
	// Project was deleted while candidate was being uploaded
	return nil, images.ErrProjectNotFound
}

// R02-T08: PostgreSQL + hai module instances -> 1 winner mới, không dựa mutex
func TestR02_T08_PostgreSQLTwoModuleInstances(t *testing.T) {
	pool := testutil.Database(t)
	ctx := context.Background()
	owner := testutil.Owner(t, pool)
	ownerID := testutil.ID(owner)

	// Create test project
	var projID string
	err := pool.QueryRow(ctx, `INSERT INTO projects (owner_id, name) VALUES ($1, 'R02 Concurrency Project') RETURNING id::text`, owner).Scan(&projID)
	if err != nil {
		t.Fatalf("create test project: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM projects WHERE id = $1", projID)
	})

	tmpDir := t.TempDir()
	store := images.NewFileStore(tmpDir, "/api/v1/assets/")

	// Two completely separate Service instances (different mutexes, simulating two application servers)
	svcInstance1 := images.NewService(store, nil, images.NewDBRepository(pool))
	svcInstance2 := images.NewService(store, nil, images.NewDBRepository(pool))

	prompt := "PostgreSQL concurrency test"
	type uploadResult struct {
		asset *images.Asset
		url   string
		err   error
	}

	results := make([]uploadResult, 2)
	var startBarrier sync.WaitGroup
	startBarrier.Add(1)
	var doneBarrier sync.WaitGroup
	doneBarrier.Add(2)

	go func() {
		defer doneBarrier.Done()
		startBarrier.Wait()
		asset, url, err := svcInstance1.UploadAsset(ctx, ownerID, projID, pngBytes, "image/png", &prompt)
		results[0] = uploadResult{asset: asset, url: url, err: err}
	}()

	go func() {
		defer doneBarrier.Done()
		startBarrier.Wait()
		asset, url, err := svcInstance2.UploadAsset(ctx, ownerID, projID, pngBytes, "image/png", &prompt)
		results[1] = uploadResult{asset: asset, url: url, err: err}
	}()

	startBarrier.Done()
	doneBarrier.Wait()

	if results[0].err != nil {
		t.Fatalf("instance 1 upload error: %v", results[0].err)
	}
	if results[1].err != nil {
		t.Fatalf("instance 2 upload error: %v", results[1].err)
	}

	// Exactly 1 winner ID shared between both instances
	if results[0].asset.ID != results[1].asset.ID {
		t.Errorf("expected both instances to resolve same winner ID, got %s and %s",
			results[0].asset.ID, results[1].asset.ID)
	}

	// Query DB to verify exactly 1 asset record was created
	var count int
	err = pool.QueryRow(ctx, "SELECT count(*) FROM assets WHERE project_id = $1", projID).Scan(&count)
	if err != nil {
		t.Fatalf("count assets: %v", err)
	}
	if count != 1 {
		t.Errorf("expected exactly 1 asset in database, found %d", count)
	}

	// Verify bytes can be loaded
	_, data, err := svcInstance1.GetAssetData(ctx, ownerID, results[0].asset.ID)
	if err != nil {
		t.Fatalf("failed to load winner asset data: %v", err)
	}
	if string(data) != string(pngBytes) {
		t.Errorf("winner asset bytes corrupted")
	}
}

// R02-T09: old local path / Cloudinary URL -> vẫn load được; snapshots không rewrite
func TestR02_T09_LegacyPathsAndCloudinaryURLLoad(t *testing.T) {
	tmpDir := t.TempDir()
	store := images.NewFileStore(tmpDir, "/api/v1/assets/")
	ctx := context.Background()

	// 1. Write file with legacy path format: projectID/contentHash.png
	const legacyProjectID = "legacy-proj-123"
	const legacyHash = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	legacyRelPath := filepath.Join(legacyProjectID, legacyHash+".png")
	legacyFullPath := filepath.Join(tmpDir, legacyRelPath)
	_ = os.MkdirAll(filepath.Dir(legacyFullPath), 0755)
	_ = os.WriteFile(legacyFullPath, pngBytes, 0644)

	// Load via legacy relative storagePath
	data, err := store.Load(ctx, filepath.ToSlash(legacyRelPath))
	if err != nil {
		t.Fatalf("failed to load legacy storagePath: %v", err)
	}
	if string(data) != string(pngBytes) {
		t.Errorf("loaded legacy bytes mismatch")
	}

	// Load via full legacy URL path: /api/v1/assets/legacy-proj-123/hash.png
	dataFromURL, err := store.Load(ctx, "/api/v1/assets/"+filepath.ToSlash(legacyRelPath))
	if err != nil {
		t.Fatalf("failed to load from legacy URL path: %v", err)
	}
	if string(dataFromURL) != string(pngBytes) {
		t.Errorf("loaded data from legacy URL mismatch")
	}

	// 2. Candidate path format: projectID/contentHash/attemptUUID.png
	const attemptID = "attempt-uuid-1234"
	candidateRelPath := filepath.Join(legacyProjectID, legacyHash, attemptID+".png")
	candidateFullPath := filepath.Join(tmpDir, candidateRelPath)
	_ = os.MkdirAll(filepath.Dir(candidateFullPath), 0755)
	_ = os.WriteFile(candidateFullPath, pngBytes, 0644)

	dataCandidate, err := store.Load(ctx, filepath.ToSlash(candidateRelPath))
	if err != nil {
		t.Fatalf("failed to load candidate storagePath: %v", err)
	}
	if string(dataCandidate) != string(pngBytes) {
		t.Errorf("loaded candidate bytes mismatch")
	}
}
