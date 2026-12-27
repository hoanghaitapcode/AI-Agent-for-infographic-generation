package layouts

import (
	"strings"
	"testing"
)

func TestCompiledGuidanceIncludesOnlySelectedReferences(t *testing.T) {
	for _, sel := range []Selection{{}, {LayoutID: "invalid", StyleID: "invalid"}, {LayoutID: "dashboard", VariantID: "timeline"}} {
		if sel.LayoutGuidance() != "" || sel.StyleGuidance() != "" {
			t.Fatalf("unexpected guidance for %+v", sel)
		}
	}
	for _, layout := range Options() {
		for _, variant := range append([]Variant{{}}, layout.Variants...) {
			s := Selection{LayoutID: layout.ID, VariantID: variant.ID}
			guidance := s.LayoutGuidance()
			if s.StyleGuidance() != "" || strings.Contains(guidance, "Best For") || strings.Contains(guidance, "Recommended Pairings") || strings.Contains(guidance, "Variants:") {
				t.Errorf("selection hints leaked into layout %s", layout.ID)
			}
			for _, heading := range []string{"Structure", "Visual Elements", "Text Placement", "Module Archetypes", "Information Density Rules"} {
				body := current.sections[layout.ID][heading]
				if body != "" && !strings.Contains(guidance, heading+":\n"+variant.specialize(body)) {
					t.Errorf("missing %s in %s/%s", heading, layout.ID, variant.ID)
				}
			}
			if (variant.ID != "") != strings.Contains(guidance, "Variant Rules:") {
				t.Errorf("unexpected variant guidance for %s/%s", layout.ID, variant.ID)
			}
			for _, candidate := range layout.Variants {
				want := 0
				if candidate.ID == variant.ID {
					want = 1
				}
				if strings.Count(guidance, candidate.Focus) != want || strings.Count(guidance, candidate.Instruction) != want {
					t.Errorf("wrong number of rules for %s in %s/%s", candidate.ID, layout.ID, variant.ID)
				}
			}
		}
	}
}

func TestCompiledStylesRetainRenderingSectionsOnly(t *testing.T) {
	for _, style := range Styles() {
		s := Selection{StyleID: style.ID}
		guidance := s.StyleGuidance()
		if s.LayoutGuidance() != "" || strings.Contains(guidance, "## Best For") || strings.Contains(guidance, "## Variants") {
			t.Errorf("unselected layout or picker metadata in %s", style.ID)
		}
		for heading, body := range styles.recipes[style.ID].sections {
			if heading == summary || heading == "Best For" || heading == "Variants" {
				continue
			}
			if !strings.Contains(guidance, "## "+heading+"\n"+body) {
				t.Errorf("missing %s in %s", heading, style.ID)
			}
		}
	}
}

func TestGuidedCatalogHasDedicatedRecipes(t *testing.T) {
	for _, l := range Options() {
		ref := current.sections[l.ID]
		if ref["Guided Structure"] == "" || ref["Guided Adaptation"] == "" {
			t.Error(l.ID)
		}
		for _, s := range Styles() {
			sel := Selection{LayoutID: l.ID, StyleID: s.ID}
			identity := sel.GuidedIdentity()
			if StylePlanning(s.ID).Identity == "" || identity == "" || strings.Contains(identity, "Best For") {
				t.Error(sel)
			}
		}
	}
}
