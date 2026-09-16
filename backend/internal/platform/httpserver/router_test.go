package httpserver

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
)

func TestHealthIsAvailableWithoutExternalServices(t *testing.T) {
	response := httptest.NewRecorder()
	New().ServeHTTP(response, httptest.NewRequest("GET", "/api/healthz", nil))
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
	New().ServeHTTP(response, httptest.NewRequest("GET", "/api/v1/projects", nil))
	if response.Code != 404 {
		t.Fatalf("status: %d", response.Code)
	}
}
