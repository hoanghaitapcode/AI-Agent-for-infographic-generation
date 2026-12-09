package httpserver

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"infocraft.local/api/internal/images"
	"infocraft.local/api/internal/platform/config"
)

func TestPersonalGPTi2AmbiguousOutcomeDoesNotFallback(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/v1/images/generations" || r.Header.Get("Authorization") != "Bearer fake-personal-key" {
			t.Error("wrong operation or credential")
		}
		w.WriteHeader(http.StatusGatewayTimeout)
		_, _ = w.Write([]byte(`{"error":{"message":"fake-personal-key: use jobs endpoint"}}`))
	}))
	defer srv.Close()

	execute := privateGPTi2Executor(config.RuntimeConfig{GPTI2BaseURL: srv.URL + "/v1"})
	_, err := execute(context.Background(), "fake-personal-key", images.GenerateRequest{Prompt: "test brief"}, "request-1")
	var classified *images.ClassifiedError
	if !errors.As(err, &classified) || classified.Code != "provider_outcome_unknown" || strings.Contains(err.Error(), "fake-personal-key") {
		t.Fatalf("unexpected classification: %v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("requests=%d", calls.Load())
	}
}
