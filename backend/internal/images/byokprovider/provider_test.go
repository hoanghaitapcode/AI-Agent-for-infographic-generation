package byokprovider

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func fixture(t *testing.T, mime string) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 1))
	img.Set(1, 0, color.RGBA{R: 255, A: 255})
	var buf bytes.Buffer
	var err error
	if mime == "image/jpeg" {
		err = jpeg.Encode(&buf, img, nil)
	} else {
		err = png.Encode(&buf, img)
	}
	if err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func openAIReply(w http.ResponseWriter, b []byte) {
	_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]any{{"b64_json": b}}})
}

func geminiReply(w http.ResponseWriter, b []byte, mime string) {
	_ = json.NewEncoder(w).Encode(map[string]any{"status": "completed", "steps": []map[string]any{
		{"type": "model_output", "content": []map[string]any{
			{"type": "text", "text": "ignored"},
			{"type": "image", "data": b, "mime_type": mime},
		}},
	}})
}

func TestOpenAIGenerateAndEdit(t *testing.T) {
	prompt := "  Tạo ảnh có dấu: giữ nguyên khoảng trắng.\n"
	result := fixture(t, "image/png")
	source := fixture(t, "image/jpeg")
	var requests atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Method != http.MethodPost || r.Header.Get("Authorization") != "Bearer fake-openai" || r.Header.Get("Idempotency-Key") != "" {
			t.Error("unexpected method or request headers")
		}
		switch r.URL.Path {
		case "/v1/images/generations":
			var input map[string]any
			if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
				t.Error(err)
				return
			}
			if input["prompt"] != prompt || input["size"] != "1024x1024" || input["quality"] != "high" || input["model"] != "test-image-model" || input["output_format"] != "png" || input["n"] != float64(1) || input["response_format"] != nil {
				t.Error("unexpected generation body")
			}
		case "/v1/images/edits":
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				t.Error(err)
				return
			}
			defer r.MultipartForm.RemoveAll()
			masks := r.MultipartForm.File["mask"]
			if len(masks) != 1 || masks[0].Header.Get("Content-Type") != "image/png" || masks[0].Size != int64(len(result)) {
				t.Error("missing PNG mask")
			}
			files := r.MultipartForm.File["image[]"]
			if len(files) == 3 {
				for i, want := range [][]byte{source, result, source} {
					f, err := files[i].Open()
					if err != nil {
						t.Error(err)
						return
					}
					got, _ := io.ReadAll(f)
					f.Close()
					if !bytes.Equal(got, want) {
						t.Error("incorrect OpenAI input order")
					}
				}
			} else {
				t.Error("expected three image files")
			}
			if len(files) != 3 || r.FormValue("prompt") != prompt || r.FormValue("size") != "1024x1024" || r.FormValue("quality") != "high" || r.FormValue("model") != "test-image-model" || r.FormValue("output_format") != "png" || r.FormValue("n") != "1" {
				t.Error("unexpected edit form")
				return
			}
			f, err := files[0].Open()
			if err != nil {
				t.Error(err)
				return
			}
			defer f.Close()
			got, err := io.ReadAll(f)
			if err != nil || !bytes.Equal(got, source) || files[0].Header.Get("Content-Type") != "image/jpeg" {
				t.Error("source image changed")
			}
		default:
			t.Errorf("unknown route: %s", r.URL.Path)
			return
		}
		openAIReply(w, result)
	}))
	defer s.Close()
	p, err := NewOpenAI("test-image-model", s.URL+"/v1", s.Client())
	if err != nil {
		t.Fatal(err)
	}

	opts := Options{Prompt: prompt, Size: "1024x1024", Quality: "high"}
	got, err := p.Generate(context.Background(), "fake-openai", opts)
	if err != nil || got.MIME != "image/png" || !bytes.Equal(got.Bytes, result) {
		t.Fatalf("generate: %v", err)
	}
	opts.EditReferences = [][]byte{result, source}
	opts.EditMask = result
	got, err = p.Edit(context.Background(), "fake-openai", opts, Image{Bytes: source, MIME: "image/jpeg"})
	if err != nil || got.MIME != "image/png" || !bytes.Equal(got.Bytes, result) || requests.Load() != 2 {
		t.Fatalf("edit: %v, calls: %d", err, requests.Load())
	}
}

func TestGeminiGenerateAndEdit(t *testing.T) {
	prompt := "  Chuyển nền thành xanh.  "
	result, source := fixture(t, "image/jpeg"), fixture(t, "image/png")
	var requestNumber atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		call := requestNumber.Add(1)
		if r.Method != http.MethodPost || r.URL.RequestURI() != "/v1beta/interactions" || r.Header.Get("x-goog-api-key") != "fake-gemini" || r.Header.Get("Api-Revision") != "2026-05-20" {
			t.Error("unexpected Gemini request")
		}
		var input struct {
			Model  string        `json:"model"`
			Input  []geminiBlock `json:"input"`
			Store  *bool         `json:"store"`
			Format struct {
				Type  string `json:"type"`
				Ratio string `json:"aspect_ratio"`
				Size  string `json:"image_size"`
			} `json:"response_format"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			t.Error(err)
			return
		}
		if input.Model != "test-gemini-image" || input.Store == nil || *input.Store ||
			input.Format.Type != "image" || input.Format.Ratio != "16:9" || input.Format.Size != "2K" || len(input.Input) != 1+3*(int(call)-1) {
			t.Error("unexpected settings")
			return
		}
		if input.Input[0].Type != "text" || input.Input[0].Text != prompt {
			t.Error("prompt changed")
		}
		if call == 2 && (!bytes.Equal(input.Input[2].Data, result) || !bytes.Equal(input.Input[3].Data, source)) {
			t.Error("incorrect Gemini references")
		}
		if call == 2 && (input.Input[1].Type != "image" || input.Input[1].MIME != "image/png" || !bytes.Equal(input.Input[1].Data, source)) {
			t.Error("source image changed")
		}
		geminiReply(w, result, "image/jpeg")
	}))
	defer s.Close()
	p, err := NewGemini("test-gemini-image", s.URL+"/v1beta", s.Client())
	if err != nil {
		t.Fatal(err)
	}
	opts := Options{Prompt: prompt, AspectRatio: "16:9", ImageSize: "2K"}
	got, err := p.Generate(context.Background(), "fake-gemini", opts)
	if err != nil || got.MIME != "image/jpeg" || !bytes.Equal(got.Bytes, result) {
		t.Fatalf("generate: %v", err)
	}
	opts.EditReferences = [][]byte{result, source}
	got, err = p.Edit(context.Background(), "fake-gemini", opts, Image{Bytes: source})
	if err != nil || got.MIME != "image/jpeg" || !bytes.Equal(got.Bytes, result) || requestNumber.Load() != 2 {
		t.Fatalf("edit: %v, calls: %d", err, requestNumber.Load())
	}
}

func TestSafeFailureClassification(t *testing.T) {
	cases := []struct {
		name, body string
		status     int
		code       ErrorCode
	}{
		{"missing_key", `{"error":{"message":"raw-secret"}}`, 401, InvalidAPIKey},
		{"bad_google_key", `{"error":{"code":400,"details":[{"reason":"API_KEY_INVALID"}],"message":"raw-secret"}}`, 400, InvalidAPIKey},
		{"quota", `{"error":{"code":"insufficient_quota","message":"raw-secret"}}`, 429, QuotaExceeded},
		{"rate_limit", `{"error":{"message":"raw-secret"}}`, 429, RateLimited},
		{"moderation", `{"error":{"code":"content_policy_violation","message":"raw-secret"}}`, 400, ContentRejected},
		{"upstream_timeout", `{"error":{"message":"raw-secret"}}`, 504, OutcomeUnknown},
		{"bad_body", `{"data": [raw-secret}`, 200, OutcomeUnknown},
		{"no_image_url_not_followed", `{"data":[{"url":"https://example.com/raw-secret"}]}`, 200, NoImage},
		{"bad_base64", `{"data":[{"b64_json":"raw-secret"}]}`, 200, InvalidImage},
		{"gemini_text_only", `{"status":"completed","steps":[{"type":"model_output","content":[{"type":"text","text":"raw-secret"}]}]}`, 200, NoImage},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			}))
			defer s.Close()
			var p Adapter
			var err error
			if tc.name == "gemini_text_only" {
				p, err = NewGemini("test-model", s.URL, s.Client())
			} else {
				p, err = NewOpenAI("test-model", s.URL, s.Client())
			}
			if err != nil {
				t.Fatal(err)
			}
			_, err = p.Generate(context.Background(), "fake-secret", Options{Prompt: "private-prompt"})
			if Code(err) != tc.code || err.Error() != string(tc.code) || calls.Load() != 1 {
				t.Fatalf("want %s and one request, got %v and %d requests", tc.code, err, calls.Load())
			}
		})
	}
}

func TestDoesNotFollowRedirectOrReplayAmbiguousRequest(t *testing.T) {
	var redirected, requests atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { redirected.Add(1) }))
	defer target.Close()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Location", target.URL)
		w.WriteHeader(http.StatusTemporaryRedirect)
	}))
	defer origin.Close()
	p, err := NewGemini("test-model", origin.URL, origin.Client())
	if err != nil {
		t.Fatal(err)
	}
	_, err = p.Generate(context.Background(), "fake-secret", Options{Prompt: "test"})
	if Code(err) != Unavailable || redirected.Load() != 0 || requests.Load() != 1 {
		t.Fatal("redirect unexpectedly followed")
	}

	requests.Store(0)
	c := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		requests.Add(1)
		if r.GetBody != nil {
			t.Error("request body can be replayed")
		}
		return nil, errors.New("raw-secret")
	})}
	openai, err := NewOpenAI("test-model", "", c)
	if err != nil {
		t.Fatal(err)
	}
	_, err = openai.Generate(context.Background(), "fake-secret", Options{Prompt: "test"})
	if Code(err) != OutcomeUnknown || strings.Contains(err.Error(), "secret") || requests.Load() != 1 {
		t.Fatalf("ambiguous result: %v, calls %d", err, requests.Load())
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestConcurrentCallsDoNotExchangeCredentials(t *testing.T) {
	result := fixture(t, "image/png")
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input struct{ Prompt string }
		if json.NewDecoder(r.Body).Decode(&input) != nil {
			t.Error("bad JSON")
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+input.Prompt {
			t.Error("credential was shared across concurrent calls")
			w.WriteHeader(401)
			return
		}
		openAIReply(w, result)
	}))
	defer s.Close()
	p, err := NewOpenAI("test-model", s.URL, s.Client())
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for _, key := range []string{"fake-A", "fake-B"} {
		wg.Add(1)
		go func(key string) {
			defer wg.Done()
			if _, err := p.Generate(context.Background(), key, Options{Prompt: key}); err != nil {
				t.Error(err)
			}
		}(key)
	}
	wg.Wait()
}

func TestRejectsUnsafeAndOversizedResponses(t *testing.T) {
	cases := []struct {
		name, body string
		code       ErrorCode
	}{
		{"mismatched_mime", `{"status":"completed","steps":[{"type":"model_output","content":[{"type":"image","mime_type":"image/jpeg","data":"` + base64.StdEncoding.EncodeToString(fixture(t, "image/png")) + `"}]}]}`, InvalidImage},
		{"oversize", strings.Repeat(" ", maxResponseBytes+1), ResponseTooBig},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, tc.body) }))
			defer s.Close()
			p, err := NewGemini("test-model", s.URL, s.Client())
			if err != nil {
				t.Fatal(err)
			}
			_, err = p.Generate(context.Background(), "fake-secret", Options{Prompt: "test"})
			if Code(err) != tc.code {
				t.Fatalf("got %v, want %s", err, tc.code)
			}
		})
	}
}

func TestRejectsInvalidRequestsBeforeDispatch(t *testing.T) {
	var calls atomic.Int32
	c := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		calls.Add(1)
		return nil, errors.New("unexpected dispatch")
	})}
	openai, err := NewOpenAI("test-model", "", c)
	if err != nil {
		t.Fatal(err)
	}
	gemini, err := NewGemini("test-model", "", c)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	opts := Options{Prompt: "Keep Vietnamese: Tiếng Việt"}
	tests := []struct {
		code ErrorCode
		run  func() (Result, error)
	}{
		{Cancelled, func() (Result, error) { return openai.Generate(cancelled, "fake", opts) }},
		{InvalidAPIKey, func() (Result, error) { return openai.Generate(ctx, "fake\x01key", opts) }},
		{InvalidImage, func() (Result, error) { return openai.Edit(ctx, "fake", opts, Image{Bytes: []byte("not an image")}) }},
		{InvalidRequest, func() (Result, error) {
			return openai.Generate(ctx, "fake", Options{Prompt: "test", AspectRatio: "16:9"})
		}},
		{InvalidRequest, func() (Result, error) { return gemini.Generate(ctx, "fake", Options{Prompt: "test", Quality: "low"}) }},
	}
	for _, tc := range tests {
		_, err := tc.run()
		if Code(err) != tc.code {
			t.Errorf("got %v, want %s", err, tc.code)
		}
	}
	if calls.Load() != 0 {
		t.Fatal("dispatched invalid input")
	}
	if _, err := NewOpenAI("test-model", "http://example.com/v1", nil); Code(err) != InvalidConfig {
		t.Fatal("accepted non-TLS deployment endpoint")
	}
}
