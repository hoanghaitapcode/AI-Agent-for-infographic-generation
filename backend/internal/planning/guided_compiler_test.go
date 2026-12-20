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

func TestGuidedHonorsReviewedTextMode(t *testing.T) {
	choice := layouts.Selection{LayoutID: "bento-grid"}
	o := guidedCopyFixture()
	o.Pages = o.Pages[:1]
	o.PagePlan.Count = 1
	o.PagePlan.Mode = "none"
	if _, err := CompileGuidedPrompts(o, choice, "4:5"); err == nil {
		t.Fatal("silently dropped approved text")
	}
	o.Pages[0].Title = ""
	o.Pages[0].Sections = []OutlineSection{{ID: "v", VisualDescription: "draw stadium"}}
	got, err := CompileGuidedPrompts(o, choice, "4:5")
	if err != nil || !strings.HasSuffix(got[0].DesignSnapshot.FrozenPrompt, "## TEXT LABELS\nNone.") || !strings.Contains(got[0].DesignSnapshot.FrozenPrompt, "draw stadium") {
		t.Fatalf("text-free mode: %v", err)
	}
	o.PagePlan.Mode = "minimal"
	o.Brief.ContentLanguage = "vi"
	o.Pages[0].Sections[0].TextLabels = []PrintItem{{Text: "Sân nhà"}}
	got, err = CompileGuidedPrompts(o, choice, "4:5")
	if err != nil || !strings.Contains(got[0].DesignSnapshot.FrozenPrompt, "Language: vi\nText mode: minimal") || !strings.Contains(got[0].DesignSnapshot.FrozenPrompt, "Sân nhà") {
		t.Fatalf("minimal mode: %v", err)
	}
	o.Pages[0].Sections[0].Dialogues = []PrintItem{{Text: "Chào!"}}
	if _, err := CompileGuidedPrompts(o, choice, "4:5"); err == nil {
		t.Fatal("minimal prompt would suppress approved dialogue")
	}
}

func TestGuidedCatalogPreservesReviewedPage(t *testing.T) {
	o := guidedCopyFixture()
	o.Pages = o.Pages[:1]
	o.PagePlan.Count = 1
	for _, layout := range layouts.Options() {
		for _, variant := range append([]layouts.Variant{{}}, layout.Variants...) {
			for _, style := range layouts.Styles() {
				choice := layouts.Selection{LayoutID: layout.ID, VariantID: variant.ID, StyleID: style.ID}
				pages, err := CompileGuidedPrompts(o, choice, "2:3")
				if err != nil {
					t.Fatalf("%+v: %v", choice, err)
				}
				p := pages[0].DesignSnapshot.FrozenPrompt
				for _, part := range []string{"Text Placement:\n", "Layout: " + layout.ID, "Style: " + style.ID, "Santiago  Bernabéu", "Welcome!"} {
					if !strings.Contains(p, part) {
						t.Fatalf("%+v: missing %q", choice, part)
					}
				}
				if variant.ID != "" && !strings.Contains(p, "Variant: "+variant.ID) {
					t.Fatalf("%+v: missing variant", choice)
				}
			}
		}
	}
}
