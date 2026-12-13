package layouts

import (
	"fmt"
	"strings"
)

type Variant struct {
	ID          string `json:"id"`
	VI          string `json:"vi"`
	EN          string `json:"en"`
	Instruction string `json:"instruction"`
	Focus       string `json:"-"`
	rules       map[string]string
}

type Option struct {
	Layout
	Variants []Variant `json:"variants,omitempty"`
}

func parseVariants(table string, labels metadata) ([]Variant, error) {
	if table == "" {
		return nil, nil
	}
	var result []Variant
	seen := map[string]bool{}
	for i, row := range strings.Split(table, "\n") {
		if i < 2 || strings.TrimSpace(row) == "" {
			continue
		}
		cells := strings.Split(row, "|")
		if len(cells) != 5 || strings.TrimSpace(cells[2]) == "" || strings.TrimSpace(cells[3]) == "" {
			return nil, fmt.Errorf("invalid variant row %q", row)
		}
		name := strings.Trim(cells[1], " *")
		id := strings.Join(strings.Fields(strings.ToLower(name)), "-")
		label, ok := labels.Variants[id]
		if !ok || seen[id] || strings.TrimSpace(label.VI) == "" || strings.TrimSpace(label.Instruction) == "" {
			return nil, fmt.Errorf("missing or duplicate variant metadata: %q", id)
		}
		seen[id] = true
		result = append(result, Variant{rules: label.Rules, ID: id, VI: label.VI, EN: name, Instruction: label.Instruction, Focus: strings.TrimSpace(cells[2]) + " — " + strings.TrimSpace(cells[3])})
	}
	if len(result) == 0 {
		return nil, fmt.Errorf("empty variants table")
	}
	return result, nil
}

func FindVariant(layoutID, variantID string) (Variant, bool) {
	for _, option := range Options() {
		if option.ID != layoutID {
			continue
		}
		for _, variant := range option.Variants {
			if variant.ID == variantID {
				return variant, true
			}
		}
	}
	return Variant{}, false
}

// Match complete Markdown bullets only. An empty replacement removes a
// variant-specific rule; unlisted lines retain their wording and order.
func (v Variant) specialize(section string) string {
	if len(v.rules) == 0 {
		return section
	}
	lines := strings.Split(section, "\n")
	out := lines[:0]
	for _, line := range lines {
		rule, bullet := strings.CutPrefix(strings.TrimSpace(line), "- ")
		if replacement, ok := v.rules[rule]; bullet && ok {
			if replacement == "" {
				continue
			}
			line = "- " + replacement
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}
