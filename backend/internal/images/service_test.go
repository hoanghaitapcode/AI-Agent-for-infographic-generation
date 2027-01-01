package images_test

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"infocraft.local/api/internal/images"
	"infocraft.local/api/internal/images/mock"
)

func createValidPNG(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.RGBA{R: 255, G: 0, B: 0, A: 255})
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func setupTestService(t *testing.T) (*images.Service, string) {
	t.Helper()
	tmpDir := t.TempDir()
	store := images.NewFileStore(tmpDir, "/api/v1/assets/")
	mockAdapter := mock.NewMockAdapter("../../testdata/placeholder.png")
	svc := images.NewService(store, mockAdapter, nil)
	return svc, tmpDir
}

const (
	testProjUUID = "11111111-1111-1111-1111-111111111111"
)

var (
	pngBytes = createValidPNG(1, 1)
)

func TestService_UploadAndGetAsset(t *testing.T) {
	svc, _ := setupTestService(t)
	ctx := context.Background()

	prompt := "Test image prompt"

	asset, url, err := svc.UploadAsset(ctx, "", testProjUUID, pngBytes, "image/png", &prompt)
	if err != nil {
		t.Fatalf("UploadAsset failed: %v", err)
	}

	if len(asset.ID) != 36 {
		t.Errorf("expected 36-character UUID for asset ID, got '%s'", asset.ID)
	}
	if url == "" {
		t.Errorf("expected non-empty asset URL")
	}
	if asset.ProjectID != testProjUUID {
		t.Errorf("expected project ID '%s', got '%s'", testProjUUID, asset.ProjectID)
	}

	fetchedAsset, fetchedData, err := svc.GetAssetData(ctx, "", asset.ID)
	if err != nil {
		t.Fatalf("GetAssetData failed: %v", err)
	}

	if fetchedAsset.ID != asset.ID {
		t.Errorf("expected asset ID '%s', got '%s'", asset.ID, fetchedAsset.ID)
	}
	if string(fetchedData) != string(pngBytes) {
		t.Errorf("expected fetched data to match uploaded content")
	}
}

func TestService_UploadValidation(t *testing.T) {
	svc, _ := setupTestService(t)
	ctx := context.Background()

	// 1. Invalid MIME type (text/plain) -> ErrInvalidMediaType
	_, _, errInvalidMime := svc.UploadAsset(ctx, "", testProjUUID, []byte("plain text file content"), "text/plain", nil)
	if errInvalidMime == nil {
		t.Errorf("expected error for text/plain upload")
	}

	// 2. Oversized file (>10 MiB) -> ErrFileTooLarge
	hugeBytes := make([]byte, 10*1024*1024+1)
	copy(hugeBytes, pngBytes)
	_, _, errOversized := svc.UploadAsset(ctx, "", testProjUUID, hugeBytes, "image/png", nil)
	if errOversized == nil {
		t.Errorf("expected error for >10 MiB upload")
	}
}

func TestService_GenerateImageAndPollJob(t *testing.T) {
	svc, _ := setupTestService(t)
	ctx := context.Background()

	targetID := "element-title-img"
	baseRevision := int64(1)
	prompt := "Generate a flowchart icon"
	idempKey := "11111111-2222-3333-4444-555555555555"

	// 1. Generate image (submit job)
	job, err := svc.GenerateImage(ctx, "", testProjUUID, targetID, baseRevision, prompt, idempKey)
	if err != nil {
		t.Fatalf("GenerateImage failed: %v", err)
	}

	if job.Status != "queued" && job.Status != "running" {
		t.Errorf("expected initial status 'queued' or 'running', got '%s'", job.Status)
	}
	if len(job.ID) != 36 {
		t.Errorf("expected 36-character UUID for job ID, got '%s'", job.ID)
	}

	// Idempotency test: submitting again with same key returns same job
	jobAgain, err := svc.GenerateImage(ctx, "", testProjUUID, targetID, baseRevision, prompt, idempKey)
	if err != nil {
		t.Fatalf("GenerateImage again failed: %v", err)
	}
	if jobAgain.ID != job.ID {
		t.Errorf("idempotency check failed: expected job ID '%s', got '%s'", job.ID, jobAgain.ID)
	}

	// 2. Poll job status (should transition from queued to succeeded via MockAdapter)
	polledJob, assetURL, err := svc.GetJobStatus(ctx, "", job.ID)
	if err != nil {
		t.Fatalf("GetJobStatus failed: %v", err)
	}

	if polledJob.Status != "succeeded" {
		t.Errorf("expected polled status 'succeeded', got '%s'", polledJob.Status)
	}
	if polledJob.ResultAssetID == nil || *polledJob.ResultAssetID == "" {
		t.Errorf("expected resultAssetId to be populated")
	}
	if assetURL == "" {
		t.Errorf("expected assetUrl to be populated")
	}
}

func TestService_IdempotencyConflict(t *testing.T) {
	svc, _ := setupTestService(t)
	ctx := context.Background()

	idempKey := "22222222-3333-4444-5555-666666666666"

	// Initial request
	job1, err := svc.GenerateImage(ctx, "", testProjUUID, "target-1", 1, "prompt 1", idempKey)
	if err != nil {
		t.Fatalf("initial GenerateImage failed: %v", err)
	}

	// Identical request -> returns same job
	job2, err := svc.GenerateImage(ctx, "", testProjUUID, "target-1", 1, "prompt 1", idempKey)
	if err != nil {
		t.Fatalf("identical GenerateImage failed: %v", err)
	}
	if job1.ID != job2.ID {
		t.Errorf("expected same job ID %s, got %s", job1.ID, job2.ID)
	}

	// Request with different targetId -> ErrIdempotencyConflict
	_, errConflictTarget := svc.GenerateImage(ctx, "", testProjUUID, "target-2", 1, "prompt 1", idempKey)
	if errConflictTarget != images.ErrIdempotencyConflict {
		t.Errorf("expected ErrIdempotencyConflict for targetId mismatch, got %v", errConflictTarget)
	}

	// Request with different baseRevision -> ErrIdempotencyConflict
	_, errConflictRev := svc.GenerateImage(ctx, "", testProjUUID, "target-1", 2, "prompt 1", idempKey)
	if errConflictRev != images.ErrIdempotencyConflict {
		t.Errorf("expected ErrIdempotencyConflict for baseRevision mismatch, got %v", errConflictRev)
	}
}

func TestHTTPHandlers(t *testing.T) {
	svc, _ := setupTestService(t)
	handler := images.NewHandler(svc)

	r := chi.NewRouter()
	r.Post("/api/v1/assets/upload", handler.UploadAssetHandler)
	r.Get("/api/v1/assets/{id}", handler.GetAssetHandler)
	r.Post("/api/v1/projects/{id}/images/generate", handler.GenerateImageHandler)
	r.Get("/api/v1/jobs/{jobId}", handler.GetJobHandler)

	// Test UploadAsset multipart POST
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	part, err := writer.CreateFormFile("file", "test.png")
	if err != nil {
		t.Fatalf("CreateFormFile failed: %v", err)
	}
	_, _ = part.Write(pngBytes)
	_ = writer.WriteField("projectId", testProjUUID)
	_ = writer.Close()

	reqUpload := httptest.NewRequest("POST", "/api/v1/assets/upload", body)
	reqUpload.Header.Set("Content-Type", writer.FormDataContentType())
	recUpload := httptest.NewRecorder()
	r.ServeHTTP(recUpload, reqUpload)

	if recUpload.Code != http.StatusCreated {
		t.Fatalf("expected status 201 Created, got %d: %s", recUpload.Code, recUpload.Body.String())
	}

	var uploadResp map[string]any
	if err := json.Unmarshal(recUpload.Body.Bytes(), &uploadResp); err != nil {
		t.Fatalf("failed to decode upload response: %v", err)
	}
	assetID, ok := uploadResp["assetId"].(string)
	if !ok || len(assetID) != 36 {
		t.Fatalf("expected valid 36-char UUID assetId in upload response, got %v", uploadResp["assetId"])
	}

	// Test GET asset
	reqGet := httptest.NewRequest("GET", "/api/v1/assets/"+assetID, nil)
	recGet := httptest.NewRecorder()
	r.ServeHTTP(recGet, reqGet)

	if recGet.Code != http.StatusOK {
		t.Fatalf("expected status 200 OK, got %d: %s", recGet.Code, recGet.Body.String())
	}
	if recGet.Body.String() != string(pngBytes) {
		t.Errorf("expected asset body to match pngBytes")
	}

	// Test Generate Image
	genBody := []byte(`{"targetId":"elem-1","baseRevision":1,"prompt":"make an illustration","idempotencyKey":"11111111-2222-3333-4444-555555555555"}`)
	reqGen := httptest.NewRequest("POST", "/api/v1/projects/"+testProjUUID+"/images/generate", bytes.NewReader(genBody))
	reqGen.Header.Set("Content-Type", "application/json")
	recGen := httptest.NewRecorder()
	r.ServeHTTP(recGen, reqGen)

	if recGen.Code != http.StatusAccepted {
		t.Fatalf("expected status 202 Accepted, got %d: %s", recGen.Code, recGen.Body.String())
	}

	var genResp map[string]any
	_ = json.Unmarshal(recGen.Body.Bytes(), &genResp)
	jobID, ok := genResp["jobId"].(string)
	if !ok || len(jobID) != 36 {
		t.Fatalf("expected valid 36-char UUID jobId, got %v", genResp["jobId"])
	}

	// Test Generate Image Idempotency Conflict HTTP 409
	conflictGenBody := []byte(`{"targetId":"elem-2-different","baseRevision":1,"prompt":"make an illustration","idempotencyKey":"11111111-2222-3333-4444-555555555555"}`)
	reqGenConflict := httptest.NewRequest("POST", "/api/v1/projects/"+testProjUUID+"/images/generate", bytes.NewReader(conflictGenBody))
	reqGenConflict.Header.Set("Content-Type", "application/json")
	recGenConflict := httptest.NewRecorder()
	r.ServeHTTP(recGenConflict, reqGenConflict)

	if recGenConflict.Code != http.StatusConflict {
		t.Fatalf("expected status 409 Conflict, got %d: %s", recGenConflict.Code, recGenConflict.Body.String())
	}

	// Test Poll Job
	reqJob := httptest.NewRequest("GET", "/api/v1/jobs/"+jobID, nil)
	recJob := httptest.NewRecorder()
	r.ServeHTTP(recJob, reqJob)

	if recJob.Code != http.StatusOK {
		t.Fatalf("expected status 200 OK for job poll, got %d: %s", recJob.Code, recJob.Body.String())
	}

	var jobResp map[string]any
	_ = json.Unmarshal(recJob.Body.Bytes(), &jobResp)
	for _, field := range []string{"jobId", "projectId", "artifactId", "targetId", "baseRevision", "idempotencyKey", "providerMode"} {
		if genResp[field] == nil || genResp[field] != jobResp[field] {
			t.Errorf("inconsistent %s on submit and poll", field)
		}
	}
	if _, ok := genResp["providerJobId"]; !ok || jobResp["providerJobId"] != nil || genResp["executionPhase"] != nil || jobResp["executionPhase"] == nil {
		t.Error("submit and status fields leaked across endpoints")
	}
	if jobResp["status"] != "succeeded" {
		t.Errorf("expected job status 'succeeded', got '%v'", jobResp["status"])
	}
}
