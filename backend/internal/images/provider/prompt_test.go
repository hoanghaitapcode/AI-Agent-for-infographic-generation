package provider_test

import (
	"strings"
	"testing"

	"infocraft.local/api/internal/images/provider"
)

func TestFormatInfographicPrompt_Empty(t *testing.T) {
	if res := provider.FormatInfographicPrompt(""); res != "" {
		t.Fatalf("expected empty, got %q", res)
	}
	if res := provider.FormatInfographicPrompt("   "); res != "" {
		t.Fatalf("expected empty, got %q", res)
	}
}

func TestFormatInfographicPrompt_FrenchWithAccents(t *testing.T) {
	raw := "Le vélo électrique à Paris pour la santé et l'énergie"
	formatted := provider.FormatInfographicPrompt(raw)

	// Original prompt must be wrapped in quotes
	expectedQuoted := "\"" + raw + "\""
	if !strings.Contains(formatted, expectedQuoted) {
		t.Errorf("expected prompt to be quoted %s, got: %s", expectedQuoted, formatted)
	}
	// Must instruct to match language inside the quotes
	if !strings.Contains(formatted, "language as the text inside the quotes") {
		t.Errorf("expected directive to match language of the quoted text, got: %s", formatted)
	}
	// Must instruct to preserve proper nouns
	if !strings.Contains(formatted, "proper nouns") {
		t.Errorf("expected proper nouns directive, got: %s", formatted)
	}
}

func TestFormatInfographicPrompt_Vietnamese(t *testing.T) {
	raw := "Quy trình xử lý rác thải sinh hoạt tại Hà Nội do GS Trần Văn B nghiên cứu"
	formatted := provider.FormatInfographicPrompt(raw)

	expectedQuoted := "\"" + raw + "\""
	if !strings.Contains(formatted, expectedQuoted) {
		t.Errorf("expected prompt to be quoted %s, got: %s", expectedQuoted, formatted)
	}
	if !strings.Contains(formatted, "language as the text inside the quotes") {
		t.Errorf("expected directive to match language of the quoted text, got: %s", formatted)
	}
	if !strings.Contains(formatted, "proper nouns") {
		t.Errorf("expected proper nouns directive, got: %s", formatted)
	}
}

func TestFormatInfographicPrompt_English(t *testing.T) {
	raw := "Renewable energy adoption in Tokyo by Apple and Tesla"
	formatted := provider.FormatInfographicPrompt(raw)

	expectedQuoted := "\"" + raw + "\""
	if !strings.Contains(formatted, expectedQuoted) {
		t.Errorf("expected prompt to be quoted %s, got: %s", expectedQuoted, formatted)
	}
	if !strings.Contains(formatted, "language as the text inside the quotes") {
		t.Errorf("expected directive to match language of the quoted text, got: %s", formatted)
	}
	if !strings.Contains(formatted, "proper nouns") {
		t.Errorf("expected proper nouns directive, got: %s", formatted)
	}
}
