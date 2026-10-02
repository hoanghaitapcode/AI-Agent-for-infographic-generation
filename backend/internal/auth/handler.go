package auth

import (
	"encoding/json"
	"net/http"
)

// LoginRequest represents the JSON payload sent from the Frontend.
type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// LoginHandler handles the POST /api/v1/auth/login API route.
func LoginHandler(w http.ResponseWriter, r *http.Request) {
	// 1. Parse the JSON payload from the incoming request body.
	var req LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON payload", http.StatusBadRequest)
		return
	}

	// 2. Authenticate the user.
	// (Hardcoded temporarily until the Users table is implemented in the DB).
	if req.Email != "test@infocraft.local" || req.Password != "local123" {
		http.Error(w, "Invalid email or password", http.StatusUnauthorized)
		return
	}

	// 3. Request a session instance named "infocraft_session" from the CookieStore.
	session, _ := Store.Get(r, "infocraft_session")

	// 4. Store user identifiers inside the session's internal map.
	session.Values["userID"] = "00000000-0000-0000-0000-000000000001"
	session.Values["email"] = req.Email

	// 5. Encrypt the data, generate a signature, and inject it as a Set-Cookie header.
	if err := session.Save(r, w); err != nil {
		http.Error(w, "Failed to initialize session", http.StatusInternalServerError)
		return
	}

	// 6. Return a successful JSON response to the client.
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": "Login successful",
		"user": map[string]interface{}{
			"id":    "00000000-0000-0000-0000-000000000001",
			"email": req.Email,
		},
	})
}

// MeHandler handles the GET /api/v1/auth/me API route.
func MeHandler(w http.ResponseWriter, r *http.Request) {
	// 1. Lấy cái hộp Cookie từ Trình duyệt gửi lên
	session, _ := Store.Get(r, "infocraft_session")

	// 2. Kiểm tra xem trong hộp có thẻ bài "userID" không?
	userID, ok := session.Values["userID"]
	if !ok {
		// Nếu không có (hoặc hộp rỗng), đuổi về ngay lập tức
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// 3. Nếu có, móc nốt email ra
	email := session.Values["email"]

	// 4. Trả lời bằng JSON báo danh tính người dùng
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"user": map[string]interface{}{
			"id":    userID,
			"email": email,
		},
	})
}

// LogoutHandler handles the POST /api/v1/auth/logout API route.
func LogoutHandler(w http.ResponseWriter, r *http.Request) {
	session, _ := Store.Get(r, "infocraft_session")

	// 1. Chỉnh tuổi thọ của Cookie thành số âm (-1)
	session.Options.MaxAge = -1

	// 2. Lưu lại (Lệnh này sẽ tạo ra thẻ Set-Cookie bắt trình duyệt xóa tem đi)
	if err := session.Save(r, w); err != nil {
		http.Error(w, "Failed to clear session", http.StatusInternalServerError)
		return
	}

	// 3. Báo thành công
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"message": "Logged out successfully",
	})
}
