package images

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"infocraft.local/api/internal/designplanner"
)

type editorialTransport func(*http.Request) (*http.Response, error)

func (f editorialTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestContentEditorSingleCall(t *testing.T) {
	in := contentInput{Prompt: "Software engineer", Language: "vi"}
	draft := mockContent(in)
	draft.Title = "Kỹ sư phần mềm"
	draft.LayoutCandidates = []designplanner.Candidate{{ID: "bento-grid"}, {ID: "invalid"}}
	for _, tc := range []struct {
		name, stop string
		status     int
		ok         bool
	}{
		{"success", "STOP", 200, true}, {"timeout", "", 0, false}, {"broken", "STOP", 200, false}, {"truncated", "MAX_TOKENS", 200, false}, {"busy", "", 503, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			client := &http.Client{Transport: editorialTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				if tc.name == "timeout" {
					return nil, context.DeadlineExceeded
				}
				var req geminiRequest
				if json.NewDecoder(r.Body).Decode(&req) != nil || req.System == nil || req.Config["responseJsonSchema"] == nil || req.Config["thinkingConfig"] == nil || !strings.Contains(req.Contents[0].Parts[0].Text, in.Prompt) {
					t.Fatal("missing instructions or schema")
				}
				if !strings.Contains(req.System.Parts[0].Text, "Best For:") || !strings.Contains(req.System.Parts[0].Text, "linear-progression |") {
					t.Fatal("missing Markdown catalog in single analysis")
				}
				raw, _ := json.Marshal(draft)
				if tc.name == "broken" {
					raw = []byte("{")
				}
				part, _ := json.Marshal(string(raw))
				reply := `{"candidates":[{"finishReason":"` + tc.stop + `","content":{"parts":[{"text":` + string(part) + `}]}}]}`
				return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(reply))}, nil
			})}
			got, err := NewGeminiEnhancer(GeminiConfig{APIKey: "test", HTTPClient: client}).analyzeContent(context.Background(), in)
			if calls != 1 || (err == nil) != tc.ok || tc.ok && (got.Title != draft.Title || len(got.LayoutCandidates) != 1 || got.LayoutCandidates[0].ID != "bento-grid") {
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

func TestConcurrentAnalysisClaim(t *testing.T) {
	key := contentScope{owner: "local", project: "demo", artifact: "a"}
	defer activeAnalyses.Delete(key)
	start := make(chan struct{})
	claims := make(chan bool, 2)
	for range 2 {
		go func() { <-start; claims <- claimAnalysis(key) }()
	}
	close(start)
	if <-claims == <-claims {
		t.Fatal("only one parallel request may analyze")
	}
	activeAnalyses.Delete(key)
	if !claimAnalysis(key) {
		t.Fatal("explicit new action must be allowed")
	}
}

func TestEditorialDeadlineIsolation(t *testing.T) {
	g := NewGeminiEnhancer(GeminiConfig{})
	if g.editorialClient.Timeout != 40*time.Second || g.cfg.HTTPClient.Timeout != 30*time.Second {
		t.Fatal("wrong budgets")
	}
	custom := &http.Client{Timeout: time.Second}
	g = NewGeminiEnhancer(GeminiConfig{HTTPClient: custom})
	if g.editorialClient.Timeout != custom.Timeout || g.cfg.HTTPClient.Timeout != custom.Timeout {
		t.Fatal("overrode custom timeout")
	}
}
