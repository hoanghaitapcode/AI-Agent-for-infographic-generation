package layouts

import "testing"

func TestRuleValidation(t *testing.T) {
	l := LayoutRule{Structures: "overview", Kinds: "list", Shape: "grid", Min: 1, Max: 7, Characters: 900}
	if !l.valid() {
		t.Fatal("valid layout rejected")
	}
	for _, change := range []func(*LayoutRule){
		func(r *LayoutRule) { r.Shape = "other" }, func(r *LayoutRule) { r.Max = 0 }, func(r *LayoutRule) { r.Structures = "story" }, func(r *LayoutRule) { r.Kinds = "list list" }, func(r *LayoutRule) { r.Compatibility = map[string]string{"test": "invalid"} },
	} {
		r := l
		change(&r)
		if r.valid() {
			t.Fatal(r)
		}
	}
	s := StyleRule{Domains: "career", Audiences: "students", Tones: "friendly", Traits: "flat", Shapes: "grid path", Legibility: 3}
	if !s.valid() {
		t.Fatal(s)
	}
	s.Legibility = 4
	if s.valid() {
		t.Fatal("legibility out of range")
	}
}

func TestUnknownPairing(t *testing.T) {
	c := &catalog{rules: map[string]LayoutRule{"sample": {}}, sections: map[string]reference{"sample": {"Recommended Pairings": "- `unknown-3d`: example"}}}
	if resolvePairs(c, &styleCatalog{}) == nil {
		t.Fatal("missing style accepted")
	}
}
