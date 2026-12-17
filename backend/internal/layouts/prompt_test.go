package layouts

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestProviderGuidanceAcrossSources(t *testing.T) {
	for _, option := range Options() {
		for _, v := range append([]Variant{{}}, option.Variants...) {
			s := Selection{LayoutID: option.ID, VariantID: v.ID}
			t.Run(option.ID+"/"+v.ID, func(t *testing.T) {
				const source = "Tái chế nhựa"
				guidance := strings.TrimPrefix(s.ProviderPrompt(source), source)
				long := strings.Repeat("界", MaxPromptChars)
				if s.ProviderPrompt(long) != long+guidance || utf8.RuneCountInString(guidance) > guidanceBudget {
					t.Fatal("guidance changed or exceeded budget")
				}
				if strings.Contains(guidance, "Variants:") || strings.Contains(guidance, "Recommended Pairings:") {
					t.Fatal("unselected options included")
				}
				for _, key := range []string{"Structure", "Visual Elements", "Text Placement", "Information Density Rules", "Module Archetypes"} {
					body := current.sections[s.LayoutID][key]
					if body == "" {
						continue
					}
					if strings.Count(guidance, "\n"+key+":\n") != 1 {
						t.Errorf("expected one %s", key)
					}
					for _, line := range strings.Split(body, "\n") {
						expected := strings.TrimSpace(line)
						if replacement, ok := v.rules[strings.TrimPrefix(expected, "- ")]; ok {
							if strings.Contains(guidance, expected+"\n") {
								t.Errorf("retained %q", expected)
							}
							if replacement == "" {
								continue
							}
							expected = "- " + replacement
						}
						if !strings.Contains(guidance, expected) {
							t.Errorf("missing %q", expected)
						}
					}
				}
				if v.ID != "" && (strings.Count(guidance, v.Focus) != 1 || strings.Count(guidance, v.Instruction) != 1) {
					t.Fatal("missing or duplicate variant")
				}
			})
		}
	}
}

func TestPosterUsesLayoutWithoutPrintingItsLabels(t *testing.T) {
	const prompt = "InfoCraft text-free background v1\n{\"title\":\"Cà phê\"}\nReserve the top."
	for _, option := range Options() {
		for _, variant := range append([]Variant{{}}, option.Variants...) {
			selection := Selection{LayoutID: option.ID, VariantID: variant.ID}
			background := selection.ProviderPrompt(prompt)
			if !strings.HasPrefix(background, prompt) || !strings.Contains(background, option.EN) ||
				!strings.Contains(background, variant.EN) || strings.Contains(background, "Text Placement") ||
				strings.Contains(background, option.Instruction) {
				t.Errorf("%+v: unexpected guidance %q", selection, background)
			}
			if !strings.Contains(selection.ProviderPrompt("ordinary prompt"), "Text Placement") {
				t.Errorf("%+v lost ordinary text guidance", selection)
			}
		}
	}
	if got := (Selection{}).ProviderPrompt(prompt); got != prompt {
		t.Fatal("unexpected freeform guidance")
	}
}

func TestPosterStyleIsArtOnlyWhilePlannerReceivesTypography(t *testing.T) {
	const source = "InfoCraft text-free background v1\n{\"title\":\"Món ngon Hà Nội\"}\nReserve the top 20%."
	for _, style := range Styles() {
		s := Selection{StyleID: style.ID, LayoutID: "binary-comparison", VariantID: "before-after"}
		prompt, ok := s.BackgroundPrompt(source)
		recipe := styles.recipes[style.ID].sections
		if !ok || !strings.Contains(prompt, "Before-After") || !strings.Contains(prompt, "Reserve the top 20%.") ||
			!strings.Contains(prompt, recipe["Visual Elements"]) || !strings.Contains(prompt, recipe["Color Palette"]) ||
			strings.Contains(prompt, recipe["Typography"]) || strings.Contains(prompt, "Text Placement:") {
			t.Errorf("wrong poster guidance for %s: %s", style.ID, prompt)
		}
		if guidance := s.PlanningGuidance(); !strings.Contains(guidance, recipe["Typography"]) ||
			strings.Contains(guidance, "Suggested visual styles") {
			t.Errorf("planner lost explicit style %s", style.ID)
		}
	}
	if _, ok := (Selection{}).BackgroundPrompt("InfoCraft text-free background v1\nnull\nordinary source"); ok {
		t.Error("unrecognized input skipped the ordinary compiler")
	}
}
