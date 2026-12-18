package layouts

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"strings"
)

// InfoCraft rendering recipes share the stable IDs used by Studio and Batch.
//
//go:embed styles.json styles/*.md
var styleFiles embed.FS

// Style identifiers are immutable recipes. Publish changed recipes under new IDs.
type Style struct {
	ID          string `json:"id"`
	VI          string `json:"vi"`
	EN          string `json:"en"`
	Group       int    `json:"group"`
	Recommended string `json:"recommendedLayout"`
}

type styleRecipe struct {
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
	return result
}

func loadStyles(source fs.FS, layouts *catalog) (*styleCatalog, error) {
	raw, err := fs.ReadFile(source, "styles.json")
	if err != nil {
		return nil, err
	}
	result := &styleCatalog{recipes: make(map[string]styleRecipe)}
	if err := json.Unmarshal(raw, &result.options); err != nil {
		return nil, fmt.Errorf("styles.json: %w", err)
	}
	if len(result.options) == 0 {
		return nil, fmt.Errorf("styles.json: empty style catalog")
	}
	for _, s := range result.options {
		_, exists := result.recipes[s.ID]
		if exists || !layoutID.MatchString(s.ID) || strings.TrimSpace(s.VI) == "" || strings.TrimSpace(s.EN) == "" || s.Group < 1 || s.Group > 5 || layouts.sections[s.Recommended] == nil {
			return nil, fmt.Errorf("styles.json: invalid or duplicate style metadata: %q", s.ID)
		}
		path := "styles/" + s.ID + ".md"
		data, err := fs.ReadFile(source, path)
		if err != nil {
			return nil, err
		}
		md := strings.TrimSpace(strings.ReplaceAll(string(data), "\r\n", "\n"))
		parts, err := parseReference(s.ID, md, "Color Palette", "Visual Elements", "Typography", "Best For")
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		if parts[summary] == "" {
			return nil, fmt.Errorf("%s: missing description", path)
		}
		result.recipes[s.ID] = styleRecipe{
			sections: parts,
			// Jobs saved before the design compiler require the original recipe.
			legacy: "\n[Visual style: " + s.EN + "]\n" + md +
				"\nApply this reference to the artwork and lettering only. Preserve the requested layout, Text Placement, explicit colors, facts, language, accents and proper nouns. Render legible titles, labels and captions as directed unless explicitly asked for no text. Do not print design instructions or examples.",
		}
	}
	paths, err := fs.Glob(source, "styles/*.md")
	if err != nil {
		return nil, err
	}
	if len(paths) != len(result.options) {
		return nil, fmt.Errorf("styles.json: unlisted style reference")
	}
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
