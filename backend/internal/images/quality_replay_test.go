//go:build quality_eval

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
	type benchmarkCase struct{ ID, Prompt, Audience, Goal, Source string }
	var cases []benchmarkCase
	casePath := "../../../scripts/quality/cases.json"
	var locked map[string]layouts.Selection
	contextRun := run == "SContext" || run == "SProbe"
	withBrief := run == "Brief40" || run == "Brief20" || run == "Evidence" || contextRun
	switch run {
	case "SContext", "SProbe":
		root += "/simplified"
		casePath = "../../../scripts/quality/context.json"
	case "A", "B", "C", "D":
	case "ContentOnly", "Editorial":
		root += "/content-only"
	case "Evidence":
		root += "/content-only"
		casePath = "../../../scripts/quality/brief40.json"
	case "Brief40", "Brief20":
		root += "/content-only"
		casePath = "../../../scripts/quality/brief40.json"
	case "Diverse24":
		root += "/content-only"
		casePath = "../../../scripts/quality/diverse24.json"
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
	if contextRun {
		var controls []benchmarkCase
		qualityRead(t, "../../../scripts/quality/brief40.json", &controls)
		byID := map[string]benchmarkCase{}
		for _, c := range controls {
			byID[c.ID] = c
		}
		var paired []benchmarkCase
		for i, c := range cases {
			base, ok := byID[c.ID]
			if !ok {
				if !strings.HasPrefix(c.ID, "X") {
					t.Fatal("missing control", c.ID)
				}
				if run == "SContext" {
					paired = append(paired, c)
				}
				continue
			}
			c.Audience, c.Goal = base.Audience, base.Goal
			if run == "SProbe" {
				c.ID += "-I"
				c.Prompt += "\n\nDữ kiện tình huống:\n" + c.Source
				c.Source = ""
				paired = append(paired, c)
				continue
			}
			base.ID += "-B"
			c.ID += "-R"
			if i%2 == 0 {
				paired = append(paired, c, base)
			} else {
				paired = append(paired, base, c)
			}
		}
		cases = paired
		if run == "SProbe" {
			var extra []benchmarkCase
			qualityRead(t, "../../../scripts/quality/context-probe.json", &extra)
			cases = append(extra, cases...)
		}
	}
	if run == "Evidence" {
		var extra []benchmarkCase
		qualityRead(t, "../../../scripts/quality/evidence.json", &extra)
		cases = append(cases, extra...)
	}
	if run == "SLocked" {
		var extra []benchmarkCase
		qualityRead(t, "../../../scripts/quality/simplified.json", &extra)
		cases = append(cases, extra...)
	}
	if run == "Brief40" || run == "Brief20" {
		topics := cases
		cases = nil
		modes := []string{"T", "A", "G", "B"}
		for i, topic := range topics {
			for j := range modes {
				// Rotate order across topics to distribute possible timeouts.
				c := topic
				mode := modes[(j+i)%len(modes)]
				if run == "Brief20" && mode != "T" && mode != "B" {
					continue
				}
				c.ID += "-" + mode
				if mode == "T" || mode == "G" {
					c.Audience = ""
				}
				if mode == "T" || mode == "A" {
					c.Goal = ""
				}
				cases = append(cases, c)
			}
		}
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
			if withBrief {
				snap.Input.Source = c.Source
				snap.Input.Audience, snap.Input.Goal = c.Audience, c.Goal
			}
			if contextRun && !snap.Input.valid() {
				t.Fatal("invalid benchmark input")
			}
			source := dir
			if run == "Brief20" {
				source = filepath.Join(root, "Brief40", c.ID)
			}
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
				var d contentDraft
				var err error
				if contextRun {
					// Record only the visible response for synthetic benchmark inputs.
					in := snap.Input
					var raw string
					raw, err = g.requestEditorialJSON(context.Background(), in, in.editorialSystem(), editorialSchema(in))
					if err == nil {
						qualityCheck(t, os.WriteFile(filepath.Join(dir, "response.txt"), []byte(raw), 0600))
						d, err = decodeContentDraft(in, raw)
					}
				} else {
					d, err = g.analyzeContent(context.Background(), snap.Input)
				}
				qualitySave(t, filepath.Join(dir, "analysis.json"), map[string]any{"input": snap.Input, "draft": d, "model": g.cfg.Model, "calls": calls, "ms": time.Since(start).Milliseconds(), "success": err == nil, "revision": os.Getenv("QUALITY_REV")})
				if err != nil || calls != 1 {
					t.Fatalf("analysis failed (%v), no retry", err)
				}
				snap.Draft = d
				qualitySave(t, file, snap)
			} else {
				qualityRead(t, file, &snap)
			}
			if contextRun {
				qualitySave(t, filepath.Join(dir, "warnings.json"), snap.quantityWarnings())
			}
			if !snap.Approved || !snap.Draft.valid(snap.Input, true) || snap.Input.Prompt != c.Prompt || withBrief && (snap.Input.Source != c.Source || snap.Input.Audience != c.Audience || snap.Input.Goal != c.Goal) {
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
			if run == "ContentOnly" || run == "Editorial" || run == "Diverse24" || run == "Brief40" || run == "Evidence" || os.Getenv("QUALITY_TEXT_ONLY") == "1" {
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
			if run == "D" || run == "Brief20" {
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

// Offline experiment on synthetic examples. Never modify the frozen files or submit a job.
func TestContextEvidenceAudit(t *testing.T) {
	if os.Getenv("QUALITY_CONTEXT_AUDIT") != "1" {
		t.Skip("requires local SContext and SProbe results")
	}
	for _, run := range []string{"SContext", "SProbe"} {
		files, err := filepath.Glob(filepath.Join("../../../output/quality/simplified", run, "*", "approved.json"))
		qualityCheck(t, err)
		if len(files) == 0 {
			t.Fatal("missing results", run)
		}
		sourced, references := 0, 0
		for _, f := range files {
			var snap contentSnapshot
			qualityRead(t, f, &snap)
			if !snap.Input.valid() || !snap.Draft.valid(snap.Input, true) {
				t.Fatal(f)
			}
			if snap.Input.Source == "" {
				continue
			}
			sourced++
			for _, group := range snap.Draft.Sections {
				for i := range group.Items {
					item := &group.Items[i]
					if item.Origin != "source" {
						continue
					}
					references++
					before := *item
					item.Quote = before.Quote + " [extra]"
					if snap.Draft.valid(snap.Input, true) {
						t.Fatal("unexpected acceptance of altered quote", f)
					}
					*item = before
					item.Description = "Số liệu mới không có trong nguồn 98765%."
					flagged := false
					for _, issue := range snap.quantityWarnings() {
						if issue.Value == "98765%" {
							flagged = true
						}
					}
					if !snap.Draft.valid(snap.Input, true) || !flagged {
						t.Fatal("unexpected result for changed copy", f)
					}
					*item = before
				}
			}
		}
		t.Log(run, len(files), "approved drafts,", sourced, "with source,", references, "source items checked")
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

func TestQuantityReplay(t *testing.T) {
	if os.Getenv("QUALITY_EVIDENCE") != "1" {
		t.Skip("requires local content benchmark results")
	}
	root := "../../../output/quality/content-only"
	total := 0
	results := map[string][]quantityWarning{}
	for _, run := range []string{"Brief40", "Diverse24", "Combined10", "Evidence"} {
		files, err := filepath.Glob(filepath.Join(root, run, "*", "analysis.json"))
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range files {
			var a struct {
				Input   contentInput
				Draft   contentDraft
				Success bool
			}
			qualityRead(t, path, &a)
			if !a.Success {
				continue
			}
			if run != "Evidence" {
				total++
			}
			key := run + "/" + filepath.Base(filepath.Dir(path))
			results[key] = (contentSnapshot{Input: a.Input, Draft: a.Draft}).quantityWarnings()
		}
	}
	qualitySave(t, filepath.Join(root, "Evidence", "warnings.json"), results)
	if total != 68 {
		t.Fatalf("got %d historical drafts", total)
	}
	for k, want := range map[string]string{"Brief40/B09-B": "40% 20%", "Combined10/B09": "70% 40%"} {
		var percentages []string
		for _, w := range results[k] {
			if strings.HasSuffix(w.Value, "%") {
				percentages = append(percentages, w.Value)
			}
		}
		if strings.Join(percentages, " ") != want {
			t.Errorf("%s: %v", k, results[k])
		}
	}
}
