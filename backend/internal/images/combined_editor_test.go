//go:build quality_eval

package images

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/joho/godotenv"
)

// This schema is confined to the text experiment. Studio keeps its existing contract.
func combinedSchema(in contentInput) map[string]any {
	type obj = map[string]any
	schema := editorialSchema(in)
	properties := schema["properties"].(obj)
	str := obj{"type": "string"}
	properties["learningObjectives"] = obj{"type": "array", "items": str, "minItems": 1, "maxItems": 3}
	properties["preservedFacts"] = obj{"type": "array", "items": str}
	schema["required"] = append(schema["required"].([]string), "learningObjectives", "preservedFacts")
	schema["propertyOrdering"] = append([]string{"learningObjectives", "preservedFacts"}, schema["propertyOrdering"].([]string)...)
	properties["goal"] = obj{"type": "string", "description": "Brief reader goal. Keep specific outcomes in learningObjectives."}
	group := properties["sections"].(obj)["items"].(obj)
	fields := group["properties"].(obj)
	fields["content"], fields["visualMeaning"] = str, str
	group["required"] = append(group["required"].([]string), "content", "visualMeaning")
	group["propertyOrdering"] = []string{"content", "visualMeaning", "heading", "relationship", "priority", "kind", "items"}
	return schema
}

// Remove only the experimental annotations before applying the Studio validator.
func combinedCopy(t *testing.T, in contentInput, raw string) contentDraft {
	t.Helper()
	var data map[string]json.RawMessage
	qualityCheck(t, json.Unmarshal([]byte(raw), &data))
	var objectives, facts []string
	qualityCheck(t, json.Unmarshal(data["learningObjectives"], &objectives))
	qualityCheck(t, json.Unmarshal(data["preservedFacts"], &facts))
	if len(objectives) < 1 || len(objectives) > 3 || facts == nil {
		t.Fatal("invalid editorial metadata")
	}
	for _, fact := range facts {
		if fact == "" || (!strings.Contains(in.Prompt, fact) && !strings.Contains(in.Source, fact)) {
			t.Fatal("unmatched evidence")
		}
	}
	delete(data, "learningObjectives")
	delete(data, "preservedFacts")
	var groups []map[string]json.RawMessage
	qualityCheck(t, json.Unmarshal(data["sections"], &groups))
	for _, g := range groups {
		for _, field := range []string{"content", "visualMeaning"} {
			var s string
			qualityCheck(t, json.Unmarshal(g[field], &s))
			if strings.TrimSpace(s) == "" {
				t.Fatal("empty annotation")
			}
			delete(g, field)
		}
	}
	b, err := json.Marshal(groups)
	qualityCheck(t, err)
	data["sections"] = b
	b, err = json.Marshal(data)
	qualityCheck(t, err)
	d, err := decodeContentDraft(in, string(b))
	qualityCheck(t, err)
	return d
}

// Explicit opt-in, one immutable attempt per archived brief. No image provider.
func TestCombinedEditorReplay(t *testing.T) {
	if os.Getenv("QUALITY_RUN") != "Combined10" {
		t.Skip("requires Brief40 text fixtures")
	}
	root := "../../../output/quality/content-only"
	guide, err := os.ReadFile("../../../scripts/quality/combined-editor.md")
	qualityCheck(t, err)
	var cases []struct{ ID, Prompt, Audience, Goal string }
	qualityRead(t, "../../../scripts/quality/brief40.json", &cases)
	if len(cases) != 10 {
		t.Fatal("expected ten topics")
	}
	for _, c := range cases {
		t.Run(c.ID, func(t *testing.T) {
			var base struct {
				Input   contentInput
				Model   string
				Success bool
				Calls   int
			}
			qualityRead(t, filepath.Join(root, "Brief40", c.ID+"-B", "analysis.json"), &base)
			in := base.Input
			if !base.Success || base.Calls != 1 || !in.valid() || in.Prompt != c.Prompt || in.Goal != c.Goal || in.Audience != c.Audience {
				t.Fatal("mismatched control")
			}
			dir := filepath.Join(root, "Combined10", c.ID)
			qualityCheck(t, os.MkdirAll(dir, 0700))
			path := filepath.Join(dir, "response.json")
			var a struct {
				Raw   string
				Calls int
				MS    int64
				Model string
				Input contentInput
			}
			if _, err := os.Stat(path); os.IsNotExist(err) && os.Getenv("QUALITY_LIVE") == "Combined10" {
				env, err := godotenv.Read("../../.env")
				qualityCheck(t, err)
				if env["GEMINI_API_KEY"] == "" {
					t.Fatal("missing Gemini key")
				}
				lock, err := os.OpenFile(filepath.Join(dir, "analysis.lock"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
				qualityCheck(t, err)
				lock.Close()
				client := &http.Client{Timeout: editorialTimeout, Transport: editorialTransport(func(r *http.Request) (*http.Response, error) {
					a.Calls++
					if a.Calls != 1 {
						t.Fatal("duplicate analysis")
					}
					return http.DefaultTransport.RoundTrip(r)
				})}
				a.Input, a.Model = in, base.Model
				g := NewGeminiEnhancer(GeminiConfig{APIKey: env["GEMINI_API_KEY"], Model: a.Model, HTTPClient: client})
				system := in.editorialSystem() + "\n" + string(guide)
				qualityCheck(t, os.WriteFile(filepath.Join(dir, "system.md"), []byte(system), 0600))
				start := time.Now()
				a.Raw, err = g.requestEditorialJSON(context.Background(), in, system, combinedSchema(in))
				a.MS = time.Since(start).Milliseconds()
				qualitySave(t, path, a)
				if err != nil {
					t.Fatal("text request failed, no retry")
				}
			} else {
				qualityRead(t, path, &a)
			}
			if a.Input != in || a.Model != base.Model || a.Calls != 1 || a.Raw == "" {
				t.Fatal("invalid or unavailable response")
			}
			d := combinedCopy(t, in, a.Raw)
			qualitySave(t, filepath.Join(dir, "analysis.json"), map[string]any{"draft": d, "input": in, "calls": a.Calls, "ms": a.MS, "model": a.Model, "success": true, "editorial": json.RawMessage(a.Raw)})
		})
	}
}
