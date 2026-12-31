package layouts

import (
	"encoding/json"
	"io/fs"
	"sort"
	"strings"
)

// Agent references are the same embedded, versioned recipes used by the app.
// They are prompt context, not MCP tool schemas.
func agentReferences(source fs.FS, pattern string) []json.RawMessage {
	paths, _ := fs.Glob(source, pattern)
	type item struct {
		order int
		raw   json.RawMessage
	}
	var entries []item
	for _, p := range paths {
		b, e := fs.ReadFile(source, p)
		if e != nil {
			continue
		}
		text := strings.ReplaceAll(string(b), "\r\n", "\n")
		front, ok := strings.CutPrefix(text, "---\n")
		if !ok {
			continue
		}
		front, _, ok = strings.Cut(front, "\n---\n")
		if !ok {
			continue
		}
		var meta struct{ Order int }
		if json.Unmarshal([]byte(front), &meta) == nil {
			entries = append(entries, item{meta.Order, json.RawMessage(front)})
		}
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].order < entries[j].order })
	result := make([]json.RawMessage, 0, len(entries))
	for _, e := range entries {
		result = append(result, e.raw)
	}
	return result
}
func AgentTemplateReferences() []json.RawMessage { return agentReferences(files, "references/*.md") }
func AgentStyleReferences() []json.RawMessage    { return agentReferences(styleFiles, "styles/*.md") }
