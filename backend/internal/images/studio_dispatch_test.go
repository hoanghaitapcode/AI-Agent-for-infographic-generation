package images

import (
	"context"
	"infocraft.local/api/internal/layouts"
	"infocraft.local/api/internal/promptpipeline"
	"strings"
	"testing"
)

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
