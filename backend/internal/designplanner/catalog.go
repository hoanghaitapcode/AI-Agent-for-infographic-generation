// Package designplanner computes Studio recommendations without provider or database calls.
package designplanner

import "strings"

// Semantic tags augment the visual recipes. Ranges and copy budgets are soft preferences.
type layoutRule struct {
	structures, kinds, shape string
	min, max, characters     int
	hero                     bool
}

var layoutsByID = map[string]layoutRule{
	"bento-grid":           {"overview collection", "definition list process icon_grid comparison", "grid", 1, 7, 900, true},
	"linear-progression":   {"sequence timeline", "process", "path", 1, 7, 650, false},
	"winding-roadmap":      {"sequence timeline", "process", "path", 1, 8, 480, true},
	"binary-comparison":    {"comparison", "comparison", "columns", 1, 2, 720, false},
	"comparison-matrix":    {"comparison", "comparison list", "grid", 1, 6, 1050, false},
	"bridge":               {"transition", "comparison process", "path", 1, 3, 520, false},
	"circular-flow":        {"cycle", "process", "radial", 1, 6, 450, false},
	"comic-strip":          {"narrative sequence", "process list", "grid", 1, 6, 400, true},
	"dashboard":            {"metrics", "list comparison icon_grid", "grid", 2, 8, 720, false},
	"dense-modules":        {"metrics collection", "list comparison icon_grid", "grid", 6, 7, 1500, false},
	"funnel":               {"funnel", "process", "stack", 1, 6, 460, false},
	"hierarchical-layers":  {"hierarchy", "list definition", "stack", 1, 6, 570, false},
	"hub-spoke":            {"overview collection", "icon_grid list definition", "radial", 1, 7, 650, true},
	"iceberg":              {"contrast", "comparison definition", "stack", 1, 2, 520, false},
	"isometric-map":        {"spatial", "list definition", "map", 1, 6, 420, true},
	"jigsaw":               {"components", "icon_grid list", "grid", 1, 6, 480, false},
	"periodic-table":       {"collection", "icon_grid list", "grid", 2, 9, 850, false},
	"story-mountain":       {"narrative", "process", "path", 1, 6, 510, false},
	"structural-breakdown": {"components spatial", "list definition", "map", 1, 6, 620, true},
	"tree-branching":       {"hierarchy", "list icon_grid", "stack", 1, 7, 720, false},
	"venn-diagram":         {"overlap", "comparison", "radial", 1, 3, 400, false},
}

type styleRule struct {
	domains, audiences, tones, traits, shapes string
	legibility                                int // 1 (decorative) to 3 (copy-oriented)
}

var stylesByID = map[string]styleRule{
	"aged-academia":        {"history education", "students experts", "formal", "editorial", "path grid columns", 3},
	"bold-graphic":         {"business general", "general professionals", "bold", "graphic", "grid stack columns", 3},
	"chalkboard":           {"education science", "students", "friendly", "sketch", "radial stack path", 2},
	"claymation":           {"education general", "children students", "playful friendly", "soft_3d character", "radial grid map", 1},
	"corporate-memphis":    {"business career technology", "students professionals general", "professional friendly", "character flat", "grid columns radial", 3},
	"craft-handmade":       {"education general", "children general", "friendly", "craft", "radial grid", 2},
	"cyberpunk-neon":       {"technology gaming", "experts students", "bold", "graphic", "grid map", 1},
	"hand-drawn-edu":       {"education science career", "students general", "friendly", "sketch character", "grid path radial stack", 3},
	"ikea-manual":          {"technology education", "general professionals", "neutral", "diagram", "path map", 3},
	"kawaii":               {"education general", "children", "playful", "character", "grid radial", 1},
	"knolling":             {"general technology", "general professionals", "neutral", "soft_3d", "grid map", 2},
	"lego-brick":           {"technology education", "children students", "playful", "soft_3d craft", "map grid stack", 1},
	"morandi-journal":      {"wellness general", "general", "calm", "editorial", "grid columns", 2},
	"origami":              {"general education", "students general", "calm", "craft", "stack path", 2},
	"pixel-art":            {"gaming technology", "students children", "playful", "graphic", "grid path", 1},
	"pop-laboratory":       {"science education", "students experts", "bold", "diagram", "grid columns", 2},
	"retro-pop-grid":       {"general business", "general", "bold", "graphic", "grid columns", 2},
	"retro-popup-pop":      {"technology gaming", "students", "playful", "graphic", "grid columns", 2},
	"storybook-watercolor": {"nature education", "children general", "calm friendly", "character", "path grid", 1},
	"subway-map":           {"career technology", "students professionals", "neutral", "diagram", "path stack", 2},
	"technical-schematic":  {"technology science", "experts professionals", "professional formal", "diagram", "map grid columns stack", 3},
	"ui-wireframe":         {"technology business", "professionals experts", "neutral", "diagram", "grid path", 3},
}

func has(tags, value string) bool {
	return value != "" && strings.Contains(" "+tags+" ", " "+value+" ")
}

// The same vocabulary constrains Gemini and validates drafts restored from JSON.
var Vocabulary = map[string]string{
	"domain":    "general technology career business education science history nature wellness gaming",
	"audience":  "general students professionals children experts",
	"purpose":   "overview instructions career_overview comparison reference storytelling",
	"tone":      "neutral friendly professional playful calm formal bold",
	"structure": "overview collection sequence timeline comparison transition cycle narrative metrics funnel hierarchy contrast spatial components overlap",
	"visual":    "character diagram flat soft_3d graphic sketch craft editorial",
	"hero":      "large small none",
	"palette":   "auto cool warm neutral",
}

type Intent struct {
	Domain    string `json:"domain"`
	Audience  string `json:"audience"`
	Purpose   string `json:"purpose"`
	Tone      string `json:"tone"`
	Structure string `json:"structure"`
	Visual    string `json:"visual"`
	Hero      string `json:"hero"`
	Palette   string `json:"palette"`
}

func (i Intent) Valid() bool {
	for k, v := range map[string]string{"domain": i.Domain, "audience": i.Audience, "purpose": i.Purpose, "tone": i.Tone, "structure": i.Structure, "visual": i.Visual, "hero": i.Hero, "palette": i.Palette} {
		if !has(Vocabulary[k], v) || strings.Contains(v, " ") {
			return false
		}
	}
	return true
}
