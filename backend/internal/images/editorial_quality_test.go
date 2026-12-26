package images

import (
	"strings"
	"testing"
)

func TestEditorialContract(t *testing.T) {
	for _, phrase := range []string{"degree", "workplaces", "cycle", "components", "one comparison group per shared criterion", "same named alternatives in the same order", "unit", "sourceOnly"} {
		if !strings.Contains((contentInput{}).editorialSystem(), phrase) {
			t.Error(phrase)
		}
	}
	for _, detail := range []string{"brief", "standard", "detailed"} {
		in := contentInput{Source: "15% của 80 hồ sơ", SourceOnly: true, Language: "vi", Detail: detail}
		d := mockContent(in)
		if !d.valid(in, true) {
			t.Fatal("sparse source rejected")
		}
		d.Sections[0].Items[0].Label = "51%"
		if d.valid(in, true) {
			t.Fatal("changed percentage")
		}
	}
}

func TestDepthRangeIsGuidance(t *testing.T) {
	for _, tc := range []struct {
		in   contentInput
		want copyRange
	}{
		{contentInput{Detail: "standard", Aspect: "16:9"}, copyRange{520, 780}},
		{contentInput{Detail: "brief"}, copyRange{0, 420}},
		{contentInput{Detail: "detailed"}, copyRange{680, 1020}},
		{contentInput{Detail: "standard", Aspect: "9:16"}, copyRange{468, 702}},
		{contentInput{Prompt: "Giữ chữ ngắn gọn."}, copyRange{0, 420}},
		{contentInput{Source: "Only a title", SourceOnly: true}, copyRange{0, 780}},
	} {
		if got := tc.in.suggestedCopy(); got != tc.want {
			t.Error(tc, got)
		}
	}
	if strings.Contains(editorialInstructions, "Aim below") || strings.Contains(editorialInstructions, "2–3 compact items") {
		t.Fatal("old limits still active")
	}
	in := contentInput{Language: "vi", Detail: "brief", Prompt: "Test"}
	draft := mockContent(in)
	draft.Sections[0].Items = []contentItem{{Origin: "ai", Label: "A", Description: strings.Repeat("a", 250)}, {Origin: "ai", Label: "B", Description: strings.Repeat("b", 250)}}
	if !draft.valid(in, true) {
		t.Fatal("copy outside suggested range rejected")
	}
}

func TestDepthGuidanceRespectsModeAndEvidence(t *testing.T) {
	for _, in := range []contentInput{{Prompt: "Engineer", Detail: "brief"}, {Prompt: "Ngắn gọn"}, {Source: "Text", SourceOnly: true}, {Source: "Text"}} {
		if in.Source != "" && in.pageBudget() != "" || in.Source == "" && !strings.Contains(in.pageBudget(), "420") {
			t.Fatal(in, in.pageBudget())
		}
		if strings.Contains(in.editorialSystem(), "4–7 words") {
			t.Fatal(in)
		}
	}
	in := contentInput{Detail: "standard", Aspect: "16:9"}
	if !strings.Contains(in.editorialSystem(), "520–780") {
		t.Fatal("missing soft range")
	}
}

func TestSingleEditorialPolicy(t *testing.T) {
	for _, q := range []string{"Explain the water cycle", "How do the components interact?", "Lộ trình học AI trong 6 tháng", "So sánh hai công nghệ A và B"} {
		in := contentInput{Prompt: q, Language: "vi", Detail: "standard"}
		system := in.editorialSystem()
		for _, term := range []string{"cause and effect", "actor", "deliverable", "criterion", "sender and recipient"} {
			if !strings.Contains(system, term) {
				t.Errorf("%s missing %s", q, term)
			}
		}
		if strings.Count(system, "Evidence for quantities") != 1 || strings.Contains(system, "recommendations") {
			t.Fatal("expected shared evidence rules without design choices")
		}
		if strings.Contains(system, "Layout catalog") {
			t.Fatal("catalog leaked")
		}
	}
}
