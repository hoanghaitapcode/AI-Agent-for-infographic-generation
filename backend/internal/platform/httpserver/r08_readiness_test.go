package httpserver_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"infocraft.local/api/internal/platform/config"
	"infocraft.local/api/internal/platform/httpserver"
)

// fakeDBPinger is an injectable DBPinger for R08 tests.
type fakeDBPinger struct {
	err     error
	latency time.Duration
}

func (f *fakeDBPinger) Ping(ctx context.Context) error {
	if f.latency > 0 {
		select {
		case <-time.After(f.latency):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return f.err
}

// testRouterWithPinger builds a router with a custom pinger for readiness tests.
func testRouterWithPinger(pinger httpserver.DBPinger) http.Handler {
	cfg := config.DefaultRuntimeConfig()
	cfg.CORSAllowedOrigins = []string{"http://localhost:3000"}
	return httpserver.NewRouterWithPinger(nil, nil, cfg, httpserver.Adapters{}, pinger)
}

// R08-T01: nil pool → 503 / disconnected, exact safe envelope, no raw error
func TestR08_T01_NilPool(t *testing.T) {
	for _, path := range []string{"/api/readyz", "/readyz"} {
		t.Run(path, func(t *testing.T) {
			handler := testRouterWithPinger(nil)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))

			if rec.Code != http.StatusServiceUnavailable {
				t.Fatalf("expected 503, got %d", rec.Code)
			}
			var body map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("invalid JSON: %v", err)
			}
			if body["status"] != "unavailable" {
				t.Errorf("status want unavailable got %v", body["status"])
			}
			if body["service"] != "infocraft-api" {
				t.Errorf("service want infocraft-api got %v", body["service"])
			}
			if body["database"] != "disconnected" {
				t.Errorf("database want disconnected got %v", body["database"])
			}
			if body["errorCode"] != "database_unavailable" {
				t.Errorf("errorCode want database_unavailable got %v", body["errorCode"])
			}
			errField, ok := body["error"].(string)
			if !ok || errField == "" {
				t.Errorf("error field must be a non-empty safe string, got %v", body["error"])
			}
			for _, sentinel := range []string{"pool", "not initialized", "nil", "pq:", "pgx:", "postgres://"} {
				if strings.Contains(strings.ToLower(errField), sentinel) {
					t.Errorf("response.error leaks internal detail %q: %s", sentinel, errField)
				}
			}
		})
	}
}

// R08-T02: driver diagnostics must stay out of both the response and the log.
func TestR08_T02_SentinelAndDSNErrorSanitized(t *testing.T) {
	sentinels := []struct {
		name string
		err  string
	}{
		{"dsn", "postgres://user:secret@db.internal:5432/prod"},
		{"password", "FATAL:  password authentication failed for user \"postgres\""},
		{"dial", "dial tcp 10.0.0.1:5432: connect: connection refused"},
		{"sentinel", "infocraft: session store unavailable"},
	}

	for _, tc := range sentinels {
		t.Run(tc.name, func(t *testing.T) {
			pinger := &fakeDBPinger{err: errors.New(tc.err)}
			handler := testRouterWithPinger(pinger)
			// SetDefault also redirects the standard logger.
			defer log.SetOutput(log.Writer())
			defer log.SetFlags(log.Flags())
			defer slog.SetDefault(slog.Default())
			var logs bytes.Buffer
			slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))

			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequest("GET", "/api/readyz", nil))

			if rec.Code != http.StatusServiceUnavailable {
				t.Fatalf("expected 503, got %d", rec.Code)
			}

			var diagnostic map[string]any
			if err := json.Unmarshal(logs.Bytes(), &diagnostic); err != nil {
				t.Fatalf("invalid readiness diagnostic: %v", err)
			}
			requestID := rec.Header().Get("X-Request-Id")
			if requestID == "" || diagnostic["requestId"] != requestID || diagnostic["errorClass"] != "unhealthy" {
				t.Error("readiness diagnostic must correlate the failure class with the response request ID")
			}

			for _, forbidden := range []string{tc.err, "secret", "password", "postgres://", "FATAL"} {
				if strings.Contains(rec.Body.String(), forbidden) || strings.Contains(logs.String(), forbidden) {
					t.Fatal("database diagnostic leaked in the response or log")
				}
			}

			var envelope map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
				t.Fatalf("response is not valid JSON: %v", err)
			}
			if envelope["errorCode"] != "database_unavailable" {
				t.Errorf("errorCode want database_unavailable got %v", envelope["errorCode"])
			}
			if envelope["error"] != "Database is unavailable." {
				t.Errorf("error want 'Database is unavailable.' got %v", envelope["error"])
			}
		})
	}
}

// R08-T03: ping timeout via context cancellation → 503/unhealthy within bounded time
func TestR08_T03_PingTimeout(t *testing.T) {
	pinger := &fakeDBPinger{latency: 5 * time.Second}
	handler := testRouterWithPinger(pinger)

	req := httptest.NewRequest("GET", "/api/readyz", nil)
	ctx, cancel := context.WithTimeout(req.Context(), 50*time.Millisecond)
	defer cancel()
	req = req.WithContext(ctx)

	rec := httptest.NewRecorder()
	start := time.Now()
	handler.ServeHTTP(rec, req)
	elapsed := time.Since(start)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d body=%s", rec.Code, rec.Body.String())
	}
	if elapsed > 2*time.Second {
		t.Errorf("handler took too long: %v", elapsed)
	}

	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if body["database"] != "unhealthy" {
		t.Errorf("database want unhealthy got %v", body["database"])
	}
	if body["errorCode"] != "database_unavailable" {
		t.Errorf("errorCode want database_unavailable got %v", body["errorCode"])
	}
	if body["error"] != "Database is unavailable." {
		t.Errorf("error want 'Database is unavailable.' got %v", body["error"])
	}
}

// R08-T04: healthy ping returns 200/connected; liveness stays 200 regardless of DB state
func TestR08_T04_HealthyPingAndLivenessIndependence(t *testing.T) {
	for _, pingerErr := range []error{nil, errors.New("db is dead")} {
		var p httpserver.DBPinger
		if pingerErr != nil {
			p = &fakeDBPinger{err: pingerErr}
		}
		handler := testRouterWithPinger(p)
		for _, path := range []string{"/api/healthz", "/healthz"} {
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
			if rec.Code != http.StatusOK {
				t.Errorf("liveness %s: expected 200 got %d", path, rec.Code)
			}
		}
	}

	pinger := &fakeDBPinger{err: nil}
	handler := testRouterWithPinger(pinger)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest("GET", "/api/readyz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("healthy ping: expected 200 got %d body=%s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if body["status"] != "ready" {
		t.Errorf("status want ready got %v", body["status"])
	}
	if body["database"] != "connected" {
		t.Errorf("database want connected got %v", body["database"])
	}
	if _, hasErr := body["error"]; hasErr {
		t.Errorf("success response must not have error field, got: %v", body)
	}
}

// R08-T05: aliases, Cache-Control: no-store, and X-Request-Id correlation header
func TestR08_T05_AliasesCorrelationNoStore(t *testing.T) {
	for _, path := range []string{"/api/readyz", "/readyz"} {
		t.Run(path, func(t *testing.T) {
			handler := testRouterWithPinger(nil)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))

			if rec.Code != http.StatusServiceUnavailable {
				t.Fatalf("expected 503, got %d", rec.Code)
			}
			cc := rec.Header().Get("Cache-Control")
			if cc != "no-store" {
				t.Errorf("Cache-Control want no-store got %q", cc)
			}
			ct := rec.Header().Get("Content-Type")
			if !strings.HasPrefix(ct, "application/json") {
				t.Errorf("Content-Type want application/json..., got %q", ct)
			}
			xrid := rec.Header().Get("X-Request-Id")
			if xrid == "" {
				t.Errorf("X-Request-Id correlation header missing")
			}
		})
	}

	for _, path := range []string{"/api/healthz", "/healthz"} {
		t.Run(path, func(t *testing.T) {
			handler := testRouterWithPinger(nil)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d", rec.Code)
			}
			cc := rec.Header().Get("Cache-Control")
			if cc != "no-store" {
				t.Errorf("liveness Cache-Control want no-store got %q", cc)
			}
		})
	}
}
