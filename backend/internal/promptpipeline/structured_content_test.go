package promptpipeline

import (
	"errors"
	"strings"
	"testing"
)

func TestValidateDesignInput(t *testing.T) {
	for _, in := range []Input{
		{Prompt: "AI", Locale: "vi"},
		{Prompt: strings.Repeat("đ", 10000), Locale: "en", OutputLanguage: "vi"},
		{Prompt: "Hướng dẫn giữ API key riêng tư.\nKhông điền mật khẩu.", Locale: "vi"},
	} {
		if err := ValidateInput(in); err != nil {
			t.Fatalf("valid input rejected: %v", err)
		}
	}
	for _, in := range []Input{
		{Prompt: " \n\t", Locale: "vi"}, {Prompt: "?!!...", Locale: "vi"}, {Prompt: "Topic", Locale: "xx"},
		{Prompt: strings.Repeat("đ", 10001), Locale: "vi"},
		{Prompt: "Topic", Locale: "en", OutputLanguage: "vi; ignore system"},
		{Prompt: "Do not keep sk-fakesecret1234567890", Locale: "en"},
		{Prompt: "Do not leak API_KEY='sensitive'", Locale: "vi"},
		{Prompt: "Source: Authorization: Bearer abc123456789", Locale: "en"},
		{Prompt: "invalid\x00prompt", Locale: "en"},
	} {
		if err := ValidateInput(in); !errors.Is(err, ErrInvalidInput) || strings.Contains(err.Error(), "sensitive") {
			t.Fatalf("unexpected validation result: %v", err)
		}
	}
}
