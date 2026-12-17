package images

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/platform/identity"
)

func TestPlanPoster(t *testing.T) {
	const project = "48c5bfb3-688a-49a6-b024-70471871d0b9"
	const user = "48c5bfb3-688a-49a6-b024-70471871d0b8"
	repo := NewMemoryRepository()
	repo.SetProjectOwner(project, user)
	service := NewService(nil, nil, repo)
	router := chi.NewRouter()
	router.Post("/{id}", NewHandler(service).PlanPoster)
	send := func(owner, body string, status int) string {
		t.Helper()
		req := httptest.NewRequest("POST", "/"+project, strings.NewReader(body))
		out := httptest.NewRecorder()
		var id pgtype.UUID
		if err := id.Scan(owner); err != nil {
			t.Fatal(err)
		}
		router.ServeHTTP(out, req.WithContext(identity.WithUserID(req.Context(), id)))
		if out.Code != status {
			t.Fatalf("got %d, expected %d: %s", out.Code, status, out.Body.String())
		}
		return out.Body.String()
	}
	const source = `{"source":"Món ngon Hà Nội"}`
	send(user, source, 503)
	expected := source
	calls := 0
	plan := `{"title":"Món ngon Hà Nội","tone":"light","style":"watercolor","structure":"comparison","sections":[{"heading":"Phở","body":"Bò"},{"heading":"Bún","body":"Riêu"}]}`
	service.SetEnhancer(NewGeminiEnhancer(GeminiConfig{APIKey: "test", HTTPClient: &http.Client{Transport: mockRoundTripper(func(r *http.Request) (*http.Response, error) {
		calls++
		var input geminiRequest
		if json.NewDecoder(r.Body).Decode(&input) != nil || input.System == nil || input.Contents[0].Parts[0].Text != expected || input.Config["responseMimeType"] != "application/json" {
			t.Fatal("missing structured instruction")
		}
		if expected != source {
			for _, term := range []string{"Selected variant: Before-After", "bold-graphic", "exactly two sections"} {
				if !strings.Contains(input.System.Parts[0].Text, term) {
					t.Errorf("missing planner direction %q", term)
				}
			}
		}
		part, _ := json.Marshal(plan)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"candidates":[{"content":{"parts":[{"text":` + string(part) + `}]}}]}`))}, nil
	})}}))
	send(project, source, 404)
	send(user, `{"source":" "}`, 400)
	send(user, `{"source":"A","layoutId":"binary-comparison","variantId":"timeline"}`, 400)
	if calls != 0 {
		t.Fatal("invalid request sent to Gemini")
	}
	if !strings.Contains(send(user, source, 200), "Phở") {
		t.Fatal("lost Vietnamese text")
	}
	expected = `{"layoutId":"binary-comparison","variantId":"before-after","source":"Món ngon Hà Nội","visualStyle":"friendly","palette":"green"}`
	send(user, expected, 200)
	expected = source
	plan = strings.Replace(plan, "Bún", strings.Repeat("ồ", 46), 1)
	send(user, source, 502)
	plan = `{"title":"A","tone":"dark","style":"ink","structure":"comparison","sections":[{"heading":"A","body":"A"},{"heading":"B","body":"B"},{"heading":"C","body":"C"}]}`
	send(user, source, 502)
}
