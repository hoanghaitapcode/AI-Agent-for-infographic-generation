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
type Candidate struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}
type Input struct {
	LayoutCandidates, StyleCandidates []Candidate
	Intent                            Intent
	Groups                            []Group
	Aspect                            string
	Header                            int
	Hero, Numeric                     bool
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
	// Ordered stages can each contain a list of tasks and deliverables.
	case p.Count == 1 && has("sequence timeline", p.Structure):
		p.Structure = "overview"
	case p.Structure == "" || has("comparison cycle funnel", p.Structure) || p.Structure == "metrics" && !in.Numeric:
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
	l := layouts.LayoutPlanning(sel.LayoutID)
	s := layouts.StylePlanning(sel.StyleID)
	free := sel.LayoutID == ""
	if free {
		l = layouts.LayoutRule{Shape: "auto", Max: 10, Characters: 1000, Hero: true}
	}
	exact := has(l.Structures, p.Structure)
	flexible := has("bento-grid hub-spoke", sel.LayoutID)
	mismatch := !free && !flexible && !exact
	if sel.LayoutID == "dashboard" && !in.Numeric || sel.LayoutID == "dense-modules" && (!in.Numeric || p.Count < 6 || p.Count > 7) {
		mismatch = true
	}
	if p.Structure == "title" && !free {
		mismatch = true
	}
	budget := l.Characters
	if portrait(in.Aspect) && has("columns radial", l.Shape) {
		budget = budget * 3 / 4
	}
	if s.Legibility == 1 {
		budget = budget * 3 / 4
	}
	dense := p.Characters > budget || p.Items > 24
	matched := 0
	for _, g := range in.Groups {
		matched += points(has(l.Kinds, g.Kind), 1)
	}
	layout := points(exact, 35) + 20*matched/max(1, p.Count) + points(!dense && p.Count >= l.Min && p.Count <= l.Max, 20) + points(!portrait(in.Aspect) || !has("columns radial", l.Shape), 15) + points(!in.Hero || l.Hero, 10)
	i := in.Intent
	style := points(has(s.Domains, i.Domain) || i.Purpose == "career_overview" && has(s.Domains, "career"), 25) + points(has(s.Audiences, i.Audience), 20) + points(has(s.Tones, i.Tone), 20) + s.Legibility*20/3 + points(has(s.Traits, i.Visual), 15)
	compatible := points(has(s.Shapes, l.Shape), 65)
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
	return Plan{Selection: sel, StyleConflict: !free && sel.StyleID != "" && compatible == 0, Score: score, Shape: l.Shape, Dense: dense, Mismatch: mismatch, Reason: reason}
}
func compose(in Input, p Plan) Plan {
	p.Hero = "title only"
	if in.Hero && in.Intent.Hero != "none" {
		p.Hero = "small illustration next to title"
		switch {
		case p.Mismatch:
			// Do not imply a relationship that the copy cannot support.
		case p.LayoutID == "hub-spoke":
			p.Hero = "central hub"
			if in.Intent.Hero == "small" {
				p.Hero = "small symbol in central hub"
			}
		case p.LayoutID == "bento-grid" && in.Intent.Hero != "small":
			p.Hero = "large upper right illustration beside title"
			if portrait(in.Aspect) {
				p.Hero = "large centered illustration below title"
			}
		case in.Intent.Hero == "large" && (p.LayoutID == "" || layouts.LayoutPlanning(p.LayoutID).Hero):
			p.Hero = "prominent illustration integrated into the main region"
		}
	}
	for j, g := range in.Groups {
		pos := fmt.Sprintf("reading order %d", j+1)
		switch {
		case p.Mismatch:
		case p.LayoutID == "bento-grid":
			pos = fmt.Sprintf("tile %d in reading order", j+1)
			if g.Kind == "process" && g.Items > 1 && !portrait(in.Aspect) {
				pos += " spanning the row"
			}
		case p.LayoutID == "hub-spoke":
			pos = fmt.Sprintf("clockwise branch %d", j+1)
		case p.LayoutID == "linear-progression":
			pos = fmt.Sprintf("track segment %d", j+1)
		case p.LayoutID == "binary-comparison" && len(in.Groups) == 2:
			pos = []string{"left", "right"}[j]
		case p.Shape == "path":
			pos = fmt.Sprintf("stage %d", j+1)
		case p.Shape == "stack":
			pos = fmt.Sprintf("level %d", j+1)
		}
		display := map[string]string{"process": "connected steps", "definition": "definition", "list": "icon list", "icon_grid": "icon grid", "comparison": "aligned comparison"}[g.Kind]
		if p.LayoutID == "linear-progression" && !p.Mismatch {
			display = "linked milestones"
			if p.VariantID == "timeline" {
				display = "chronological milestones"
			}
		}
		emphasis := "standard"
		if g.Priority == "high" {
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
	return RecommendFor(in, withStyles, layouts.Selection{})
}

func RecommendFor(in Input, withStyles bool, fixed layouts.Selection) []Plan {
	profile := Analyze(in)
	if profile.Count == 0 {
		return []Plan{}
	}
	if fixed.LayoutID != "" && (fixed.StyleID != "" || !withStyles) {
		return []Plan{Compose(in, fixed)}
	}
	styles := layouts.Styles()
	if !withStyles {
		styles = []layouts.Style{{}}
	}
	var ranked []Plan
	for _, layout := range layouts.Options() {
		if fixed.LayoutID != "" && layout.ID != fixed.LayoutID {
			continue
		}
		for _, style := range styles {
			if fixed.StyleID != "" && style.ID != fixed.StyleID {
				continue
			}
			sel := layouts.Selection{LayoutID: layout.ID, StyleID: style.ID}
			if fixed.LayoutID != "" {
				sel.VariantID = fixed.VariantID
			} else if layout.ID == "linear-progression" {
				sel.VariantID = "process"
				if profile.Structure == "timeline" {
					sel.VariantID = "timeline"
				}
			}
			plan := evaluate(in, profile, sel)
			if (!plan.Mismatch || fixed.LayoutID != "") && sel.Valid() {
				ranked = append(ranked, plan)
			}
		}
	}
	slices.SortStableFunc(ranked, func(a, b Plan) int { return b.Score - a.Score })
	result := []Plan{}
	used, look := map[string]int{}, map[string]bool{}
	for _, unique := range []bool{true, false} {
		for _, p := range ranked {
			if fixed.LayoutID != "" || fixed.StyleID != "" {
				if !unique {
					continue
				}
			} else if used[p.LayoutID] >= 2 || unique && used[p.LayoutID] > 0 || look[p.StyleID] && withStyles || !withStyles && used[p.LayoutID] > 0 {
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

// Contract is assembled only from server-side recipes and a freshly computed plan.
type Contract struct {
	Selection                                   layouts.Selection
	Identity, Structure, Adaptive, Illustration string
	Blocks                                      []Block
}

func (p Plan) Contract(i Intent) *Contract {
	structure, adapt := p.GuidedLayout(p.Mismatch)
	identity := p.GuidedIdentity()
	if i.Valid() && p.StyleID == "" {
		identity += " Visual treatment: " + i.Visual + ". Tone: " + i.Tone + "."
		if i.Palette != "auto" {
			identity += " Palette: " + i.Palette + "."
		}
	}
	if p.Dense {
		adapt += " Expand dense text regions and remove decoration first. Keep the focal region, readable type and all wording."
	} else if p.StyleConflict {
		adapt += " Simplify ornaments to fit the selected layout."
	}
	return &Contract{Selection: p.Selection, Identity: identity, Structure: structure, Adaptive: strings.TrimSpace(adapt), Illustration: p.Hero, Blocks: p.Blocks}
}
