// Package layouts defines prompt guidance shared by Studio and planning.
// Layout taxonomy: https://github.com/JimLiu/baoyu-skills/tree/main/skills/baoyu-infographic
package layouts

import (
	"embed"

	"fmt"
	"io/fs"
	"regexp"
	"sort"
	"strings"
)

//go:embed references/*.md
var files embed.FS

type Layout struct {
	ID          string `json:"id"`
	VI          string `json:"vi"`
	EN          string `json:"en"`
	Instruction string `json:"instruction"`
}

type metadata struct {
	Layout
	Order    int
	Planner  LayoutRule
	Variants map[string]struct {
		Rules       map[string]string `json:"rules"`
		VI          string            `json:"vi"`
		Instruction string            `json:"instruction"`
	} `json:"variants"`
}

type catalog struct {
	rules    map[string]LayoutRule
	options  []Option
	sections map[string]reference
}

var layoutID = regexp.MustCompile("^[a-z]+(-[a-z]+)*$")
var current = mustLoadCatalog()

func mustLoadCatalog() *catalog {
	result, err := loadCatalog(files)
	if err != nil {
		panic(err)
	}
	return result
}

func loadCatalog(source fs.FS) (*catalog, error) {
	order := map[string]int{}
	seen := map[int]bool{}
	paths, err := fs.Glob(source, "references/*.md")
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("no layout references")
	}
	result := &catalog{rules: map[string]LayoutRule{}, sections: make(map[string]reference)}
	for _, path := range paths {
		id := strings.TrimSuffix(strings.TrimPrefix(path, "references/"), ".md")
		var m metadata
		body, err := readRecipe(source, path, &m)
		if err != nil {
			return nil, err
		}
		if m.ID != id || !layoutID.MatchString(id) || strings.TrimSpace(m.VI) == "" || strings.TrimSpace(m.EN) == "" || strings.TrimSpace(m.Instruction) == "" || m.Order < 1 || seen[m.Order] || !m.Planner.valid() {
			return nil, fmt.Errorf("%s: invalid metadata or duplicate order", path)
		}
		order[id] = m.Order
		seen[m.Order] = true
		result.rules[id] = m.Planner
		parts, err := parseReference(id, body, summary, "Structure", "Best For", "Visual Elements", "Text Placement")
		if err != nil {
			return nil, err
		}
		variants, err := parseVariants(parts["Variants"], m)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		if len(variants) != len(m.Variants) {
			return nil, fmt.Errorf("%s: unmatched variants", path)
		}
		result.sections[id] = parts
		result.options = append(result.options, Option{Layout: m.Layout, Variants: variants})
	}
	// Preserve the public picker order independently of filesystem order.
	sort.Slice(result.options, func(i, j int) bool { return order[result.options[i].ID] < order[result.options[j].ID] })
	return result, nil
}

func Options() []Option { return current.options }

// Catalog retains the existing layout-only view for Go callers.
var Catalog = func() []Layout {
	var items []Layout
	for _, option := range Options() {
		items = append(items, option.Layout)
	}
	return items
}()

func ForFormat(format string) Layout {
	id := map[string]string{
		"list":       "bento-grid",
		"process":    "linear-progression",
		"timeline":   "winding-roadmap",
		"comparison": "binary-comparison",
		"statistics": "dashboard",
	}[format]
	for _, layout := range Catalog {
		if layout.ID == id {
			return layout
		}
	}
	return Layout{}
}
