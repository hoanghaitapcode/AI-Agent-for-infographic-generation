package designplanner

func presentation(g Group, p Plan) string {
	display := map[string]string{kindProcess: "connected steps", "definition": "definition", "list": "icon list", "icon_grid": "icon grid", structureComparison: "aligned comparison"}[g.Kind]
	if g.Items > 1 {
		switch g.Relationship {
		case "progression":
			display = "ascending levels in supplied order"
		case "ordered":
			display = "steps in supplied order"
		case structureTimeline:
			display = "dated milestones"
		case structureCycle:
			display = "closed loop of supplied stages"
		case "paired":
			display = "aligned attributes"
		case relationParts:
			display = "labeled components without inferred links"
		case "independent":
			display = "parallel items without arrows"
		}
	}
	if p.LayoutID == layoutLinear && !p.Mismatch {
		if p.VariantID == structureTimeline {
			display = "chronological milestone, " + display
		} else {
			display = "track stage, " + display
		}
	}

	return display
}

func hasNestedCycle(groups []Group) bool {
	for _, g := range groups {
		if g.Relationship == structureCycle && g.Items >= 2 {
			return true
		}
	}
	return false
}

// Comparisons may be grouped by criterion (one row per group) or by
// alternative (one column per group). Never align incomplete rows by index.
func pairedRows(groups []Group) bool {
	if len(groups) == 0 || groups[0].Items < 2 {
		return false
	}
	for _, g := range groups {
		if g.Relationship != "paired" || g.Items != groups[0].Items {
			return false
		}
	}
	return true
}

func hasCopyDetails(groups []Group) bool {
	for _, g := range groups {
		if g.Descriptions > 0 {
			return true
		}
	}
	return false
}
