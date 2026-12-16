// Package layouts defines prompt guidance shared by Studio and planning.
// Layout taxonomy: https://github.com/JimLiu/baoyu-skills/tree/main/skills/baoyu-infographic
package layouts

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"regexp"
	"sort"
	"strings"
)

//go:embed metadata.json references/*.md
var files embed.FS

type Layout struct {
	ID          string `json:"id"`
	VI          string `json:"vi"`
	EN          string `json:"en"`
	Instruction string `json:"instruction"`
}

type metadata struct {
	Layouts  []Layout `json:"layouts"`
	Variants map[string]struct {
		Rules       map[string]string `json:"rules"`
		VI          string            `json:"vi"`
		Instruction string            `json:"instruction"`
	} `json:"variants"`
}

type catalog struct {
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
	raw, err := fs.ReadFile(source, "metadata.json")
	if err != nil {
		return nil, err
	}
	var m metadata
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("metadata.json: %w", err)
	}
	order := map[string]int{}
	for i, item := range m.Layouts {
		if _, exists := order[item.ID]; exists || !layoutID.MatchString(item.ID) || strings.TrimSpace(item.VI) == "" || strings.TrimSpace(item.EN) == "" || strings.TrimSpace(item.Instruction) == "" {
			return nil, fmt.Errorf("invalid or duplicate layout metadata: %q", item.ID)
		}
		order[item.ID] = i
	}
	paths, err := fs.Glob(source, "references/*.md")
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("no layout references")
	}
	result := &catalog{sections: make(map[string]reference)}
	for _, path := range paths {
		id := strings.TrimSuffix(strings.TrimPrefix(path, "references/"), ".md")
		index, ok := order[id]
		if !ok {
			return nil, fmt.Errorf("%s: missing layout metadata", path)
		}
		raw, err := fs.ReadFile(source, path)
		if err != nil {
			return nil, err
		}
		parts, err := parseReference(id, string(raw), "Structure", "Best For", "Visual Elements", "Text Placement")
		if err != nil {
			return nil, err
		}
		variants, err := parseVariants(parts["Variants"], m)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		result.sections[id] = parts
		result.options = append(result.options, Option{Layout: m.Layouts[index], Variants: variants})
	}
	for id := range order {
		if result.sections[id] == nil {
			return nil, fmt.Errorf("missing layout reference: %s", id)
		}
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
