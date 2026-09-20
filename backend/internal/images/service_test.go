package images_test

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"infocraft.local/api/internal/images"
	"infocraft.local/api/internal/images/mock"
)

func setupTestService(t *testing.T) (*images.Service, string) {
	t.Helper()
	tmpDir := t.TempDir()
	store := images.NewFileStore(tmpDir, "/api/v1/assets/")
	mockAdapter := mock.NewMockAdapter("../../testdata/placeholder.png")
	svc := images.NewService(store, mockAdapter, nil)
	return svc, tmpDir
}

func TestService_UploadAndGetAsset(t *testing.T) {
	svc, _ := setupTestService(t)
	ctx := context.Background()

	data := []byte("test-image-content-12345")
	projectID := "proj-01"
	prompt := "Test image prompt"

	asset, url, err := svc.UploadAsset(ctx, data, "image/png", &projectID, &prompt)
	if err != nil {
		t.Fatalf("UploadAsset failed: %v", err)
	}

	if asset.ID == "" {
		t.Errorf("expected non-empty asset ID")
	}
	if url == "" {
		t.Errorf("expected non-empty asset URL")
	}

	fetchedAsset, fetchedData, err := svc.GetAssetData(ctx, asset.ID)
	if err != nil {
		t.Fatalf("GetAssetData failed: %v", err)
	}

	if fetchedAsset.ID != asset.ID {
		t.Errorf("expected asset ID '%s', got '%s'", asset.ID, fetchedAsset.ID)
	}
	if string(fetchedData) != string(data) {
		t.Errorf("expected fetched data to match uploaded content")
	}
}

func TestService_GenerateImageAndPollJob(t *testing.T) {
	svc, _ := setupTestService(t)
	ctx := context.Background()

	projectID := "proj-01"
	targetElementID := "element-title-img"
	prompt := "Generate a flowchart icon"
	idempKey := "idemp-test-999"

	// 1. Generate image (submit job)
	job, err := svc.GenerateImage(ctx, projectID, targetElementID, prompt, idempKey)
	if err != nil {
		t.Fatalf("GenerateImage failed: %v", err)
	}

	if job.Status != "pending" {
		t.Errorf("expected initial status 'pending', got '%s'", job.Status)
	}

	// Idempotency test: submitting again with same key returns same job
	jobAgain, err := svc.GenerateImage(ctx, projectID, targetElementID, prompt, idempKey)
	if err != nil {
		t.Fatalf("GenerateImage again failed: %v", err)
	}
	if jobAgain.ID != job.ID {
		t.Errorf("idempotency check failed: expected job ID '%s', got '%s'", job.ID, jobAgain.ID)
	}

	// 2. Poll job status (should transition from pending to done via MockAdapter)
	polledJob, assetURL, err := svc.GetJobStatus(ctx, job.ID)
	if err != nil {
		t.Fatalf("GetJobStatus failed: %v", err)
	}

	if polledJob.Status != "done" {
		t.Errorf("expected polled status 'done', got '%s'", polledJob.Status)
	}
	if polledJob.ResultAssetID == nil || *polledJob.ResultAssetID == "" {
		t.Errorf("expected resultAssetId to be populated")
	}
	if assetURL == "" {
		t.Errorf("expected assetUrl to be populated")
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
	_, _ = part.Write([]byte("dummy-png-bytes"))
	_ = writer.WriteField("project_id", "p1")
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
	if !ok || assetID == "" {
		t.Fatalf("expected valid assetId in upload response")
	}

	// Test GET asset
	reqGet := httptest.NewRequest("GET", "/api/v1/assets/"+assetID, nil)
	recGet := httptest.NewRecorder()
	r.ServeHTTP(recGet, reqGet)

	if recGet.Code != http.StatusOK {
		t.Fatalf("expected status 200 OK, got %d: %s", recGet.Code, recGet.Body.String())
	}
	if recGet.Body.String() != "dummy-png-bytes" {
		t.Errorf("expected asset body 'dummy-png-bytes', got '%s'", recGet.Body.String())
	}

	// Test Generate Image
	genBody := []byte(`{"targetElementId":"elem-1","prompt":"make an illustration","idempotencyKey":"test-key-http"}`)
	reqGen := httptest.NewRequest("POST", "/api/v1/projects/p1/images/generate", bytes.NewReader(genBody))
	reqGen.Header.Set("Content-Type", "application/json")
	recGen := httptest.NewRecorder()
	r.ServeHTTP(recGen, reqGen)

	if recGen.Code != http.StatusAccepted {
		t.Fatalf("expected status 202 Accepted, got %d: %s", recGen.Code, recGen.Body.String())
	}

	var genResp map[string]any
	_ = json.Unmarshal(recGen.Body.Bytes(), &genResp)
	jobID := genResp["jobId"].(string)

	// Test Poll Job
	reqJob := httptest.NewRequest("GET", "/api/v1/jobs/"+jobID, nil)
	recJob := httptest.NewRecorder()
	r.ServeHTTP(recJob, reqJob)

	if recJob.Code != http.StatusOK {
		t.Fatalf("expected status 200 OK for job poll, got %d: %s", recJob.Code, recJob.Body.String())
	}

	var jobResp map[string]any
	_ = json.Unmarshal(recJob.Body.Bytes(), &jobResp)
	if jobResp["status"] != "done" {
		t.Errorf("expected job status 'done', got '%v'", jobResp["status"])
	}
}
