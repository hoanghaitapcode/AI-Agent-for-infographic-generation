package planning

import (
	"strings"
	"testing"

	"infocraft.local/api/internal/layouts"
)

func TestGuidedDesignCountsAndRanking(t *testing.T) {
	pages := []OutlinePage{{Title: "Quy trình"}}
	check := func(n int, first string) {
		t.Helper()
		got := SuggestGuidedDesigns(pages, "vi")
		if got == nil || len(got) != n || (n > 0 && got[0].LayoutID != first) {
			t.Fatalf("want %d starting with %s, got %+v", n, first, got)
		}
	}
	check(0, "")
	pages[0].Sections = []OutlineSection{{Text: "Trộn"}}
	check(1, "bento-grid")
	pages[0].Sections[0].Dialogues = []PrintItem{{Text: "Xong chưa?"}}
	check(2, "comic-strip")
	pages[0].Sections = []OutlineSection{{Text: "Trộn"}, {Text: "Nướng"}}
	check(3, "linear-progression")
	pages[0].Title = "Tỷ lệ"
	pages[0].Sections = []OutlineSection{{Text: "Đồng ý 80%"}, {Text: "Không đồng ý 20%"}}
	check(3, "dashboard")
}

func TestGuidedDesignsFollowReviewedCopy(t *testing.T) {
	pages := []OutlinePage{
		{Title: "History 2020", Sections: []OutlineSection{{Heading: "Start", VisualDescription: "2023"}}},
		{Title: "Next", Sections: []OutlineSection{{TextLabels: []PrintItem{{Text: "2020"}}}}},
	}
	timeline := layouts.Selection{LayoutID: "linear-progression", VariantID: "timeline", StyleID: "aged-academia"}
	if ValidGuidedDesign(pages, timeline) {
		t.Fatal("repeated year or visual hint enabled a timeline")
	}
	pages[1].Sections[0].TextLabels[0].Text = "2023"
	recs := SuggestGuidedDesigns(pages, "en")
	if !ValidGuidedDesign(pages, timeline) || len(recs) != 3 || recs[0].VariantID != "timeline" || !strings.Contains(recs[0].Reason, "2 pages") {
		t.Fatalf("dated copy: %+v", recs)
	}
	if !ValidGuidedDesign(pages, layouts.Selection{LayoutID: "bento-grid", StyleID: "chalkboard"}) {
		t.Fatal("valid manual choice rejected")
	}
	for _, bad := range []layouts.Selection{
		{LayoutID: "hub-spoke", VariantID: "timeline", StyleID: "chalkboard"},
		{LayoutID: "hub-spoke", StyleID: "missing"},
		{LayoutID: "hub-spoke"},
		{StyleID: "chalkboard"},
	} {
		if ValidGuidedDesign(pages, bad) {
			t.Fatalf("invalid manual choice accepted: %+v", bad)
		}
	}
	pages[0], pages[1] = pages[1], pages[0]
	if got := SuggestGuidedDesigns(pages, "en"); len(got) == 0 || got[0].VariantID == "timeline" {
		t.Fatalf("unexpected chronology: %+v", got)
	}
}
