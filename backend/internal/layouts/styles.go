package layouts

import (
	"embed"
	"fmt"
	"io/fs"
	"sort"
	"strings"
)

// InfoCraft rendering recipes share the stable IDs used by Studio and Batch.
//
//go:embed styles/*.md
var styleFiles embed.FS

// Style identifiers are immutable recipes. Publish changed recipes under new IDs.
type Style struct {
	ID          string `json:"id"`
	VI          string `json:"vi"`
	EN          string `json:"en"`
	Group       int    `json:"group"`
	Recommended string `json:"recommendedLayout"`
}

type styleHeader struct {
	Style
	Order   int
	Planner StyleRule
}

type styleRecipe struct {
	rule     StyleRule
	sections reference
	legacy   string
}

type styleCatalog struct {
	options []Style
	recipes map[string]styleRecipe
}

var styles = mustLoadStyles()

func mustLoadStyles() *styleCatalog {
	result, err := loadStyles(styleFiles, current)
	if err != nil {
		panic(err)
	}
	if err := resolvePairs(current, result); err != nil {
		panic(err)
	}
	return result
}

// Curated levels override the Recommended Pairings bullets. Validate once at startup.
func resolvePairs(c *catalog, styles *styleCatalog) error {
	for id, r := range c.rules {
		if r.Compatibility == nil {
			r.Compatibility = map[string]string{}
		}
		for _, line := range strings.Split(c.sections[id]["Recommended Pairings"], "\n") {
			if line == "" {
				continue
			}
			name, ok := strings.CutPrefix(line, "- `")
			style, _, found := strings.Cut(name, "`")
			if !ok || !found {
				return fmt.Errorf("%s: malformed pairing %q", id, line)
			}
			if _, exists := r.Compatibility[style]; !exists {
				r.Compatibility[style] = "excellent"
			}
		}
		for style := range r.Compatibility {
			if _, ok := styles.recipes[style]; !ok {
				return fmt.Errorf("%s: unknown pairing %s", id, style)
			}
		}
		c.rules[id] = r
	}
	return nil
}

func loadStyles(source fs.FS, layouts *catalog) (*styleCatalog, error) {
	paths, err := fs.Glob(source, "styles/*.md")
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("no style references")
	}
	result := &styleCatalog{recipes: map[string]styleRecipe{}}
	order := map[string]int{}
	seen := map[int]bool{}
	for _, path := range paths {
		var h styleHeader
		md, err := readRecipe(source, path, &h)
		if err != nil {
			return nil, err
		}
		s := h.Style
		if path != "styles/"+s.ID+".md" || !layoutID.MatchString(s.ID) || strings.TrimSpace(s.VI) == "" || strings.TrimSpace(s.EN) == "" || s.Group < 1 || s.Group > 5 || layouts.sections[s.Recommended] == nil || h.Order < 1 || seen[h.Order] || !h.Planner.valid() {
			return nil, fmt.Errorf("%s: invalid style metadata or duplicate order", path)
		}
		order[s.ID] = h.Order
		seen[h.Order] = true
		result.options = append(result.options, s)
		parts, err := parseReference(s.ID, md, "Color Palette", "Visual Elements", "Typography", "Best For")
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		if parts[summary] == "" {
			return nil, fmt.Errorf("%s: missing description", path)
		}
		result.recipes[s.ID] = styleRecipe{
			rule: h.Planner, sections: parts,
			// Jobs saved before the design compiler require the original recipe.
			legacy: "\n[Visual style: " + s.EN + "]\n" + md +
				"\nApply this reference to the artwork and lettering only. Preserve the requested layout, Text Placement, explicit colors, facts, language, accents and proper nouns. Render legible titles, labels and captions as directed unless explicitly asked for no text. Do not print design instructions or examples.",
		}
	}
	sort.Slice(result.options, func(i, j int) bool { return order[result.options[i].ID] < order[result.options[j].ID] })
	return result, nil
}

func Styles() []Style { return append([]Style(nil), styles.options...) }
func ValidStyle(id string) bool {
	_, ok := styles.recipes[id]
	return id == "" || ok
}

func StyleDescription(id string) string { return styles.recipes[id].sections[summary] }
func StyleBestFor(id string) string     { return styles.recipes[id].sections["Best For"] }

func styleGuidance(id string) string { return styles.recipes[id].legacy }
