package images

import (
	"infocraft.local/api/internal/designplanner"
	"infocraft.local/api/internal/layouts"
	"strings"
	"testing"
)

func TestSelectionHints(t *testing.T) {
	if strings.Count(selectionHints, " | Best For: ") != len(layouts.Options())+len(layouts.Styles()) || !strings.Contains(selectionHints, "KPI") || strings.Contains(selectionHints, "## Text Placement") {
		t.Fatal("catalog hints")
	}
	a := designplanner.Candidate{ID: "bento-grid", Reason: "PRIVATE"}
	d := contentDraft{Title: "One", LayoutCandidates: filterCandidates([]designplanner.Candidate{a, a, {ID: "bad"}}, layoutIDs)}
	next := d
	next.LayoutCandidates = []designplanner.Candidate{{ID: "dashboard"}}
	if got := d.reviewed(next); len(got.LayoutCandidates) != 1 || got.LayoutCandidates[0] != a {
		t.Fatal(got)
	}
	next.Title = "Two"
	if len(d.reviewed(next).LayoutCandidates) != 0 {
		t.Fatal("stale")
	}
	design, in := (contentSnapshot{Draft: d}).planInput("16:9")
	if len(in.LayoutCandidates) != 1 || strings.Contains(design.DesignContext, "PRIVATE") {
		t.Fatal("advice leaked")
	}
}
