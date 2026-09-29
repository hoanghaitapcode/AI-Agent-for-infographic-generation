package gpti2_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"infocraft.local/api/internal/images"
	"infocraft.local/api/internal/images/gpti2"
)

func TestGPTi2Adapter_SubmitAsyncAndPoll(t *testing.T) {
	dummyBase64 := base64.StdEncoding.EncodeToString([]byte("fake-async-image-bytes"))

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/images/jobs" && r.Method == http.MethodPost {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusAccepted)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":     "job_async_100",
				"status": "queued",
			})
			return
		}

		if r.URL.Path == "/v1/images/jobs/job_async_100" && r.Method == http.MethodGet {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":     "job_async_100",
				"status": "succeeded",
				"data": []map[string]string{
					{"b64_json": dummyBase64},
				},
			})
			return
		}

		http.Error(w, "not found", http.StatusNotFound)
	}))
	defer ts.Close()

	adapter := gpti2.NewAdapter("test-key-123", ts.URL+"/v1")

	// 1. Submit -> returns pending with ProviderJobID
	resSubmit, err := adapter.Submit(context.Background(), images.GenerateRequest{
		Prompt: "phong cảnh núi sương mù",
	})
	if err != nil {
		t.Fatalf("Submit failed: %v", err)
	}
	if resSubmit.Status != "pending" {
		t.Errorf("expected status 'pending', got '%s'", resSubmit.Status)
	}
	if resSubmit.ProviderJobID != "job_async_100" {
		t.Errorf("expected job ID 'job_async_100', got '%s'", resSubmit.ProviderJobID)
	}

	// 2. Poll -> returns done with ImageBytes
	resPoll, err := adapter.Poll(context.Background(), resSubmit.ProviderJobID)
	if err != nil {
		t.Fatalf("Poll failed: %v", err)
	}
	if resPoll.Status != "done" {
		t.Errorf("expected status 'done', got '%s'", resPoll.Status)
	}
	if string(resPoll.ImageBytes) != "fake-async-image-bytes" {
		t.Errorf("expected image bytes 'fake-async-image-bytes', got '%s'", string(resPoll.ImageBytes))
	}
}

func TestGPTi2Adapter_MissingAPIKey(t *testing.T) {
	adapter := gpti2.NewAdapter("", "")
	res, err := adapter.Submit(context.Background(), images.GenerateRequest{
		Prompt: "test prompt",
	})

	if err != nil {
		t.Fatalf("Submit returned unexpected Go error: %v", err)
	}
	if res.Status != "failed" {
		t.Errorf("expected status 'failed', got '%s'", res.Status)
	}
	if res.Error == "" {
		t.Errorf("expected error message when API key is missing")
	}
}
