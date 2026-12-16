package layouts

import (
	"fmt"
	"strings"
)

// A Markdown reference is split at level-two headings. The unnamed opening
// paragraph is a compact summary; nested headings, bullets and tables stay
// intact. Recommendation and generation consume different sections.
type reference map[string]string

const summary = ""

func LayoutDescription(id string) string {
	return current.sections[id][summary]
}

func BestFor(id string) string {
	return current.sections[id]["Best For"]
}

func parseReference(id, source string, required ...string) (reference, error) {
	blocks := strings.Split(strings.ReplaceAll(source, "\r\n", "\n"), "\n## ")
	title, intro, _ := strings.Cut(blocks[0], "\n")
	if strings.TrimSuffix(strings.TrimSpace(title), " (DEFAULT)") != "# "+id {
		return nil, fmt.Errorf("%s: expected matching Markdown title", id)
	}
	parts := reference{summary: strings.TrimSpace(intro)}
	for _, section := range blocks[1:] {
		key, body, _ := strings.Cut(section, "\n")
		key = strings.TrimSpace(key)
		if _, exists := parts[key]; exists {
			return nil, fmt.Errorf("%s: empty or duplicate section %q", id, key)
		}
		parts[key] = strings.TrimSpace(body)
	}
	for _, key := range required {
		if parts[key] == "" {
			return nil, fmt.Errorf("%s: missing %s", id, key)
		}
	}
	return parts, nil
}
