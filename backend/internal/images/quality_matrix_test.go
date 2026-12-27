//go:build quality_eval

package images

import (
	"infocraft.local/api/internal/designplanner"
	"infocraft.local/api/internal/layouts"
	"infocraft.local/api/internal/promptpipeline"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Use stored text only. This cannot send provider requests.
func TestQualityCatalogMatrix(t *testing.T) {
	if os.Getenv("QUALITY_MATRIX") != "1" {
		t.Skip("requires frozen local drafts")
	}
	root := "../../../output/quality"
	type row struct {
		Run, Case, Aspect string
		Picks             []layouts.Selection
		Characters        int
		Levels            map[string]int
	}
	var summaries []row
	runs := []string{"A", "B"}
	if os.Getenv("QUALITY_SIMPLIFIED") == "1" {
		root += "/simplified"
		runs = []string{"SFinal"}
	} else if os.Getenv("QUALITY_P5") == "1" {
		root += "/p5"
		runs = []string{"Final"}
	} else if os.Getenv("QUALITY_P4") == "1" {
		root += "/p4"
		runs = []string{"J", "L", "F", "M", "N"}
	}
	for _, run := range runs {
		count := 0
		files, err := filepath.Glob(filepath.Join(root, run, "*", "approved.json"))
		qualityCheck(t, err)
		if run == "SFinal" {
			for _, r := range []string{"SFinalH", "SAgain", "SAgainH"} {
				more, err := filepath.Glob(filepath.Join(root, r, "*", "approved.json"))
				qualityCheck(t, err)
				files = append(files, more...)
			}
			if len(files) != 10 {
				t.Fatal("expected ten approved drafts")
			}
		}
		if run == "Final" {
			other, err := filepath.Glob(filepath.Join(root, "Availability", "*", "approved.json"))
			qualityCheck(t, err)
			files = append(files, other...)
			for i, file := range files {
				for _, revision := range []string{"Brief", "Direction"} {
					fixed := filepath.Join(root, revision, filepath.Base(filepath.Dir(file)), "approved.json")
					if _, err := os.Stat(fixed); err == nil {
						if files[i] != file {
							t.Fatal("ambiguous revision", file)
						}
						files[i] = fixed
					}
				}
			}
		}
		seen := map[string]bool{}
		if len(files) == 0 || (run == "A" || run == "B" || run == "Final") && len(files) != 7 {
			t.Fatal("missing fixtures", run)
		}
		for _, file := range files {
			id := filepath.Base(filepath.Dir(file))
			if seen[id] {
				t.Fatal("duplicate fixture", id)
			}
			seen[id] = true
			source := filepath.Base(filepath.Dir(filepath.Dir(file)))
			var snap contentSnapshot
			qualityRead(t, file, &snap)
			for _, aspect := range []string{"16:9", "9:16", "1:1"} {
				d, in := snap.planInput(aspect)
				r := row{Run: source, Case: id, Aspect: aspect, Characters: designplanner.Analyze(in).Characters, Levels: map[string]int{}}
				for _, p := range designplanner.Recommend(in, true) {
					if p.Mismatch || p.StyleConflict {
						t.Fatal("incompatible auto plan", id, p.Selection)
					}
					r.Picks = append(r.Picks, p.Selection)
				}
				if len(r.Picks) == 0 {
					t.Fatal("no ranking", id)
				}
				if aspect == "16:9" {
					t.Log(run, id, r.Characters, r.Picks[0])
				}
				var expected string
				for _, l := range layouts.Options() {
					for _, s := range layouts.Styles() {
						sel := layouts.Selection{LayoutID: l.ID, StyleID: s.ID}
						p := designplanner.Compose(in, sel)
						d.Contract = p.Contract(in.Intent)
						prompt, err := promptpipeline.CompilePrompt(sel, aspect, d)
						qualityCheck(t, err)
						_, labels, ok := strings.Cut(prompt, "## TEXT LABELS\n")
						if !ok || p.Selection != sel || len(p.Blocks) != len(in.Groups) || labels == "" || expected != "" && labels != expected {
							t.Fatal("invalid mapping", id, sel)
						}
						expected = labels
						r.Levels[p.Reading.Level]++
						count++
					}
				}
				summaries = append(summaries, r)
			}
		}
		t.Log(run, "compiled", count)
		if count != len(files)*3*len(layouts.Styles())*len(layouts.Options()) {
			t.Fatal(count)
		}
	}
	qualitySave(t, filepath.Join(root, "matrix.json"), summaries)
}
