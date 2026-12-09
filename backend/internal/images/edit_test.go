package images_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"infocraft.local/api/internal/artifacts"
	"infocraft.local/api/internal/images"
	"infocraft.local/api/internal/images/credentials"
	"infocraft.local/api/internal/images/imagebilling"
	"infocraft.local/api/internal/platform/identity"
	"infocraft.local/api/internal/projects"
	"infocraft.local/api/internal/testutil"
)

type editCall struct {
	prompt string
	key    string
	source []byte
	mime   string
}

type recordingImageEditor struct {
	calls  []editCall
	result []byte
}

func (e *recordingImageEditor) Execute(context.Context, images.GenerateRequest, string) (images.ImageResult, error) {
	return images.ImageResult{}, errors.New("an image edit must not dispatch to generation")
}

func (e *recordingImageEditor) Edit(_ context.Context, req images.GenerateRequest, key string, source []byte, mime string) (images.ImageResult, error) {
	e.calls = append(e.calls, editCall{prompt: req.Prompt, key: key, source: bytes.Clone(source), mime: mime})
	return images.ImageResult{ProviderJobID: "provider-edit-" + key, ImageBytes: e.result, MIMEType: "image/png"}, nil
}

func editTestUUID(t *testing.T, value string) pgtype.UUID {
	t.Helper()
	var id pgtype.UUID
	if err := id.Scan(value); err != nil {
		t.Fatal(err)
	}
	return id
}

func editTestRouter(service *images.Service) http.Handler {
	router := chi.NewRouter()
	handler := images.NewHandler(service)
	router.Post("/projects/{id}/artifacts/{artifactId}/images/edit", handler.EditImageHandler)
	router.Get("/projects/{id}/artifacts/{artifactId}/jobs/latest", handler.LatestArtifactJobHandler)
	router.Get("/jobs/{jobId}", handler.GetJobHandler)
	return router
}

func editTestRequest(t *testing.T, router http.Handler, owner pgtype.UUID, method, path string, body map[string]any, status int) *httptest.ResponseRecorder {
	t.Helper()
	payload, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(method, path, bytes.NewReader(payload))
	request = request.WithContext(identity.WithUserID(request.Context(), owner))
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != status {
		t.Fatalf("%s %s = %d, want %d: %s", method, path, response.Code, status, response.Body.String())
	}
	return response
}

func editTestJob(t *testing.T, response *httptest.ResponseRecorder) images.Job {
	t.Helper()
	var job images.Job
	if err := json.Unmarshal(response.Body.Bytes(), &job); err != nil || job.ID == "" {
		t.Fatalf("invalid job response: %s (%v)", response.Body.String(), err)
	}
	if text := response.Body.String(); strings.Contains(text, `"targetId"`) || strings.Contains(text, `"baseRevision"`) {
		t.Fatalf("edit responses should have no target or revision: %s", text)
	}
	return job
}

func editTestUpload(t *testing.T, service *images.Service, owner, project pgtype.UUID, data []byte) string {
	t.Helper()
	asset, _, err := service.UploadAsset(context.Background(), owner.String(), project.String(), data, "image/png", nil)
	if err != nil {
		t.Fatal(err)
	}
	return asset.ID
}

func TestStandaloneImageEditHTTP(t *testing.T) {
	ctx := context.Background()
	owner := editTestUUID(t, "10000000-0000-0000-0000-000000000001")
	otherOwner := editTestUUID(t, "10000000-0000-0000-0000-000000000002")
	project := editTestUUID(t, "20000000-0000-0000-0000-000000000001")
	otherProject := editTestUUID(t, "20000000-0000-0000-0000-000000000002")
	artifact := editTestUUID(t, "30000000-0000-0000-0000-000000000001")
	repo := images.NewMemoryRepository()
	repo.SetProjectOwner(project.String(), owner.String())
	repo.SetProjectOwner(otherProject.String(), owner.String())
	repo.SetDocument(project.String(), artifact.String(), []byte(`{"revision":1,"elements":[]}`))
	store := images.NewFileStore(t.TempDir(), "/api/v1/assets/")
	service := images.NewService(store, nil, repo)
	service.SetProviderMode("mock")
	sourceBytes := createValidPNG(10, 10)
	sourceAsset := editTestUpload(t, service, owner, project, sourceBytes)
	replacementAsset := editTestUpload(t, service, owner, project, createValidPNG(11, 11))
	wrongProjectAsset := editTestUpload(t, service, owner, otherProject, createValidPNG(12, 12))
	executor := &recordingImageEditor{result: createValidPNG(13, 13)}
	worker := images.NewJobWorker(service, repo, executor, store, images.NewFileStagingStore(t.TempDir()), images.DefaultWorkerConfig())
	router := editTestRouter(service)
	path := "/projects/" + project.String() + "/artifacts/" + artifact.String() + "/images/edit"
	prompt := "Đổi nền sang xanh nhạt, giữ nguyên chữ"
	input := func(source, key string) map[string]any {
		return map[string]any{"sourceAssetId": source, "idempotencyKey": key, "prompt": prompt}
	}

	editTestRequest(t, router, owner, http.MethodPost, path, input(wrongProjectAsset, "wrong-project"), http.StatusNotFound)
	editTestRequest(t, router, otherOwner, http.MethodPost, path, input(sourceAsset, "wrong-owner"), http.StatusNotFound)
	if len(repo.AllJobs()) != 0 {
		t.Fatal("a request with a source outside its scope created a job")
	}
	job := editTestJob(t, editTestRequest(t, router, owner, http.MethodPost, path, input(sourceAsset, "edit-1"), http.StatusAccepted))
	if job.Kind != "edit_image" || job.Status != "queued" || job.DocumentID != artifact.String() || job.SourceAssetID != sourceAsset {
		t.Fatalf("unexpected reserved edit job: %+v", job)
	}
	replay := editTestJob(t, editTestRequest(t, router, owner, http.MethodPost, path, input(sourceAsset, "edit-1"), http.StatusAccepted))
	if replay.ID != job.ID {
		t.Fatalf("replay returned %s, want %s", replay.ID, job.ID)
	}
	editTestRequest(t, router, owner, http.MethodPost, path, input(replacementAsset, "edit-1"), http.StatusConflict)
	if len(repo.AllJobs()) != 1 {
		t.Fatal("replay or changed source created another job")
	}
	if processed, err := worker.ProcessOne(ctx); err != nil || !processed {
		t.Fatalf("process edit: %t, %v", processed, err)
	}
	if len(executor.calls) != 1 || !bytes.Equal(executor.calls[0].source, sourceBytes) || executor.calls[0].prompt != prompt ||
		executor.calls[0].mime != "image/png" || executor.calls[0].key == "" {
		t.Fatalf("provider received the wrong edit input: %+v", executor.calls)
	}
	completed := editTestJob(t, editTestRequest(t, router, owner, http.MethodGet, "/jobs/"+job.ID, nil, http.StatusOK))
	if completed.Status != "succeeded" || completed.ResultAssetID == nil || *completed.ResultAssetID == sourceAsset {
		t.Fatalf("expected a separate image from the edit: %+v", completed)
	}
	_, result, err := service.GetAssetData(ctx, owner.String(), *completed.ResultAssetID)
	if err != nil || !bytes.Equal(result, executor.result) {
		t.Fatalf("incorrect stored edit result: %v", err)
	}
}

func testStandaloneImageVersionChain(t *testing.T, pool *pgxpool.Pool) {
	ctx := context.Background()
	owner := testutil.Owner(t, pool)
	otherOwner := testutil.Owner(t, pool)
	created, err := projects.NewService(pool).Create(ctx, owner, "Standalone image edit version chain")
	if err != nil {
		t.Fatal(err)
	}
	project := created.Project.ID
	artifactService := artifacts.NewService(pool)
	createdArtifact, err := artifactService.Create(ctx, owner, project, artifacts.Input{})
	if err != nil {
		t.Fatal(err)
	}
	artifact := createdArtifact.Artifact.ID
	otherArtifact, err := artifactService.Create(ctx, owner, project, artifacts.Input{})
	if err != nil {
		t.Fatal(err)
	}
	repo := images.NewDBRepository(pool)
	store := images.NewFileStore(t.TempDir(), "/api/v1/assets/")
	service := images.NewService(store, nil, repo)
	service.SetProviderMode("mock")
	firstSource := editTestUpload(t, service, owner, project, createValidPNG(10, 10))
	firstResult := createValidPNG(11, 11)
	executor := &recordingImageEditor{result: firstResult}
	worker := images.NewJobWorker(service, repo, executor, store, images.NewFileStagingStore(t.TempDir()), images.DefaultWorkerConfig())
	router := editTestRouter(service)
	artifactPath := "/projects/" + project.String() + "/artifacts/" + artifact.String()
	editAndFinish := func(sourceField, source, key string) images.Job {
		t.Helper()
		input := map[string]any{sourceField: source, "prompt": "Chỉnh ảnh " + key, "idempotencyKey": key}
		job := editTestJob(t, editTestRequest(t, router, owner, http.MethodPost, artifactPath+"/images/edit", input, http.StatusAccepted))
		if processed, err := worker.ProcessOne(ctx); err != nil || !processed {
			t.Fatalf("process edit: %t, %v", processed, err)
		}
		completed := editTestJob(t, editTestRequest(t, router, owner, http.MethodGet, "/jobs/"+job.ID, nil, http.StatusOK))
		if completed.Status != "succeeded" || completed.ResultAssetID == nil || completed.VersionID == "" {
			t.Fatalf("standalone edit did not create an image version: %+v", completed)
		}
		return completed
	}
	v1 := editAndFinish("sourceAssetId", firstSource, "standalone-edit-1")
	executor.result = createValidPNG(12, 12)
	v2 := editAndFinish("sourceVersionId", v1.VersionID, "standalone-edit-2")
	if v2.SourceVersionID != v1.VersionID || v2.SourceAssetID != *v1.ResultAssetID || !bytes.Equal(executor.calls[1].source, firstResult) {
		t.Fatalf("source version did not carry its asset into the new job: %+v", v2)
	}
	version, err := service.ResolveSourceVersion(ctx, owner, project, artifact, editTestUUID(t, v2.VersionID))
	if err != nil || version.ParentVersionID == nil || *version.ParentVersionID != v1.VersionID || version.Operation != "edit" || version.VersionNumber != 2 {
		t.Fatalf("incorrect edit lineage: %+v, %v", version, err)
	}
	var standalone bool
	if err := pool.QueryRow(ctx, "SELECT target_id IS NULL AND base_revision IS NULL FROM jobs WHERE id=$1", editTestUUID(t, v2.ID)).Scan(&standalone); err != nil || !standalone {
		t.Fatalf("edit has unexpected target or revision: %t, %v", standalone, err)
	}
	storedArtifact, err := artifactService.Get(ctx, owner, project, artifact)
	if err != nil || !bytes.Equal(storedArtifact.Document, createdArtifact.Document) {
		t.Fatalf("edit changed the document revision or contents: %v", err)
	}
	editTestRequest(t, router, otherOwner, http.MethodGet, "/jobs/"+v2.ID, nil, http.StatusNotFound)
	otherArtifactPath := "/projects/" + project.String() + "/artifacts/" + otherArtifact.Artifact.ID.String()
	editTestRequest(t, router, owner, http.MethodPost, otherArtifactPath+"/images/edit", map[string]any{
		"sourceVersionId": v1.VersionID, "prompt": "Chỉnh ở artifact khác", "idempotencyKey": "wrong-artifact",
	}, http.StatusNotFound)
	latest := editTestRequest(t, router, owner, http.MethodGet, artifactPath+"/jobs/latest?kind=edit_image", nil, http.StatusOK)
	var latestEdit struct{ Job *images.Job }
	if err := json.Unmarshal(latest.Body.Bytes(), &latestEdit); err != nil || latestEdit.Job == nil || latestEdit.Job.ID != v2.ID {
		t.Fatalf("latest edit did not restore the correct job: %s (%v)", latest.Body.String(), err)
	}
	latest = editTestRequest(t, router, owner, http.MethodGet, artifactPath+"/jobs/latest", nil, http.StatusOK)
	var latestGeneration struct{ Job *images.Job }
	if err := json.Unmarshal(latest.Body.Bytes(), &latestGeneration); err != nil || latestGeneration.Job != nil {
		t.Fatalf("latest generation returned a standalone edit: %s (%v)", latest.Body.String(), err)
	}
}

func testPlatformEditAndBYOKGenerateStaySeparate(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	owner := testutil.Owner(t, pool)
	var project, artifact pgtype.UUID
	if err := pool.QueryRow(ctx, "INSERT INTO projects(owner_id,name) VALUES ($1,'Mixed image jobs') RETURNING id", owner).Scan(&project); err != nil {
		t.Fatal(err)
	}
	spec := []byte(`{"revision":1,"elements":[{"id":"target","kind":"image","locks":{"content":false}}]}`)
	if err := pool.QueryRow(ctx, "INSERT INTO documents(project_id,spec) VALUES ($1,$2) RETURNING id", project, spec).Scan(&artifact); err != nil {
		t.Fatal(err)
	}
	vault, err := credentials.NewVault(credentials.NewPostgresStore(pool), "test", map[string]string{
		"test": base64.StdEncoding.EncodeToString(make([]byte, 32)),
	})
	if err != nil {
		t.Fatal(err)
	}
	const fakeKey = "fixture-only-personal-key"
	key, err := vault.Add(ctx, owner.String(), credentials.ProviderOpenAI, "Fixture", fakeKey)
	if err != nil {
		t.Fatal(err)
	}

	personalResult := createValidPNG(12, 12)
	platform := &recordingImageEditor{result: createValidPNG(11, 11)}
	var privateCalls int
	executors := map[imagebilling.Provider]images.BYOKExecutor{
		imagebilling.OpenAI: func(_ context.Context, apiKey string, req images.GenerateRequest, dedupe string) (images.ImageResult, error) {
			privateCalls++
			if apiKey != fakeKey || req.Prompt != "Generate with personal billing" || dedupe == "" || req.IdempotencyKey != dedupe {
				t.Fatal("private generation lost its frozen execution identity")
			}
			return images.ImageResult{ImageBytes: personalResult, MIMEType: "image/png"}, nil
		},
	}
	store := images.NewFileStore(t.TempDir(), "/api/v1/assets/")
	create := func(acceptNew bool) (*images.Service, *images.JobWorker) {
		repo := images.NewDBRepository(pool)
		service := images.NewService(store, nil, repo)
		service.SetProviderMode("mock")
		worker := images.NewJobWorker(service, repo, platform, store, images.NewFileStagingStore(t.TempDir()), images.DefaultWorkerConfig())
		service.SetImageBilling(vault, executors, acceptNew)
		return service, worker
	}

	svc, _ := create(true)
	generate := images.GenerateImageParams{
		OwnerID: owner.String(), ProjectID: project.String(), ArtifactID: artifact.String(), TargetID: "target", BaseRevision: 1,
		Prompt: "Generate with personal billing", IdempotencyKey: "mixed-generate",
		ImageBilling: &imagebilling.Selection{Source: imagebilling.User, Provider: imagebilling.OpenAI, CredentialID: key.ID},
	}
	generated, err := svc.GenerateImageAdvanced(ctx, generate)
	if err != nil {
		t.Fatal(err)
	}
	source := editTestUpload(t, svc, owner, project, createValidPNG(10, 10))
	edit := images.EditImageParams{
		OwnerID: owner, ProjectID: project, ArtifactID: artifact, SourceAssetID: editTestUUID(t, source),
		Prompt: "Edit on the platform", IdempotencyKey: generate.IdempotencyKey,
	}
	if _, err := svc.EditImage(ctx, edit); !errors.Is(err, images.ErrIdempotencyConflict) {
		t.Fatalf("edit matched the Generate job's key: %v", err)
	}
	svc, worker := create(false) // queue survives restart and a pause on new private jobs
	if replay, err := svc.GenerateImageAdvanced(ctx, generate); err != nil || replay.ID != generated.ID {
		t.Fatalf("private replay changed after restart: %+v (%v)", replay, err)
	}
	if done, err := worker.ProcessOne(ctx); !done || err != nil {
		t.Fatalf("process private generation: %v %v", done, err)
	}
	result, _, err := svc.GetJobStatus(ctx, owner.String(), generated.ID)
	if err != nil || result.Status != "succeeded" || result.VersionID == "" || privateCalls != 1 || len(platform.calls) != 0 {
		t.Fatalf("private generation did not complete exclusively via its own provider: %+v (%v)", result, err)
	}

	edit.SourceAssetID = pgtype.UUID{}
	edit.SourceVersionID = editTestUUID(t, result.VersionID)
	edit.IdempotencyKey = "mixed-edit"
	edited, err := svc.EditImage(ctx, edit)
	if err != nil {
		t.Fatal(err)
	}
	generate.IdempotencyKey = edit.IdempotencyKey
	if _, err := svc.GenerateImageAdvanced(ctx, generate); !errors.Is(err, images.ErrIdempotencyConflict) {
		t.Fatalf("Generate matched the Edit job's key: %v", err)
	}
	svc, worker = create(false)
	if done, err := worker.ProcessOne(ctx); !done || err != nil {
		t.Fatalf("process platform edit after restart: %v %v", done, err)
	}
	afterEdit, _, err := svc.GetJobStatus(ctx, owner.String(), edited.ID)
	if err != nil || afterEdit.Status != "succeeded" || afterEdit.SourceVersionID != result.VersionID ||
		afterEdit.VersionID == "" || afterEdit.TargetID != "" || afterEdit.BaseRevision != 0 ||
		privateCalls != 1 || len(platform.calls) != 1 || !bytes.Equal(platform.calls[0].source, personalResult) {
		t.Fatalf("standalone edit did not consume its frozen source via the platform: %+v (%v)", afterEdit, err)
	}
	version, err := svc.ResolveSourceVersion(ctx, owner, project, artifact, editTestUUID(t, afterEdit.VersionID))
	if err != nil || version.Operation != "edit" || version.ParentVersionID == nil || *version.ParentVersionID != result.VersionID {
		t.Fatalf("edit lost version ancestry: %+v (%v)", version, err)
	}
	latestGenerate, err := svc.LatestArtifactJob(ctx, project.String(), owner.String(), artifact.String())
	if err != nil || latestGenerate == nil || latestGenerate.ID != generated.ID {
		t.Fatalf("standalone edit displaced the latest generation: %+v (%v)", latestGenerate, err)
	}
}
