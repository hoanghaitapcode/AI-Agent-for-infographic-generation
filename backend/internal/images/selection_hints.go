package images

import (
	"reflect"
	"slices"
	"strings"
	"unicode/utf8"

	"infocraft.local/api/internal/designplanner"
	"infocraft.local/api/internal/layouts"
)

var selectionHints, layoutIDs, styleIDs = buildSelectionHints()

func buildSelectionHints() (string, []string, []string) {
	var b strings.Builder
	var ll, ss []string
	add := func(id, desc, best string) {
		b.WriteString(id + " | " + strings.Join(strings.Fields(desc), " ") + " | Best For: " + strings.Join(strings.Fields(best), " ") + "\n")
	}
	b.WriteString("\nLayout catalog (selection only)\n")
	for _, l := range layouts.Options() {
		ll = append(ll, l.ID)
		add(l.ID, layouts.LayoutDescription(l.ID), layouts.BestFor(l.ID))
	}
	b.WriteString("Style catalog (selection only)\n")
	for _, s := range layouts.Styles() {
		ss = append(ss, s.ID)
		add(s.ID, layouts.StyleDescription(s.ID), layouts.StyleBestFor(s.ID))
	}
	return b.String(), ll, ss
}

// Invalid optional advice must not invalidate otherwise usable copy.
func filterCandidates(raw []designplanner.Candidate, ids []string) []designplanner.Candidate {
	var result []designplanner.Candidate
	seen := map[string]bool{}
	for _, c := range raw {
		if seen[c.ID] || !slices.Contains(ids, c.ID) || utf8.RuneCountInString(c.Reason) > 120 {
			continue
		}
		result = append(result, c)
		seen[c.ID] = true
		if len(result) == 3 {
			break
		}
	}
	return result
}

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
	ll, ss := d.LayoutCandidates, d.StyleCandidates
	d.LayoutCandidates, d.StyleCandidates = nil, nil
	next.LayoutCandidates, next.StyleCandidates = nil, nil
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
		next.LayoutCandidates, next.StyleCandidates = ll, ss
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
