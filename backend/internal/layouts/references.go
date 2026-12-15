package layouts

import (
	"fmt"
	"strings"
)

func BestFor(id string) string {
	return current.sections[id]["Best For"]
}

func parseReference(id, source string) (map[string]string, error) {
	blocks := strings.Split(source, "\n## ")
	title, _, _ := strings.Cut(blocks[0], "\n")
	if strings.TrimSpace(title) != "# "+id {
		return nil, fmt.Errorf("%s: expected matching Markdown title", id)
	}
	parts := make(map[string]string)
	for _, section := range blocks[1:] {
		key, body, _ := strings.Cut(section, "\n")
		key = strings.TrimSpace(key)
		if _, exists := parts[key]; exists {
			return nil, fmt.Errorf("%s: duplicate section %q", id, key)
		}
		parts[key] = strings.TrimSpace(body)
	}
	for _, key := range []string{"Structure", "Best For", "Visual Elements", "Text Placement"} {
		if parts[key] == "" {
			return nil, fmt.Errorf("%s: missing %s", id, key)
		}
	}
	return parts, nil
}
