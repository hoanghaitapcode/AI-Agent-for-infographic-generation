package images

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

type editorialTransport func(*http.Request) (*http.Response, error)

func (f editorialTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestContentEditorSingleCall(t *testing.T) {
	in := contentInput{Prompt: "Software engineer", Language: "vi"}
	draft := mockContent(in)
	draft.Title = "Kỹ sư phần mềm"
	for _, tc := range []struct {
		name, stop string
		status     int
		ok         bool
	}{
		{"success", "STOP", 200, true}, {"truncated", "MAX_TOKENS", 200, false}, {"busy", "", 503, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			client := &http.Client{Transport: editorialTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				var req geminiRequest
				if json.NewDecoder(r.Body).Decode(&req) != nil || req.System == nil || req.Config["responseJsonSchema"] == nil || req.Config["thinkingConfig"] == nil || !strings.Contains(req.Contents[0].Parts[0].Text, in.Prompt) {
					t.Fatal("missing instructions or schema")
				}
				raw, _ := json.Marshal(draft)
				part, _ := json.Marshal(string(raw))
				reply := `{"candidates":[{"finishReason":"` + tc.stop + `","content":{"parts":[{"text":` + string(part) + `}]}}]}`
				return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(reply))}, nil
			})}
			got, err := NewGeminiEnhancer(GeminiConfig{APIKey: "test", HTTPClient: client}).analyzeContent(context.Background(), in)
			if calls != 1 || (err == nil) != tc.ok || tc.ok && got.Title != draft.Title {
				t.Fatalf("calls=%d err=%v", calls, err)
			}
		})
	}
}

func TestContentOnlyFromSource(t *testing.T) {
	in := contentInput{Source: "API design", SourceOnly: true, Language: "en"}
	d := mockContent(in)
	if !d.valid(in, true) {
		t.Fatal("rejected supported excerpts")
	}
	d.Sections[0].Items[0].Description = "unverified"
	if d.valid(in, true) {
		t.Fatal("accepted unsupported claim")
	}
	d.Sections = []contentSection{}
	if !d.valid(in, true) {
		t.Fatal("title-only should work")
	}
}
