package layouts

import (
	"encoding/json"
	"strings"
	"unicode/utf8"
)

const MaxPromptChars = 10_000

type Selection struct {
	StyleID   string `json:"styleId,omitempty"`
	LayoutID  string `json:"layoutId,omitempty"`
	VariantID string `json:"variantId,omitempty"`
}

func (s Selection) Valid() bool {
	if !ValidStyle(s.StyleID) {
		return false
	}
	if s.VariantID != "" {
		_, ok := FindVariant(s.LayoutID, s.VariantID)
		return ok
	}
	return s.LayoutID == "" || current.sections[s.LayoutID] != nil
}

func (s Selection) Accepts(prompt string) bool {
	return s.Valid() && utf8.RuneCountInString(prompt) <= MaxPromptChars
}

// BackgroundBody identifies a recoverable Studio plan followed by art directions.
func BackgroundBody(prompt string) (string, bool) {
	body, ok := strings.CutPrefix(strings.TrimSpace(prompt), "InfoCraft text-free background v1\n")
	if !ok {
		return "", false
	}
	plan, directions, found := strings.Cut(body, "\n")
	var poster struct {
		Title string `json:"title"`
	}
	return body, found && strings.TrimSpace(directions) != "" &&
		json.Unmarshal([]byte(plan), &poster) == nil && strings.TrimSpace(poster.Title) != ""
}

// PlanningGuidance is for the copy planner, which can use text placement and
// style recommendations. Image providers must leave that typography to Studio.
func (s Selection) PlanningGuidance() string {
	if !s.Valid() {
		return ""
	}
	guidance := s.layoutPrompt("")
	if s.StyleID != "" {
		guidance += "\nSelected visual style: " + s.StyleID + "\n" + s.StyleGuidance()
	} else if pairings := current.sections[s.LayoutID]["Recommended Pairings"]; pairings != "" {
		guidance += "\nSuggested visual styles for this layout:\n" + pairings
	}
	return guidance
}

// BackgroundPrompt is already composed in Studio. A second text analysis would
// lose the artwork coordinates and could reintroduce printed captions.
func (s Selection) BackgroundPrompt(prompt string) (string, bool) {
	body, ok := BackgroundBody(prompt)
	if !ok {
		return "", false
	}
	return "Illustrate a text-free background. Treat the JSON as visual context only. Never draw letters, numbers or labels.\n" + body + s.backgroundGuidance(), true
}

func (s Selection) backgroundGuidance() string {
	var guidance string
	// Full layout guides include labels or a VS sign. Preserve only the motif.
	for _, option := range Options() {
		if option.ID == s.LayoutID {
			guidance = "\nVisual motif: " + option.EN
			if variant, ok := FindVariant(s.LayoutID, s.VariantID); ok {
				guidance += " (" + variant.EN + ")"
			}
			break
		}
	}
	if recipe, ok := styles.recipes[s.StyleID]; ok {
		art := recipe.sections
		guidance += "\nArtwork style: " + s.StyleID + ". " + art[summary] + "\n" + art["Color Palette"] + "\n" + art["Visual Elements"]
	}
	if guidance != "" {
		guidance += "\nApply these references to illustrations only. Preserve the specified tone, colors and reserved zones. Draw no typography, labels, numbers or lettering."
	}
	return guidance
}

// ProviderPrompt preserves the legacy free-form path, including existing
// jobs and batch prompts that may already contain an inline layout suffix.
func (s Selection) ProviderPrompt(prompt string) string {
	if _, background := BackgroundBody(prompt); background {
		return prompt + s.backgroundGuidance()
	}
	return s.layoutPrompt(prompt) + styleGuidance(s.StyleID)
}

func (s Selection) layoutPrompt(prompt string) string {
	if s.LayoutID == "" {
		return Expand(prompt)
	}
	for _, option := range Options() {
		if option.ID != s.LayoutID {
			continue
		}
		suffix := "\n\n[Layout: " + s.LayoutID + "] "
		if s.VariantID == "" {
			return prompt + Expand(suffix+option.Instruction)
		}
		if v, ok := FindVariant(s.LayoutID, s.VariantID); ok {
			return prompt + Expand(suffix+"[Variant: "+v.ID+"] "+v.Instruction)
		}
	}
	return prompt
}
