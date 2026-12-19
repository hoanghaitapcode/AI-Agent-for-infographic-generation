package promptpipeline

import (
	"bytes"
	"strings"
	"text/template"

	"infocraft.local/api/internal/layouts"
)

// Quick has no reviewed labels. The image model receives the effective prompt
// once, as data, and must not treat catalog examples as user content.
var quickBase = template.Must(template.New("quick").Parse(`Create a single finished infographic.

## IMAGE SPECIFICATIONS
Canvas: {{.AspectRatio}}
Language: {{.Language}}
{{if .Layout}}Layout: {{.Layout}}{{end}}
{{if .Variant}}Variant: {{.Variant}}{{end}}
{{if .Style}}Style: {{.Style}}{{end}}

## USER PROMPT
{{.Content}}

## CONTENT AND TEXT PLACEMENT
Follow the user's subject, wording, reading order and explicit language preferences.
Keep names, numbers, units, dates, quotations and diacritics accurate. Do not invent
statistics, events or citations. Never print template headings or guide examples.
{{if .SourceOnly}}Use only information supplied in the user prompt. Leave unsupported details out.
{{end}}{{if eq .TextMode "none"}}No visible words, numerals, captions or lettering. Ignore typography in the guides.
{{else}}Respect requests for no text or minimal text. Otherwise use a legible title and
concise labels where appropriate. Reserve space for text. Follow the layout's
Text Placement rules. Style changes appearance, not meaning or wording.
{{end}}
## LAYOUT GUIDELINES
{{if .LayoutGuidance}}{{.LayoutGuidance}}{{else}}Choose a clear reading path suited to the user prompt.{{end}}

## STYLE GUIDELINES
{{if .StyleGuidance}}{{.StyleGuidance}}{{else}}Use a consistent visual treatment suited to the subject.{{end}}`))

func CompileQuickPrompt(in Input, selection layouts.Selection, aspect string) (string, error) {
	in = NormalizeInput(in)
	if err := ValidateInput(in); err != nil {
		return "", err
	}
	if !selection.Valid() {
		return "", ErrInvalidPromptDesign
	}
	if aspect == "" {
		aspect = "provider default"
	}
	language := requestedLanguage(in)
	if language == "" {
		language = "Follow the user's request, otherwise match the prompt language"
	}
	mode := "standard"
	if noText.MatchString(in.Prompt) {
		mode = "none"
	}
	var out bytes.Buffer
	err := quickBase.Execute(&out, struct {
		promptTemplateData
		SourceOnly bool
	}{promptTemplateData{
		Layout: selection.LayoutID, Variant: selection.VariantID, Style: selection.StyleID,
		AspectRatio: aspect, Language: language, TextMode: mode, Content: in.Prompt,
		LayoutGuidance: selection.LayoutGuidance(), StyleGuidance: selection.StyleGuidance(),
	}, in.SourceOnly})
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out.String()), nil
}
