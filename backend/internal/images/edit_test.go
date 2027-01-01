package images_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"infocraft.local/api/internal/artifacts"
	"infocraft.local/api/internal/images"
	"infocraft.local/api/internal/images/credentials"
	"infocraft.local/api/internal/images/imagebilling"
	"infocraft.local/api/internal/images/provider"
	"infocraft.local/api/internal/platform/identity"
	"infocraft.local/api/internal/projects"
	"infocraft.local/api/internal/testutil"
)

type editCall struct {
	references [][]byte
	prompt     string
	size       string
	key        string
	source     []byte
	mime       string
}

type recordingImageEditor struct {
	calls  []editCall
	result []byte
}

func (e *recordingImageEditor) Execute(context.Context, images.GenerateRequest, string) (images.ImageResult, error) {
	return images.ImageResult{}, errors.New("an image edit must not dispatch to generation")
}

func (e *recordingImageEditor) Edit(_ context.Context, req images.GenerateRequest, key string, source []byte, mime string) (images.ImageResult, error) {
	e.calls = append(e.calls, editCall{size: req.Size, references: req.EditReferences, prompt: req.Prompt, key: key, source: bytes.Clone(source), mime: mime})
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

func TestGPTi2EditResumeAfterInterruptedPoll(t *testing.T) {
	ctx := context.Background()
	firstCtx, stop := context.WithCancel(ctx)
	defer stop()
	owner := editTestUUID(t, "10000000-0000-0000-0000-000000000001")
	project := editTestUUID(t, "20000000-0000-0000-0000-000000000001")
	artifact := editTestUUID(t, "30000000-0000-0000-0000-000000000001")
	repo := images.NewMemoryRepository()
	repo.SetProjectOwner(project.String(), owner.String())
	repo.SetDocument(project.String(), artifact.String(), []byte(`{"revision":1,"elements":[]}`))
	var posts, gets atomic.Int32
	result := createValidPNG(64, 64)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "POST /v1/images/jobs/edits":
			posts.Add(1)
			if r.Header.Get("Idempotency-Key") == "" || !strings.Contains(r.FormValue("prompt"), "input image 2 only for region 2") || len(r.MultipartForm.File["image[]"]) != 2 {
				t.Error("invalid async reference request")
			}
			w.WriteHeader(http.StatusAccepted)
			w.Write([]byte(`{"id":"job_original","status":"queued"}`))
		case "GET /v1/images/jobs/job_original":
			if gets.Add(1) == 1 {
				stop()
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"status": "succeeded", "data": []map[string]string{{"b64_json": base64.StdEncoding.EncodeToString(result)}}})
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	adapter := provider.NewGPTi2Adapter(provider.Config{BaseURL: server.URL + "/v1", APIKey: "fixture", Quality: "low"})
	store := images.NewFileStore(t.TempDir(), "/api/v1/assets/")
	service := images.NewService(store, adapter, repo)
	service.SetProviderMode("real")
	newWorker := func() *images.JobWorker {
		return images.NewJobWorker(service, repo, adapter, store, images.NewFileStagingStore(t.TempDir()), images.DefaultWorkerConfig())
	}
	worker := newWorker()
	router := editTestRouter(service)
	path := "/projects/" + project.String() + "/artifacts/" + artifact.String() + "/images/edit"
	base := editTestUpload(t, service, owner, project, result)
	ref := editTestUpload(t, service, owner, project, createValidPNG(32, 32))
	region := images.EditRegion{Right: 4000, Bottom: 4000, Additional: []images.EditRegion{{Left: 5000, Top: 5000, Right: 10000, Bottom: 10000}},
		Composition: &images.Composition{Mode: "references", AssetIDs: []string{ref}, RegionNumbers: []int{2}}}
	body := map[string]any{"sourceAssetId": base, "prompt": "apply logo", "region": region, "idempotencyKey": "one-edit"}
	j := editTestJob(t, editTestRequest(t, router, owner, http.MethodPost, path, body, 202))
	if ok, err := worker.ProcessOne(firstCtx); !ok || err != nil {
		t.Fatal(err)
	}
	row, _ := repo.GetJobByID(ctx, j.ID)
	if row.ExecutionPhase != "edit_polling" || row.ProviderJobID != "job_original" || row.Status != "running" {
		t.Fatalf("missing checkpoint: %+v", row)
	}
	expired := time.Now().Add(-time.Minute)
	row.LeaseExpiresAt = &expired
	if n, err := repo.ReconcileJobs(ctx); err != nil || n != 0 {
		t.Fatal("checkpoint lost on restart")
	}
	if ok, err := newWorker().ProcessOne(ctx); !ok || err != nil {
		t.Fatal(err)
	}
	if posts.Load() != 1 || gets.Load() != 2 || row.Status != "succeeded" || row.ResultAssetID == nil {
		t.Fatalf("posts=%d gets=%d status=%s", posts.Load(), gets.Load(), row.Status)
	}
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
	regional := input(sourceAsset, "edit-1")
	regional["region"] = images.EditRegion{Right: 5000, Bottom: 5000}
	editTestRequest(t, router, owner, http.MethodPost, path, regional, http.StatusConflict)
	regional["region"] = images.EditRegion{Right: 10001, Bottom: 5000}
	editTestRequest(t, router, owner, http.MethodPost, path, regional, http.StatusBadRequest)
	if len(repo.AllJobs()) != 1 {
		t.Fatal("replay or changed source created another job")
	}
	if processed, err := worker.ProcessOne(ctx); err != nil || !processed {
		t.Fatalf("process edit: %t, %v", processed, err)
	}
	if len(executor.calls) != 1 || !bytes.Equal(executor.calls[0].source, sourceBytes) ||
		!strings.HasPrefix(executor.calls[0].prompt, prompt+"\n\nBlend changes naturally") || strings.Contains(executor.calls[0].prompt, "selected pixels") ||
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

func TestReferenceCompositionHTTP(t *testing.T) {
	ctx := context.Background()
	owner := editTestUUID(t, "10000000-0000-0000-0000-000000000001")
	project := editTestUUID(t, "20000000-0000-0000-0000-000000000001")
	other := editTestUUID(t, "20000000-0000-0000-0000-000000000002")
	artifact := editTestUUID(t, "30000000-0000-0000-0000-000000000001")
	repo := images.NewMemoryRepository()
	repo.SetProjectOwner(project.String(), owner.String())
	repo.SetProjectOwner(other.String(), owner.String())
	repo.SetDocument(project.String(), artifact.String(), []byte(`{"revision":1,"elements":[]}`))
	store := images.NewFileStore(t.TempDir(), "/api/v1/assets/")
	svc := images.NewService(store, nil, repo)
	svc.SetProviderMode("mock")
	editor := &recordingImageEditor{result: createValidPNG(100, 100)}
	worker := images.NewJobWorker(svc, repo, editor, store, images.NewFileStagingStore(t.TempDir()), images.DefaultWorkerConfig())
	router := editTestRouter(svc)
	path := "/projects/" + project.String() + "/artifacts/" + artifact.String() + "/images/edit"
	solid := func(w, h int, c color.Color) string {
		im := image.NewRGBA(image.Rect(0, 0, w, h))
		draw.Draw(im, im.Bounds(), image.NewUniform(c), image.Point{}, draw.Src)
		var b bytes.Buffer
		png.Encode(&b, im)
		return editTestUpload(t, svc, owner, project, b.Bytes())
	}
	base := solid(100, 100, color.White)
	red, blue := color.RGBA{255, 0, 0, 255}, color.RGBA{0, 0, 255, 255}
	a, b := solid(20, 10, red), solid(10, 10, blue)
	foreign := editTestUpload(t, svc, owner, other, createValidPNG(12, 12))
	comp := &images.Composition{Mode: "references", AssetIDs: []string{a, foreign}}
	r := images.EditRegion{Right: 4000, Bottom: 4000, Composition: comp, Additional: []images.EditRegion{{Left: 6000, Top: 6000, Right: 10000, Bottom: 10000, Shape: "circle"}}}
	req := map[string]any{"sourceAssetId": base, "region": r, "idempotencyKey": "compose", "prompt": "apply references"}
	editTestRequest(t, router, owner, http.MethodPost, path, req, 404)
	comp.AssetIDs = []string{a}
	editTestRequest(t, router, owner, http.MethodPost, path, req, 400)
	comp.AssetIDs = []string{a, b}
	for _, old := range []string{"direct", "ai"} {
		comp.Mode = old
		editTestRequest(t, router, owner, http.MethodPost, path, req, 400)
	}
	comp.Mode = "references"
	run := func() []byte {
		j := editTestJob(t, editTestRequest(t, router, owner, http.MethodPost, path, req, 202))
		if ok, e := worker.ProcessOne(ctx); !ok || e != nil {
			t.Fatal(e)
		}
		done := editTestJob(t, editTestRequest(t, router, owner, http.MethodGet, "/jobs/"+j.ID, nil, 200))
		if done.ResultAssetID == nil {
			t.Fatalf("job failed %+v", done)
		}
		_, data, e := svc.GetAssetData(ctx, owner.String(), *done.ResultAssetID)
		if e != nil {
			t.Fatal(e)
		}
		return data
	}
	run()
	if len(editor.calls) != 1 {
		t.Fatal("expected one paid edit")
	}
	call := editor.calls[0]
	if len(call.references) != 2 || !strings.Contains(call.prompt, "input image 3 only for region 2") ||
		!strings.Contains(call.prompt, "Continue contours") || !strings.Contains(call.prompt, "reference subject's distinctive features") {
		t.Fatal("missing assignment")
	}
	for i, id := range []string{base, a, b} {
		_, data, e := svc.GetAssetData(ctx, owner.String(), id)
		if e != nil || !bytes.Equal(data, [][]byte{call.source, call.references[0], call.references[1]}[i]) {
			t.Fatalf("changed or reordered input %d", i)
		}
	}
	comp.AssetIDs = []string{b, a}
	editTestRequest(t, router, owner, http.MethodPost, path, req, 409)
	for _, numbers := range [][]int{{1, 1}, {0, 2}, {1, 3}, {2}} {
		comp.RegionNumbers = numbers
		editTestRequest(t, router, owner, http.MethodPost, path, req, 400)
	}
	req["idempotencyKey"] = "sparse"
	comp.AssetIDs = []string{a}
	comp.RegionNumbers = []int{2}
	run()
	if len(editor.calls) != 2 || len(editor.calls[1].references) != 1 ||
		!strings.Contains(editor.calls[1].prompt, "input image 2 only for region 2") ||
		strings.Contains(editor.calls[1].prompt, "only for region 1") {
		t.Fatal("incorrect reference assignment for a subset of regions")
	}
	comp.RegionNumbers = []int{1}
	editTestRequest(t, router, owner, http.MethodPost, path, req, 409)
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
