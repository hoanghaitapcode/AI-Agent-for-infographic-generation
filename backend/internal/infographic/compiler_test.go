package infographic

import (
	"strings"
	"testing"
	"unicode/utf8"

	"infocraft.local/api/internal/layouts"
)

func TestCompilerMatrix(t *testing.T) {
	var options []layouts.Selection
	add := func(layoutID, variantID string, includeUnstyled bool) {
		if includeUnstyled {
			options = append(options, layouts.Selection{LayoutID: layoutID, VariantID: variantID})
		}
		for _, s := range layouts.Styles() {
			options = append(options, layouts.Selection{LayoutID: layoutID, VariantID: variantID, StyleID: s.ID})
		}
	}
	add("", "", true)
	for _, l := range layouts.Options() {
		add(l.ID, "", true)
		for _, v := range l.Variants {
			add(l.ID, v.ID, false)
		}
	}
	if len(options) != 770 {
		t.Fatalf("unexpected matrix size: %d", len(options))
	}
	cases := 0
	for _, option := range options {
		for _, characters := range []int{30, 2000, 10_000} {
			source := strings.Repeat("ắ", characters)
			design := PromptDesign{
				StructuredContent: StructuredContent{
					Title: "Điểm tin", Language: "vi", TextMode: "standard",
					Sections: []Section{{ID: "s1", Content: source, VisualDescription: "Two labeled columns", TextLabels: []string{"120 hộ gia đình"}}},
				},
				PreservedFacts: []string{"48 người tham gia"},
			}
			prompt, err := CompilePrompt(option, "16:9", design)
			if err != nil {
				t.Fatalf("%+v length %d: %v", option, characters, err)
			}
			cases++
			for _, required := range []string{"IMAGE SPECIFICATIONS", "STRUCTURED CONTENT", "TEXT LABELS",
				"120 hộ gia đình", "48 người tham gia", "Điểm tin", "16:9", source} {
				if strings.Count(prompt, required) != 1 {
					t.Fatalf("%+v length %d: lost or duplicated %q", option, characters, required[:min(len(required), 32)])
				}
			}
			if !utf8.ValidString(prompt) || strings.Contains(prompt, "[Layout:") || strings.Contains(prompt, "[Visual style:") {
				t.Fatalf("%+v: invalid encoding or legacy prompt wrapping", option)
			}
			for _, check := range []struct {
				active bool
				marker string
			}{
				{option.LayoutID != "", "Structure:"},
				{option.LayoutID != "", "Text Placement:"},
				{option.VariantID != "", "Variant Rules:"},
				{option.StyleID != "", "## Typography"},
			} {
				if check.active && !strings.Contains(prompt, check.marker) {
					t.Fatalf("%+v lacks %q", option, check.marker)
				}
			}
		}
	}
	t.Logf("Checked %d compiled prompts across %d independent layout/style configurations", cases, len(options))
}

func TestCompilerNoTextKeepsFactsAsSourceData(t *testing.T) {
	out, err := CompilePrompt(layouts.Selection{}, "1:1", PromptDesign{
		StructuredContent: StructuredContent{Language: "vi", TextMode: "none", Title: "must not render",
			Sections: []Section{{ID: "s", Content: "Giữ đúng 48 người", Heading: "must not render", TextLabels: []string{"must not render"}}}},
	})
	if err != nil || !strings.Contains(out, "Giữ đúng 48 người") || strings.Contains(out, "must not render") {
		t.Fatalf("invalid no-text prompt: %v %q", err, out)
	}
}
