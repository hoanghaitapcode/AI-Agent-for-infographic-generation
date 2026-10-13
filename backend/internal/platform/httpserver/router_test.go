package httpserver

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/platform/identity"
	"infocraft.local/api/internal/platform/textprovider"
)

func TestHealthIsAvailableWithoutExternalServices(t *testing.T) {
	response := httptest.NewRecorder()
	New(nil, nil).ServeHTTP(response, httptest.NewRequest("GET", "/api/healthz", nil))
	if response.Code != 200 {
		t.Fatalf("status: %d", response.Code)
	}
	var body map[string]string
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["status"] != "ok" || body["service"] != "infocraft-api" {
		t.Fatal(body)
	}
}

func TestUnimplementedFeatureReturnsNotFound(t *testing.T) {
	response := httptest.NewRecorder()
	New(nil, nil).ServeHTTP(response, httptest.NewRequest("GET", "/missing", nil))
	if response.Code != 404 {
		t.Fatalf("status: %d", response.Code)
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
