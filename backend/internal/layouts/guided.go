package layouts

import "strings"

func (s Selection) GuidedIdentity() string {
	if s.StyleID == "" {
		return "Use one restrained palette, one type family and a consistent icon treatment."
	}
	if identity := styles.recipes[s.StyleID].rule.Identity; identity != "" {
		// A manual pairing may impose incompatible perspectives or imply
		// links that are absent from the content. Keep the color and type
		// signature, replacing only the conflicting visual direction.
		switch LayoutPlanning(s.LayoutID).Compatibility[s.StyleID] {
		case "weak", "conflict":
			switch s.StyleID {
			case "knolling":
				return identity + " Use the layout's perspective for the main scene. Keep objects evenly spaced and shadows aligned."
			case "subway-map":
				return identity + " Use station dots as isolated markers. No routes between unrelated cells."
			case "ikea-manual":
				return identity + " Use isolated contour drawings without motion arrows between alternatives."
			}
		}
		return identity + "\n" + styles.recipes[s.StyleID].sections["Visual Elements"]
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
