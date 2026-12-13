package layouts

import (
	"embed"
	"strings"
	"unicode/utf8"
)

//go:embed references/*.md
var references embed.FS

var sections = loadSections()

func loadSections() map[string]map[string]string {
	result := make(map[string]map[string]string)
	for _, layout := range Catalog {
		raw, err := references.ReadFile("references/" + layout.ID + ".md")
		if err != nil {
			panic(err)
		}
		parts := make(map[string]string)
		for _, section := range strings.Split(string(raw), "\n## ")[1:] {
			title, body, _ := strings.Cut(section, "\n")
			parts[strings.TrimSpace(title)] = strings.TrimSpace(body)
		}
		result[layout.ID] = parts
	}
	return result
}

func BestFor(id string) string {
	return sections[id]["Best For"]
}

// Expand only the stored layout suffix. Keep the user's draft and retry payload compact.
func Expand(prompt string) string {
	_, last, found := strings.Cut(prompt, "\n\n[Layout: ")
	if !found || strings.Contains(last, "\n") {
		return prompt
	}
	id, body, ok := strings.Cut(last, "] ")
	guide := sections[id]
	if !ok || guide == nil {
		return prompt
	}
	const intro = "\nLayout guidance only. Keep the requested language and style. Use only supplied facts.\n"
	remaining := 2000 - utf8.RuneCountInString(prompt+intro)
	var details strings.Builder
	// Generic guidance can contradict the selected geometry (e.g. vertical vs radial).
	if rest, selected := strings.CutPrefix(body, "[Variant: "); selected {
		variantID, _, complete := strings.Cut(rest, "] ")
		variant, valid := FindVariant(id, variantID)
		if !complete || !valid {
			return prompt
		}
		focus := "Visual emphasis: " + variant.Focus
		if utf8.RuneCountInString(focus) > remaining {
			return prompt
		}
		return prompt + intro + focus
	}
	for _, key := range []string{"Structure", "Text Placement", "Visual Elements", "Information Density Rules", "Module Archetypes"} {
		if guide[key] == "" {
			continue
		}
		block := key + ":\n" + guide[key] + "\n"
		if size := utf8.RuneCountInString(block); size <= remaining {
			details.WriteString(block)
			remaining -= size
		}
	}
	if details.Len() == 0 {
		return prompt
	}
	return prompt + intro + details.String()
}
