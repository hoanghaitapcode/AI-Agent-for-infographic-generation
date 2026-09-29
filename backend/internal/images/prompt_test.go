package images_test

import (
	"testing"

	"infocraft.local/api/internal/images"
)

func TestNormalizePrompt(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		expected  string
		expectErr bool
	}{
		{
			name:      "empty prompt",
			input:     "   ",
			expected:  "",
			expectErr: true,
		},
		{
			name:      "simple prompt with extra spaces",
			input:     "  chú   mèo   phi  hành gia  \n  màu nước ",
			expected:  "chú mèo phi hành gia màu nước",
			expectErr: false,
		},
		{
			name:      "prompt with commas and special punctuation",
			input:     "phố cổ Hội An, (đèn lồng:1.5), không người",
			expected:  "phố cổ Hội An, (đèn lồng:1.5), không người",
			expectErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := images.NormalizePrompt(tt.input)
			if tt.expectErr {
				if err == nil {
					t.Errorf("expected error, got nil")
				}
			} else {
				if err != nil {
					t.Errorf("unexpected error: %v", err)
				}
				if got != tt.expected {
					t.Errorf("expected '%s', got '%s'", tt.expected, got)
				}
			}
		})
	}
}
