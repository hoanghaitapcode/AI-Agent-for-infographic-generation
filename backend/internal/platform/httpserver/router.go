package httpserver

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"infocraft.local/api/internal/auth"
)

func New() http.Handler {
	router := chi.NewRouter()
	// Cấu hình CORS (Mở cửa cho Frontend)
	router.Use(cors.Handler(cors.Options{
		// Chỉ cho phép đúng anh hàng xóm 3000 này vào nhà
		AllowedOrigins: []string{"http://localhost:3000"},
		// Cho phép các phương thức cơ bản
		AllowedMethods: []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		// Cho phép các loại tiêu đề (Header) thông dụng
		AllowedHeaders: []string{"Accept", "Authorization", "Content-Type", "X-CSRF-Token"},
		// ĐẶC BIỆT QUAN TRỌNG: Cho phép gửi Cookie qua lại giữa 2 nhà
		AllowCredentials: true,
		MaxAge:           300, // Nhớ mặt anh hàng xóm này trong 5 phút để khỏi hỏi lại
	}))

	router.Use(middleware.RequestID, middleware.Logger, middleware.Recoverer)
	router.Use(middleware.Timeout(10 * time.Second))
	router.Get("/api/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok", "service": "infocraft-api"})
	})
	// Register feature routes here as the team implements them.
	router.Post("/api/v1/auth/login", auth.LoginHandler)
	router.Group(func(r chi.Router) {
		r.Use(auth.RequireAuth)
		r.Get("/api/v1/auth/me", auth.MeHandler)
		r.Post("/api/v1/auth/logout", auth.LogoutHandler)
	})

	router.NotFound(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": "not_found", "message": "Endpoint chưa được triển khai"}})
	})
	return router
}
