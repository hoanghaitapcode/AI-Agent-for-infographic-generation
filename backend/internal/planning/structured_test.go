package planning

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func structuredInput() OutlineInput {
	const topic = "Real Madrid"
	u := Unit{ID: "u", Priority: "required", Text: topic, Evidence: []Evidence{{SourceID: "src", Quote: topic, End: 11}}}
	return OutlineInput{SourceID: "src", SourceText: topic, Analysis: Analysis{AnalysisContent: AnalysisContent{Topic: topic, Units: []Unit{u}, Evaluation: &Evaluation{Decision: "enrich", MissingAspects: []string{"identity"}}}}}
}
func TestStructuredEnrich(t *testing.T) {
	in := structuredInput()
	c, m, _, err := GenerateOutline(context.Background(), MockOutlineProvider{}, in, nil)
	if err != nil || m.Calls != 1 || len(c.Pages) != 1 || len(c.Pages[0].Sections) != 2 {
		t.Fatal(c, m, err)
	}
	s := c.Pages[0].Sections
	if s[0].TextLabels[0].Origin != "source" || s[1].TextLabels[0].Origin != "ai_enriched" || len(s[1].TextLabels[0].Evidence) != 0 {
		t.Fatal(s)
	}
	in.Analysis.Evaluation.SourceOnly = true
	c, m, _, err = GenerateOutline(context.Background(), MockOutlineProvider{}, in, nil)
	if err != nil || m.Calls != 0 || len(c.Pages[0].Sections) != 1 {
		t.Fatal(c, m, err)
	}
}

func TestStructuredCoverage(t *testing.T) {
	in := structuredInput()
	in.Analysis.ContentInput = &ContentOptions{Overrides: ContentOverrides{TextMode: "none"}}
	c, _, issues, err := GenerateOutline(t.Context(), MockOutlineProvider{}, in, nil)
	if err != nil || len(issues) == 0 || issues[0].Code != "text_mode_conflict" || c.Pages[0].Title != "" {
		t.Fatal(c, issues, err)
	}
	in.Analysis.Evaluation.Decision = "clarify"
	if _, m, _, err := GenerateOutline(t.Context(), MockOutlineProvider{}, in, nil); err == nil || m.Calls != 0 {
		t.Fatal(err, m)
	}
}

func TestStructuredWeightedPlan(t *testing.T) {
	in := structuredInput()
	in.Analysis.ContentInput = &ContentOptions{Locale: "en"}
	in.Analysis.Evaluation.Decision = "proceed"
	in.Analysis.Units = nil
	for i, n := range []int{800, 210, 230, 250} {
		text := strings.Repeat(string(rune('a'+i)), n)
		in.Analysis.Units = append(in.Analysis.Units, Unit{ID: fmt.Sprint(i), Text: text, Priority: "required", Evidence: []Evidence{{SourceID: "src", Quote: text}}})
	}
	c, m, issues, err := GenerateOutline(t.Context(), MockOutlineProvider{}, in, nil)
	if err != nil || m.Calls != 0 || len(issues) != 0 || len(c.Pages) != 2 || len(c.Pages[0].Sections) != 1 || !strings.Contains(c.PagePlan.Reason, "page") {
		t.Fatal(c.PagePlan, issues, err)
	}
}

func TestStructuredFourIdeas(t *testing.T) {
	prompt := "A. B. C. D."
	opts := &ContentOptions{Locale: "vi", OutputLanguage: "vi", Prompt: prompt}
	raw, err := (MockAnalysisProvider{}).Complete(t.Context(), AnalysisRequest{Input: AnalysisInput{SourceID: "s", SourceText: prompt, Content: opts}})
	if err != nil || !strings.Contains(string(raw.Raw), "unit-4") {
		t.Fatal(string(raw.Raw), err)
	}
}

func TestStructuredGeminiQuick(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"candidates":[{"content":{"parts":[{"text":"[{\"aspect\":\"identity\",\"text\":\"White kit\"},{\"aspect\":\"fans\",\"text\":\"Supporters share team traditions\"},{\"aspect\":\"titles\",\"text\":\"15 titles\"}]"}]}}]}`)
	}))
	defer srv.Close()
	provider := &geminiOutlineProvider{baseURL: srv.URL + "/", budget: outlineContextLimit, client: srv.Client()}
	in := structuredInput()
	in.SourceText = "Real Madrid wears a blue kit"
	in.Quick = true
	in.Analysis.Evaluation.MissingAspects = []string{"identity", "fans", "titles"}
	c, m, _, err := GenerateOutline(t.Context(), provider, in, nil)
	if err != nil || m.Calls != 1 || len(c.Pages[0].Sections) != 2 || c.Pages[0].Sections[1].TextLabels[0].Aspect != "fans" {
		t.Fatal(c, m, err)
	}
}
func TestStructuredLegacyRead(t *testing.T) {
	s := OutlineSection{ID: "old", Text: "Legacy", Origin: "user"}
	labels := s.PrintLabels()
	if len(labels) != 1 || labels[0].Text != "Legacy" || labels[0].Origin != "user_edited" || s.Origin != "user" {
		t.Fatal(labels, s)
	}
}

func TestStructuredSourceOnlyKeepsComparison(t *testing.T) {
	in := structuredInput()
	in.SourceText = "A: 14 kg khi khô, so với B: 10 kg."
	ev := Evidence{SourceID: "src", Quote: in.SourceText, End: len([]rune(in.SourceText))}
	in.Analysis.Units = []Unit{{ID: "a", Text: "A nặng hơn", Priority: "required", Evidence: []Evidence{ev}, Facts: []Fact{{ID: "a-kg", Literal: "14 kg", Evidence: ev}}}}
	in.Analysis.Evaluation.SourceOnly = true
	c, _, issues, err := GenerateOutline(t.Context(), MockOutlineProvider{}, in, nil)
	if err != nil || len(issues) != 0 || c.Pages[0].Sections[0].TextLabels[0].Text != in.SourceText {
		t.Fatal(c, issues, err)
	}
}

func TestSparsePreviewPreservesSectionOnce(t *testing.T) {
	old := []OutlinePage{{ID: "first"}, {ID: "second", Title: "Details", Sections: []OutlineSection{{ID: "only"}}}}
	pages := distribute(old, old[1].Sections, 3, "")
	if len(pages) != 3 || len(pages[0].Sections) != 1 || pages[0].Sections[0].ID != "only" ||
		pages[1].Title != "Details" || len(pages[1].Sections) != 0 || len(pages[2].Sections) != 0 || len(old[1].Sections) != 1 {
		t.Fatalf("unexpected redistribution: %+v", pages)
	}
}
