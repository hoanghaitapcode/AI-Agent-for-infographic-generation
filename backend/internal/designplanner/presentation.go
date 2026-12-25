package designplanner

import (
	"fmt"
	"strings"
)

// Positions refer to the one-based textLabels array after excluded items are removed.
func presentation(g Group, p Plan) string {
	display := map[string]string{"process": "connected steps", "definition": "definition", "list": "icon list", "icon_grid": "icon grid", "comparison": "aligned comparison"}[g.Kind]
	if g.Items > 1 {
		switch g.Relationship {
		case "progression":
			display = "ascending levels in supplied order"
		case "ordered":
			display = "steps in supplied order"
		case "timeline":
			display = "dated milestones"
		case "cycle":
			display = "closed loop of supplied stages"
		case "paired":
			display = "aligned attributes"
		case "parts":
			display = "labeled components without inferred links"
		case "independent":
			display = "parallel items without arrows"
		}
	}
	if p.LayoutID == "linear-progression" && !p.Mismatch {
		if p.VariantID == "timeline" {
			display = "chronological milestone, " + display
		} else {
			display = "track stage, " + display
		}
	}
	if g.Items > 0 && g.Descriptions == g.Items {
		return display + fmt.Sprintf(", %d label-description pairs", g.Items)
	}
	if len(g.PairStarts) > 0 {
		pairs := make([]string, 0, len(g.PairStarts))
		for _, start := range g.PairStarts {
			pairs = append(pairs, fmt.Sprintf("%d+%d", start, start+1))
		}
		display += ", pair label and description at text positions " + strings.Join(pairs, ", ") + " (1-based), others standalone"
	}
	return display
}

func hasNestedCycle(groups []Group) bool {
	for _, g := range groups {
		if g.Relationship == "cycle" && g.Items >= 2 {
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
