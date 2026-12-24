package designplanner

import (
	"infocraft.local/api/internal/layouts"
	"reflect"
	"strings"
	"testing"
)

func TestGuidedSelectionAndDensity(t *testing.T) {
	in := Input{Aspect: "16:9", Hero: true, Intent: Intent{Hero: "large", Structure: "overview"}, Groups: []Group{
		{Kind: "list", Items: 3, Characters: 560, Priority: "low"},
		{Kind: "process", Items: 3, Characters: 510, Priority: "high"},
	}}
	for _, fixed := range []layouts.Selection{{StyleID: "claymation"}, {LayoutID: "linear-progression", VariantID: "process"}, {StyleID: "corporate-memphis", LayoutID: "bento-grid"}} {
		plans := RecommendFor(in, true, fixed)
		if len(plans) == 0 {
			t.Fatalf("missing choices for %+v", fixed)
		}
		for _, p := range plans {
			if fixed.StyleID != "" && p.StyleID != fixed.StyleID || fixed.LayoutID != "" && (fixed.LayoutID != p.LayoutID || fixed.VariantID != p.VariantID) {
				t.Fatalf("lost selection %+v: %+v", fixed, p)
			}
		}
	}
	sel := layouts.Selection{LayoutID: "bento-grid", StyleID: "corporate-memphis"}
	p := Compose(in, sel)
	if !p.Dense || !strings.Contains(p.Hero, "large") || p.Blocks[0].Emphasis != "supporting" || !strings.Contains(p.Blocks[1].Position, "spanning") {
		t.Fatal(p)
	}
	in.Aspect = "9:16"
	portrait := Compose(in, sel)
	if portrait.Hero == p.Hero || strings.Contains(portrait.Blocks[1].Position, "spanning") || portrait.Contract(in.Intent).Identity != p.Contract(in.Intent).Identity {
		t.Fatal(portrait)
	}
}

func TestSequenceAcrossGroups(t *testing.T) {
	in := Input{Intent: Intent{Structure: "sequence"}, Groups: []Group{
		{Kind: "list", Items: 2}, {Kind: "list", Items: 2}, {Kind: "icon_grid", Items: 2},
	}}
	selection := layouts.Selection{LayoutID: "linear-progression", VariantID: "process"}
	if plan := Compose(in, selection); plan.Mismatch || len(plan.Blocks) != 3 {
		t.Fatalf("lost ordered stages: %+v", plan)
	}
	in.Groups = in.Groups[:1]
	if !Compose(in, selection).Mismatch {
		t.Fatal("one remaining unordered group cannot form a sequence")
	}
}

func TestPlanning(t *testing.T) {
	in := Input{Aspect: "16:9", Hero: true, Intent: Intent{Structure: "overview"}, Groups: []Group{{Kind: "process", Items: 4, Characters: 230}}}
	a := Recommend(in, true)
	if len(a) != 3 || !reflect.DeepEqual(a, Recommend(in, true)) || a[0].LayoutID != "linear-progression" {
		t.Fatalf("%+v", a)
	}
	in.Groups = append(in.Groups, Group{Kind: "list", Items: 3, Characters: 710})
	for _, p := range Recommend(in, false) {
		if p.StyleID != "" || len(p.Blocks) != 2 || p.LayoutID == "dashboard" || p.LayoutID == "linear-progression" {
			t.Fatal(p)
		}
	}
	manual := Compose(in, layouts.Selection{LayoutID: "dashboard"})
	if !manual.Mismatch || manual.LayoutID != "dashboard" {
		t.Fatal(manual)
	}
	in.Groups = nil
	if len(Recommend(in, true)) != 0 {
		t.Fatal("invented groups")
	}
}
