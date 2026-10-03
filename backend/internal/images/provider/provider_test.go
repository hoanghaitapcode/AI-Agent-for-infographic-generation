package provider_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"infocraft.local/api/internal/images"
	"infocraft.local/api/internal/images/provider"
)

func TestOpenAIAdapter_SubmitMissingKey(t *testing.T) {
	adapter := provider.NewOpenAIAdapter(provider.Config{
		APIKey: "",
	})

	res, err := adapter.Submit(context.Background(), images.GenerateRequest{
		Prompt: "A cat illustration",
	})

	if !errors.Is(err, provider.ErrProviderConfigMissing) {
		t.Fatalf("expected ErrProviderConfigMissing, got %v", err)
	}
	if res.Status != "failed" {
		t.Errorf("expected status failed, got %s", res.Status)
	}
}

func TestOpenAIAdapter_SubmitSuccess(t *testing.T) {
	fakeImageBytes := []byte("\x89PNG\r\n\x1a\nfake-image-bytes")

	// Mock HTTP Server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/images/generations" {
			if r.Header.Get("Authorization") != "Bearer sk-testkey12345" {
				http.Error(w, `{"error":{"message":"Unauthorized"}}`, http.StatusUnauthorized)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{
				"created": 1700000000,
				"data": [{"url": "` + "http://" + r.Host + "/download/image.png" + `"}]
			}`))
			return
		}

		if r.URL.Path == "/download/image.png" {
			w.Header().Set("Content-Type", "image/png")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(fakeImageBytes)
			return
		}

		http.NotFound(w, r)
	}))
	defer server.Close()

	adapter := provider.NewOpenAIAdapter(provider.Config{
		APIKey:  "sk-testkey12345",
		BaseURL: server.URL,
		Model:   "dall-e-3",
		Size:    "1024x1024",
		Timeout: 5 * time.Second,
	})

	res, err := adapter.Submit(context.Background(), images.GenerateRequest{
		Prompt: "A beautiful mountain vector graphic",
	})

	if err != nil {
		t.Fatalf("expected success, got error: %v", err)
	}
	if res.Status != "succeeded" {
		t.Fatalf("expected status succeeded, got %s", res.Status)
	}
	if string(res.ImageBytes) != string(fakeImageBytes) {
		t.Errorf("expected image bytes to match downloaded content")
	}

	// Test Poll
	pollRes, err := adapter.Poll(context.Background(), res.ProviderJobID)
	if err != nil {
		t.Fatalf("poll failed: %v", err)
	}
	if pollRes.Status != "succeeded" {
		t.Errorf("expected poll status succeeded, got %s", pollRes.Status)
	}
}

func TestOpenAIAdapter_SubmitUnauthorized(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"message":"Invalid API key"}}`))
	}))
	defer server.Close()

	adapter := provider.NewOpenAIAdapter(provider.Config{
		APIKey:  "sk-invalidkey",
		BaseURL: server.URL,
	})

	_, err := adapter.Submit(context.Background(), images.GenerateRequest{
		Prompt: "Test prompt",
	})

	if !errors.Is(err, provider.ErrProviderUnauthorized) {
		t.Fatalf("expected ErrProviderUnauthorized, got %v", err)
	}
}

func TestOpenAIAdapter_SubmitRateLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"error":{"message":"Rate limit reached"}}`))
	}))
	defer server.Close()

	adapter := provider.NewOpenAIAdapter(provider.Config{
		APIKey:  "sk-validkey",
		BaseURL: server.URL,
	})

	_, err := adapter.Submit(context.Background(), images.GenerateRequest{
		Prompt: "Test prompt",
	})

	if !errors.Is(err, provider.ErrRateLimitExceeded) {
		t.Fatalf("expected ErrRateLimitExceeded, got %v", err)
	}
}
