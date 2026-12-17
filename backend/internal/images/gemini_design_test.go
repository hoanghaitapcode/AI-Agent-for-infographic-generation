package images

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"infocraft.local/api/internal/promptpipeline"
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
		{"internal thoughts only", 200, `{"candidates":[{"finishReason":"STOP","content":{"parts":[{"thought":true,"text":"private"}]}}]}`, false},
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

func TestAnalyzeDesignThroughFakeGeminiTransport(t *testing.T) {
	in := promptpipeline.Input{Prompt: "Tái chế: 120 hộ tham gia.", Locale: "vi"}
	const response = `{
        "analysis":{"topic":"Tái chế","contentType":"statistics","complexity":"low","audience":"Cư dân","sourceLanguage":"vi","outputLanguage":"vi","learningObjectives":["Biết số hộ tham gia."],"preservedFacts":["120 hộ tham gia"]},
        "structuredContent":{"title":"Tái chế","language":"vi","textMode":"standard","sections":[{"id":"homes","heading":"Tham gia","content":"120 hộ tham gia.","visualDescription":"Cụm nhà","textLabels":["120 hộ"],"dialogues":[],"preservedFacts":["120 hộ tham gia"]}]},
        "recommendations":[
            {"layoutId":"dashboard","variantId":null,"styleId":"technical-schematic","reason":"Nhấn mạnh số hộ."},
            {"layoutId":"dashboard","variantId":null,"styleId":"corporate-memphis","reason":"Tách riêng số liệu."},
            {"layoutId":"bento-grid","variantId":null,"styleId":"craft-handmade","reason":"Tạo cảm giác gần gũi."}
        ]
    }`
	const key = "synthetic-text-credential"
	calls := 0
	client := &http.Client{Transport: mockRoundTripper(func(r *http.Request) (*http.Response, error) {
		calls++
		payload, err := io.ReadAll(r.Body)
		var req geminiRequest
		var source promptpipeline.Input
		if err != nil || strings.Contains(string(payload), key) || r.Header.Get("x-goog-api-key") != key ||
			json.Unmarshal(payload, &req) != nil || req.System == nil || strings.Contains(req.System.Parts[0].Text, in.Prompt) ||
			json.Unmarshal([]byte(req.Contents[0].Parts[0].Text), &source) != nil || source != in {
			t.Fatal("credential or prompt crossed its request boundary")
		}
		text, err := json.Marshal(response)
		if err != nil {
			t.Fatal(err)
		}
		body := `{"candidates":[{"finishReason":"STOP","content":{"parts":[{"text":` + string(text) + `}]}}]}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}
	a := promptpipeline.NewAnalyzer(NewGeminiEnhancer(GeminiConfig{APIKey: key, HTTPClient: client}))
	d, err := a.Analyze(context.Background(), in)
	if calls != 1 || err != nil || d.Recommendations[0].Reason != "Nhấn mạnh số hộ." ||
		d.StructuredContent.Sections[0].TextLabels[0] != "120 hộ" {
		t.Fatalf("calls=%d, err=%v, design or recommendation lost", calls, err)
	}
}
