package planning

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// Save trusts only the previous immutable snapshot. IDs follow a line when
// moving it between sections, pages or dialogue and label lists.
func validateStructured(parent *Outline, c *OutlineContent) error {
	if parent.PagePlan == nil || len(c.Pages) < 1 || len(c.Pages) > 5 || c.SchemaVersion != "" && c.SchemaVersion != structuredVersion {
		return errReferences
	}
	review := c.Brief
	c.StructuredMetadata = parent.StructuredMetadata
	if review != nil {
		if parent.Brief == nil || !validGoal(review.Goal) || !validLanguage(review.ContentLanguage) || !validBriefText(strings.TrimSpace(review.Audience)) {
			return invalidRequest("Invalid reviewed brief.")
		}
		options := ContentOptions{Locale: "vi", OutputLanguage: review.ContentLanguage, Overrides: ContentOverrides{
			Topic: review.Topic, MainMessage: review.MainMessage, MustKeepNotes: review.MustKeepNotes,
		}}
		if err := options.validate(); err != nil {
			return err
		}
		review.Detail, review.DesiredPageCount = parent.Brief.Detail, parent.Brief.DesiredPageCount
		c.Brief = review
	}
	plan := *parent.PagePlan
	plan.Count = len(c.Pages)
	c.PagePlan = &plan
	pages := map[string]OutlinePage{}
	sections := map[string]OutlineSection{}
	lines := map[string]PrintItem{}
	for _, p := range parent.Pages {
		pages[p.ID] = p
		for _, s := range p.Sections {
			sections[s.ID] = s
			for _, it := range sectionItems(s) {
				lines[it.ID] = it
			}
		}
	}
	originals := map[string]PrintItem{}
	for _, it := range parent.SourceItems {
		originals[it.ID] = it
	}
	seen := map[string]bool{}
	valid := func(id string) bool {
		if !localIDPattern.MatchString(id) || seen[id] {
			return false
		}
		seen[id] = true
		return true
	}
	n := 0
	for i := range c.Pages {
		p := &c.Pages[i]
		if !valid(p.ID) || utf8.RuneCountInString(p.Title) > 300 {
			return invalidRequest("Invalid page.")
		}
		p.TitleOrigin = "user_edited"
		if old, ok := pages[p.ID]; ok && old.Title == p.Title {
			p.TitleOrigin = old.TitleOrigin
		}
		for j := range p.Sections {
			s := &p.Sections[j]
			n++
			if n > MaxSectionsTotal || !valid(s.ID) || s.Text != "" || utf8.RuneCountInString(s.Heading) > 300 || utf8.RuneCountInString(s.VisualDescription) > 16000 {
				return invalidRequest("Invalid structured section.")
			}
			old, found := sections[s.ID]
			if !slices.Equal(old.UnitIDs, s.UnitIDs) || !slices.Equal(old.PreservedFactIDs, s.PreservedFactIDs) {
				return errReferences
			}
			s.Origin = "user_edited"
			if found && old.Heading == s.Heading && old.VisualDescription == s.VisualDescription {
				s.Origin = old.Origin
			}
			for _, list := range [][]PrintItem{s.TextLabels, s.Dialogues} {
				for k := range list {
					it := &list[k]
					if !valid(it.ID) || strings.TrimSpace(it.Text) == "" || utf8.RuneCountInString(it.Text) > 16000 {
						return invalidRequest("Invalid print item.")
					}
					prev, ok := lines[it.ID]
					if original, known := originals[it.ID]; known && (!ok || it.Origin == "source" && it.Text == original.Text) {
						if it.Text != original.Text {
							return errReferences
						}
						prev, ok = original, true
					}
					if !slices.Equal(prev.UnitIDs, it.UnitIDs) || !slices.Equal(prev.PreservedFactIDs, it.PreservedFactIDs) || !slices.Equal(prev.Evidence, it.Evidence) || prev.Aspect != it.Aspect {
						return errReferences
					}
					it.Origin = prev.Origin
					if !ok || it.Text != prev.Text {
						it.Origin = "user_edited"
					}
					if it.Origin != s.Origin {
						s.Origin = "user_edited"
					}
				}
			}
			if len(sectionItems(*s)) == 0 && s.Heading == "" && s.VisualDescription == "" {
				return invalidRequest("Remove the empty section.")
			}
		}
	}
	return nil
}

// Upgrade older structured parents on save using only persisted data.
func (o *Outline) ensureSourceItems(analysis Analysis) {
	if o == nil || o.SchemaVersion != structuredVersion || o.PagePlan == nil || o.PagePlan.Mode == "none" || len(o.SourceItems) > 0 || analysis.Evaluation == nil {
		return
	}
	o.SourceItems, _ = sourceItems(analysis, o.PagePlan.Mode)
	for _, page := range o.Pages {
		for _, section := range page.Sections {
			for _, item := range sectionItems(section) {
				if strings.HasPrefix(item.ID, "extra-") && len(item.Evidence) == 1 {
					item.Text, item.Origin = item.Evidence[0].Quote, "source"
					o.SourceItems = append(o.SourceItems, item)
				}
			}
		}
	}
}
