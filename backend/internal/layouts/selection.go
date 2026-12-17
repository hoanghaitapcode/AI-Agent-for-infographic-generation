package layouts

import (
	"encoding/json"
	"strings"
	"unicode/utf8"
)

const MaxPromptChars = 10_000

type Selection struct {
	LayoutID  string `json:"layoutId,omitempty"`
	VariantID string `json:"variantId,omitempty"`
}

func (s Selection) Valid() bool {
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
	return body, found && json.Valid([]byte(plan)) && strings.TrimSpace(directions) != ""
}

// PlanningGuidance is for the copy planner, which can use text placement and
// style recommendations. Image providers must leave that typography to Studio.
func (s Selection) PlanningGuidance() string {
	if s.LayoutID == "" || !s.Valid() {
		return ""
	}
	guidance := s.ProviderPrompt("")
	if pairings := current.sections[s.LayoutID]["Recommended Pairings"]; pairings != "" {
		guidance += "\nSuggested visual styles for this layout:\n" + pairings
	}
	return guidance
}

// ProviderPrompt is the only point where new selections become instructions.
// Old jobs and batch prompts may already contain an inline layout suffix.
func (s Selection) ProviderPrompt(prompt string) string {
	if _, background := BackgroundBody(prompt); background {
		// The normal reference may explicitly require labels, numbers or a VS sign.
		// Use only the catalog names as motifs within the client's reserved zones.
		for _, option := range Options() {
			if option.ID == s.LayoutID {
				motif := option.EN
				if variant, ok := FindVariant(s.LayoutID, s.VariantID); ok {
					motif += " (" + variant.EN + ")"
				}
				return prompt + "\nVisual motif: " + motif + ". Respect the specified artwork and reserved zones. No typography or labels."
			}
		}
		return prompt
	}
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
