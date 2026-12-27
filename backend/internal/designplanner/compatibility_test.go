package designplanner

import (
	"infocraft.local/api/internal/layouts"
	"strings"
	"testing"
)

func TestFixedPairKeepsStyleWithoutContradiction(t *testing.T) {
	for _, tc := range []struct{ layout, style, structure, avoid string }{
		{"isometric-map", "knolling", "spatial", "directly from above"},
		{"comparison-matrix", "subway-map", "comparison", "lines between nodes"},
		{"comparison-matrix", "ikea-manual", "comparison", "indicate its motion"},
	} {
		in := Input{Intent: Intent{Structure: tc.structure}, Groups: []Group{{Kind: "list"}, {Kind: "list"}}}
		sel := layouts.Selection{LayoutID: tc.layout, StyleID: tc.style}
		p := RecommendFor(in, true, sel)[0]
		if p.Selection != sel || !p.StyleConflict || p.Mismatch || strings.Contains(p.Contract(in.Intent).Identity, tc.avoid) {
			t.Fatal(p)
		}
		for _, lock := range []layouts.Selection{{LayoutID: tc.layout}, {StyleID: tc.style}, {}} {
			plans := RecommendFor(in, true, lock)
			if len(plans) == 0 {
				t.Fatal(lock)
			}
			for _, a := range plans {
				if a.StyleConflict || lock.StyleID != "" && a.StyleID != lock.StyleID || lock.LayoutID != "" && a.LayoutID != lock.LayoutID {
					t.Fatal(a)
				}
			}
		}
	}
}
func TestRelationGeometry(t *testing.T) {
	row := Group{Kind: "comparison", Relationship: "paired", Items: 2}
	in := Input{Groups: []Group{row, row}}
	sel := layouts.Selection{LayoutID: "binary-comparison"}
	if p := Compose(in, sel); p.Mismatch || !strings.Contains(p.Blocks[0].Position, "criterion row") {
		t.Fatal(p)
	}
	in.Groups = in.Groups[:1]
	in.Groups[0].Items = 3
	if !Compose(in, sel).Mismatch {
		t.Fatal("three alternatives on two sides")
	}
	for _, tc := range []struct{ relation, layout string }{{"cycle", "circular-flow"}, {"timeline", "linear-progression"}} {
		in = Input{Groups: []Group{{Kind: "list", Relationship: tc.relation, Items: 4}}}
		p := Recommend(in, true)[0]
		if p.LayoutID != tc.layout {
			t.Fatal(p)
		}
	}
}

func TestOneStagePerGroupOnRing(t *testing.T) {
	stage := Group{Kind: "list", Items: 1, Relationship: "independent"}
	in := Input{Intent: Intent{Structure: "cycle"}, Groups: []Group{stage, stage, stage, stage}}
	in.Groups[3].Relationship = "cycle"
	p := Compose(in, layouts.Selection{LayoutID: "circular-flow"})
	for _, b := range p.Blocks {
		if !strings.Contains(b.Position, "ring node") {
			t.Error(b)
		}
	}
}
