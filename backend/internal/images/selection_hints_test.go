package images

import (
	"infocraft.local/api/internal/designplanner"
	"infocraft.local/api/internal/layouts"
	"strings"
	"testing"
)

func TestSelectionHints(t *testing.T) {
	if strings.Count(selectionHints, " | Best For: ") != len(layouts.Options())+len(layouts.Styles()) || !strings.Contains(selectionHints, "KPI") || strings.Contains(selectionHints, "## Text Placement") {
		t.Fatal("catalog hints")
	}
	a := designplanner.Candidate{ID: "bento-grid", Reason: "PRIVATE"}
	d := contentDraft{Title: "One", LayoutCandidates: filterCandidates([]designplanner.Candidate{a, a, {ID: "bad"}}, layoutIDs)}
	next := d
	next.LayoutCandidates = []designplanner.Candidate{{ID: "dashboard"}}
	if got := d.reviewed(next); len(got.LayoutCandidates) != 1 || got.LayoutCandidates[0] != a {
		t.Fatal(got)
	}
	next.Title = "Two"
	if len(d.reviewed(next).LayoutCandidates) != 0 {
		t.Fatal("stale")
	}
	design, in := (contentSnapshot{Draft: d}).planInput("16:9")
	if len(in.LayoutCandidates) != 1 || strings.Contains(design.DesignContext, "PRIVATE") {
		t.Fatal("advice leaked")
	}
}

func TestExplicitGroups(t *testing.T) {
	for _, tc := range []struct {
		prompt string
		source bool
		want   any
	}{
		{"Chia thành đúng 5 nhóm riêng biệt", false, 5}, {"Exactly 3 sections.", false, 3}, {"đúng 5 nhóm", true, nil}, {"exactly 3 steps", false, nil},
	} {
		s := editorialSchema(contentInput{Prompt: tc.prompt, SourceOnly: tc.source})["properties"].(map[string]any)["sections"].(map[string]any)
		if s["minItems"] != tc.want || s["maxItems"] != tc.want {
			t.Fatal(tc)
		}
	}
}

func TestReviewDiscardsStaleFlow(t *testing.T) {
	s := contentSection{Heading: "old", Kind: "list", Relationship: "ordered"}
	d := contentDraft{Intent: &designplanner.Intent{Structure: "sequence"}, Sections: []contentSection{s}}
	next := d
	next.Sections = []contentSection{s}
	next.Sections[0].Heading = "new"
	next.Sections[0].Relationship = "cycle"
	got := d.reviewed(next)
	if got.Intent != nil || got.Sections[0].Relationship != "" {
		t.Fatal("retained unverified order")
	}
}

func TestOpenBriefAllowsModelToChooseScope(t *testing.T) {
	for _, q := range []string{"Software Engineer", "Ngành Công nghệ thông tin", "Lộ trình học AI trong 6 tháng", "Graphic Designer", "Lộ trình học AI 4 tuần 2 dự án", "Kỹ sư phần mềm làm gì"} {
		schema := editorialSchema(contentInput{Prompt: q})["properties"].(map[string]any)
		groups := schema["sections"].(map[string]any)
		if groups["minItems"] != nil || groups["maxItems"] != nil {
			t.Error("forced group count", q)
		}
		intent := schema["designIntent"].(map[string]any)["properties"].(map[string]any)
		if len(intent["structure"].(map[string]any)["enum"].([]string)) < 2 {
			t.Error("forced intent", q)
		}
	}
}

func TestDepthUsesFlexibleItemsAndAllowsExplanations(t *testing.T) {
	type schema = map[string]any
	for _, prompt := range []string{"Software Engineer", "Ngành Công nghệ thông tin", "Lộ trình học AI 6 tháng", "So sánh A và B", "Chia đúng 5 nhóm, hai ý hành động và kết quả ngắn gọn"} {
		for _, detail := range []string{"brief", "standard", "detailed"} {
			sections := editorialSchema(contentInput{Prompt: prompt, Detail: detail})["properties"].(schema)["sections"].(schema)
			items := sections["items"].(schema)["properties"].(schema)["items"].(schema)
			for _, required := range items["items"].(schema)["required"].([]string) {
				if required == "description" {
					t.Fatal("standalone items must be expressible without a description field")
				}
			}
			desc := items["items"].(schema)["properties"].(schema)["description"].(schema)
			if desc["enum"] != nil || desc["type"] != "string" {
				t.Fatal("forced description", prompt, detail)
			}
			if strings.Contains(prompt, "hai ý") {
				if items["minItems"] != 2 || items["maxItems"] != 2 {
					t.Fatal("lost requested count")
				}
			} else if items["maxItems"] != nil || items["minItems"] != nil {
				t.Fatal("implicit quota", prompt, detail)
			}
		}
	}
}
