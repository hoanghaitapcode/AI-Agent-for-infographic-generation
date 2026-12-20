package planning

import (
	"strings"
	"testing"

	"infocraft.local/api/internal/layouts"
)

func guidedCopyFixture() ApprovedOutline {
	return ApprovedOutline{Status: "approved", StructuredMetadata: StructuredMetadata{
		SchemaVersion: structuredVersion, Brief: &briefContent{ContentLanguage: "en"}, PagePlan: &PagePlan{Count: 2, Mode: "standard", Budget: 900, Reason: "private reason"},
		SourceItems: []PrintItem{{Text: "deleted suggestion"}},
	}, Pages: []OutlinePage{
		{ID: "_page-1", Title: "Real Madrid", Sections: []OutlineSection{{ID: "a", Heading: "Home", TextLabels: []PrintItem{{Text: "Santiago  Bernabéu"}, {Text: "Madrid"}}, Dialogues: []PrintItem{{Text: "Welcome!"}}, PreservedFactIDs: []string{"removed fact"}, VisualDescription: "draw stadium"}}},
		{ID: "-page-2", Title: "Next page", Sections: []OutlineSection{{ID: "b", TextLabels: []PrintItem{{Text: "Final line"}}}}},
	}}
}

func TestGuidedReviewedCopyAcrossStyles(t *testing.T) {
	var placement string
	for _, style := range []string{"", "craft-handmade"} {
		pages, err := CompileGuidedPrompts(guidedCopyFixture(), layouts.Selection{LayoutID: "bento-grid", StyleID: style}, "1:1")
		if err != nil {
			t.Fatal(err)
		}
		if len(pages) != 2 || pages[0].PageID != "_page-1" || pages[1].PageID != "-page-2" {
			t.Fatal("changed page identity or order")
		}
		p := pages[0].DesignSnapshot.FrozenPrompt
		_, labels, _ := strings.Cut(p, "## TEXT LABELS\n")
		if labels != `{"title":"Real Madrid","sections":[{"id":"a","heading":"Home","textLabels":["Santiago  Bernabéu","Madrid"],"dialogues":["Welcome!"]}]}` {
			t.Fatalf("unexpected reviewed copy %s", labels)
		}
		for _, s := range []string{"Canvas: 1:1", "Language: en", "Text mode: standard", "Text Placement:", "draw stadium"} {
			if !strings.Contains(p, s) {
				t.Fatal(s)
			}
		}
		for _, s := range []string{"private reason", "removed fact", "deleted suggestion", "Final line"} {
			if strings.Contains(p, s) {
				t.Fatal(s)
			}
		}
		if strings.Contains(p, "Style: craft-handmade") != (style != "") {
			t.Fatal("wrong style")
		}
		_, body, _ := strings.Cut(p, "## LAYOUT GUIDELINES")
		part, _, _ := strings.Cut(body, "## STYLE GUIDELINES")
		if placement != "" && part != placement {
			t.Fatal("layout changed with style")
		}
		placement = part
	}
}

func TestGuidedRejectsOverBudgetPageBeforeReturningAnyPrompts(t *testing.T) {
	for _, overflow := range []string{"copy", "provider"} {
		o := guidedCopyFixture()
		s := &o.Pages[1].Sections[0]
		if overflow == "copy" {
			s.TextLabels[0].Text = strings.Repeat("文", 901)
		} else {
			s.VisualDescription = strings.Repeat("x", 32001)
		}
		got, err := CompileGuidedPrompts(o, layouts.Selection{LayoutID: "bento-grid"}, "1:1")
		failure, ok := err.(*requestError)
		if got != nil || !ok || failure.Code != "prompt_budget_exceeded" || failure.details["pageId"] != "-page-2" {
			t.Fatalf("%s overflow was not rejected: %v", overflow, err)
		}
	}
}
