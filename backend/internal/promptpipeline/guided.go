package promptpipeline

import (
	"fmt"
	"strings"

	"infocraft.local/api/internal/designplanner"
)

// Each decision is emitted once. Only the last JSON block is printable.
func guidedPrompt(c *designplanner.Contract, aspect, language, notes, labels string, groups []Section, rules string) string {
	var out strings.Builder
	section := func(title, body string) {
		if body != "" {
			out.WriteString("\n\n## " + title + "\n" + body)
		}
	}
	out.WriteString("Create one finished infographic. Only TEXT LABELS is printable.")
	section("IMAGE SPECIFICATIONS", "Canvas: "+aspect+"\nLanguage: "+language)
	out.WriteString("\n\n" + rules)
	identity := c.Identity
	if c.Selection.StyleID != "" {
		identity = "Style: " + c.Selection.StyleID + "\n" + identity
	}
	section("VISUAL IDENTITY", identity)
	structure := c.Structure
	if c.Selection.VariantID != "" {
		structure = "Variant: " + c.Selection.VariantID + "\n" + structure
	}
	if c.Selection.LayoutID != "" {
		structure = "Layout: " + c.Selection.LayoutID + "\n" + structure
	}
	section("LAYOUT STRUCTURE", strings.TrimSpace(structure+"\n"+c.Adaptive))
	section("CONTENT MAPPING", "Keep headings with items. Pair positions are one-based within each textLabels array. Keep each description beside its bold label. Give more space to longer groups.")
	for j, block := range c.Blocks {
		line := strings.Join([]string{block.ID, block.Position, block.Presentation, block.Emphasis}, " / ")
		if block.PairCount > 0 && block.PairCount*2 == len(groups[j+1].TextLabels) {
			line += fmt.Sprintf(", %d label-description pairs in order", block.PairCount)
		} else if len(block.PairStarts) > 0 {
			pairs := make([]string, 0, len(block.PairStarts))
			for _, start := range block.PairStarts {
				pairs = append(pairs, fmt.Sprintf("%d+%d", start, start+1))
			}
			line += ", pair " + strings.Join(pairs, ", ") + " only"
		}
		out.WriteString("\n" + line)
	}
	out.WriteString("\nHero: " + c.Illustration + ". Illustrate distinct ideas. Keep props free of writing and formulas.")
	section("STRUCTURED CONTENT", notes)
	out.WriteString("\n\nUse high contrast. Only show relationships supported by the copy.")
	section("TEXT LABELS", labels)
	return out.String()
}
