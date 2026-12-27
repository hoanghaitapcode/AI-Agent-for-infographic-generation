package images

import (
	"context"
	"infocraft.local/api/internal/designplanner"
	"infocraft.local/api/internal/layouts"
	"infocraft.local/api/internal/promptpipeline"
	"strings"
	"testing"
)

func TestGuidedCopyAcrossDesigns(t *testing.T) {
	s := contentSnapshot{Input: contentInput{Language: "vi"}, Draft: contentDraft{Title: "Báo cáo", Hero: "Bàn làm việc", Sections: []contentSection{{Kind: "process", Heading: "Các bước", Items: []contentItem{{Label: "Kiểm tra", Description: "12 hồ sơ", Quote: "private"}, {Label: "private", Excluded: true}}}}}}
	var first string
	for _, l := range []string{"bento-grid", "hub-spoke", "linear-progression"} {
		for _, style := range []string{"claymation", "corporate-memphis", "hand-drawn-edu"} {
			sel := layouts.Selection{LayoutID: l, StyleID: style}
			d, in := s.planInput("16:9")
			d.Contract = designplanner.Compose(in, sel).Contract(in.Intent)
			text, err := promptpipeline.CompilePrompt(sel, "16:9", d)
			_, labels, ok := strings.Cut(text, "## TEXT LABELS")
			palette := map[string]string{"corporate-memphis": "#162849", "claymation": "#279D99", "hand-drawn-edu": "#183858"}
			if err != nil || !ok || strings.Count(text, "Keep the source meaning intact") != 1 || strings.Contains(text, "private") || strings.Count(text, "12 hồ sơ") != 1 || strings.Count(text, "## VISUAL IDENTITY") != 1 || !strings.Contains(text, palette[style]) || strings.Contains(text, "Minimal text") {
				t.Fatalf("bad prompt for %+v: %v", sel, err)
			}
			if first != "" && first != labels {
				t.Fatal("design changed copy")
			}
			first = labels
			if _, err := promptpipeline.CompilePrompt(layouts.Selection{}, "16:9", d); err == nil {
				t.Fatal("stale contract")
			}
		}
	}
}

func TestStudioDispatch(t *testing.T) {
	s := contentSnapshot{Input: contentInput{Language: "vi"}, Draft: contentDraft{Title: "Kỹ sư", Missing: []string{"secret"}, Sections: []contentSection{{Kind: "list", Items: []contentItem{{Label: "Thiết kế API", Quote: "secret"}, {Label: "secret", Excluded: true}}}}}}
	design, in := s.planInput("16:9")
	if len(in.Groups) != 1 || in.Groups[0].Items != 1 {
		t.Fatal(in)
	}
	p, err := promptpipeline.CompilePrompt(layouts.Selection{}, "16:9", design)
	if err != nil {
		t.Fatal(err)
	}
	req, err := prepareImageRequest(context.Background(), nil, &Job{design: &generationDesign{Version: promptpipeline.CompilerVersion, OwnerID: "owner", Approved: &promptpipeline.PromptDesign{StudioPrompt: p}}})
	if err != nil || !req.Compiled || req.Prompt != p || strings.Contains(p, "secret") || !strings.Contains(p, "Thiết kế API") || !strings.Contains(p, "16:9") {
		t.Fatalf("invalid dispatch %v", err)
	}
}

func TestMetricsExcludeVersions(t *testing.T) {
	for _, s := range []string{"HTML5", "CSS3", "Python 3", "React 19", "Go 1.25"} {
		if hasMetric(s) {
			t.Error(s)
		}
	}
	for _, s := range []string{"35%", "12 hồ sơ", "200 triệu đồng", "$123.50", "3,5 kg"} {
		if !hasMetric(s) {
			t.Error(s)
		}
	}
}

func TestMixedDescriptionsAfterExclusions(t *testing.T) {
	d := contentDraft{Title: "A", Sections: []contentSection{{Kind: "list", Items: []contentItem{
		{Label: "hidden", Excluded: true}, {Label: "one"}, {Label: "two", Description: "context"}, {Label: "three"},
	}}}}
	design, in := (contentSnapshot{Input: contentInput{Language: "vi"}, Draft: d}).planInput("16:9")
	p := designplanner.Compose(in, layouts.Selection{})
	// Artwork wording may evolve without changing label/description associations.
	p.Blocks[0].Presentation = "parallel entries"
	design.Contract = p.Contract(in.Intent)
	prompt, err := promptpipeline.CompilePrompt(p.Selection, "16:9", design)
	if err != nil || !strings.Contains(prompt, "2+3") || strings.Contains(prompt, "hidden") || strings.Count(prompt, "## ") != 8 || strings.Count(prompt, "## TEXT REQUIREMENTS") != 1 || strings.Join(design.StructuredContent.Sections[1].TextLabels, " ") != "one two context three" {
		t.Fatal(p)
	}
}
