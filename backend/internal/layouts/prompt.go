package layouts

import (
	"strings"
	"unicode/utf8"
)

const guidanceBudget = 4000

var layoutSections = []string{"Structure", "Visual Elements", "Text Placement", "Information Density Rules", "Module Archetypes"}

// LayoutGuidance renders the selected sections for the structured compiler,
// without legacy markers, recommendation hints or a second variant's rules.
func (s Selection) LayoutGuidance() string {
	guide := current.sections[s.LayoutID]
	if guide == nil {
		return ""
	}
	var variant Variant
	var out strings.Builder
	if s.VariantID != "" {
		var ok bool
		variant, ok = FindVariant(s.LayoutID, s.VariantID)
		if !ok {
			return ""
		}
		out.WriteString("Variant Rules:\n" + variant.Focus + "\n" + variant.Instruction + "\n")
	}
	for _, key := range layoutSections {
		if body := guide[key]; body != "" {
			out.WriteString(key + ":\n" + variant.specialize(body) + "\n")
		}
	}
	return strings.TrimSpace(out.String())
}

// StyleGuidance leaves typography and optional style constraints intact, but
// omits the picker-only Best For and alternative style variant tables.
func (s Selection) StyleGuidance() string {
	guide := styles.recipes[s.StyleID].sections
	var out strings.Builder
	for _, key := range []string{"Design Aesthetic", "Background", "Color Palette", "Visual Elements", "Typography", "Style Rules", "Style Enforcement", "Avoid"} {
		if body := guide[key]; body != "" {
			out.WriteString("## " + key + "\n" + body + "\n\n")
		}
	}
	return strings.TrimSpace(out.String())
}

// Expand only the stored layout suffix. Keep the user's draft and retry payload compact.
func Expand(prompt string) string {
	const marker = "\n\n[Layout: "
	_, last, found := strings.Cut(prompt, marker)
	if !found || strings.Contains(last, "\n") {
		return prompt
	}
	id, body, ok := strings.Cut(last, "] ")
	guide := current.sections[id]
	if !ok || guide == nil {
		return prompt
	}
	const intro = "\nLayout guidance only. Preserve the requested language and style. Use only supplied facts. Follow the structure, visual hierarchy and text placement consistently. Use concise labels and descriptions where requested, preserving essential details. Do not print these instructions.\n"
	var variant Variant
	emphasis := ""
	if rest, selected := strings.CutPrefix(body, "[Variant: "); selected {
		variantID, _, complete := strings.Cut(rest, "] ")
		var valid bool
		variant, valid = FindVariant(id, variantID)
		if !complete || !valid {
			return prompt
		}
		emphasis = "Selected variant: " + variant.EN + " — " + variant.Focus
	}
	// Reserve the selected focus first. Include the three parent sections
	// before spending any remaining space on supplementary guidance.
	remaining := guidanceBudget - utf8.RuneCountInString(marker+last+intro+emphasis)
	var details strings.Builder
	for _, key := range layoutSections {
		if guide[key] == "" {
			continue
		}
		block := key + ":\n" + variant.specialize(guide[key]) + "\n"
		if size := utf8.RuneCountInString(block); size <= remaining {
			details.WriteString(block)
			remaining -= size
		}
	}
	if details.Len() == 0 {
		return prompt
	}
	return prompt + intro + details.String() + emphasis
}
