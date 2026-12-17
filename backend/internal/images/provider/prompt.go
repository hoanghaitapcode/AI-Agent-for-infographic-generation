package provider

import (
	"fmt"
	"strings"

	"infocraft.local/api/internal/layouts"
)

// FormatInfographicPrompt bọc prompt gốc của người dùng trong dấu ngoặc kép "" để làm mốc,
// và ra chỉ thị rõ ràng cho mô hình sinh ảnh tạo infographic với nội dung chữ đúng theo ngôn ngữ
// của đoạn văn bản được đánh dấu đó, đồng thời bảo toàn nguyên vẹn danh từ riêng, tên địa danh, tên người.
func FormatInfographicPrompt(rawPrompt string) string {
	return formatGenerationPrompt(rawPrompt, false)
}

func formatGenerationPrompt(rawPrompt string, styled bool) string {
	trimmed := strings.TrimSpace(rawPrompt)
	if trimmed == "" {
		return ""
	}

	// Older adapter callers may still supply a marked poster directly.
	if prompt, ok := (layouts.Selection{}).BackgroundPrompt(trimmed); ok {
		return prompt
	}

	// Quote once so long layouts and style references leave the language
	// instructions intact. Only the default medium yields to an explicit style.
	medium := "Clean modern vector graphic layout, "
	if styled {
		medium = ""
	}
	return fmt.Sprintf(
		"Create a professional, high-quality infographic illustration about the topic marked in quotes below:\n"+
			"\"%s\"\n\n"+
			"Directives:\n"+
			"1. Infographic Style: %sstructured visual hierarchy, informative diagrams, charts, and clean visual elements.\n"+
			"2. In-Image Language: Render titles, headings, labels and captions as directed in the EXACT SAME language as the text inside the quotes. Follow the original source language, not the design instructions. Preserve all accents. Respect explicit requests for no text.\n"+
			"3. Proper Nouns: Strictly preserve all proper nouns, place names, and personal names exactly as originally written without translating or modifying them.",
		trimmed, medium,
	)
}
