package planning

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"infocraft.local/api/internal/promptpipeline"
)

type quickFixture struct {
	calls     int
	decision  string
	additions []addition
}

func (f *quickFixture) GenerateDesignJSON(ctx context.Context, _, raw string) (string, error) {
	f.calls++
	var in promptpipeline.Input
	if err := json.Unmarshal([]byte(raw), &in); err != nil {
		return "", err
	}
	d, err := (promptpipeline.MockAnalyzer{}).Analyze(ctx, in)
	if err != nil {
		return "", err
	}
	e := mockEvaluation(AnalysisInput{Content: &ContentOptions{Prompt: in.Prompt, OutputLanguage: "en"}}, &AnalysisContent{})
	e.Decision = f.decision
	e.Reason = "Which team?"
	e.MissingAspects = []string{"identity", "sport"}
	data, err := json.Marshal(map[string]any{"analysis": d.Analysis, "structuredContent": d.StructuredContent, "recommendations": d.Recommendations,
		"quick": map[string]any{"evaluation": e, "additions": f.additions}})
	return string(data), err
}

func TestQuickSingleTextPreparation(t *testing.T) {
	for _, tc := range []struct {
		decision string
		strict   bool
		want     string
		invalid  bool
	}{
		{"enrich", false, "The team wears white", false},
		{"enrich", true, "", false},
		{"proceed", false, "", false},
		{"clarify", false, "", true},
	} {
		f := &quickFixture{decision: tc.decision, additions: []addition{{"identity", "Won 42 titles"}, {"identity", "The team wears white"}, {"sport", "Football is a team sport"}}}
		analyzer := promptpipeline.NewQuickAnalyzer(f, QuickPolicy{})
		d, err := analyzer.Analyze(t.Context(), promptpipeline.Input{Prompt: "Real Madrid", Locale: "en", SourceOnly: tc.strict})
		if f.calls != 1 || tc.invalid != errors.Is(err, promptpipeline.ErrInvalidInput) || !tc.invalid && err != nil {
			t.Fatalf("%+v: calls %d, %v", tc, f.calls, err)
		}
		if tc.invalid {
			continue
		}
		labels := d.StructuredContent.Sections[0].TextLabels
		if tc.want == "" && len(labels) != 0 || tc.want != "" && (len(labels) != 1 || labels[0] != tc.want) || len(d.Analysis.PreservedFacts) != 0 {
			t.Fatalf("%+v: %+v", tc, d)
		}
	}
}

func TestQuickMockWithoutWorkspace(t *testing.T) {
	analyzer := MockQuickAnalyzer{}
	if _, err := analyzer.Analyze(t.Context(), promptpipeline.Input{Prompt: "Football", Locale: "en"}); !errors.Is(err, promptpipeline.ErrInvalidInput) {
		t.Fatal(err)
	}
	for _, prompt := range []string{"Real Madrid", "Real Madrid. Use only the supplied text."} {
		d, err := analyzer.Analyze(t.Context(), promptpipeline.Input{Prompt: prompt, Locale: "en"})
		if err != nil || (len(d.StructuredContent.Sections[0].TextLabels) == 1) != (prompt == "Real Madrid") {
			t.Fatal(d, err)
		}
	}
}
