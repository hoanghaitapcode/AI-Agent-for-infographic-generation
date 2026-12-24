package designplanner

import (
	"infocraft.local/api/internal/layouts"
	"testing"
)

func TestMatrixWeights(t *testing.T) {
	s := Scores{100, 80, 60, 40}
	for fixed, want := range map[layouts.Selection]int{{}: 81, {StyleID: "claymation"}: 88, {LayoutID: "bento-grid"}: 61} {
		if got := s.weighted(fixed); got != want {
			t.Errorf("%+v got %d want %d", fixed, got, want)
		}
	}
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
func TestAdvisorySuggestions(t *testing.T) {
	in := Input{Intent: Intent{Structure: "sequence"}, Groups: []Group{{Kind: "list"}, {Kind: "list"}, {Kind: "list"}}, LayoutCandidates: []Candidate{{ID: "dashboard"}}}
	if got := Recommend(in, true)[0]; got.LayoutID != "linear-progression" {
		t.Fatal(got)
	}
	a := Compose(in, layouts.Selection{LayoutID: "bento-grid"})
	in.LayoutCandidates = []Candidate{{ID: "bento-grid"}}
	b := Compose(in, a.Selection)
	if b.Scores.ContentLayout != a.Scores.ContentLayout+8 {
		t.Fatal(a, b)
	}
}
