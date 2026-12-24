package layouts

import (
	"embed"
	"strings"
)

// Series-specific refinements are kept out of legacy jobs that send entire style files.
//
//go:embed guided/*.md
var identities embed.FS

func (s Selection) GuidedIdentity() string {
	if s.StyleID == "" {
		return "Use one restrained palette, one type family and a consistent icon treatment."
	}
	if data, err := identities.ReadFile("guided/" + s.StyleID + ".md"); err == nil {
		return strings.TrimSpace(string(data)) + "\n" + styles.recipes[s.StyleID].sections["Visual Elements"]
	}
	return s.StyleGuidance()
}

// Studio only prints approved labels. Avoid examples and fixed counts from free-form recipes.
func (s Selection) GuidedLayout(motif bool) (structure, adaptive string) {
	if s.LayoutID == "" {
		return "Use a clear reading path suited to the supplied relationships.", ""
	}
	if motif {
		return "Use the selected layout as a visual motif only. Keep groups independent where the copy does not support relationships.", ""
	}
	ref := current.sections[s.LayoutID]
	structure, adaptive = ref["Guided Structure"], ref["Guided Adaptation"]
	if structure == "" {
		structure = ref[summary]
		if s.LayoutID == "dense-modules" {
			structure = "Compact modular grid with clear boundaries, inset headings and aligned highlights for supplied figures."
		} else {
			for _, line := range strings.Split(ref["Structure"], "\n") {
				if strings.Contains(line, "typically") {
					continue
				}
				structure += "\n" + line
			}
			adaptive = "Use only the supplied categories and values. Keep the title above the content. Adapt spacing to preserve the visual hierarchy."
		}
	}
	if v, ok := FindVariant(s.LayoutID, s.VariantID); ok {
		switch s.VariantID {
		case "timeline":
			structure += " Use only supplied dates as time markers, in chronological order."
		case "process":
			structure += " Connect actions in order with arrows and action icons."
		case "coordinate-labeled":
			structure += " Use grid lines and unlettered ruler ticks at the module boundaries."
		default:
			structure = v.specialize(structure) + "\n" + v.Instruction
		}
	}
	return structure, adaptive
}
