package promptpipeline

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"text/template"

	"infocraft.local/api/internal/layouts"
	"infocraft.local/api/internal/promptpipeline/references"
)

const CompilerVersion = 1

var ErrInvalidPromptDesign = errors.New("invalid prompt design")

type PromptDesign struct {
	StudioLayout      bool              `json:"-"`
	MotifOnly         bool              `json:"-"`
	StudioPrompt      string            `json:"studioPrompt,omitempty"`
	ContentVersion    int64             `json:"contentVersion,omitempty"`
	StructuredContent StructuredContent `json:"structuredContent"`
	PreservedFacts    []string          `json:"preservedFacts,omitempty"`
	DesignContext     string            `json:"designContext,omitempty"`
	SourceLanguage    string            `json:"sourceLanguage,omitempty"`
}

type promptTemplateData struct {
	Layout, Variant, Style, AspectRatio, Language, TextMode string
	LayoutGuidance, StyleGuidance, Content, TextLabels      string
}

var loadPromptTemplate = sync.OnceValues(func() (*template.Template, error) {
	return template.New("infographic").Option("missingkey=error").Parse(references.BasePrompt())
})

func CompilePrompt(selection layouts.Selection, aspectRatio string, design PromptDesign) (string, error) {
	content := design.StructuredContent
	if !selection.Valid() || len(content.Sections) == 0 || strings.TrimSpace(content.Language) == "" {
		return "", ErrInvalidPromptDesign
	}
	switch content.TextMode {
	case "standard", "minimal", "none":
	default:
		return "", ErrInvalidPromptDesign
	}
	type sectionContent struct {
		ID                string   `json:"id"`
		Content           string   `json:"content,omitempty"`
		VisualDescription string   `json:"visualDescription,omitempty"`
		PreservedFacts    []string `json:"preservedFacts,omitempty"`
	}
	type sectionLabels struct {
		ID         string   `json:"id"`
		Heading    string   `json:"heading,omitempty"`
		TextLabels []string `json:"textLabels,omitempty"`
		Dialogues  []string `json:"dialogues,omitempty"`
	}
	if carriesCredential(content.Title, design.DesignContext) || carriesCredential(design.PreservedFacts...) || carriesCredential(content.DesignInstructions...) {
		return "", ErrInvalidPromptDesign
	}
	sections := make([]sectionContent, 0, len(content.Sections))
	labels := make([]sectionLabels, 0, len(content.Sections))
	for _, s := range content.Sections {
		if carriesCredential(s.ID, s.Heading, s.Content, s.VisualDescription) || carriesCredential(s.PreservedFacts...) || carriesCredential(s.TextLabels...) || carriesCredential(s.Dialogues...) {
			return "", ErrInvalidPromptDesign
		}
		sections = append(sections, sectionContent{s.ID, s.Content, s.VisualDescription, s.PreservedFacts})
		if content.TextMode != "none" {
			items := s.TextLabels
			if content.TextMode == "standard" && (design.SourceLanguage == "" || strings.EqualFold(design.SourceLanguage, content.Language)) {
				items = withVisibleFacts(content.Title, s)
			}
			labels = append(labels, sectionLabels{s.ID, s.Heading, items, s.Dialogues})
		}
	}
	structured, err := json.Marshal(struct {
		Context            string           `json:"context,omitempty"`
		DesignInstructions []string         `json:"designInstructions,omitempty"`
		PreservedFacts     []string         `json:"preservedFacts,omitempty"`
		Sections           []sectionContent `json:"sections"`
	}{design.DesignContext, content.DesignInstructions, design.PreservedFacts, sections})
	if err != nil {
		return "", err
	}
	textLabels := ""
	if content.TextMode != "none" {
		b, err := json.Marshal(struct {
			Title    string          `json:"title,omitempty"`
			Sections []sectionLabels `json:"sections"`
		}{content.Title, labels})
		if err != nil {
			return "", err
		}
		textLabels = string(b)
	}
	if aspectRatio == "" {
		aspectRatio = "provider default"
	}
	tmpl, err := loadPromptTemplate()
	if err != nil {
		return "", err
	}
	var result bytes.Buffer
	layout := selection.LayoutGuidance()
	if design.StudioLayout {
		if design.MotifOnly {
			layout = "Respect the chosen layout motif only where supported by supplied facts."
		} else {
			var lines []string
			for _, line := range strings.Split(layout, "\n") {
				switch strings.TrimSpace(line) {
				case "- CTA or summary in prominent cell", "- Summary at bottom if needed", "- Minimal text, maximum visual", "- Brief content per cell":
					continue
				}
				lines = append(lines, line)
			}
			layout = strings.Join(lines, "\n")
		}
		layout += "\nApproved wording and the composition plan take priority over examples, counts and space preferences. Adjust region sizes, never shorten the supplied text. Use the selected style for colors."
	}
	err = tmpl.Execute(&result, promptTemplateData{
		Layout: selection.LayoutID, Variant: selection.VariantID, Style: selection.StyleID, AspectRatio: aspectRatio,
		Language: content.Language, TextMode: content.TextMode, LayoutGuidance: layout,
		StyleGuidance: selection.StyleGuidance(), Content: string(structured), TextLabels: textLabels,
	})
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(result.String()), nil
}

func carriesCredential(values ...string) bool {
	for _, value := range values {
		if credentialPattern.MatchString(value) {
			return true
		}
	}
	return false
}

func withVisibleFacts(title string, section Section) []string {
	labels := append([]string(nil), section.TextLabels...)
	visible := strings.Join(append(append([]string{title, section.Heading}, labels...), section.Dialogues...), "\n")
	visibleNumbers := numericLiterals(visible)
	for _, fact := range section.PreservedFacts {
		if fact == "" || strings.Contains(visible, fact) {
			continue
		}
		quantities := numericLiterals(fact)
		hasNewQuantity := len(quantities) == 0
		for quantity := range quantities {
			hasNewQuantity = hasNewQuantity || !visibleNumbers[quantity]
			visibleNumbers[quantity] = true
		}
		if hasNewQuantity {
			labels = append(labels, fact)
			visible += "\n" + fact
		}
	}
	return labels
}
