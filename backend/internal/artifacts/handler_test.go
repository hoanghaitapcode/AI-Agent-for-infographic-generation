package artifacts

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/platform/identity"
)

func TestRoutesRejectUnauthenticatedAndInvalidIDs(t *testing.T) {
	router := chi.NewRouter()
	// No DB is needed: authentication and UUID validation must run first.
	NewHandler(NewService(nil)).Routes(router)
	base := "/projects/11111111-1111-4111-8111-111111111111/artifacts"
	for _, route := range []struct{ method, path string }{
		{"GET", base}, {"POST", base}, {"GET", base + "/22222222-2222-4222-8222-222222222222"},
		{"PATCH", base + "/22222222-2222-4222-8222-222222222222"}, {"DELETE", base + "/22222222-2222-4222-8222-222222222222"},
	} {
		req := httptest.NewRequest(route.method, route.path, strings.NewReader(`{}`))
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		if response.Code != 401 {
			t.Fatalf("%s: expected 401, got %d", route.method, response.Code)
		}
	}
	var owner pgtype.UUID
	if err := owner.Scan("11111111-1111-4111-8111-111111111111"); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{
		"/projects/bad/artifacts", base + "/bad",
		"/projects/00000000-0000-0000-0000-000000000000/artifacts",
		base + "/00000000-0000-0000-0000-000000000000",
	} {
		req := httptest.NewRequest("GET", path, nil)
		req = req.WithContext(identity.WithUserID(req.Context(), owner))
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		if response.Code != 400 {
			t.Fatalf("%s: expected 400, got %d", path, response.Code)
		}
	}
}
