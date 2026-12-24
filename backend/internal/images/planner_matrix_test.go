package images

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"infocraft.local/api/internal/designplanner"
	"infocraft.local/api/internal/layouts"
	"infocraft.local/api/internal/promptpipeline"
)

// Offline replay of an approved draft. This test never submits a generation job.
func TestExportPlannerMatrix(t *testing.T) {
	dir := os.Getenv("SC_EXPORT")
	if dir == "" {
		t.Skip("set SC_EXPORT to replay a local benchmark")
	}
	src := "../../../output/coverage-matrix/final"
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	read := func(path string) []byte { data, err := os.ReadFile(filepath.Join(src, path)); check(err); return data }
	var s contentSnapshot
	check(json.Unmarshal(read("draft5.json"), &s))
	design, in := s.planInput("16:9")
	check(os.MkdirAll(dir, 0755))
	plans := []designplanner.Plan{}
	for j, l := range []string{"bento-grid", "hub-spoke", "linear-progression"} {
		for k, style := range []string{"corporate-memphis", "hand-drawn-edu", "claymation"} {
			sel := layouts.Selection{LayoutID: l, StyleID: style}
			if j == 2 {
				sel.VariantID = "process"
			}
			plan := designplanner.Compose(in, sel)
			plans = append(plans, plan)
			design.Contract = plan.Contract(in.Intent)
			prompt, err := promptpipeline.CompilePrompt(sel, "16:9", design)
			check(err)
			name := fmt.Sprintf("%d.txt", 3*j+k)
			_, old, ok := strings.Cut(string(read(name)), "## TEXT LABELS")
			_, labels, found := strings.Cut(prompt, "## TEXT LABELS")
			if !ok || !found || old != labels {
				t.Fatal("copy changed", name)
			}
			check(os.WriteFile(filepath.Join(dir, name), []byte(prompt), 0644))
		}
	}
	data, err := json.MarshalIndent(map[string]any{"profile": designplanner.Analyze(in), "plans": plans, "top": designplanner.Recommend(in, true)}, "", "  ")
	check(err)
	check(os.WriteFile(filepath.Join(dir, "scores.json"), data, 0644))
}
