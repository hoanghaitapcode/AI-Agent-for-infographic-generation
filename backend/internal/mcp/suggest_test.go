package mcp

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/platform/identity"
)

func TestSuggestRequiresOutputBeforeLayout(t *testing.T) {
	ctx := identity.WithUserID(context.Background(), pgtype.UUID{Bytes: [16]byte{1}, Valid: true})
	plannerCalls := 0
	s := service{integrations: Integrations{PlanJSON: func(context.Context, string, string) (string, error) {
		plannerCalls++
		return "", nil
	}}}
	input := suggestInput{Prompt: "Tạo ảnh về chuyện Cô bé quàng khăn đỏ"}
	_, pending, err := s.suggest(ctx, nil, input)
	if err != nil || pending.Question == "" || len(pending.Outputs) != 2 || len(pending.Layouts) != 0 || pending.RecommendedLayout != "" || plannerCalls != 0 {
		t.Fatalf("output selection: %+v, planner calls %d, error %v", pending, plannerCalls, err)
	}
	input.Title, input.Content = "Câu chuyện", []string{"Mở đầu", "Kết thúc"}
	input.Output = "png"
	for _, quote := range []string{"", "tạo ảnh", "Canvas Editor", "PNG hoặc Canvas Editor"} {
		input.UserOutputChoice = quote
		_, pending, err := s.suggest(ctx, nil, input)
		if err != nil || pending.Question == "" || pending.Output != "" || len(pending.Layouts) != 0 || plannerCalls != 0 {
			t.Fatalf("unconfirmed PNG (%q): %+v, calls %d, err %v", quote, pending, plannerCalls, err)
		}
	}
	input.Output, input.UserOutputChoice = "editor", "2"
	_, editor, err := s.suggest(ctx, nil, input)
	if err != nil || editor.Output != "editor" || len(editor.Layouts) != 2 || len(editor.AvailableLayouts) != 0 {
		t.Fatalf("editor suggestions: %+v, error %v", editor, err)
	}
	input.Output, input.UserOutputChoice = "png", "xuất PNG"
	_, png, err := s.suggest(ctx, nil, input)
	if err != nil || png.Output != "png" || len(png.AvailableLayouts) <= 2 || png.RecommendedLayout == "" {
		t.Fatalf("PNG suggestions: %+v, error %v", png, err)
	}
}
