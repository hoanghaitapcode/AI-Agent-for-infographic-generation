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

// Never trust suggestions submitted by the browser. Retain server suggestions only on an unchanged draft.
func (d contentDraft) reviewed(next contentDraft) contentDraft {
	ll, ss := d.LayoutCandidates, d.StyleCandidates
	d.LayoutCandidates, d.StyleCandidates = nil, nil
	next.LayoutCandidates, next.StyleCandidates = nil, nil
	if reflect.DeepEqual(d, next) {
		next.LayoutCandidates, next.StyleCandidates = ll, ss
	}
	return next
}
