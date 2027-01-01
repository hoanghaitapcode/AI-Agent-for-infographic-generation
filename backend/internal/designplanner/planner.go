package designplanner

import (
	"fmt"
	"slices"
	"strings"

	"infocraft.local/api/internal/layouts"
)

const (
	layoutCircular  = "circular-flow"
	layoutHubSpoke  = "hub-spoke"
	layoutBreakdown = "structural-breakdown"
	layoutLinear    = "linear-progression"
	layoutBento     = "bento-grid"
	shapePath       = "path"
	relationParts   = "parts"
	heroSmall       = "small"
	heroLarge       = "large"
)

type Group struct {
	Lines                                        []int // Rune lengths of visible heading, labels and descriptions.
	Relationship                                 string
	PairStarts                                   []int
	Kind, Priority                               string
	Items, Characters, LongestItem, Descriptions int
}
type Input struct {
	Intent        Intent
	Groups        []Group
	Aspect        string
	Header, Title int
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
	hasLoop := false
	for _, g := range in.Groups {
		hasLoop = hasLoop || g.Relationship == structureCycle && g.Items >= 2
		p.Items += g.Items
		p.Characters += g.Characters
		allSteps = allSteps && g.Kind == kindProcess
		allCompare = allCompare && g.Kind == structureComparison
	}
	switch {
	case p.Count == 0:
		p.Structure = titleOnly
	case p.Count == 1 && in.Groups[0].Relationship == structureTimeline && p.Items >= 2:
		p.Structure = structureTimeline
	case hasLoop && (p.Count == 1 || p.Structure == structureCycle):
		p.Structure = structureCycle
	case allCompare:
		p.Structure = structureComparison
	case allSteps:
		if !has("timeline cycle funnel narrative components hierarchy", p.Structure) {
			p.Structure = structureSequence
		}
	// Ordered stages can each contain a list of tasks and deliverables.
	case p.Count == 1 && has("sequence timeline", p.Structure):
		p.Structure = intentOverview
	case p.Structure == structureComparison && p.Count >= 2:
	// Each side may be a list of attributes.
	case p.Structure == structureCycle && (hasLoop || p.Count >= 3):
	// Individual stages may each contain supporting items.
	case p.Structure == "" || has("comparison cycle funnel", p.Structure) || p.Structure == "metrics" && !in.Numeric:
		p.Structure = intentOverview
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
	// One-based label positions in the visible group, after exclusions.
	PairStarts   []int  `json:"pairStarts,omitempty"`
	PairCount    int    `json:"pairCount,omitempty"`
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
		l = layouts.LayoutRule{Shape: intentAuto, Max: 10, Characters: 1000, Hero: true}
	}
	exact := has(l.Structures, p.Structure)
	flexible := has("bento-grid hub-spoke", sel.LayoutID)
	mismatch := !free && !flexible && !exact
	if sel.LayoutID == "binary-comparison" && (p.Count > 2 || p.Count == 1 && p.Items > 2 || pairedRows(in.Groups) && in.Groups[0].Items > 2) {
		mismatch = true
	}
	if sel.LayoutID == layoutHubSpoke && p.Structure == structureCycle {
		mismatch = true
	}
	if sel.LayoutID == "dashboard" && !in.Numeric || sel.LayoutID == "dense-modules" && (!in.Numeric || p.Count < 6 || p.Count > 7) {
		mismatch = true
	}
	if p.Structure == titleOnly && !free {
		mismatch = true
	}
	reading := readability(in, p, l, s)
	dense := reading.Level == "tight" || reading.Level == "overloaded"
	scores := Scores{layoutFit(in, p, sel, l, exact), reading.Score, compatibility(l, s, sel), styleFit(in, s, sel.StyleID)}
	if mismatch {
		scores.ContentLayout = 0
	}
	reason := "flexible"
	if sel.LayoutID == layoutHubSpoke && has("sequence timeline", p.Structure) {
		reason = "clockwise"
	}
	if exact {
		reason = p.Structure
	}
	return Plan{Reading: reading, Selection: sel, StyleConflict: !free && sel.StyleID != "" && scores.LayoutStyle <= 35, Scores: scores, Score: scores.total(), Shape: l.Shape, Dense: dense, Mismatch: mismatch, Reason: reason}
}
func heroPlacement(in Input, p Plan) string {
	hero := "title only"
	if in.Hero && in.Intent.Hero != "none" {
		hero = "small illustration next to title"
		switch {
		case p.Mismatch:
			// Do not imply a relationship that the copy cannot support.
		case p.Dense && hasCopyDetails(in.Groups):
			// Keep text space ahead of a decorative hero in a crowded layout.
			if p.LayoutID == layoutHubSpoke {
				hero = "small symbol in central hub"
			}
		case p.LayoutID == layoutHubSpoke:
			hero = "central hub"
			if in.Intent.Hero == heroSmall {
				hero = "small symbol in central hub"
			}
		case p.LayoutID == layoutBento && in.Intent.Hero != heroSmall:
			hero = "large upper right illustration beside title"
			if portrait(in.Aspect) {
				hero = "large centered illustration below title"
			}
		case in.Intent.Hero == heroLarge && (p.LayoutID == "" || layouts.LayoutPlanning(p.LayoutID).Hero):
			hero = "prominent illustration integrated into the main region"
		}
	}
	return hero
}

func compose(in Input, p Plan) Plan {
	p.Hero = heroPlacement(in, p)
	for j, g := range in.Groups {
		pos := fmt.Sprintf("reading order %d", j+1)
		switch {
		case p.Mismatch:
		case p.LayoutID == layoutBreakdown && g.Relationship == "ordered":
			pos = "separate transaction strip"
		case p.LayoutID == layoutBreakdown && g.Relationship == relationParts:
			pos = "component callouts on the diagram"
		case p.LayoutID == layoutCircular && !hasNestedCycle(in.Groups) && len(in.Groups) > 1:
			pos = fmt.Sprintf("ring node %d in order", j+1)
		case p.LayoutID == layoutCircular && g.Relationship == structureCycle && g.Items >= 2:
			pos = "stages on the closed ring"
		case p.LayoutID == layoutCircular && hasNestedCycle(in.Groups):
			pos = "separate explanatory inset outside the cycle"
		case p.LayoutID == layoutBento:
			pos = fmt.Sprintf("tile %d in reading order", j+1)
			if g.Kind == kindProcess && g.Items > 1 && !portrait(in.Aspect) {
				pos += " spanning the row"
			}
		case p.LayoutID == layoutHubSpoke:
			pos = fmt.Sprintf("clockwise branch %d", j+1)
		case p.LayoutID == layoutLinear:
			pos = fmt.Sprintf("track segment %d", j+1)
		case has("binary-comparison comparison-matrix", p.LayoutID) && pairedRows(in.Groups):
			pos = fmt.Sprintf("criterion row %d, align alternatives by item order", j+1)
		case p.LayoutID == "binary-comparison" && len(in.Groups) == 2:
			pos = []string{"left", "right"}[j]
		case p.Shape == shapePath:
			pos = fmt.Sprintf("stage %d", j+1)
		case p.Shape == "stack":
			pos = fmt.Sprintf("level %d", j+1)
		}
		display := presentation(g, p)
		emphasis := blockEmphasis(g, p)
		p.Blocks = append(p.Blocks, Block{ID: fmt.Sprintf("group%d", j+1), Position: pos, Presentation: display, Emphasis: emphasis, PairStarts: g.PairStarts, PairCount: g.Descriptions})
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
	ranked := rankPlans(in, profile, withStyles, fixed)
	return selectPlans(in, ranked, withStyles, fixed)
}

func rankPlans(in Input, profile Profile, withStyles bool, fixed layouts.Selection) []Plan {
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
			sel := planSelection(layout.ID, style.ID, fixed, profile)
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
	return ranked
}

func planSelection(layoutID, styleID string, fixed layouts.Selection, profile Profile) layouts.Selection {
	sel := layouts.Selection{LayoutID: layoutID, StyleID: styleID}
	if fixed.LayoutID != "" {
		sel.VariantID = fixed.VariantID
	} else if layoutID == layoutLinear {
		sel.VariantID = kindProcess
		if profile.Structure == structureTimeline {
			sel.VariantID = structureTimeline
		}
	}
	return sel
}

func selectPlans(in Input, ranked []Plan, withStyles bool, fixed layouts.Selection) []Plan {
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
		if i.Palette != intentAuto {
			identity += " Palette: " + i.Palette + "."
		}
	}
	if p.Reason == "clockwise" {
		adapt += " Respect the supplied order clockwise from the top. Keep the final step distinct from the beginning."
	}
	if p.Reason == structureComparison && !p.Mismatch {
		adapt += " Use matching attributes across alternatives. Never invent data for an empty cell."
	}
	if p.Reason == "components" && p.LayoutID == layoutBreakdown {
		adapt += " Distinguish component callouts from the ordered transaction. Use consistent symbols for recurring actors."
	}
	if p.Dense {
		adapt += " Expand dense text regions and remove decoration first. Keep the focal region, readable type and all wording."
		if p.Reading.Group > 0 {
			if p.Reason == structureComparison || p.Reason == structureTimeline || p.Reason == structureSequence {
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
