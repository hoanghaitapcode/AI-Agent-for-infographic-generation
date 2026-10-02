package auth

import (
	"log/slog"
	"net/http"
	"os"

	"github.com/gorilla/sessions"
)

// Store là bộ quản lý Cookie Session toàn cục
var Store *sessions.CookieStore

// InitSession khởi tạo bộ quản lý Cookie với Chìa khóa bí mật
func InitSession() {
	secretKey := os.Getenv("SESSION_SECRET")
	if secretKey == "" {
		slog.Warn("SESSION_SECRET is empty, using a default hardcoded key (UNSAFE for production)")
		// Trong thực tế, Secret Key phải là một chuỗi ngẫu nhiên siêu dài và được bảo mật tuyệt đối.
		secretKey = "super-secret-key-for-infocraft-vi-do-not-use-in-prod"
	}

	// Tạo một CookieStore mới với cái Chìa khóa bí mật đó
	Store = sessions.NewCookieStore([]byte(secretKey))

	// Cấu hình các thuộc tính bảo mật cho Cookie
	Store.Options = &sessions.Options{
		Path:     "/",                  // Cookie này có hiệu lực trên toàn bộ API
		MaxAge:   86400 * 7,            // Hết hạn sau 7 ngày (Tính bằng giây)
		HttpOnly: true,                 // Bảo mật XSS: Javascript ở trình duyệt KHÔNG THỂ đọc được Cookie này
		Secure:   false,                // Đặt = true nếu chạy HTTPS. Ở localhost (HTTP) thì phải để false.
		SameSite: http.SameSiteLaxMode, // Bảo mật CSRF: Tránh bị tấn công giả mạo từ trang web khác
	}

	slog.Info("Session store initialized successfully")
}
