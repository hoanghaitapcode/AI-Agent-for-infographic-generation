package provider_test

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"infocraft.local/api/internal/images"
	"infocraft.local/api/internal/images/provider"
)

func TestGPTi2Adapter_MissingKey(t *testing.T) {
	adapter := provider.NewGPTi2Adapter(provider.Config{
		APIKey: "",
	})

	res, err := adapter.Submit(context.Background(), images.GenerateRequest{
		Prompt: "Một chú mèo dễ thương",
	})

	if !errors.Is(err, provider.ErrProviderConfigMissing) {
		t.Fatalf("expected ErrProviderConfigMissing, got %v", err)
	}
	if res.Status != "failed" {
		t.Errorf("expected status failed, got %s", res.Status)
	}
}

func TestGPTi2Adapter_SuccessB64JSON(t *testing.T) {
	fakeImageBytes := []byte("\x89PNG\r\n\x1a\nfake-gpti2-png-bytes")
	fakeB64 := base64.StdEncoding.EncodeToString(fakeImageBytes)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/images/generations" {
			if r.Header.Get("Authorization") != "Bearer sk-gpti2-test" {
				http.Error(w, `{"error":{"message":"Unauthorized","code":"invalid_api_key"}}`, http.StatusUnauthorized)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{
				"model": "gpt-image-2",
				"data": [{"b64_json": "` + fakeB64 + `"}],
				"price_vnd": 50
			}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	adapter := provider.NewGPTi2Adapter(provider.Config{
		APIKey:  "sk-gpti2-test",
		BaseURL: server.URL,
		Timeout: 5 * time.Second,
	})

	submitRes, err := adapter.Submit(context.Background(), images.GenerateRequest{
		Prompt:         "Quy trình sản xuất cà phê",
		IdempotencyKey: "test-idemp-1",
	})

	if err != nil {
		t.Fatalf("expected submit success, got: %v", err)
	}
	if submitRes.Status != "queued" {
		t.Errorf("expected status queued, got %s", submitRes.Status)
	}

	// Poll until goroutine finishes
	var pollRes images.GenerateResult
	for i := 0; i < 20; i++ {
		time.Sleep(50 * time.Millisecond)
		pollRes, err = adapter.Poll(context.Background(), submitRes.ProviderJobID)
		if err == nil && (pollRes.Status == "succeeded" || pollRes.Status == "failed") {
			break
		}
	}

	if pollRes.Status != "succeeded" {
		t.Fatalf("expected poll status succeeded, got %s (err: %s)", pollRes.Status, pollRes.Error)
	}
	if string(pollRes.ImageBytes) != string(fakeImageBytes) {
		t.Errorf("expected decoded image bytes to match %q, got %q", fakeImageBytes, pollRes.ImageBytes)
	}
}

func TestGPTi2Adapter_InsufficientBalance402(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusPaymentRequired)
		_, _ = w.Write([]byte(`{"error":{"message":"Số dư không đủ","code":"insufficient_balance"}}`))
	}))
	defer server.Close()

	adapter := provider.NewGPTi2Adapter(provider.Config{
		APIKey:  "sk-valid-key",
		BaseURL: server.URL,
		Timeout: 5 * time.Second,
	})

	submitRes, err := adapter.Submit(context.Background(), images.GenerateRequest{
		Prompt:         "Test balance",
		IdempotencyKey: "test-idemp-402",
	})
	if err != nil {
		t.Fatalf("expected submit to return queued, got %v", err)
	}

	var pollRes images.GenerateResult
	for i := 0; i < 20; i++ {
		time.Sleep(50 * time.Millisecond)
		pollRes, err = adapter.Poll(context.Background(), submitRes.ProviderJobID)
		if err == nil && pollRes.Status == "failed" {
			break
		}
	}

	if pollRes.Status != "failed" {
		t.Fatalf("expected status failed, got %s", pollRes.Status)
	}
}
