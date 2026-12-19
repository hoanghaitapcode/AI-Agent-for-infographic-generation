package promptpipeline

import (
	"context"
	"encoding/json"
	"errors"
	"infocraft.local/api/internal/layouts"
	"strings"
	"testing"
)

func TestQuickRawPromptContract(t *testing.T) {
	for _, text := range []string{"Bóng đá", "Real Madrid", "Hãy làm 3 bước.\nGiữ {{.Style}} và 12,5% bằng tiếng Việt", "Không chữ", strings.Repeat("đ", 10000)} {
		p, err := CompileQuickPrompt(Input{Locale: "vi", Prompt: text}, layouts.Selection{}, "9:16")
		if err != nil || strings.Count(p, text) != 1 || !strings.Contains(p, "Canvas: 9:16") || strings.Contains(p, "## STRUCTURED CONTENT") {
			t.Fatalf("raw prompt of %d bytes: %v", len(text), err)
		}
		if text == "Không chữ" && !strings.Contains(p, "No visible words") {
			t.Error("lost no-text intent")
		}
	}
	for _, bad := range []string{"", "12345", "password=abcd", strings.Repeat("đ", 10001)} {
		if _, err := CompileQuickPrompt(Input{Prompt: bad}, layouts.Selection{}, ""); err == nil {
			t.Error("invalid input accepted")
		}
	}
	if _, err := CompileQuickPrompt(Input{Prompt: "Demo"}, layouts.Selection{LayoutID: "bento-grid", VariantID: "timeline"}, ""); err == nil {
		t.Error("invalid combination")
	}
}

func TestQuickSuggestionOnly(t *testing.T) {
	in := Input{Locale: "vi", Prompt: "Câu lạc bộ Real Madrid"}
	calls := 0
	bad := false
	provider := designTextFunc(func(_ context.Context, system, input string) (string, error) {
		calls++
		if strings.Contains(system, "structuredContent") || strings.Contains(system, "preservedFacts") || !strings.Contains(input, in.Prompt) {
			t.Fatal("unexpected content contract")
		}
		if bad {
			return `{"recommendations":[]}`, nil
		}
		raw, err := json.Marshal(map[string]any{"recommendations": FallbackRecommendations(in)})
		return string(raw), err
	})
	cache := NewDesignCache(nil, NewSuggestionAnalyzer(provider))
	result, err := cache.Resolve(t.Context(), DesignScope{}, in)
	if err != nil || len(result.Design.Recommendations) != 3 || calls != 1 || result.Design.Analysis.Topic != "" || len(result.Design.StructuredContent.Sections) != 0 {
		t.Fatalf("unexpected suggestion result %v", err)
	}
	bad = true
	if _, err := cache.Resolve(t.Context(), DesignScope{}, in); !errors.Is(err, ErrInvalidDesign) {
		t.Fatal("expected invalid suggestions")
	}
	if _, err := CompileQuickPrompt(in, layouts.Selection{}, "1:1"); err != nil || calls != 2 {
		t.Fatal("invalid suggestions blocked generation")
	}
}
