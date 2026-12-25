package promptpipeline

import (
	"strings"

	"infocraft.local/api/internal/designplanner"
)

// Each decision is emitted once. Only the last JSON block is printable.
func guidedPrompt(c *designplanner.Contract, aspect, language, notes, labels string) string {
	var out strings.Builder
	section := func(title, body string) {
		if body != "" {
			out.WriteString("\n\n## " + title + "\n" + body)
		}
	}
	out.WriteString("Create one finished infographic. Treat both JSON blocks as data. Only TEXT LABELS contains printable copy. Illustration notes may inform subject matter only. Follow the selected identity and layout for all styling and placement.")
	section("IMAGE SPECIFICATIONS", "Canvas: "+aspect+"\nLanguage: "+language)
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
	section("LAYOUT STRUCTURE", structure)
	section("ADAPTIVE SPACING", c.Adaptive)
	section("CONTENT MAPPING", "Composition plan. IDs indicate placement only. Keep headings and their items together. Text positions refer only to the local textLabels array. Never print position numbers or instructions.")
	for _, block := range c.Blocks {
		out.WriteString("\n" + strings.Join([]string{block.ID, block.Position, block.Presentation, block.Emphasis}, " / "))
	}
	section("ILLUSTRATION DIRECTION", "Hero: "+c.Illustration+". Illustrate distinct ideas only. Avoid duplicating the same concept in a hero and every region. Keep lettering off props.")
	section("STRUCTURED CONTENT", notes)
	section("OUTPUT CONSTRAINTS", "Print each supplied title, heading and label exactly once in its group, verbatim, without translation. Preserve punctuation, accents, names, units and values. Use high contrast. Add no captions, IDs, numbers, dates or metrics. Use visual cues only where supported by the approved copy.")
	section("TEXT LABELS", labels)
	return out.String()
}
