package images_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/billing"
	"infocraft.local/api/internal/images"
	"infocraft.local/api/internal/platform/httpserver"
	"infocraft.local/api/internal/platform/identity"
)

func TestImagePricingRoute(t *testing.T) {
	r := chi.NewRouter()
	var pricingErr error
	images.NewHandler(nil).Routes(r, func(context.Context) (*billing.Prices, error) {
		return &billing.Prices{Model: "local-test-model"}, pricingErr
	})
	get := func() *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest("GET", "/images/pricing", nil))
		return rec
	}
	rec := get()
	var prices billing.Prices
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &prices) != nil || prices.Model != "local-test-model" {
		t.Fatalf("unexpected pricing response: %d %s", rec.Code, rec.Body)
	}

	pricingErr = errors.New("catalogue unavailable")
	rec = get()
	var failure struct{ Error struct{ Code string } }
	if rec.Code != http.StatusServiceUnavailable || json.Unmarshal(rec.Body.Bytes(), &failure) != nil || failure.Error.Code != "pricing_unavailable" {
		t.Fatalf("unexpected pricing error: %d %s", rec.Code, rec.Body)
	}
}

func TestImageWebRoutes(t *testing.T) {
	router := httpserver.New(nil, nil)
	owner := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}
	// Invalid IDs and empty uploads reach request validation without external I/O.
	const project = "/api/v1/projects/invalid"
	const artifact = project + "/artifacts/invalid"
	for _, route := range []struct{ method, path string }{
		{"POST", "/api/v1/assets/upload"},
		{"GET", "/api/v1/assets/invalid"},
		{"POST", project + "/images/generate"},
		{"POST", project + "/images/enhance-prompt"},
		{"POST", project + "/images/suggest-layouts"},
		{"POST", project + "/images/plan-poster"},
		{"POST", project + "/images/compose-poster"},
		{"POST", project + "/images/suggest-designs"},
		{"POST", artifact + "/images/generate"},
		{"POST", artifact + "/images/edit"},
		{"POST", artifact + "/images/enhance-prompt"},
		{"GET", artifact + "/image-versions"},
		{"GET", artifact + "/jobs/latest"},
		{"GET", artifact + "/content"},
		{"PUT", artifact + "/content"},
		{"POST", artifact + "/content/plans"},
		{"POST", artifact + "/content/analyze"},
		{"POST", artifact + "/content/import"},
		{"POST", artifact + "/content/approve"},
		{"GET", "/api/v1/jobs/invalid"},
	} {
		t.Run(route.method+route.path, func(t *testing.T) {
			check := func(req *http.Request, want int) {
				t.Helper()
				rec := httptest.NewRecorder()
				router.ServeHTTP(rec, req)
				if rec.Code != want {
					t.Fatalf("got %d, want %d: %s", rec.Code, want, rec.Body)
				}
			}
			req := httptest.NewRequest(route.method, route.path, nil)
			req.Header.Set("Origin", "http://localhost:3000")
			check(req, http.StatusUnauthorized)
			req = req.WithContext(identity.WithUserID(req.Context(), owner))
			check(req, http.StatusBadRequest)
			if route.method != http.MethodGet {
				req.Header.Set("Origin", "https://untrusted.invalid")
				check(req, http.StatusForbidden)
			}
		})
	}
}
