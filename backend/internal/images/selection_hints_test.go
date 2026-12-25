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

func TestExplicitGroups(t *testing.T) {
	for _, tc := range []struct {
		prompt string
		source bool
		want   any
	}{
		{"Chia thành đúng 5 nhóm riêng biệt", false, 5}, {"Exactly 3 sections.", false, 3}, {"đúng 5 nhóm", true, nil}, {"exactly 3 steps", false, nil},
	} {
		s := editorialSchema(contentInput{Prompt: tc.prompt, SourceOnly: tc.source})["properties"].(map[string]any)["sections"].(map[string]any)
		if s["minItems"] != tc.want || s["maxItems"] != tc.want {
			t.Fatal(tc)
		}
	}
}

func TestReviewDiscardsStaleFlow(t *testing.T) {
	s := contentSection{Heading: "old", Kind: "list", Relationship: "ordered"}
	d := contentDraft{Intent: &designplanner.Intent{Structure: "sequence"}, Sections: []contentSection{s}}
	next := d
	next.Sections = []contentSection{s}
	next.Sections[0].Heading = "new"
	next.Sections[0].Relationship = "cycle"
	got := d.reviewed(next)
	if got.Intent != nil || got.Sections[0].Relationship != "" {
		t.Fatal("retained unverified order")
	}
}
