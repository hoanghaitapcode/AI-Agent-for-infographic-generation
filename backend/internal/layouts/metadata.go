package layouts

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"strings"
)

// Vocabulary is shared by the Markdown validator, editorial schema and saved intent.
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

type LayoutRule struct {
	Structures    string            `json:"structures"`
	Kinds         string            `json:"kinds"`
	Shape         string            `json:"shape"`
	Min           int               `json:"min"`
	Max           int               `json:"max"`
	Characters    int               `json:"characters"`
	Hero          bool              `json:"hero"`
	Compatibility map[string]string `json:"compatibility,omitempty"`
}
type StyleRule struct {
	Domains    string `json:"domains"`
	Audiences  string `json:"audiences"`
	Tones      string `json:"tones"`
	Traits     string `json:"traits"`
	Shapes     string `json:"shapes"`
	Legibility int    `json:"legibility"`
	Identity   string `json:"identity,omitempty"`
}

const shapes = "grid columns stack radial path map"

func tags(values, allowed string) bool {
	fields := strings.Fields(values)
	if len(fields) == 0 || strings.Join(fields, " ") != values {
		return false
	}
	seen := map[string]bool{}
	for _, v := range fields {
		if seen[v] || !strings.Contains(" "+allowed+" ", " "+v+" ") {
			return false
		}
		seen[v] = true
	}
	return true
}
func (r LayoutRule) valid() bool {
	for _, level := range r.Compatibility {
		if !tags(level, "excellent good neutral weak conflict") || strings.Contains(level, " ") {
			return false
		}
	}
	return tags(r.Structures, Vocabulary["structure"]) && tags(r.Kinds, "definition list icon_grid process comparison") && tags(r.Shape, shapes) && !strings.Contains(r.Shape, " ") && r.Min >= 1 && r.Max >= r.Min && r.Characters > 0
}
func (r StyleRule) valid() bool {
	return tags(r.Domains, Vocabulary["domain"]) && tags(r.Audiences, Vocabulary["audience"]) && tags(r.Tones, Vocabulary["tone"]) && tags(r.Traits, Vocabulary["visual"]) && tags(r.Shapes, shapes) && r.Legibility >= 1 && r.Legibility <= 3
}

// Parse the JSON subset of YAML front matter. Never send the header as recipe text.
func readRecipe(source fs.FS, path string, header any) (string, error) {
	raw, err := fs.ReadFile(source, path)
	if err != nil {
		return "", err
	}
	doc, start := strings.CutPrefix(strings.ReplaceAll(string(raw), "\r\n", "\n"), "---\n")
	data, body, end := strings.Cut(doc, "\n---\n")
	if !start || !end || !json.Valid([]byte(data)) {
		return "", fmt.Errorf("%s: missing or malformed JSON front matter", path)
	}
	dec := json.NewDecoder(strings.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(header); err != nil {
		return "", fmt.Errorf("%s: %w", path, err)
	}
	return strings.TrimSpace(body), nil
}

func LayoutPlanning(id string) LayoutRule { return current.rules[id] }
func StylePlanning(id string) StyleRule   { return styles.recipes[id].rule }
