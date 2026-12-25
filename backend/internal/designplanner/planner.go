package designplanner

import (
	"fmt"
	"slices"
	"strings"

	"infocraft.local/api/internal/layouts"
)

type Group struct {
	Lines                                        []int // Rune lengths of visible heading, labels and descriptions.
	Relationship                                 string
	PairStarts                                   []int
	Kind, Priority                               string
	Items, Characters, LongestItem, Descriptions int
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
	Header, Title                     int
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
	hasLoop := false
	for _, g := range in.Groups {
		hasLoop = hasLoop || g.Relationship == "cycle" && g.Items >= 2
		p.Items += g.Items
		p.Characters += g.Characters
		allSteps = allSteps && g.Kind == "process"
		allCompare = allCompare && g.Kind == "comparison"
	}
	switch {
	case p.Count == 0:
		p.Structure = "title"
	case p.Count == 1 && in.Groups[0].Relationship == "timeline" && p.Items >= 2:
		p.Structure = "timeline"
	case hasLoop && (p.Count == 1 || p.Structure == "cycle"):
		p.Structure = "cycle"
	case allCompare:
		p.Structure = "comparison"
	case allSteps:
		if !has("timeline cycle funnel narrative components hierarchy", p.Structure) {
			p.Structure = "sequence"
		}
	// Ordered stages can each contain a list of tasks and deliverables.
	case p.Count == 1 && has("sequence timeline", p.Structure):
		p.Structure = "overview"
	case p.Structure == "comparison" && p.Count >= 2:
	// Each side may be a list of attributes.
	case p.Structure == "cycle" && (hasLoop || p.Count >= 3):
	// Individual stages may each contain supporting items.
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
	Reading       Reading `json:"reading"`
	Scores        Scores  `json:"scores"`
	StyleConflict bool    `json:"styleConflict"`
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
	if sel.LayoutID == "binary-comparison" && (p.Count > 2 || p.Count == 1 && p.Items > 2 || pairedRows(in.Groups) && in.Groups[0].Items > 2) {
		mismatch = true
	}
	if sel.LayoutID == "hub-spoke" && p.Structure == "cycle" {
		mismatch = true
	}
	if sel.LayoutID == "dashboard" && !in.Numeric || sel.LayoutID == "dense-modules" && (!in.Numeric || p.Count < 6 || p.Count > 7) {
		mismatch = true
	}
	if p.Structure == "title" && !free {
		mismatch = true
	}
	reading := readability(in, p, l, s)
	dense := reading.Level == "tight" || reading.Level == "overloaded"
	scores := Scores{layoutFit(in, p, sel, l, exact), reading.Score, compatibility(l, s, sel), styleFit(in, s, sel.StyleID)}
	if mismatch {
		scores.ContentLayout = 0
	}
	reason := "flexible"
	if sel.LayoutID == "hub-spoke" && has("sequence timeline", p.Structure) {
		reason = "clockwise"
	}
	if exact {
		reason = p.Structure
	}
	return Plan{Reading: reading, Selection: sel, StyleConflict: !free && sel.StyleID != "" && scores.LayoutStyle <= 35, Scores: scores, Score: scores.total(), Shape: l.Shape, Dense: dense, Mismatch: mismatch, Reason: reason}
}
func compose(in Input, p Plan) Plan {
	p.Hero = "title only"
	if in.Hero && in.Intent.Hero != "none" {
		p.Hero = "small illustration next to title"
		switch {
		case p.Mismatch:
			// Do not imply a relationship that the copy cannot support.
		case p.Dense && hasCopyDetails(in.Groups):
			// Keep text space ahead of a decorative hero in a crowded layout.
			if p.LayoutID == "hub-spoke" {
				p.Hero = "small symbol in central hub"
			}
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
		case p.LayoutID == "structural-breakdown" && g.Relationship == "ordered":
			pos = "separate transaction strip"
		case p.LayoutID == "structural-breakdown" && g.Relationship == "parts":
			pos = "component callouts on the diagram"
		case p.LayoutID == "circular-flow" && !hasNestedCycle(in.Groups) && len(in.Groups) > 1:
			pos = fmt.Sprintf("ring node %d in order", j+1)
		case p.LayoutID == "circular-flow" && g.Relationship == "cycle" && g.Items >= 2:
			pos = "stages on the closed ring"
		case p.LayoutID == "circular-flow" && hasNestedCycle(in.Groups):
			pos = "separate explanatory inset outside the cycle"
		case p.LayoutID == "bento-grid":
			pos = fmt.Sprintf("tile %d in reading order", j+1)
			if g.Kind == "process" && g.Items > 1 && !portrait(in.Aspect) {
				pos += " spanning the row"
			}
		case p.LayoutID == "hub-spoke":
			pos = fmt.Sprintf("clockwise branch %d", j+1)
		case p.LayoutID == "linear-progression":
			pos = fmt.Sprintf("track segment %d", j+1)
		case has("binary-comparison comparison-matrix", p.LayoutID) && pairedRows(in.Groups):
			pos = fmt.Sprintf("criterion row %d, align alternatives by item order", j+1)
		case p.LayoutID == "binary-comparison" && len(in.Groups) == 2:
			pos = []string{"left", "right"}[j]
		case p.Shape == "path":
			pos = fmt.Sprintf("stage %d", j+1)
		case p.Shape == "stack":
			pos = fmt.Sprintf("level %d", j+1)
		}
		display := presentation(g, p)
		emphasis := blockEmphasis(in, g, p)
		p.Blocks = append(p.Blocks, Block{fmt.Sprintf("group%d", j+1), pos, display, emphasis})
	}
	return p
}
func Compose(in Input, sel layouts.Selection) Plan {
	return compose(in, evaluate(in, Analyze(in), sel))
}

// Preview runs locally on the persisted draft, with the same selection used at dispatch.
type PreviewResult struct {
	Aspect   string  `json:"aspect"`
	Profile  Profile `json:"profile"`
	Plans    []Plan  `json:"plans"`
	Selected Plan    `json:"selected"`
	Crowded  bool    `json:"crowded"`
}

func Preview(in Input, withStyles bool, fixed layouts.Selection) PreviewResult {
	plans := RecommendFor(in, withStyles, fixed)
	return PreviewResult{Aspect: in.Aspect, Profile: Analyze(in), Plans: plans, Selected: Compose(in, fixed), Crowded: len(plans) > 0 && plans[0].Dense}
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
			if !plan.StyleConflict && (!plan.Mismatch || fixed.LayoutID != "") && sel.Valid() {
				ranked = append(ranked, plan)
			}
		}
	}
	// The first suggestion is dense only when no eligible pair fits.
	slices.SortStableFunc(ranked, func(a, b Plan) int {
		if a.Dense != b.Dense || a.Dense && a.Reading.Score != b.Reading.Score {
			return b.Reading.Score - a.Reading.Score
		}
		return b.Score - a.Score
	})
	// Vary layouts first, then offer another look. A locked dimension may repeat.
	result := make([]Plan, 0, 3)
	used, look := map[string]int{}, map[string]bool{}
	for pass := 0; pass < 2; pass++ {
		for _, p := range ranked {
			if fixed.LayoutID == "" && used[p.LayoutID] > pass {
				continue
			}
			if withStyles && fixed.StyleID == "" && look[p.StyleID] {
				continue
			}
			if pass > 0 && (!withStyles || fixed.StyleID != "" || fixed.LayoutID != "") {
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
	for _, b := range p.Blocks {
		if strings.Contains(b.Presentation, "label-description pairs") || strings.Contains(b.Presentation, "pair label and description") {
			adapt += " In fully paired groups read text in consecutive label then description pairs. Keep each mapped description beside its bold label in the same region. Allocate area by line count. Keep standalone labels independent."
			break
		}
	}
	if p.Reason == "clockwise" {
		adapt += " Respect the supplied order clockwise from the top. Keep the final step distinct from the beginning."
	}
	if p.Reason == "comparison" && !p.Mismatch {
		adapt += " Use matching attributes across alternatives. Never invent data for an empty cell."
	}
	if p.Reason == "components" && p.LayoutID == "structural-breakdown" {
		adapt += " Distinguish component callouts from the ordered transaction. Use consistent symbols for recurring actors."
	}
	if p.Dense {
		adapt += " Expand dense text regions and remove decoration first. Keep the focal region, readable type and all wording."
		if p.Reading.Group > 0 {
			if p.Reason == "comparison" || p.Reason == "timeline" || p.Reason == "sequence" {
				adapt += fmt.Sprintf(" Allow extra lines in group%d without moving markers or breaking alignment.", p.Reading.Group)
			} else {
				adapt += fmt.Sprintf(" Reserve extra width for group%d.", p.Reading.Group)
			}
		}
		if p.Reading.Pressure == "title" {
			adapt += " Wrap the title at a natural phrase boundary."
		}
	}
	if p.StyleConflict {
		adapt += " Simplify ornaments to fit the selected layout."
	}
	return &Contract{Selection: p.Selection, Identity: identity, Structure: structure, Adaptive: strings.TrimSpace(adapt), Illustration: p.Hero, Blocks: p.Blocks}
}
