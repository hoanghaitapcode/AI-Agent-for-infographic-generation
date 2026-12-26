package images

import (
	"reflect"
	"slices"
	"strings"
)

// Compare display-only changes without rewriting printed text. Keep punctuation
// inside numbers, symbols, names and units significant.
func reviewText(s string) string {
	return strings.TrimSuffix(strings.Join(strings.Fields(s), " "), ".")
}

func reviewGroup(g contentSection) contentSection {
	g.Heading = reviewText(g.Heading)
	g.Items = slices.Clone(g.Items)
	for j := range g.Items {
		item := &g.Items[j]
		item.Label, item.Description = reviewText(item.Label), reviewText(item.Description)
		// Editing an AI suggestion changes attribution, not the relationship.
		item.Origin, item.Quote = "", ""
	}
	return g
}

func (d contentDraft) displayKey() contentDraft {
	d.Title, d.Subtitle = reviewText(d.Title), reviewText(d.Subtitle)
	d.Sections = slices.Clone(d.Sections)
	for i, g := range d.Sections {
		d.Sections[i] = reviewGroup(g)
	}
	return d
}

// Never trust suggestions submitted by the browser. Retain server suggestions only on an unchanged draft.
func (d contentDraft) reviewed(next contentDraft) contentDraft {
	// Restore server-owned hints only for unchanged semantic content.
	next.Intent = d.Intent
	next.Sections = slices.Clone(next.Sections)
	for i := range next.Sections {
		next.Sections[i].Relationship = ""
		if i < len(d.Sections) {
			previous := d.Sections[i]
			rel := previous.Relationship
			previous.Relationship = ""
			if reflect.DeepEqual(reviewGroup(previous), reviewGroup(next.Sections[i])) {
				next.Sections[i].Relationship = rel
			}
		}
	}
	if reflect.DeepEqual(d.displayKey(), next.displayKey()) {
		return next
	}
	oldContent, _ := (contentSnapshot{Draft: d}).planInput("")
	newContent, _ := (contentSnapshot{Draft: next}).planInput("")
	if d.Intent != nil && !reflect.DeepEqual(oldContent.StructuredContent, newContent.StructuredContent) || !sameGroupKinds(d, next) {
		// Recompute from visible kinds. Avoid inferring a global sequence from
		// an edited set of independent lists.
		next.Intent = nil
	}
	return next
}

func sameGroupKinds(a, b contentDraft) bool {
	visible := func(d contentDraft) []string {
		var kinds []string
		for _, g := range d.Sections {
			if !g.Excluded {
				kinds = append(kinds, g.Kind)
			}
		}
		return kinds
	}
	return slices.Equal(visible(a), visible(b))
}
