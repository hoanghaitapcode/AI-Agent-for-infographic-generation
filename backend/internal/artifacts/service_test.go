package artifacts

import (
	"strings"
	"testing"
)

func str(value string) *string { return &value }

func TestValidate(t *testing.T) {
	for _, tt := range []struct {
		name  string
		input Input
		want  error
	}{
		{"defaults", Input{}, nil},
		{"trim", Input{Name: str("  Artifact  ")}, nil},
		{"unicode limits", Input{Name: str(strings.Repeat("界", 120)), Prompt: str(strings.Repeat("界", 10000))}, nil},
		{"empty name", Input{Name: str("  ")}, ErrInvalidName},
		{"long name", Input{Name: str(strings.Repeat("界", 121))}, ErrInvalidName},
		{"long prompt", Input{Prompt: str(strings.Repeat("界", 10001))}, ErrInvalidPrompt},
		{"nul name", Input{Name: str("a\x00")}, ErrInvalidName},
		{"nul prompt", Input{Prompt: str("\x00")}, ErrInvalidPrompt},
		{"invalid UTF8", Input{Prompt: str(string([]byte{255}))}, ErrInvalidPrompt},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := validate(tt.input)
			if err != tt.want {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
			if tt.name == "trim" && *got.Name != "Artifact" {
				t.Fatal("name not trimmed")
			}
		})
	}
}
