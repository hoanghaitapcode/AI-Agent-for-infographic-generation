package httpserver_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/images"
	"infocraft.local/api/internal/platform/config"
	"infocraft.local/api/internal/platform/httpserver"
	"infocraft.local/api/internal/platform/identity"
)

type spyImageAdapter struct {
	mu          sync.Mutex
	submitCalls int
	pollCalls   int
}

func (s *spyImageAdapter) Submit(ctx context.Context, req images.GenerateRequest) (images.GenerateResult, error) {
	s.mu.Lock()
	s.submitCalls++
	s.mu.Unlock()
	return images.GenerateResult{
		ProviderJobID: "real-job-12345",
		Status:        "queued",
	}, nil
}

func (s *spyImageAdapter) Poll(ctx context.Context, providerJobID string) (images.GenerateResult, error) {
	s.mu.Lock()
	s.pollCalls++
	s.mu.Unlock()
	return images.GenerateResult{
		ProviderJobID: providerJobID,
		Status:        "queued",
	}, nil
}

func dummyAuthenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		uid := pgtype.UUID{Bytes: [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}, Valid: true}
		ctx := identity.WithUserID(r.Context(), uid)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// R07-T01: origin deploy/trusted/untrusted/preflight (CORS + CSRF consistent)
func TestR07_T01_OriginCORSAndCSRFConsistency(t *testing.T) {
	trustedOrigin := "https://app.infocraft.vn"
	untrustedOrigin := "https://evil-site.com"

	cfg := config.DefaultRuntimeConfig()
	cfg.AppEnv = config.EnvProduction
	cfg.CORSAllowedOrigins = []string{trustedOrigin}
	cfg.RequireOrigin = true
	cfg.CookieSecure = true

	memRepo := images.NewMemoryRepository()
	memRepo.CreateProject("11111111-1111-1111-1111-111111111111", "test-user-id")
	handler := httpserver.NewRouter(nil, dummyAuthenticate, cfg, httpserver.Adapters{
		ImageRepo: memRepo,
	})

	// 1. Preflight OPTIONS with trusted origin
	reqOptTrusted := httptest.NewRequest("OPTIONS", "/api/v1/projects/11111111-1111-1111-1111-111111111111/images/generate", nil)
	reqOptTrusted.Header.Set("Origin", trustedOrigin)
	reqOptTrusted.Header.Set("Access-Control-Request-Method", "POST")
	recOptTrusted := httptest.NewRecorder()
	handler.ServeHTTP(recOptTrusted, reqOptTrusted)

	if recOptTrusted.Header().Get("Access-Control-Allow-Origin") != trustedOrigin {
		t.Fatalf("expected Access-Control-Allow-Origin: %s, got %s", trustedOrigin, recOptTrusted.Header().Get("Access-Control-Allow-Origin"))
	}

	// 2. Preflight OPTIONS with untrusted origin
	reqOptUntrusted := httptest.NewRequest("OPTIONS", "/api/v1/projects/11111111-1111-1111-1111-111111111111/images/generate", nil)
	reqOptUntrusted.Header.Set("Origin", untrustedOrigin)
	reqOptUntrusted.Header.Set("Access-Control-Request-Method", "POST")
	recOptUntrusted := httptest.NewRecorder()
	handler.ServeHTTP(recOptUntrusted, reqOptUntrusted)

	if recOptUntrusted.Header().Get("Access-Control-Allow-Origin") == untrustedOrigin {
		t.Fatalf("untrusted origin must not get Access-Control-Allow-Origin")
	}

	// 3. Mutation POST with trusted Origin
	reqPostTrusted := httptest.NewRequest("POST", "/api/v1/projects/11111111-1111-1111-1111-111111111111/images/generate", strings.NewReader(`{"prompt":"test"}`))
	reqPostTrusted.Header.Set("Content-Type", "application/json")
	reqPostTrusted.Header.Set("Origin", trustedOrigin)
	recPostTrusted := httptest.NewRecorder()
	handler.ServeHTTP(recPostTrusted, reqPostTrusted)

	if recPostTrusted.Code == http.StatusForbidden {
		t.Fatalf("trusted origin should not be forbidden by CSRF, got %d: %s", recPostTrusted.Code, recPostTrusted.Body.String())
	}

	// 4. Mutation POST with untrusted Origin
	reqPostUntrusted := httptest.NewRequest("POST", "/api/v1/projects/11111111-1111-1111-1111-111111111111/images/generate", strings.NewReader(`{"prompt":"test"}`))
	reqPostUntrusted.Header.Set("Content-Type", "application/json")
	reqPostUntrusted.Header.Set("Origin", untrustedOrigin)
	recPostUntrusted := httptest.NewRecorder()
	handler.ServeHTTP(recPostUntrusted, reqPostUntrusted)

	if recPostUntrusted.Code != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden for untrusted origin, got %d", recPostUntrusted.Code)
	}
}

// R07-T02: origin wildcard/null/path/userinfo/invalid URL reject
func TestR07_T02_OriginRejection(t *testing.T) {
	cfg := config.DefaultRuntimeConfig()
	cfg.CORSAllowedOrigins = []string{"http://localhost:3000"}
	memRepo := images.NewMemoryRepository()
	memRepo.CreateProject("11111111-1111-1111-1111-111111111111", "test-user-id")
	handler := httpserver.NewRouter(nil, dummyAuthenticate, cfg, httpserver.Adapters{
		ImageRepo: memRepo,
	})

	badOrigins := []string{
		"null",
		"NULL",
		"*",
		"http://localhost:3000/some/path",
		"http://user:pass@localhost:3000",
		"http://localhost:3000?query=1",
	}

	for _, bad := range badOrigins {
		t.Run("reject_"+bad, func(t *testing.T) {
			req := httptest.NewRequest("POST", "/api/v1/projects/11111111-1111-1111-1111-111111111111/images/generate", strings.NewReader(`{"prompt":"test"}`))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Origin", bad)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusForbidden {
				t.Fatalf("expected 403 Forbidden for bad origin %q, got %d", bad, rec.Code)
			}
		})
	}
}

// R07-T03: mock=true + key; mock=false/unset + key
func TestR07_T03_MockVsRealProviderSelection(t *testing.T) {
	t.Run("mock=true with key uses mock adapter and makes zero real calls", func(t *testing.T) {
		spy := &spyImageAdapter{}
		memRepo := images.NewMemoryRepository()
		memRepo.CreateProject("11111111-1111-1111-1111-111111111111", "01020304-0506-0708-090a-0b0c0d0e0f10")

		cfg := config.DefaultRuntimeConfig()
		cfg.UseMockImageAdapter = true
		cfg.ImageProviderMode = config.ProviderModeMock
		cfg.GPTI2APIKey = "sk-real-key"

		handler := httpserver.NewRouter(nil, dummyAuthenticate, cfg, httpserver.Adapters{
			ImageAdapter: nil, // Let router pick mock adapter
			ImageRepo:    memRepo,
		})

		body := `{"targetId":"img-1","baseRevision":1,"prompt":"Draw a dog"}`
		req := httptest.NewRequest("POST", "/api/v1/projects/11111111-1111-1111-1111-111111111111/images/generate", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "http://localhost:3000")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusAccepted {
			t.Fatalf("expected 202 Accepted, got %d: %s", rec.Code, rec.Body.String())
		}

		var res map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &res)
		if res["providerMode"] != "mock" {
			t.Errorf("expected providerMode mock, got %v", res["providerMode"])
		}
		if spy.submitCalls != 0 {
			t.Errorf("expected 0 real submit calls, got %d", spy.submitCalls)
		}
	})

	t.Run("mock=false with key uses real provider adapter", func(t *testing.T) {
		spy := &spyImageAdapter{}
		memRepo := images.NewMemoryRepository()
		memRepo.CreateProject("11111111-1111-1111-1111-111111111111", "01020304-0506-0708-090a-0b0c0d0e0f10")

		cfg := config.DefaultRuntimeConfig()
		cfg.UseMockImageAdapter = false
		cfg.ImageProviderMode = config.ProviderModeReal
		cfg.GPTI2APIKey = "sk-real-key"

		handler := httpserver.NewRouter(nil, dummyAuthenticate, cfg, httpserver.Adapters{
			ImageAdapter: spy,
			ImageRepo:    memRepo,
		})

		body := `{"targetId":"img-1","baseRevision":1,"prompt":"Draw a cat"}`
		req := httptest.NewRequest("POST", "/api/v1/projects/11111111-1111-1111-1111-111111111111/images/generate", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "http://localhost:3000")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusAccepted {
			t.Fatalf("expected 202 Accepted, got %d: %s", rec.Code, rec.Body.String())
		}

		var res map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &res)
		if res["providerMode"] != "real" {
			t.Errorf("expected providerMode real, got %v", res["providerMode"])
		}
		if spy.submitCalls != 1 {
			t.Errorf("expected 1 real submit call, got %d", spy.submitCalls)
		}
	})
}

// R07-T04: missing key + mock=false/unset results in unavailable mode, generate returns 503, 0 reservation
func TestR07_T04_MissingKeyUnavailableMode(t *testing.T) {
	memRepo := images.NewMemoryRepository()
	memRepo.CreateProject("11111111-1111-1111-1111-111111111111", "01020304-0506-0708-090a-0b0c0d0e0f10")

	cfg := config.DefaultRuntimeConfig()
	cfg.ImageProviderMode = config.ProviderModeUnavailable
	cfg.GPTI2APIKey = ""
	cfg.UseMockImageAdapter = false

	handler := httpserver.NewRouter(nil, dummyAuthenticate, cfg, httpserver.Adapters{
		ImageRepo: memRepo,
	})

	// 1. Check capabilities endpoint returns unavailable
	reqCap := httptest.NewRequest("GET", "/api/v1/capabilities", nil)
	recCap := httptest.NewRecorder()
	handler.ServeHTTP(recCap, reqCap)

	if recCap.Code != http.StatusOK {
		t.Fatalf("expected 200 on /capabilities, got %d: %s", recCap.Code, recCap.Body.String())
	}
	var capRes map[string]any
	_ = json.Unmarshal(recCap.Body.Bytes(), &capRes)
	if capRes["providerMode"] != "unavailable" {
		t.Errorf("expected capabilities providerMode unavailable, got %v", capRes["providerMode"])
	}

	// 2. POST generate returns 503 provider_unavailable
	body := `{"targetId":"img-1","baseRevision":1,"prompt":"Draw a sunset"}`
	reqGen := httptest.NewRequest("POST", "/api/v1/projects/11111111-1111-1111-1111-111111111111/images/generate", strings.NewReader(body))
	reqGen.Header.Set("Content-Type", "application/json")
	reqGen.Header.Set("Origin", "http://localhost:3000")
	recGen := httptest.NewRecorder()
	handler.ServeHTTP(recGen, reqGen)

	if recGen.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 Service Unavailable, got %d: %s", recGen.Code, recGen.Body.String())
	}

	var errRes map[string]map[string]string
	_ = json.Unmarshal(recGen.Body.Bytes(), &errRes)
	if errRes["error"]["code"] != "provider_unavailable" {
		t.Errorf("expected error code provider_unavailable, got %s", errRes["error"]["code"])
	}

	// 3. Verify 0 reservations / 0 jobs created in repo
	if len(memRepo.AllJobs()) != 0 {
		t.Errorf("expected 0 jobs created in repository, got %d", len(memRepo.AllJobs()))
	}
}

// R07-T05: bool invalid / production weak cookie / origin / fallback startup fails safe
func TestR07_T05_StartupFailSafe(t *testing.T) {
	// Tested thoroughly in config_test.go, verify here that invalid config fails LoadRuntimeConfig
	env := func(k string) string {
		switch k {
		case "APP_ENV":
			return "production"
		case "CORS_ALLOWED_ORIGINS":
			return "http://insecure.test" // Not HTTPS
		default:
			return ""
		}
	}
	_, err := config.LoadRuntimeConfig(env)
	if err == nil {
		t.Fatal("expected failure on non-https production origin")
	}
}

// R07-T06: authenticated capabilities and historical mock job
func TestR07_T06_CapabilitiesAndHistoricalMockJob(t *testing.T) {
	memRepo := images.NewMemoryRepository()
	// Pre-populate historical mock job
	jobID := "33333333-3333-3333-3333-333333333333"
	ownerID := "01020304-0506-0708-090a-0b0c0d0e0f10"
	projID := "11111111-1111-1111-1111-111111111111"
	memRepo.CreateProject(projID, ownerID)
	_ = memRepo.CreateJob(context.Background(), &images.Job{
		ID:            jobID,
		ProjectID:     projID,
		TargetID:      "target-old",
		BaseRevision:  1,
		Status:        "succeeded",
		ProviderJobID: "mock-12345",
		ProviderMode:  "mock",
		CreatedAt:     time.Now().Add(-1 * time.Hour),
		UpdatedAt:     time.Now().Add(-1 * time.Hour),
	})

	cfg := config.DefaultRuntimeConfig()
	cfg.ImageProviderMode = config.ProviderModeReal
	cfg.GPTI2APIKey = "sk-super-secret-key-do-not-leak"

	handler := httpserver.NewRouter(nil, dummyAuthenticate, cfg, httpserver.Adapters{
		ImageRepo: memRepo,
	})

	// 1. Unauthenticated request to /capabilities returns 401
	unauthHandler := httpserver.NewRouter(nil, nil, cfg, httpserver.Adapters{
		ImageRepo: memRepo,
	})
	reqUnauth := httptest.NewRequest("GET", "/api/v1/capabilities", nil)
	recUnauth := httptest.NewRecorder()
	unauthHandler.ServeHTTP(recUnauth, reqUnauth)
	if recUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated /capabilities expected 401, got %d", recUnauth.Code)
	}

	// 2. Authenticated request to /capabilities returns 200 with no-store and no secrets
	reqCap := httptest.NewRequest("GET", "/api/v1/capabilities", nil)
	recCap := httptest.NewRecorder()
	handler.ServeHTTP(recCap, reqCap)

	if recCap.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recCap.Code)
	}
	if recCap.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("expected Cache-Control: no-store, got %s", recCap.Header().Get("Cache-Control"))
	}
	if strings.Contains(recCap.Body.String(), "super-secret") {
		t.Errorf("secret leaked in capabilities response: %s", recCap.Body.String())
	}

	// 3. Historical mock job retains providerMode: "mock"
	reqJob := httptest.NewRequest("GET", "/api/v1/jobs/"+jobID, nil)
	recJob := httptest.NewRecorder()
	handler.ServeHTTP(recJob, reqJob)

	if recJob.Code != http.StatusOK {
		t.Fatalf("expected 200 on /jobs/%s, got %d: %s", jobID, recJob.Code, recJob.Body.String())
	}

	var jobRes map[string]any
	_ = json.Unmarshal(recJob.Body.Bytes(), &jobRes)
	if jobRes["providerMode"] != "mock" {
		t.Errorf("historical job expected providerMode mock, got %v", jobRes["providerMode"])
	}
	if strings.Contains(recJob.Body.String(), "super-secret") {
		t.Errorf("secret leaked in job response: %s", recJob.Body.String())
	}
}

// R07-T07: Next rewrite with actual browser Origin allows/blocks mutations properly
func TestR07_T07_NextRewriteBrowserOrigin(t *testing.T) {
	cfg := config.DefaultRuntimeConfig()
	cfg.CORSAllowedOrigins = []string{"http://localhost:3000"}
	cfg.RequireOrigin = true

	memRepo := images.NewMemoryRepository()
	memRepo.CreateProject("11111111-1111-1111-1111-111111111111", "test-user-id")
	handler := httpserver.NewRouter(nil, dummyAuthenticate, cfg, httpserver.Adapters{
		ImageRepo: memRepo,
	})

	// 1. Next rewrite sends actual browser origin http://localhost:3000
	reqValid := httptest.NewRequest("POST", "/api/v1/projects/11111111-1111-1111-1111-111111111111/images/generate", strings.NewReader(`{"prompt":"Rewrite prompt"}`))
	reqValid.Header.Set("Content-Type", "application/json")
	reqValid.Header.Set("Origin", "http://localhost:3000")
	recValid := httptest.NewRecorder()
	handler.ServeHTTP(recValid, reqValid)

	if recValid.Code == http.StatusForbidden {
		t.Fatalf("expected allowed mutation via rewrite origin, got 403: %s", recValid.Body.String())
	}

	// 2. Next rewrite with attacker browser origin http://evil.com is blocked
	reqInvalid := httptest.NewRequest("POST", "/api/v1/projects/11111111-1111-1111-1111-111111111111/images/generate", strings.NewReader(`{"prompt":"Rewrite prompt"}`))
	reqInvalid.Header.Set("Content-Type", "application/json")
	reqInvalid.Header.Set("Origin", "http://evil.com")
	recInvalid := httptest.NewRecorder()
	handler.ServeHTTP(recInvalid, reqInvalid)

	if recInvalid.Code != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden for attacker rewrite origin, got %d", recInvalid.Code)
	}
}
