package designplanner

import (
	"infocraft.local/api/internal/layouts"
	"strings"
	"testing"
)

func TestRegionPressureAndOrder(t *testing.T) {
	in := Input{Aspect: "16:9", Groups: []Group{{Kind: "list", Characters: 350, Lines: []int{40, 100, 110, 100}}, {Kind: "list", Characters: 350, Lines: []int{40, 100, 110, 100}}}}
	sel := layouts.Selection{LayoutID: "bento-grid", StyleID: "corporate-memphis"}
	if Compose(in, sel).Dense {
		t.Fatal("balanced example")
	}
	in.Groups[0].Characters = 630
	in.Groups[1].Characters = 70
	in.Groups[0].Lines = []int{80, 90, 100, 90, 80, 90, 100}
	for _, aspect := range []string{"16:9", "9:16", "1:1"} {
		in.Aspect = aspect
		p := Compose(in, sel)
		if !p.Dense || p.Reading.Group != 1 {
			t.Error(aspect, p.Reading)
		}
	}
	in = Input{Intent: Intent{Structure: "cycle"}, Groups: []Group{{Kind: "process", Items: 4, Relationship: "cycle"}, {Kind: "list", Items: 2}}}
	p := Recommend(in, true)[0]
	if p.LayoutID != "circular-flow" || p.Blocks[1].Position != "separate explanatory inset outside the cycle" {
		t.Fatal(p)
	}
	in.Intent.Structure = "comparison"
	in.Groups = append(in.Groups, Group{Kind: "comparison"})
	if p = Recommend(in, true)[0]; p.LayoutID != "comparison-matrix" {
		t.Fatal(p)
	}
}

func TestDeepCopyReservesTextSpace(t *testing.T) {
	in := Input{Aspect: "16:9", Hero: true, Intent: Intent{Hero: "large", Structure: "overview"}, Groups: []Group{
		{Kind: "list", Items: 3, Descriptions: 1, PairStarts: []int{2}, Characters: 520},
		{Kind: "list", Items: 4, Characters: 490},
	}}
	sel := layouts.Selection{LayoutID: "bento-grid", StyleID: "corporate-memphis"}
	p := Compose(in, sel)
	if p.Selection != sel || !p.Dense || !strings.Contains(p.Hero, "small") || !strings.Contains(p.Contract(in.Intent).Adaptive, "mapped description") || !strings.Contains(p.Blocks[0].Presentation, "2+3") {
		t.Fatal(p)
	}
	in.Groups[0].Characters = 120
	in.Groups[1].Characters = 90
	p = Compose(in, sel)
	if p.Dense || !strings.Contains(p.Hero, "large") {
		t.Fatal(p)
	}
}
