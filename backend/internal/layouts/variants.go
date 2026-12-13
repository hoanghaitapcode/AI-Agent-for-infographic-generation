package layouts

import "strings"

type Variant struct {
	ID          string `json:"id"`
	VI          string `json:"vi"`
	EN          string `json:"en"`
	Instruction string `json:"instruction"`
	Focus       string `json:"-"`
}

type Option struct {
	Layout
	Variants []Variant `json:"variants,omitempty"`
}

// Keep explicit placement guidance short enough to survive the prompt limit.
var options = buildOptions()

func buildOptions() []Option {
	var result []Option
	for _, layout := range Catalog {
		option := Option{Layout: layout}
		for _, row := range strings.Split(sections[layout.ID]["Variants"], "\n") {
			cells := strings.Split(row, "|")
			if len(cells) != 5 || !strings.HasPrefix(strings.TrimSpace(cells[1]), "**") {
				continue
			}
			name := strings.Trim(cells[1], " *")
			id := strings.ReplaceAll(strings.ToLower(name), " ", "-")
			label, ok := labels.Variants[id]
			if !ok {
				panic("missing layout variant: " + id)
			}
			option.Variants = append(option.Variants, Variant{ID: id, VI: label.VI, EN: name, Instruction: label.Instruction, Focus: strings.TrimSpace(cells[2]) + " — " + strings.TrimSpace(cells[3])})
		}
		result = append(result, option)
	}
	return result
}

func Options() []Option { return options }

func FindVariant(layoutID, variantID string) (Variant, bool) {
	for _, option := range options {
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
