package designplanner

import (
	"infocraft.local/api/internal/layouts"
	"strings"
	"unicode"
)

type Scores struct {
	ContentLayout int `json:"contentLayout"`
	Readability   int `json:"readability"`
	LayoutStyle   int `json:"layoutStyle"`
	ContentStyle  int `json:"contentStyle"`
}

// Locks filter the catalog. They never change how the same pair is assessed.
func (s Scores) total() int {
	return (45*s.ContentLayout + 25*s.Readability + 20*s.LayoutStyle + 10*s.ContentStyle + 50) / 100
}

// The planner metadata in Markdown controls compatibility. Best For is
// advisory: index complete words once, never use a substring to force a pick.
type fitTerms map[string]bool

func indexBestFor(text string) fitTerms {
	terms := fitTerms{}
	for _, word := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) }) {
		terms[word] = true
	}
	return terms
}

var layoutTerms, styleTerms = func() (map[string]fitTerms, map[string]fitTerms) {
	l, s := map[string]fitTerms{}, map[string]fitTerms{}
	for _, opt := range layouts.Options() {
		l[opt.ID] = indexBestFor(layouts.BestFor(opt.ID))
	}
	for _, opt := range layouts.Styles() {
		s[opt.ID] = indexBestFor(layouts.StyleBestFor(opt.ID))
	}
	return l, s
}()

var relatedTerms = map[string][]string{
	structureSequence:   {"workflow", "process", "processes", "steps", "instructions"},
	structureTimeline:   {"milestones", "roadmaps", "chronology"},
	structureComparison: {"contrast", "comparisons", "versus"},
	structureCycle:      {"cycles", "cyclical"},
	"metrics":           {"dashboard", "statistics", "kpi"},
	"components":        {relationParts, "systems"},
	"students":          {"student", "lessons", "educational"},
	"education":         {"educational", "learning", "teaching"},
	"career_overview":   {"career", "careers", "jobs"},
}

func (terms fitTerms) bonus(tags ...string) int {
	for _, tag := range tags {
		if tag == "" || tag == intentGeneral {
			continue
		}
		if terms[tag] || terms[tag+"s"] {
			return 8
		}
		for _, word := range relatedTerms[tag] {
			if terms[word] {
				return 8
			}
		}
	}
	return 0
}

func compatibility(l layouts.LayoutRule, s layouts.StyleRule, sel layouts.Selection) int {
	switch l.Compatibility[sel.StyleID] {
	case "excellent":
		return 100
	case "good":
		return 80
	case "neutral":
		return 60
	case "weak":
		return 35
	case "conflict":
		return 0
	}
	for _, opt := range catalogStyles {
		if opt.ID == sel.StyleID && opt.Recommended == sel.LayoutID {
			return 100
		}
	}
	if has(s.Shapes, l.Shape) {
		return 80
	}
	return 60
}

func layoutFit(in Input, p Profile, sel layouts.Selection, l layouts.LayoutRule, exact bool) int {
	matched := 0
	ordered := has("sequence timeline", p.Structure)
	for _, g := range in.Groups {
		// Ordered groups may each contain a list of tasks instead of a process item.
		if has(l.Kinds, g.Kind) || ordered && p.Count > 1 && l.Shape == shapePath {
			matched++
		}
	}
	score := points(exact, 45) + 20*matched/max(1, p.Count) + points(p.Count >= l.Min && p.Count <= l.Max, 15) + points(!portrait(in.Aspect) || !has("columns radial", l.Shape), 8) + points(!in.Hero || l.Hero, 4)
	if ordered && sel.LayoutID == layoutLinear {
		score += 4
	}
	if p.Structure == structureSequence && p.Count == 1 && sel.LayoutID != layoutLinear {
		score -= 15
	}
	// A spoke diagram needs an additional cue to communicate time order.
	if ordered && sel.LayoutID == layoutHubSpoke {
		score -= 12
	}
	if p.Structure == structureComparison && sel.LayoutID == "comparison-matrix" && p.Count > 2 {
		score += 5
	}
	return min(100, max(0, score+layoutTerms[sel.LayoutID].bonus(p.Structure, in.Intent.Purpose)))
}

func styleFit(in Input, s layouts.StyleRule, id string) int {
	if id == "" {
		return 60
	}
	i := in.Intent
	return points(has(s.Domains, i.Domain) || i.Purpose == "career_overview" && has(s.Domains, "career"), 30) + points(has(s.Audiences, i.Audience), 22) + points(has(s.Tones, i.Tone), 20) + points(has(s.Traits, i.Visual), 20) + styleTerms[id].bonus(i.Domain, i.Audience, i.Purpose, i.Structure)
}
