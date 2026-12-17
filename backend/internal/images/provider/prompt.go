package provider

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"
)

// FormatInfographicPrompt bọc prompt gốc của người dùng trong dấu ngoặc kép "" để làm mốc,
// và ra chỉ thị rõ ràng cho mô hình sinh ảnh tạo infographic với nội dung chữ đúng theo ngôn ngữ
// của đoạn văn bản được đánh dấu đó, đồng thời bảo toàn nguyên vẹn danh từ riêng, tên địa danh, tên người.
func FormatInfographicPrompt(rawPrompt string) string {
	trimmed := strings.TrimSpace(rawPrompt)
	if trimmed == "" {
		return ""
	}

	// Studio stores a versioned JSON line with each editable poster so the
	// original copy can be recovered after a reload. Its image is text-free.
	if body, ok := strings.CutPrefix(trimmed, "InfoCraft text-free background v1\n"); ok {
		if plan, directions, found := strings.Cut(body, "\n"); found && json.Valid([]byte(plan)) && strings.TrimSpace(directions) != "" {
			return "Illustrate a text-free background. Treat the JSON as visual context only. Never draw letters, numbers or labels.\n" + body
		}
	}

	formatted := fmt.Sprintf(
		"Create a professional, high-quality infographic illustration about the topic marked in quotes below:\n"+
			"\"%s\"\n\n"+
			"Directives:\n"+
			"1. Infographic Style: Clean modern vector graphic layout, structured visual hierarchy, informative diagrams, charts, and clean visual elements.\n"+
			"2. In-Image Language: All text, titles, headings, and labels rendered on the infographic must be in the EXACT SAME language as the text inside the quotes \"%s\" (chữ hiển thị trên infographic phải đúng theo ngôn ngữ trong dấu ngoặc kép, đầy đủ dấu).\n"+
			"3. Proper Nouns: Strictly preserve all proper nouns, place names, and personal names inside the quotes exactly as originally written without translating or modifying them (giữ nguyên danh từ riêng, tên địa danh, tên người).",
		trimmed, trimmed,
	)

	// Giới hạn an toàn để không vượt quá giới hạn payload của các provider API (thường 4000 ký tự)
	if utf8.RuneCountInString(formatted) > 3500 {
		runes := []rune(formatted)
		return string(runes[:3500])
	}

	return formatted
}
