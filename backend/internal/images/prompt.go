package images

import (
	"errors"
	"strings"
	"unicode"
)

var (
	ErrEmptyPrompt = errors.New("prompt cannot be empty")
)

// NormalizePrompt chuẩn hóa prompt trước khi gửi sang provider sinh ảnh.
// Loại bỏ khoảng trắng thừa, ký tự điều khiển không in được, và đảm bảo UTF-8 sạch.
func NormalizePrompt(prompt string) (string, error) {
	// Trim khoảng trắng đầu cuối
	trimmed := strings.TrimSpace(prompt)
	if trimmed == "" {
		return "", ErrEmptyPrompt
	}

	// Chuẩn hóa khoảng trắng: thay các dãy space/newline/tab liên tiếp thành 1 dấu cách
	var sb strings.Builder
	sb.Grow(len(trimmed))

	inSpace := false
	for _, r := range trimmed {
		// Bỏ các ký tự điều khiển ngoại trừ khoảng trắng tiêu chuẩn
		if unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t' {
			continue
		}

		if unicode.IsSpace(r) {
			if !inSpace {
				sb.WriteRune(' ')
				inSpace = true
			}
		} else {
			sb.WriteRune(r)
			inSpace = false
		}
	}

	result := strings.TrimSpace(sb.String())
	if result == "" {
		return "", ErrEmptyPrompt
	}

	// Giới hạn độ dài tối đa an toàn (ví dụ 4000 ký tự)
	if len([]rune(result)) > 4000 {
		runes := []rune(result)
		result = string(runes[:4000])
	}

	return result, nil
}
