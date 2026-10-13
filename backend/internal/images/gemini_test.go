package images

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type mockRoundTripper func(req *http.Request) (*http.Response, error)

func (m mockRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	return m(req)
}

func TestGeminiEnhancer_MissingKey(t *testing.T) {
	enhancer := NewGeminiEnhancer(GeminiConfig{APIKey: ""})
	_, err := enhancer.Enhance(context.Background(), "test prompt")
	if err != ErrGeminiKeyMissing {
		t.Fatalf("expected ErrGeminiKeyMissing, got: %v", err)
	}
}

func TestGeminiEnhancer_EmptyPrompt(t *testing.T) {
	enhancer := NewGeminiEnhancer(GeminiConfig{APIKey: "dummy-key"})
	_, err := enhancer.Enhance(context.Background(), "   ")
	if err == nil || !strings.Contains(err.Error(), "trống") {
		t.Fatalf("expected error for empty prompt, got: %v", err)
	}
}

func TestGeminiEnhancer_Success(t *testing.T) {
	fakeResponseJSON := `{
		"candidates": [
			{
				"content": {
					"parts": [
						{
							"text": "A modern 2D flat vector illustration of science microscope"
						}
					]
				}
			}
		]
	}`

	mockClient := &http.Client{
		Transport: mockRoundTripper(func(req *http.Request) (*http.Response, error) {
			if !strings.Contains(req.URL.String(), "key=test-api-key") {
				t.Errorf("expected URL to have test-api-key, got: %s", req.URL.String())
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(bytes.NewBufferString(fakeResponseJSON)),
				Header:     make(http.Header),
			}, nil
		}),
	}

	enhancer := NewGeminiEnhancer(GeminiConfig{
		APIKey:     "test-api-key",
		Model:      "gemini-1.5-flash",
		HTTPClient: mockClient,
	})

	result, err := enhancer.Enhance(context.Background(), "vẽ kính hiển vi")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expected := "A modern 2D flat vector illustration of science microscope"
	if result != expected {
		t.Fatalf("expected %q, got %q", expected, result)
	}
}

func TestGeminiEnhancer_HTTPError(t *testing.T) {
	fakeErrorJSON := `{
		"error": {
			"code": 400,
			"message": "API key not valid. Please pass a valid API key."
		}
	}`

	mockClient := &http.Client{
		Transport: mockRoundTripper(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusBadRequest,
				Body:       io.NopCloser(bytes.NewBufferString(fakeErrorJSON)),
				Header:     make(http.Header),
			}, nil
		}),
	}

	enhancer := NewGeminiEnhancer(GeminiConfig{
		APIKey:     "invalid-key",
		HTTPClient: mockClient,
	})

	_, err := enhancer.Enhance(context.Background(), "prompt")
	if err == nil || !strings.Contains(err.Error(), "API key not valid") {
		t.Fatalf("expected API key error, got: %v", err)
	}
}

func TestGeminiEnhancer_FallbackOn503Or404(t *testing.T) {
	callCount := 0
	mockClient := &http.Client{
		Transport: mockRoundTripper(func(req *http.Request) (*http.Response, error) {
			callCount++
			if strings.Contains(req.URL.String(), "gemini-3.8-flash") {
				// Giả lập 503 cho model 3.8-flash
				return &http.Response{
					StatusCode: http.StatusServiceUnavailable,
					Body:       io.NopCloser(bytes.NewBufferString(`{"error":{"code":503,"message":"high demand"}}`)),
					Header:     make(http.Header),
				}, nil
			}
			// Model fallback thành công
			successJSON := `{"candidates":[{"content":{"parts":[{"text":"A vector icon of microscope"}]}}]}`
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(bytes.NewBufferString(successJSON)),
				Header:     make(http.Header),
			}, nil
		}),
	}

	enhancer := NewGeminiEnhancer(GeminiConfig{
		APIKey:     "valid-key",
		Model:      "gemini-3.8-flash",
		HTTPClient: mockClient,
	})

	result, err := enhancer.Enhance(context.Background(), "kính hiển vi")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if callCount != 2 {
		t.Fatalf("expected 2 calls (initial + fallback), got %d", callCount)
	}
	if result != "A vector icon of microscope" {
		t.Fatalf("expected fallback result, got %q", result)
	}
}

