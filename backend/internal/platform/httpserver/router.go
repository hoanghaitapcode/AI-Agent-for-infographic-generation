package httpserver

import (
	"encoding/json"
	"net/http"
	"os"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/jackc/pgx/v5/pgxpool"
	"infocraft.local/api/internal/auth"
	"infocraft.local/api/internal/editing"
	"infocraft.local/api/internal/images"
	"infocraft.local/api/internal/images/mock"
	"infocraft.local/api/internal/platform/httpapi"
	"infocraft.local/api/internal/platform/textprovider"
	"infocraft.local/api/internal/projects"
	"infocraft.local/api/internal/versions"
)

// authenticate is TV1's verified-account middleware. With nil, feature routes
// remain closed unless a trusted upstream middleware supplies identity context.
func New(pool *pgxpool.Pool, authenticate func(http.Handler) http.Handler) http.Handler {
	return NewWithTextProvider(pool, authenticate, nil)
}

func NewWithTextProvider(pool *pgxpool.Pool, authenticate func(http.Handler) http.Handler, provider textprovider.Provider) http.Handler {
	router := chi.NewRouter()
	allowedOrigins := []string{
		"http://localhost:3000",
		"http://127.0.0.1:3000",
	}
	// Cấu hình CORS (Mở cửa cho Frontend)
	router.Use(cors.Handler(cors.Options{
		AllowedOrigins:   allowedOrigins,
		AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS", "PATCH"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-CSRF-Token", "Origin", "Referer"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	router.Use(middleware.RequestID, middleware.Logger, middleware.Recoverer)
	router.Use(middleware.Timeout(10 * time.Second))
	router.Use(auth.CSRFProtection(allowedOrigins))

	router.Get("/api/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok", "service": "infocraft-api"})
	})

	authService := auth.NewService(pool)
	authHandler := auth.NewHandler(authService)

	// Register auth feature routes
	router.Post("/api/v1/auth/register", authHandler.RegisterHandler)
	router.Post("/api/v1/auth/login", authHandler.LoginHandler)
	router.Group(func(r chi.Router) {
		r.Use(auth.RequireAuth(authService))
		r.Get("/api/v1/auth/me", authHandler.MeHandler)
		r.Post("/api/v1/auth/logout", authHandler.LogoutHandler)
	})

	// Khởi tạo ImageAdapter (Tuần 1/2 mặc định dùng MockAdapter)
	var imgAdapter images.ImageAdapter = mock.NewMockAdapter("testdata/placeholder.png")

	// W2-TV3-01: Chỉ dùng FileStore, không dùng Supabase Storage cho file bytes
	assetDir := os.Getenv("ASSET_STORAGE_DIR")
	if assetDir == "" {
		assetDir = "./storage/assets"
	}
	var store images.AssetStore = images.NewFileStore(assetDir, "/api/v1/assets/")

	var repo images.Repository
	if pool != nil {
		repo = images.NewDBRepository(pool)
	} else {
		repo = images.NewMemoryRepository()
	}

	imageService := images.NewService(store, imgAdapter, repo)
	imageHandler := images.NewHandler(imageService)

	// Tất cả feature routes dùng cùng cơ chế xác thực và identity context.
	router.Route("/api/v1", func(r chi.Router) {
		if authenticate != nil {
			r.Use(authenticate)
		}
		r.Use(httpapi.RequireUser)
		projects.NewHandler(projects.NewService(pool)).Routes(r)
		editingService := editing.NewService(pool)
		editing.NewHandlerWithProvider(editingService, provider).Routes(r)
		versionRepo := versions.NewRepository(pool)
		versions.NewHandler(versionRepo, versions.NewRestoreService(versionRepo, editingService)).Routes(r)
		r.Post("/assets/upload", imageHandler.UploadAssetHandler)
		r.Get("/assets/{id}", imageHandler.GetAssetHandler)
		r.Post("/projects/{id}/images/generate", imageHandler.GenerateImageHandler)
		r.Get("/jobs/{jobId}", imageHandler.GetJobHandler)
	})
	router.NotFound(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": "not_found", "message": "Endpoint chưa được triển khai"}})
	})
	return router
}
