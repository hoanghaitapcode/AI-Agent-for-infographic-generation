package promptpipeline

import (
	"strings"
	"testing"
)

func TestFallbackOffersThreeCatalogChoicesWithoutAnalysis(t *testing.T) {
	for _, input := range []string{"narrative", "overview", "statistics", "cycle", "process", "timeline", "comparison", "hierarchy", "Câu chuyện cô bé", "Quy trình đăng ký"} {
		vi := FallbackRecommendations(Input{Prompt: input, Locale: "vi"})
		en := FallbackRecommendations(Input{Prompt: input, Locale: "en"})
		if !validRecommendations(vi) || !validRecommendations(en) || vi[0].Reason == en[0].Reason {
			t.Fatalf("bad localized fallback for %q: %v / %v", input, vi, en)
		}
	}
	if recs := FallbackRecommendations(Input{Prompt: "...", Locale: "vi"}); recs != nil {
		t.Fatal("no subject")
	}
}

func TestRejectBadCatalogReferencesOnCacheReads(t *testing.T) {
	in, d := sampleDesign()
	d.Recommendations = recommend("vi", "process")
	if ValidateDesign(in, d) != nil || d.Recommendations[0].LayoutID != d.Recommendations[1].LayoutID {
		t.Fatal("same layout with distinct styles should be valid")
	}
	for _, bad := range []Recommendation{
		{LayoutID: "not-in-catalog", StyleID: "craft-handmade", Reason: "No such ID"},
		{LayoutID: "linear-progression", VariantID: "pro-con", StyleID: "craft-handmade", Reason: "Wrong variant"},
		{LayoutID: "linear-progression", VariantID: "timeline", StyleID: "unknown", Reason: "Unknown style"},
		{LayoutID: "dashboard", StyleID: "craft-handmade", Reason: strings.Repeat("x", 401)},
		{LayoutID: "dashboard", StyleID: "craft-handmade", Reason: "apiKey: sensitive"},
		d.Recommendations[1],
	} {
		d.Recommendations[0] = bad
		if ValidateDesign(in, d) == nil {
			t.Fatal("invalid recommendation accepted")
		}
	}
}

func TestRecommendationMatchesWholeTerms(t *testing.T) {
	for _, tc := range []struct{ prompt, want string }{
		{"History of Vietnam", "linear-progression"},
		{"The processor in a personal computer", "hub-spoke"},
		{"Recycled paper", "hub-spoke"},
		{"Quy trình: phân loại rác", "linear-progression"},
		{"Bus vs. train", "binary-comparison"},
		{"Thị phần năm 2025: 25%", "dashboard"},
	} {
		got := FallbackRecommendations(Input{Prompt: tc.prompt, Locale: "en"})
		if !validRecommendations(got) || got[0].LayoutID != tc.want {
			t.Fatalf("misclassified %q: %v", tc.prompt, got)
		}
	}
}
