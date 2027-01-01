package images

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var numberedLine = regexp.MustCompile(`^[0-9]+[.)]\s`)

// Split at word boundaries. A single oversized token is rejected by draft
// validation, never split inside a number, URL or identifier.
func copyChunk(line string) (string, string) {
	if utf8.RuneCountInString(line) <= 160 {
		return line, ""
	}
	split := 0
	for pos, c := range []rune(line) {
		if pos > 160 {
			break
		}
		if unicode.IsSpace(c) {
			split = pos
		}
	}
	if split == 0 {
		return line, ""
	}
	chars := []rune(line)
	return string(chars[:split]), strings.TrimSpace(string(chars[split:]))
}

// Source takes precedence so a separate instruction never becomes printed copy.
// Strip list/heading markup only. Keep numbering, punctuation and exact quotes.
func importCopy(in contentInput) contentDraft {
	raw, origin := in.Prompt, originUser
	if in.Source != "" {
		raw, origin = in.Source, originSource
	}
	d := contentDraft{Audience: in.Audience, Goal: in.Goal, Sections: []contentSection{}, Missing: []string{}}
	var current *contentSection
	addGroup := func(heading string) {
		d.Sections = append(d.Sections, contentSection{Kind: sectionList, Heading: heading, Items: []contentItem{}})
		current = &d.Sections[len(d.Sections)-1]
	}
	for _, line := range strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			if current != nil && len(current.Items) > 0 {
				current = nil
			}
			continue
		}
		line, heading := trimCopyPrefix(line, "### ", "## ", "# ")
		if d.Title == "" {
			d.Title, line = copyChunk(line)
			if line == "" {
				continue
			}
			heading = false
		}
		if (heading || strings.HasSuffix(line, ":")) && utf8.RuneCountInString(line) <= 120 {
			addGroup(line)
			continue
		}
		if current == nil {
			addGroup("")
		}
		if numberedLine.MatchString(line) {
			current.Kind = sectionProcess
			current.Relationship = "ordered"
		}
		line, _ = trimCopyPrefix(line, "- ", "* ", "• ")
		for line != "" {
			label, rest := copyChunk(line)
			current.Items = append(current.Items, contentItem{Label: label, Quote: label, Origin: origin})
			line = rest
			if len(current.Items) > 48 {
				return d
			}
		}
	}
	return d
}

func trimCopyPrefix(line string, prefixes ...string) (string, bool) {
	for _, prefix := range prefixes {
		if rest, ok := strings.CutPrefix(line, prefix); ok {
			return strings.TrimSpace(rest), true
		}
	}
	return line, false
}
