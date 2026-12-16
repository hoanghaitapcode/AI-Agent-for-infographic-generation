package images

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestGeminiDesignSingleStructuredRequest(t *testing.T) {
	const candidate = `{"finishReason":"STOP","content":{"parts":[{"thought":true,"text":"not output"},{"text":"{\"topic\":"},{"text":"\"Nước\"}"}]}}`
	for _, tc := range []struct {
		name   string
		status int
		body   string
		valid  bool
	}{
		{"split JSON", 200, `{"candidates":[` + candidate + `]}`, true},
		{"truncated", 200, `{"candidates":[` + strings.Replace(candidate, "STOP", "MAX_TOKENS", 1) + `]}`, false},
		{"blocked", 200, `{"promptFeedback":{"blockReason":"SAFETY"},"candidates":[` + candidate + `]}`, false},
		{"ambiguous", 200, `{"candidates":[` + candidate + `,` + candidate + `]}`, false},
		{"oversized wire", 200, `{"candidates":[` + candidate + `]}` + strings.Repeat(" ", 1<<20), false},
		{"no model fallback", 503, "private details", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			client := &http.Client{Transport: mockRoundTripper(func(r *http.Request) (*http.Response, error) {
				calls++
				var req geminiRequest
				if r.Method != "POST" || r.Header.Get("x-goog-api-key") != "dummy" || r.URL.RawQuery != "" ||
					r.URL.Path != "/v1beta/models/design-test:generateContent" || json.NewDecoder(r.Body).Decode(&req) != nil ||
					req.System == nil || req.System.Parts[0].Text != "trusted" || req.Contents[0].Parts[0].Text != "untrusted" ||
					req.Config["responseMimeType"] != "application/json" || req.Config["maxOutputTokens"] != float64(8192) {
					t.Fatal("incorrect design request, missing JSON bound, or source leaked into instructions")
				}
				return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body)), Header: make(http.Header)}, nil
			})}
			g := NewGeminiEnhancer(GeminiConfig{APIKey: "dummy", Model: "design-test", HTTPClient: client})
			got, err := g.GenerateDesignJSON(context.Background(), "trusted", "untrusted")
			if calls != 1 || (err == nil) != tc.valid || tc.valid && got != `{"topic":"Nước"}` || !tc.valid && got != "" {
				t.Fatalf("calls=%d, valid=%v, err=%v", calls, tc.valid, err)
			}
		})
	}
	if _, err := NewGeminiEnhancer(GeminiConfig{}).GenerateDesignJSON(context.Background(), "s", "p"); err != ErrGeminiKeyMissing {
		t.Fatalf("absent key: %v", err)
	}
}
