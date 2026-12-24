package designplanner

import (
	"infocraft.local/api/internal/layouts"
	"reflect"
	"testing"
)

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
