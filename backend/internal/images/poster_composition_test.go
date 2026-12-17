package images

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/platform/identity"
)

func posterJPEG(t *testing.T, width, height int) string {
	t.Helper()
	var data bytes.Buffer
	if err := jpeg.Encode(&data, image.NewGray(image.Rect(0, 0, width, height)), nil); err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(data.Bytes())
}

func TestComposePoster(t *testing.T) {
	const project = "48c5bfb3-688a-49a6-b024-70471871d0b9"
	const owner = "48c5bfb3-688a-49a6-b024-70471871d0b8"
	repo := NewMemoryRepository()
	repo.SetProjectOwner(project, owner)
	service := NewService(nil, nil, repo)
	router := chi.NewRouter()
	router.Post("/{id}", NewHandler(service).ComposePoster)
	send := func(user, body string, status int) string {
		t.Helper()
		req := httptest.NewRequest("POST", "/"+project, strings.NewReader(body))
		var id pgtype.UUID
		if err := id.Scan(user); err != nil {
			t.Fatal(err)
		}
		out := httptest.NewRecorder()
		router.ServeHTTP(out, req.WithContext(identity.WithUserID(req.Context(), id)))
		if out.Code != status || out.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("got %d, expected %d: %s", out.Code, status, out.Body.String())
		}
		return out.Body.String()
	}
	preview := posterJPEG(t, 512, 640)
	input := `{"layoutId":"binary-comparison","variantId":"before-after","structure":"comparison","title":"Hai cách pha cà phê","sections":[{"heading":"Pha phin","body":"Nước nóng"},{"heading":"Ủ lạnh","body":""}],"tone":"dark","palette":"green","visualStyle":"friendly","style":"","preview":"` + preview + `"}`
	send(owner, input, 503)

	const block = `{"x":0,"y":0,"width":900,"padding":0,"gap":12,"headingSize":52,"bodySize":28,"align":"center","flow":"stack","ink":"#112233","paper":"#FFFCEE","opacity":0.85,"radius":12}`
	second := strings.Replace(block, `"y":0`, `"y":450`, 1)
	third := strings.Replace(block, `"y":0`, `"y":820`, 1)
	valid := `{"font":"Georgia","accent":"#fff999","title":` + block + `,"sections":[` + second + `,` + third + `]}`
	response := valid
	calls := 0
	service.SetEnhancer(NewGeminiEnhancer(GeminiConfig{APIKey: "test", HTTPClient: &http.Client{Transport: mockRoundTripper(func(r *http.Request) (*http.Response, error) {
		calls++
		var req geminiRequest
		if json.NewDecoder(r.Body).Decode(&req) != nil || len(req.Contents) != 1 || len(req.Contents[0].Parts) != 2 ||
			req.System == nil || req.Config["responseMimeType"] != "application/json" || req.Config["responseSchema"] == nil {
			t.Fatal("expected multimodal composition request")
		}
		image, text := req.Contents[0].Parts[0].InlineData, req.Contents[0].Parts[1].Text
		if image == nil || image.MIMEType != "image/jpeg" || image.Data != preview ||
			strings.Contains(text, "preview") || !strings.Contains(text, "Ủ lạnh") ||
			!strings.Contains(req.System.Parts[0].Text, "Selected variant: Before-After") {
			t.Fatal("missing preview, copy or catalog guidance")
		}
		part, _ := json.Marshal(response)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"candidates":[{"content":{"parts":[{"text":` + string(part) + `}]}}]}`))}, nil
	})}}))

	send(project, input, 404)
	for _, bad := range []string{
		strings.Replace(input, "before-after", "timeline", 1),
		strings.Replace(input, "friendly", "unknown", 1),
		strings.Replace(input, "green", "unknown", 1),
		strings.Replace(input, "Pha phin", "", 1),
		strings.Replace(input, preview, "data:image/jpeg;base64,"+preview, 1),
		strings.Replace(input, preview, preview[:len(preview)/2], 1),
		strings.Replace(input, preview, posterJPEG(t, 513, 640), 1),
		strings.Replace(input, preview, posterJPEG(t, 512, 641), 1),
		strings.Replace(input, preview, strings.Repeat("A", 524292), 1),
	} {
		send(owner, bad, 400)
	}
	if calls != 0 {
		t.Fatal("invalid input sent to Gemini")
	}
	got := send(owner, input, 200)
	if !strings.Contains(got, "Georgia") || strings.Contains(got, "preview") || strings.Contains(got, "Pha phin") {
		t.Fatal("expected only composition properties")
	}
	send(owner, strings.Replace(input, `"structure":"comparison"`, `"structure":"grid"`, 1), 200)
	for _, bad := range []string{
		strings.Replace(valid, "Georgia", "unknown", 1),
		strings.Replace(valid, "#112233", "url(secret)", 1),
		strings.Replace(valid, "0.85", "1.1", 1),
		strings.Replace(valid, "900", "1081", 1),
		strings.Replace(valid, "820", "1349", 1),
		strings.Replace(valid, "stack", "absolute", 1),
		strings.Replace(valid, `"padding":0,`, "", 1),
		strings.Replace(valid, ","+third, "", 1),
		strings.Replace(valid, `"font":`, `"html":"<div>","font":`, 1),
		valid + "{}",
	} {
		response = bad
		send(owner, input, 502)
	}
}
