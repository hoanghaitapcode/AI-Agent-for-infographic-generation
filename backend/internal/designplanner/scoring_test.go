package designplanner

import (
	"infocraft.local/api/internal/layouts"
	"testing"
)

func TestPickingSuggestionKeepsSameAssessment(t *testing.T) {
	in := Input{Intent: Intent{Structure: "overview"}, Groups: []Group{{Kind: "list", Items: 2}, {Kind: "list", Items: 3}}}
	for _, lock := range []layouts.Selection{{StyleID: "claymation"}, {LayoutID: "bento-grid"}} {
		for _, candidate := range RecommendFor(in, true, lock) {
			selected := Compose(in, candidate.Selection)
			if candidate.Score != selected.Score || candidate.Reading != selected.Reading {
				t.Fatalf("assessment shifted on selection %v: %d -> %d", candidate.Selection, candidate.Score, selected.Score)
			}
		}
	}
}

func TestCompatibilityMatrix(t *testing.T) {
	for j, l := range []string{"bento-grid", "hub-spoke", "linear-progression"} {
		for k, st := range []string{"corporate-memphis", "hand-drawn-edu", "claymation"} {
			sel := layouts.Selection{LayoutID: l, StyleID: st}
			p := Compose(Input{}, sel)
			if p.StyleConflict || p.Scores.LayoutStyle != [9]int{100, 80, 100, 80, 80, 80, 100, 100, 100}[3*j+k] {
				t.Fatal(p)
			}
		}
	}
	sel := layouts.Selection{LayoutID: "test", StyleID: "test"}
	for level, want := range map[string]int{"": 60, "good": 80, "neutral": 60, "weak": 35, "conflict": 0} {
		if compatibility(layouts.LayoutRule{Compatibility: map[string]string{"test": level}}, layouts.StyleRule{}, sel) != want {
			t.Error(level)
		}
	}
}
func TestBestForIsLocalAndAdvisory(t *testing.T) {
	if layoutTerms["linear-progression"].bonus("sequence") != 8 || styleTerms["hand-drawn-edu"].bonus("students") != 8 || indexBestFor("business").bonus("sin") != 0 {
		t.Fatal("Markdown Best For terms")
	}
	in := Input{Intent: ContentIntent("sequence", "education", "students", "instructions"), Groups: []Group{{Kind: "process"}, {Kind: "process"}, {Kind: "process"}}}
	if got := Recommend(in, true)[0]; got.LayoutID != "linear-progression" {
		t.Fatal(got)
	}
	sel := layouts.Selection{LayoutID: "bento-grid", StyleID: "claymation"}
	if Compose(in, sel).Selection != sel {
		t.Fatal("changed locked pair")
	}
}
