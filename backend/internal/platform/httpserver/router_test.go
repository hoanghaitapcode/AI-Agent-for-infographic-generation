package httpserver

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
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
		{"GET", "/api/v1/projects/00000000-0000-0000-0000-000000000001/versions"},
		{"GET", "/api/v1/projects/00000000-0000-0000-0000-000000000001/versions/1"},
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
