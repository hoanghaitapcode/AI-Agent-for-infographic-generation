package images_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"syscall"
	"testing"

	"github.com/go-chi/chi/v5"
	"infocraft.local/api/internal/images"
	"infocraft.local/api/internal/images/provider"
)

func checkGenerateError(t *testing.T, svc *images.Service, status int, code, message string) {
	t.Helper()
	r := chi.NewRouter()
	r.Post("/projects/{id}/images/generate", images.NewHandler(svc).GenerateImageHandler)
	req := httptest.NewRequest(http.MethodPost, "/projects/11111111-1111-1111-1111-111111111111/images/generate",
		strings.NewReader(`{"targetId":"img-target","baseRevision":1,"prompt":"test","idempotencyKey":"request-1"}`))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	var body struct {
		Error struct{ Code, Message string }
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if rec.Code != status || body.Error.Code != code || body.Error.Message != message {
		t.Fatalf("got %d %s, want %d %s: %s", rec.Code, rec.Body, status, code, message)
	}
}

func TestGenerateReservationErrors(t *testing.T) {
	for _, tc := range []struct {
		name          string
		cause         error
		status        int
		code, message string
	}{
		{"refused", syscall.ECONNREFUSED, 503, "dependency_unavailable", "Underlying service unavailable."},
		{"capacity", images.ErrDependencyUnavailable, 503, "dependency_unavailable", "Underlying service unavailable."},
		{"invalid key", images.ErrInvalidIdempotencyKey, 400, "invalid_request", "Invalid idempotencyKey."},
		{"reused key", images.ErrIdempotencyConflict, 409, "idempotency_conflict", "Idempotency key reused with different payload."},
		{"other number", errors.New("invalid row 503"), 500, "internal_error", "Unable to complete the request."},
		{"unrelated error", errors.New("invalid idempotency key index 503 unavailable"), 500, "internal_error", "Unable to complete the request."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &failingDBRepo{
				MemoryRepository: images.NewMemoryRepository(),
				failPhase:        "reserve",
				errToReturn:      fmt.Errorf("reservation: %w", tc.cause),
			}
			adapter := &countingSubmitAdapter{}
			checkGenerateError(t, images.NewService(nil, adapter, repo), tc.status, tc.code, tc.message)
			if adapter.Count() != 0 {
				t.Fatal("failed reservation reached provider")
			}
		})
	}
}

type generateTransport func(*http.Request) (*http.Response, error)

func (f generateTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestGenerateProviderUnavailable(t *testing.T) {
	t.Run("classified", func(t *testing.T) {
		adapter := &countingSubmitAdapter{failSubmit: &images.ClassifiedError{Code: "provider_unavailable", Message: "busy"}}
		checkGenerateError(t, images.NewService(nil, adapter, nil), 503, "dependency_unavailable", "Underlying service unavailable.")
	})
	for _, tc := range []struct {
		name, failingMethod string
		networkErr          error
	}{
		{"connection refused", http.MethodPost, syscall.ECONNREFUSED},
		{"submit 503", http.MethodPost, nil},
		{"download 503", http.MethodGet, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			transport := generateTransport(func(r *http.Request) (*http.Response, error) {
				if tc.networkErr != nil {
					return nil, tc.networkErr
				}
				if r.Method == tc.failingMethod {
					return &http.Response{StatusCode: 503, Body: http.NoBody}, nil
				}
				body := strings.NewReader(`{"data":[{"url":"https://example.invalid/result.png"}]}`)
				return &http.Response{StatusCode: 200, Body: io.NopCloser(body)}, nil
			})
			adapter := provider.NewOpenAIAdapter(provider.Config{
				APIKey: "fake", BaseURL: "https://example.invalid", HTTPClient: &http.Client{Transport: transport},
			})
			checkGenerateError(t, images.NewService(nil, adapter, nil), 503, "dependency_unavailable", "Underlying service unavailable.")
		})
	}
}

func TestGenerateInvalidKeyError(t *testing.T) {
	svc, _, _ := setupR03TestService(t)
	_, err := svc.GenerateImage(t.Context(), "owner", "project", "target", 1, "prompt", "   ")
	if !errors.Is(err, images.ErrInvalidIdempotencyKey) {
		t.Fatalf("expected invalid key, got %v", err)
	}
}
