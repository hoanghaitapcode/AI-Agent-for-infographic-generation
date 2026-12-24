package designplanner

import (
	"fmt"
	"slices"
	"strings"

	"infocraft.local/api/internal/layouts"
)

type Group struct {
	Kind, Priority    string
	Items, Characters int
}
type Input struct {
	Intent        Intent
	Groups        []Group
	Aspect        string
	Header        int
	Hero, Numeric bool
}
type Profile struct {
	Structure  string `json:"structure"`
	Count      int    `json:"sectionCount"`
	Items      int    `json:"itemCount"`
	Characters int    `json:"characters"`
	Density    string `json:"density"`
}

func Analyze(in Input) Profile {
	p := Profile{Count: len(in.Groups), Characters: in.Header, Structure: in.Intent.Structure, Density: "light"}
	allSteps, allCompare := true, true
	for _, g := range in.Groups {
		p.Items += g.Items
		p.Characters += g.Characters
		allSteps = allSteps && g.Kind == "process"
		allCompare = allCompare && g.Kind == "comparison"
	}
	switch {
	case p.Count == 0:
		p.Structure = "title"
	case allCompare:
		p.Structure = "comparison"
	case allSteps:
		if !has("timeline cycle funnel narrative", p.Structure) {
			p.Structure = "sequence"
		}
	case p.Structure == "" || has("comparison sequence timeline cycle funnel", p.Structure) || p.Structure == "metrics" && !in.Numeric:
		p.Structure = "overview"
	}
	if p.Characters > 350 || p.Items > 8 {
		p.Density = "medium"
	}
	if p.Characters > 850 || p.Items > 19 {
		p.Density = "dense"
	}
	return p
}

type Block struct {
	ID           string `json:"id"`
	Position     string `json:"position"`
	Presentation string `json:"presentation"`
	Emphasis     string `json:"emphasis"`
}
type Plan struct {
	StyleConflict bool `json:"styleConflict"`
	layouts.Selection
	Score    int     `json:"score"`
	Shape    string  `json:"shape"`
	Hero     string  `json:"hero"`
	Blocks   []Block `json:"blocks"`
	Dense    bool    `json:"dense"`
	Mismatch bool    `json:"mismatch"`
	Reason   string  `json:"reason"`
}

func points(ok bool, value int) int {
	if ok {
		return value
	}
	return 0
}
func portrait(aspect string) bool { return has("9:16 3:4 2:3", aspect) }

var catalogStyles = layouts.Styles()

func evaluate(in Input, p Profile, sel layouts.Selection) Plan {
	l := layoutsByID[sel.LayoutID]
	s := stylesByID[sel.StyleID]
	free := sel.LayoutID == ""
	if free {
		l = layoutRule{"", "", "auto", 0, 10, 1000, true}
	}
	exact := has(l.structures, p.Structure)
	flexible := has("bento-grid hub-spoke", sel.LayoutID)
	mismatch := !free && !flexible && !exact
	if sel.LayoutID == "dashboard" && !in.Numeric || sel.LayoutID == "dense-modules" && (!in.Numeric || p.Count < 6 || p.Count > 7) {
		mismatch = true
	}
	if p.Structure == "title" && !free {
		mismatch = true
	}
	budget := l.characters
	if portrait(in.Aspect) && has("columns radial", l.shape) {
		budget = budget * 3 / 4
	}
	if s.legibility == 1 {
		budget = budget * 3 / 4
	}
	dense := p.Characters > budget || p.Items > 24
	matched := 0
	for _, g := range in.Groups {
		matched += points(has(l.kinds, g.Kind), 1)
	}
	layout := points(exact, 35) + 20*matched/max(1, p.Count) + points(!dense && p.Count >= l.min && p.Count <= l.max, 20) + points(!portrait(in.Aspect) || !has("columns radial", l.shape), 15) + points(!in.Hero || l.hero, 10)
	i := in.Intent
	style := points(has(s.domains, i.Domain) || i.Purpose == "career_overview" && has(s.domains, "career"), 25) + points(has(s.audiences, i.Audience), 20) + points(has(s.tones, i.Tone), 20) + s.legibility*20/3 + points(has(s.traits, i.Visual), 15)
	compatible := points(has(s.shapes, l.shape), 65)
	for _, opt := range catalogStyles {
		if opt.ID == sel.StyleID && opt.Recommended == sel.LayoutID {
			compatible += 35
			break
		}
	}
	// A single list of steps needs no story scenes or secondary milestones.
	if p.Structure == "sequence" && p.Count == 1 && sel.LayoutID != "linear-progression" {
		layout -= 15
	}
	score := (45*layout+35*style+20*compatible)/100 - points(dense, 12) - points(mismatch, 40)
	reason := "flexible"
	if exact {
		reason = p.Structure
	}
	return Plan{Selection: sel, StyleConflict: !free && sel.StyleID != "" && compatible == 0, Score: score, Shape: l.shape, Dense: dense, Mismatch: mismatch, Reason: reason}
}
func compose(in Input, p Plan) Plan {
	p.Hero = "title only"
	if in.Hero && in.Intent.Hero != "none" {
		p.Hero = "small header illustration"
		if p.Shape == "radial" {
			p.Hero = "center"
		}
		if p.Shape == "grid" && p.LayoutID == "bento-grid" && !p.Dense && in.Intent.Hero != "small" {
			p.Hero = "large upper left"
			if portrait(in.Aspect) {
				p.Hero = "top center"
			}
		}
	}
	for j, g := range in.Groups {
		pos := fmt.Sprintf("reading order %d", j+1)
		switch p.Shape {
		case "radial":
			pos = fmt.Sprintf("clockwise node %d", j+1)
		case "path":
			pos = fmt.Sprintf("stage %d", j+1)
		case "stack":
			pos = fmt.Sprintf("level %d", j+1)
		case "grid", "columns":
			columns := 2
			if portrait(in.Aspect) && p.Shape == "grid" {
				columns = 1
			}
			if len(in.Groups) == 1 {
				columns = 1
			}
			pos = fmt.Sprintf("content row %d column %d", j/columns+1, j%columns+1)
		}
		display := map[string]string{"process": "numbered steps", "definition": "short definition", "list": "icon list", "icon_grid": "icon grid", "comparison": "aligned comparison"}[g.Kind]
		emphasis := "standard"
		if g.Priority == "high" || g.Characters > 300 {
			emphasis = "prominent"
		} else if g.Priority == "low" {
			emphasis = "supporting"
		}
		p.Blocks = append(p.Blocks, Block{fmt.Sprintf("group%d", j+1), pos, display, emphasis})
	}
	return p
}
func Compose(in Input, sel layouts.Selection) Plan {
	return compose(in, evaluate(in, Analyze(in), sel))
}

func Recommend(in Input, withStyles bool) []Plan {
	profile := Analyze(in)
	if profile.Count == 0 {
		return []Plan{}
	}
	styles := layouts.Styles()
	if !withStyles {
		styles = []layouts.Style{{}}
	}
	var ranked []Plan
	for _, layout := range layouts.Options() {
		for _, style := range styles {
			sel := layouts.Selection{LayoutID: layout.ID, StyleID: style.ID}
			if layout.ID == "linear-progression" {
				sel.VariantID = "process"
				if profile.Structure == "timeline" {
					sel.VariantID = "timeline"
				}
			}
			plan := evaluate(in, profile, sel)
			if !plan.Mismatch && sel.Valid() {
				ranked = append(ranked, plan)
			}
		}
	}
	slices.SortStableFunc(ranked, func(a, b Plan) int { return b.Score - a.Score })
	result := []Plan{}
	used, look := map[string]int{}, map[string]bool{}
	for _, unique := range []bool{true, false} {
		for _, p := range ranked {
			if used[p.LayoutID] >= 2 || unique && used[p.LayoutID] > 0 || look[p.StyleID] && withStyles || !withStyles && used[p.LayoutID] > 0 {
				continue
			}
			used[p.LayoutID]++
			look[p.StyleID] = true
			result = append(result, compose(in, p))
			if len(result) == 3 {
				return result
			}
		}
	}
	return result
}

func (p Plan) Instructions(i Intent) []string {
	rules := []string{"Composition plan. IDs and visual notes are never printable. Use one coherent palette. Preserve all approved labels. No extra CTA, decorative text, invented numbers or section codes.", "Hero: " + p.Hero + ". Read left to right then top to bottom unless the selected layout has a natural sequence."}
	if i.Valid() {
		rules = append(rules, "Tone: "+i.Tone+". Purpose: "+i.Purpose+".")
		if p.StyleID == "" {
			rules = append(rules, "Visual preference: "+i.Visual+". Palette preference: "+i.Palette+".")
		}
	}
	if p.StyleConflict {
		rules = append(rules, "Keep the selected style's palette and typography but simplify ornaments to fit the layout.")
	}
	if p.Dense {
		rules = append(rules, "Prioritize legible text. Expand text areas; shrink illustrations and ornament first.")
	}
	if p.Mismatch {
		rules = append(rules, "Use the layout as a visual motif only. Do not imply relationships or metrics missing from the copy.")
	}
	for _, b := range p.Blocks {
		rules = append(rules, strings.Join([]string{b.ID, b.Position, b.Presentation, b.Emphasis}, " / "))
	}
	return rules
}
