package images

import (
	"context"
	"encoding/json"
	"github.com/joho/godotenv"
	"infocraft.local/api/internal/designplanner"
	"infocraft.local/api/internal/layouts"
	"infocraft.local/api/internal/promptpipeline"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func qualityCheck(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func qualityRead(t *testing.T, path string, out any) {
	t.Helper()
	b, e := os.ReadFile(path)
	qualityCheck(t, e)
	qualityCheck(t, json.Unmarshal(b, out))
}
func qualitySave(t *testing.T, path string, v any) {
	t.Helper()
	b, e := json.MarshalIndent(v, "", "  ")
	qualityCheck(t, e)
	qualityCheck(t, os.WriteFile(path, b, 0600))
}

// Opt-in benchmark. Reserve before sending, including failures. Never retry a paid call on replay.
func TestQualityReplay(t *testing.T) {
	run := os.Getenv("QUALITY_RUN")
	if run == "" {
		t.Skip("offline unless explicitly configured")
	}
	root := "../../../output/quality"
	var cases []struct{ ID, Prompt string }
	casePath := "../../../scripts/quality/cases.json"
	var locked map[string]layouts.Selection
	switch run {
	case "A", "B", "C", "D":
	case "ContentOnly", "Editorial":
		root += "/content-only"
	case "SLocked":
		root += "/simplified"
	case "SBase", "SHold", "SNew", "SExtra", "SRecover", "SBaseRecover", "SFinal", "SFinalH", "SAgain", "SAgainH":
		root += "/simplified"
		if run != "SNew" && run != "SRecover" && run != "SFinal" && run != "SAgain" {
			casePath = "../../../scripts/quality/simplified.json"
		}
	case "P5", "Release", "Final", "Availability", "Brief", "Direction":
		root += "/p5"
	case "J", "F", "G", "K", "L", "M", "N":
		root += "/p4"
		if run == "N" {
			casePath = "../../../scripts/quality/regression.json"
		}
		if run == "F" {
			casePath = "../../../scripts/quality/transfer.json"
		}
		if run == "M" {
			casePath = "../../../scripts/quality/roles.json"
		}
		if run == "K" {
			qualityRead(t, "../../../scripts/quality/locked.json", &locked)
		}
	default:
		t.Fatal("unknown run")
	}
	qualityRead(t, casePath, &cases)
	if run == "SLocked" {
		var extra []struct{ ID, Prompt string }
		qualityRead(t, "../../../scripts/quality/simplified.json", &extra)
		cases = append(cases, extra...)
	}
	for _, c := range cases {
		t.Run(c.ID, func(t *testing.T) {
			if original, ok := map[string]string{"SAgain": "SFinal", "SAgainH": "SFinalH", "SRecover": "SNew", "SExtra": "SHold", "SBaseRecover": "SBase"}[run]; ok {
				var attempt struct {
					Calls   int
					Success bool
				}
				qualityRead(t, filepath.Join(root, original, c.ID, "analysis.json"), &attempt)
				if attempt.Success || attempt.Calls != 1 {
					t.Fatal("requires an unavailable original")
				}
			}
			if run == "Direction" && c.ID != "C03" {
				t.Skip("only remeasure comparisons")
			}
			if run == "Brief" && !shortWorkflow.MatchString(c.Prompt) {
				t.Skip("only remeasure explicit short copy")
			}
			if run == "Availability" {
				var prior struct {
					Calls   int
					Success bool
				}
				qualityRead(t, filepath.Join(root, "Final", c.ID, "analysis.json"), &prior)
				if prior.Success || prior.Calls != 1 {
					t.Fatal("availability run requires a failed measurement")
				}
			}
			control := map[string]string{"C04": "../p5/Brief", "C05": "../p5/Final", "H03": "SBase"}[c.ID]
			if run == "SLocked" && control == "" {
				t.Skip("same design")
			}
			dir := filepath.Join(root, run, c.ID)
			qualityCheck(t, os.MkdirAll(dir, 0700))
			snap := contentSnapshot{Input: contentInput{Language: "vi", Aspect: "16:9", Detail: "standard", Prompt: c.Prompt}, Version: 1, Approved: true}
			source := dir
			if run == "SLocked" {
				revision := "SFinal"
				if c.ID == "H03" {
					revision = "SFinalH"
				}
				source = filepath.Join(root, revision, c.ID)
			}
			if run == "G" || run == "K" {
				source = filepath.Join(root, "..", "B", c.ID)
			}
			if run == "C" {
				source = filepath.Join(root, "A", c.ID)
			}
			if run == "D" {
				source = filepath.Join(root, "B", c.ID)
			}
			file := filepath.Join(source, "approved.json")
			if _, e := os.Stat(file); os.IsNotExist(e) && source == dir && os.Getenv("QUALITY_LIVE") == run {
				env, _ := godotenv.Read("../../.env")
				if env["GEMINI_API_KEY"] == "" {
					t.Fatal("missing Gemini key")
				}
				f, e := os.OpenFile(filepath.Join(dir, "analysis.lock"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
				qualityCheck(t, e)
				f.Close()
				calls := 0
				client := &http.Client{Timeout: editorialTimeout, Transport: editorialTransport(func(r *http.Request) (*http.Response, error) {
					calls++
					if calls != 1 {
						t.Fatal("duplicate analysis")
					}
					return http.DefaultTransport.RoundTrip(r)
				})}
				g := NewGeminiEnhancer(GeminiConfig{APIKey: env["GEMINI_API_KEY"], HTTPClient: client})
				start := time.Now()
				d, err := g.analyzeContent(context.Background(), snap.Input)
				qualitySave(t, filepath.Join(dir, "analysis.json"), map[string]any{"input": snap.Input, "draft": d, "model": g.cfg.Model, "calls": calls, "ms": time.Since(start).Milliseconds(), "success": err == nil, "revision": os.Getenv("QUALITY_REV")})
				if err != nil || calls != 1 {
					t.Fatalf("analysis failed (%v), no retry", err)
				}
				snap.Draft = d
				qualitySave(t, file, snap)
			} else {
				qualityRead(t, file, &snap)
			}
			if !snap.Approved || !snap.Draft.valid(snap.Input, true) || snap.Input.Prompt != c.Prompt {
				t.Fatal("not an approved fixture")
			}
			if run == "P5" || run == "Release" || run == "Final" || run == "Availability" || run == "Brief" || run == "Direction" {
				prior := "L"
				if c.ID == "C01" {
					prior = "N"
				}
				var before contentSnapshot
				qualityRead(t, filepath.Join(root, "..", "p4", prior, c.ID, "approved.json"), &before)
				if before.Input != snap.Input {
					t.Fatal("P4 and P5 inputs differ")
				}
			}
			if run == "ContentOnly" || run == "Editorial" || os.Getenv("QUALITY_TEXT_ONLY") == "1" {
				return
			}
			design, in := snap.planInput("16:9")
			top := designplanner.Recommend(in, true)
			if len(top) == 0 {
				t.Fatal("no plans")
			}
			sel := top[0].Selection
			if run == "SLocked" {
				sel = layouts.Selection{}
				qualityRead(t, filepath.Join(root, control, c.ID, "selection.json"), &sel)
				if !sel.Valid() || sel == top[0].Selection {
					t.Fatal("invalid control")
				}
			}
			if run == "C" || run == "G" {
				qualityRead(t, filepath.Join(source, "selection.json"), &sel)
			}
			if run == "D" {
				sel = layouts.Selection{LayoutID: "bento-grid", StyleID: "corporate-memphis"}
			}
			if run == "K" {
				var ok bool
				sel, ok = locked[c.ID]
				if !ok || !sel.Valid() {
					t.Fatal("invalid locked pair")
				}
			}
			p := designplanner.Compose(in, sel)
			design.Contract = p.Contract(in.Intent)
			prompt, err := promptpipeline.CompilePrompt(sel, "16:9", design)
			qualityCheck(t, err)
			req, err := prepareImageRequest(context.Background(), nil, &Job{design: &generationDesign{Version: promptpipeline.CompilerVersion, OwnerID: "benchmark", Approved: &promptpipeline.PromptDesign{StudioPrompt: prompt, ContentVersion: snap.Version}}})
			qualityCheck(t, err)
			if !req.Compiled || req.Prompt != prompt {
				t.Fatal("worker prompt changed")
			}
			path := filepath.Join(dir, "prompt.txt")
			if prev, err := os.ReadFile(path); err == nil && string(prev) != prompt {
				t.Fatal("refusing to rewrite a frozen prompt")
			}
			qualitySave(t, filepath.Join(dir, "selection.json"), sel)
			qualitySave(t, filepath.Join(dir, "plan.json"), map[string]any{"profile": designplanner.Analyze(in), "top": top, "selected": p, "contract": design.Contract, "compiler": promptpipeline.CompilerVersion})
			qualityCheck(t, os.WriteFile(path, []byte(prompt), 0600))
			t.Log(c.ID, sel.LayoutID, sel.StyleID, len(snap.Draft.Sections))
		})
	}
}

// Opt-in P5 controls. Replay edits through the same review path as save and approval.
func TestSimplifiedReviewReplay(t *testing.T) {
	if os.Getenv("QUALITY_SIMPLE") != "1" {
		t.Skip("requires frozen P5 controls")
	}
	var manifest struct {
		Cases map[string]struct{ Path string }
	}
	qualityRead(t, "../../../scripts/quality/s-base.json", &manifest)
	if len(manifest.Cases) != 7 {
		t.Fatal("missing controls")
	}
	for id, c := range manifest.Cases {
		t.Run(id, func(t *testing.T) {
			path := filepath.Join("../../../output/quality/p5", c.Path, "approved.json")
			var base contentSnapshot
			qualityRead(t, path, &base)
			_, in := base.planInput("16:9")
			top := designplanner.Recommend(in, true)[0]
			for _, edit := range []string{"title", "heading"} {
				var next contentSnapshot
				qualityRead(t, path, &next)
				if edit == "title" {
					next.Draft.Title += "."
				} else {
					next.Draft.Sections[len(next.Draft.Sections)-1].Heading += "."
				}
				next.Draft = base.Draft.reviewed(next.Draft)
				next.Draft = next.Draft.reviewed(next.Draft)
				d, current := next.planInput("16:9")
				pick := designplanner.Recommend(current, true)[0]
				if pick.Selection != top.Selection || designplanner.Analyze(current).Structure != designplanner.Analyze(in).Structure || current.Groups[len(current.Groups)-1].Relationship != in.Groups[len(in.Groups)-1].Relationship {
					t.Errorf("%s changed semantic recommendation %v -> %v", edit, top.Selection, pick.Selection)
				}
				d.Contract = pick.Contract(current.Intent)
				prompt, err := promptpipeline.CompilePrompt(pick.Selection, "16:9", d)
				qualityCheck(t, err)
				if !strings.Contains(prompt, next.Draft.Title) {
					t.Fatal("lost user edit")
				}
			}
		})
	}
}
