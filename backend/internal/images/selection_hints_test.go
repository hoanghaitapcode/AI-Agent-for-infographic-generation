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

func TestRoleScope(t *testing.T) {
	for _, tc := range []struct {
		in   contentInput
		role bool
	}{
		{contentInput{Prompt: "  Software  Engineer infographic "}, true},
		{contentInput{Prompt: "Nghề kỹ sư phần mềm"}, true},
		{contentInput{Prompt: "Graphic Designer"}, true},
		{contentInput{Prompt: "Data Analyst", Source: "Only this text"}, false},
		{contentInput{Prompt: "Architect", Detail: "brief"}, false},
		{contentInput{Prompt: "Kỹ sư phần mềm làm gì"}, false},
		{contentInput{Prompt: "Skills for developers"}, false},
		{contentInput{Prompt: "Kỹ sư phần mềm", SourceOnly: true}, false},
		{contentInput{Prompt: "Ngành kỹ thuật phần mềm"}, false},
	} {
		s := editorialSchema(tc.in)["properties"].(map[string]any)["sections"].(map[string]any)
		if (s["minItems"] == 5 && s["maxItems"] == 5) != tc.role {
			t.Error(tc)
		}
	}
}

func TestFocusedOutlinePreservesUserScope(t *testing.T) {
	for _, tc := range []struct {
		in            contentInput
		groups, items int
	}{
		{contentInput{Prompt: "Lộ trình học AI trong 6 tháng cho người đã biết Python"}, 6, 0},
		{contentInput{Prompt: "Lộ trình học AI trong 6 tháng theo 3 giai đoạn"}, 0, 0},
		{contentInput{Prompt: "Lộ trình học AI 4 tuần 2 dự án"}, 0, 0},
		{contentInput{Prompt: "Chia thành đúng 2 phần, 12 ý là hành động và kết quả, ngắn gọn"}, 2, 0},
		{contentInput{Prompt: "Lộ trình học AI 6 tháng, chỉ nói về tuần 1"}, 0, 0},
		{contentInput{Prompt: "Lộ trình học AI 6 tháng", Source: "Chỉ có một mốc"}, 0, 0},
		{contentInput{Prompt: "Chia thành đúng 5 nhóm, hai ý là hành động và kết quả, ngắn gọn"}, 5, 2},
		{contentInput{Prompt: "Chia thành đúng 5 nhóm, hành động và kết quả, ngắn gọn"}, 5, 0},
		{contentInput{Prompt: "Chia thành đúng 5 nhóm", SourceOnly: true}, 0, 0},
	} {
		f := tc.in.focus()
		if f.groups != tc.groups || f.maxItems != tc.items {
			t.Errorf("%s => %+v", tc.in.Prompt, f)
		}
	}
}

func TestEditorialOverviewIntent(t *testing.T) {
	for _, tc := range []struct {
		in      contentInput
		purpose string
	}{
		{contentInput{Prompt: "Software engineer"}, "career_overview"},
		{contentInput{Prompt: "Ngành Công nghệ thông tin"}, "overview"},
		{contentInput{Prompt: "Ngành CNTT có cần toán không"}, ""},
		{contentInput{Prompt: "Software engineer", Source: "One sentence"}, ""},
		{contentInput{Prompt: "Ngành CNTT", SourceOnly: true}, ""},
	} {
		if got := tc.in.overviewType(); got != tc.purpose {
			t.Errorf("%s: %q", tc.in.Prompt, got)
		}
	}
}

func TestDepthUsesFlexibleItemsAndAllowsExplanations(t *testing.T) {
	type schema = map[string]any
	for _, prompt := range []string{"Software Engineer", "Ngành Công nghệ thông tin", "Lộ trình học AI 6 tháng", "So sánh A và B", "Chia đúng 5 nhóm, hai ý hành động và kết quả ngắn gọn"} {
		for _, detail := range []string{"brief", "standard", "detailed"} {
			sections := editorialSchema(contentInput{Prompt: prompt, Detail: detail})["properties"].(schema)["sections"].(schema)
			items := sections["items"].(schema)["properties"].(schema)["items"].(schema)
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
