package promptpipeline

import (
	"context"
	"errors"
)

// MockAnalyzer is selected explicitly by the local mock configuration. It is
// not a fallback for the live provider. Keep the entire brief in a single
// section so fixtures exercise the same validation, cache and compiler paths.
type MockAnalyzer struct{}

func (MockAnalyzer) Analyze(ctx context.Context, in Input) (Design, error) {
	if err := ValidateInput(in); err != nil {
		return Design{}, err
	}
	if err := ctx.Err(); err != nil {
		return Design{}, errors.Join(ErrAnalysisUnavailable, err)
	}
	lang := requestedLanguage(in)
	if lang == "" {
		lang = in.Locale
	}
	title, heading := "Overview", "Content"
	if lang == "vi" {
		title, heading = "Tổng quan", "Nội dung"
	}
	mode := textModeStandard
	if noText.MatchString(in.Prompt) {
		mode, title, heading = textModeNone, "", ""
	}
	facts := []string{}
	seen := map[string]bool{}
	for _, n := range number.FindAllString(in.Prompt, -1) {
		if !seen[n] {
			facts = append(facts, n)
			seen[n] = true
		}
	}
	d := Design{
		Analysis: Analysis{
			Topic: "Mock overview", ContentType: "overview", Complexity: "low", Audience: "General audience",
			SourceLanguage: in.Locale, OutputLanguage: lang,
			LearningObjectives: []string{"Identify the main idea in the source."}, PreservedFacts: facts,
		},
		StructuredContent: StructuredContent{
			Title: title, Language: lang, TextMode: mode,
			Sections: []Section{{
				ID: "source", Heading: heading, Content: in.Prompt, VisualDescription: "Illustrate the supplied topic.",
				TextLabels: []string{}, Dialogues: []string{}, PreservedFacts: facts,
			}},
		},
		Recommendations:         FallbackRecommendations(in),
		RecommendationsFallback: true,
	}
	if err := ValidateDesign(in, d); err != nil {
		return Design{}, err
	}
	return d, nil
}
