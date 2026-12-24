package designplanner

import (
	"infocraft.local/api/internal/layouts"
	"testing"
)

func TestReadingPressure(t *testing.T) {
	sel := layouts.Selection{LayoutID: "bento-grid", StyleID: "corporate-memphis"}
	for _, tc := range []struct {
		chars int
		level string
	}{{150, "comfortable"}, {720, "balanced"}, {970, "tight"}, {1240, "overloaded"}} {
		in := Input{Groups: []Group{{Kind: "list", Characters: tc.chars / 2}, {Kind: "list", Characters: tc.chars / 2}}}
		if p := Compose(in, sel); p.Reading.Level != tc.level {
			t.Error(tc, p)
		}
	}
	in := Input{Groups: []Group{{Kind: "list", Characters: 200, LongestItem: 180}}}
	if p := Compose(in, sel); p.Reading.Pressure != "item" || p.Reading.Group != 1 {
		t.Fatal(p)
	}
	in.Title = 150
	if p := Compose(in, sel); p.Reading.Pressure != "title" {
		t.Fatal(p)
	}
	in = Input{Aspect: "16:9", Intent: Intent{Structure: "sequence"}, Groups: []Group{{Kind: "list", Characters: 140}, {Kind: "list", Characters: 140}, {Kind: "list", Characters: 140}, {Kind: "list", Characters: 140}, {Kind: "list", Characters: 140}}}
	ranked := Recommend(in, true)
	if len(ranked) != 3 || ranked[0].LayoutID != "linear-progression" {
		t.Fatal(ranked)
	}
	for _, p := range ranked {
		if p.Reading.Level == "overloaded" {
			t.Fatal(p)
		}
	}
	sel.LayoutID = "hub-spoke"
	if Compose(in, sel).Dense {
		t.Fatal("wide")
	}
	in.Aspect = "9:16"
	if !Compose(in, sel).Dense {
		t.Fatal("portrait")
	}
}
