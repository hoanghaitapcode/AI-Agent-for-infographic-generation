package httpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"infocraft.local/api/internal/platform/config"
	"infocraft.local/api/internal/platform/identity"
	"infocraft.local/api/internal/platform/textprovider"
)

func TestHealthIsAvailableWithoutExternalServices(t *testing.T) {
	for _, path := range []string{"/api/healthz", "/healthz"} {
		t.Run(path, func(t *testing.T) {
			response := httptest.NewRecorder()
			New(nil, nil).ServeHTTP(response, httptest.NewRequest("GET", path, nil))
			if response.Code != http.StatusOK {
				t.Fatalf("status: %d", response.Code)
			}
			var body map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if body["status"] != "ok" || body["service"] != "infocraft-api" {
				t.Fatalf("unexpected body: %+v", body)
			}
		})
	}
}

func TestReadinessReturns503WhenDatabasePoolIsNil(t *testing.T) {
	for _, path := range []string{"/api/readyz", "/readyz"} {
		t.Run(path, func(t *testing.T) {
			response := httptest.NewRecorder()
			New(nil, nil).ServeHTTP(response, httptest.NewRequest("GET", path, nil))
			if response.Code != http.StatusServiceUnavailable {
				t.Fatalf("expected status 503, got %d", response.Code)
			}
			var body map[string]any
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if body["status"] != "unavailable" || body["service"] != "infocraft-api" || body["database"] != "disconnected" {
				t.Fatalf("unexpected body: %+v", body)
			}
		})
	}
}

func TestReadinessReturns503WhenDatabasePingFails(t *testing.T) {
	config, err := pgxpool.ParseConfig("postgres://user:pass@127.0.0.1:59999/infocraft?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	pool.Close() // closing pool causes Ping to fail immediately

	response := httptest.NewRecorder()
	New(pool, nil).ServeHTTP(response, httptest.NewRequest("GET", "/api/readyz", nil))
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected status 503, got %d", response.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["status"] != "unavailable" || body["database"] != "unhealthy" {
		t.Fatalf("unexpected body: %+v", body)
	}
}

func TestUnimplementedFeatureReturnsNotFound(t *testing.T) {
	response := httptest.NewRecorder()
	New(nil, nil).ServeHTTP(response, httptest.NewRequest("GET", "/missing", nil))
	if response.Code != 404 {
		t.Fatalf("status: %d", response.Code)
	}
}

func TestImagePricingRequiresSessionAndRealProvider(t *testing.T) {
	for _, test := range []struct {
		mode string
		want int
	}{
		{config.ProviderModeReal, http.StatusUnauthorized},
		{config.ProviderModeMock, http.StatusNotFound},
		{config.ProviderModeUnavailable, http.StatusNotFound},
	} {
		cfg := config.DefaultRuntimeConfig()
		cfg.ImageProviderMode = test.mode
		req := httptest.NewRequest("GET", "/api/v1/images/pricing", nil)
		if test.mode != config.ProviderModeReal {
			req = req.WithContext(identity.WithUserID(req.Context(), pgtype.UUID{Bytes: [16]byte{1}, Valid: true}))
		}
		rec := httptest.NewRecorder()
		NewRouter(nil, nil, cfg, Adapters{}).ServeHTTP(rec, req)
		if rec.Code != test.want {
			t.Fatalf("%s: got %d, want %d", test.mode, rec.Code, test.want)
		}
	}
}

func TestProjectRoutesRequireVerifiedIdentity(t *testing.T) {
	for _, route := range []struct{ method, path string }{
		{"POST", "/api/v1/projects"}, {"GET", "/api/v1/projects"},
		{"GET", "/api/v1/projects/00000000-0000-0000-0000-000000000001"},
		{"DELETE", "/api/v1/projects/00000000-0000-0000-0000-000000000001"},
		{"GET", "/api/v1/projects/00000000-0000-0000-0000-000000000001/document"},
		{"PUT", "/api/v1/projects/00000000-0000-0000-0000-000000000001/document"},
		{"POST", "/api/v1/projects/00000000-0000-0000-0000-000000000001/edit-operations"},
		{"POST", "/api/v1/projects/00000000-0000-0000-0000-000000000001/edit-proposals"},
		{"POST", "/api/v1/projects/00000000-0000-0000-0000-000000000001/restore"},
		{"GET", "/api/v1/projects/00000000-0000-0000-0000-000000000001/versions"},
		{"GET", "/api/v1/projects/00000000-0000-0000-0000-000000000001/versions/1"},
		{"POST", "/api/v1/projects/00000000-0000-0000-0000-000000000001/images/enhance-prompt"},
	} {
		t.Run(route.method+route.path, func(t *testing.T) {
			req := httptest.NewRequest(route.method, route.path, nil)
			req.Header.Set("X-User-ID", "00000000-0000-0000-0000-000000000001")
			req.Header.Set("Authorization", "Bearer unverified-token")
			response := httptest.NewRecorder()
			New(nil, nil).ServeHTTP(response, req)
			if response.Code != 401 {
				t.Fatalf("status: %d", response.Code)
			}
		})
	}
}

// Keep both TV2 planner and TV4 restore wired when combining their routers.
func TestPlannerAndRestoreRoutesRemainConfiguredWithCSRF(t *testing.T) {
	authenticate := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			owner := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}
			next.ServeHTTP(w, r.WithContext(identity.WithUserID(r.Context(), owner)))
		})
	}
	for _, route := range []string{"edit-operations", "edit-proposals", "restore"} {
		for _, origin := range []struct {
			value  string
			status int
		}{{"http://localhost:3000", 400}, {"https://untrusted.invalid", 403}} {
			t.Run(route+origin.value, func(t *testing.T) {
				req := httptest.NewRequest("POST", "/api/v1/projects/00000000-0000-0000-0000-000000000001/"+route, nil)
				req.Header.Set("Origin", origin.value)
				response := httptest.NewRecorder()
				NewWithTextProvider(nil, authenticate, textprovider.LiteralMock{}).ServeHTTP(response, req)
				// An empty body is rejected before DB access; missing restore wiring would return 501.
				if response.Code != origin.status {
					t.Fatalf("status=%d, want=%d: %s", response.Code, origin.status, response.Body.String())
				}
			})
		}
	}
}
