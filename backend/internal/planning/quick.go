package planning

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"strings"

	"infocraft.local/api/internal/promptpipeline"
)

// QuickPolicy uses the same response as Design Suggestions, without loading
// a Planning workspace or requiring a second provider call.
type QuickPolicy struct{}

func (QuickPolicy) Instruction() string {
	return `
For Quick add one root key "quick" with keys evaluation and additions.
Keep structuredContent grounded only in the supplied prompt. Put all new ideas
exclusively in quick.additions. Do not include them as facts or evidence.
` + evaluationFields + `
Use additions: [] unless enriching. For enrich supply one low-risk timeless
educational idea, never advice, personal claims, numbers, quotes or current events.
Format additions as [{"aspect":"exact entry from missingAspects","text":"short printable sentence"}].
`
}

func (QuickPolicy) Prepare(in promptpipeline.Input, d *promptpipeline.Design, raw json.RawMessage) error {
	var quick struct {
		Evaluation *Evaluation     `json:"evaluation"`
		Additions  json.RawMessage `json:"additions"`
	}
	if jsonv2.Unmarshal(raw, &quick, jsonv2.RejectUnknownMembers(true)) != nil {
		return promptpipeline.ErrInvalidDesign
	}
	return applyQuick(in, d, quick.Evaluation, quick.Additions)
}

func applyQuick(in promptpipeline.Input, d *promptpipeline.Design, evaluation *Evaluation, additions json.RawMessage) error {
	lang := d.Analysis.OutputLanguage
	if !validLanguage(lang) {
		lang = in.Locale
	}
	options := ContentOptions{Prompt: in.Prompt, Locale: in.Locale, OutputLanguage: lang, SourceOnly: in.SourceOnly}
	content := AnalysisContent{Evaluation: evaluation, Topic: d.Analysis.Topic}
	if !resolveEvaluation(&options, &content) {
		return promptpipeline.ErrInvalidDesign
	}
	e := content.Evaluation
	if e.Decision == "clarify" {
		return promptpipeline.ErrInvalidInput
	}
	c := &d.StructuredContent
	if e.Decision != "enrich" || e.SourceOnly || c.TextMode == "none" {
		return nil
	}
	for _, s := range c.Sections {
		for _, text := range append([]string{s.Heading, s.Content}, s.TextLabels...) {
			content.Units = append(content.Units, Unit{Text: text})
		}
	}
	ideas, issue := readEnrichment(OutlineInput{Quick: true, SourceText: in.Prompt, Analysis: Analysis{AnalysisContent: content}}, additions)
	if issue != "" || len(c.Sections) == 0 {
		return promptpipeline.ErrInvalidDesign
	}
	c.Sections[0].TextLabels = append(c.Sections[0].TextLabels, ideas[0].Text)
	return nil
}

// MockQuickAnalyzer exercises the same policy offline with the literal Studio fixture.
type MockQuickAnalyzer struct{}

func (MockQuickAnalyzer) Analyze(ctx context.Context, in promptpipeline.Input) (promptpipeline.Design, error) {
	d, err := (promptpipeline.MockAnalyzer{}).Analyze(ctx, in)
	if err != nil {
		return promptpipeline.Design{}, err
	}
	var content AnalysisContent
	for _, s := range strings.FieldsFunc(in.Prompt, func(r rune) bool { return strings.ContainsRune(".!?\n", r) }) {
		if strings.TrimSpace(s) != "" {
			content.Units = append(content.Units, Unit{Text: s})
		}
	}
	e := mockEvaluation(AnalysisInput{Content: &ContentOptions{Prompt: in.Prompt, OutputLanguage: d.Analysis.OutputLanguage}}, &content)
	var additions []byte
	if e.Decision == "enrich" {
		additions = mockAdditions(in.Prompt, e.Brief.ContentLanguage, e.MissingAspects[0])
	}
	if err := applyQuick(in, &d, e, additions); err != nil {
		return promptpipeline.Design{}, err
	}
	return d, promptpipeline.ValidateDesign(in, d)
}
