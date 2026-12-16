package layouts

import "unicode/utf8"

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

// ProviderPrompt is the only point where new selections become instructions.
// Old jobs and batch prompts may already contain an inline layout suffix.
func (s Selection) ProviderPrompt(prompt string) string {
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
