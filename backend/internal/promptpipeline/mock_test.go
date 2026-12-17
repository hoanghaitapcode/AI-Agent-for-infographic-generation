package promptpipeline

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"infocraft.local/api/internal/layouts"
)

func TestMockAnalyzerKeepsOriginalContentAndContract(t *testing.T) {
	for _, tc := range []struct {
		in         Input
		lang, mode string
		facts      []string
	}{
		{Input{Prompt: "Năm 2025, có 120 hộ và 120 thùng. Tăng 1,5%.", Locale: "vi"}, "vi", "standard", []string{"2025", "120", "1,5%"}},
		{Input{Prompt: strings.Repeat("ớ", layouts.MaxPromptChars), Locale: "vi"}, "vi", "standard", []string{}},
		{Input{Prompt: "Water cycle. No text.", Locale: "en"}, "en", "none", []string{}},
		{Input{Prompt: "Tái chế. Viết bằng tiếng Anh.", Locale: "vi"}, "en", "standard", []string{}},
		{Input{Prompt: "Recycling. Write in English.", Locale: "en", OutputLanguage: "vi"}, "vi", "standard", []string{}},
	} {
		d, err := (MockAnalyzer{}).Analyze(context.Background(), tc.in)
		if err != nil || ValidateDesign(tc.in, d) != nil {
			t.Fatalf("invalid mock: %v", err)
		}
		c := d.StructuredContent
		if !d.RecommendationsFallback || c.Language != tc.lang || c.TextMode != tc.mode || c.Sections[0].Content != tc.in.Prompt ||
			!reflect.DeepEqual(d.Analysis.PreservedFacts, tc.facts) {
			t.Fatal("mock changed source, numbers or explicit language/text instructions")
		}
	}
}

func TestMockAnalyzerRejectsCanceledOrInvalidRequests(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := (MockAnalyzer{}).Analyze(ctx, Input{Locale: "vi", Prompt: "Thể thao"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled: %v", err)
	}
	if _, err := (MockAnalyzer{}).Analyze(context.Background(), Input{Locale: "en", Prompt: "..."}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid: %v", err)
	}
}
