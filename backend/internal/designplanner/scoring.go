package designplanner

import "infocraft.local/api/internal/layouts"

type Scores struct {
	ContentLayout int `json:"contentLayout"`
	Readability   int `json:"readability"`
	LayoutStyle   int `json:"layoutStyle"`
	ContentStyle  int `json:"contentStyle"`
}

func (s Scores) weighted(fixed layouts.Selection) int {
	weights := Scores{45, 25, 20, 10}
	switch {
	case fixed.LayoutID != "" && fixed.StyleID != "":
		return 0 // No ranking for a completed choice.
	case fixed.StyleID != "":
		weights = Scores{55, 30, 15, 0}
	case fixed.LayoutID != "":
		weights = Scores{0, 30, 45, 25}
	}
	return (weights.ContentLayout*s.ContentLayout + weights.Readability*s.Readability + weights.LayoutStyle*s.LayoutStyle + weights.ContentStyle*s.ContentStyle + 50) / 100
}

func advice(candidates []Candidate, id string) int {
	for index, c := range candidates {
		if c.ID == id {
			return max(0, 8-3*index)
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
		if has(l.Kinds, g.Kind) || ordered && p.Count > 1 && l.Shape == "path" {
			matched++
		}
	}
	score := points(exact, 45) + 20*matched/max(1, p.Count) + points(p.Count >= l.Min && p.Count <= l.Max, 15) + points(!portrait(in.Aspect) || !has("columns radial", l.Shape), 8) + points(!in.Hero || l.Hero, 4)
	if ordered && sel.LayoutID == "linear-progression" {
		score += 4
	}
	if p.Structure == "sequence" && p.Count == 1 && sel.LayoutID != "linear-progression" {
		score -= 15
	}
	// A spoke diagram needs an additional cue to communicate time order.
	if ordered && sel.LayoutID == "hub-spoke" {
		score -= 12
	}
	if p.Structure == "comparison" && sel.LayoutID == "comparison-matrix" && p.Count > 2 {
		score += 5
	}
	return min(100, max(0, score+advice(in.LayoutCandidates, sel.LayoutID)))
}

func styleFit(in Input, s layouts.StyleRule, id string) int {
	if id == "" {
		return 60
	}
	i := in.Intent
	return points(has(s.Domains, i.Domain) || i.Purpose == "career_overview" && has(s.Domains, "career"), 30) + points(has(s.Audiences, i.Audience), 22) + points(has(s.Tones, i.Tone), 20) + points(has(s.Traits, i.Visual), 20) + advice(in.StyleCandidates, id)
}
