package images

import (
	"fmt"
	"infocraft.local/api/internal/designplanner"
	"infocraft.local/api/internal/layouts"
	"infocraft.local/api/internal/promptpipeline"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Use the stored A/B text only. This cannot send provider requests.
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
	for _, run := range []string{"A", "B"} {
		count := 0
		for n := 1; n <= 7; n++ {
			id := fmt.Sprintf("C%02d", n)
			var snap contentSnapshot
			qualityRead(t, filepath.Join(root, run, id, "approved.json"), &snap)
			for _, aspect := range []string{"16:9", "9:16", "1:1"} {
				d, in := snap.planInput(aspect)
				r := row{Run: run, Case: id, Aspect: aspect, Characters: designplanner.Analyze(in).Characters, Levels: map[string]int{}}
				for _, p := range designplanner.Recommend(in, true) {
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
		if count != 7*3*len(layouts.Styles())*len(layouts.Options()) {
			t.Fatal(count)
		}
	}
	qualitySave(t, filepath.Join(root, "matrix.json"), summaries)
}
