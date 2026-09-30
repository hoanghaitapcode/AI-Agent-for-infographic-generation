package httpserver

import (
	"encoding/json"
	"net/http"
	"os"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
	"infocraft.local/api/internal/editing"
	"infocraft.local/api/internal/images"
	"infocraft.local/api/internal/images/mock"
	"infocraft.local/api/internal/platform/httpapi"
	"infocraft.local/api/internal/projects"
	"infocraft.local/api/internal/versions"
)

// authenticate is TV1's verified-account middleware. With nil, feature routes
// remain closed unless a trusted upstream middleware supplies identity context.
func New(pool *pgxpool.Pool, authenticate func(http.Handler) http.Handler) http.Handler {
	router := chi.NewRouter()
	router.Use(middleware.RequestID, middleware.Logger, middleware.Recoverer)
	router.Use(middleware.Timeout(10 * time.Second))

	router.Get("/api/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok", "service": "infocraft-api"})
	})

	// Khởi tạo ImageAdapter (Tuần 1 dùng MockAdapter)
	var imgAdapter images.ImageAdapter = mock.NewMockAdapter("testdata/placeholder.png")

	// Khởi tạo AssetStore (Ưu tiên SupabaseStore nếu có cấu hình env, mặc định dùng FileStore)
	var store images.AssetStore
	sbURL := os.Getenv("SUPABASE_URL")
	sbKey := os.Getenv("SUPABASE_SERVICE_ROLE_KEY")
	sbBucket := os.Getenv("SUPABASE_STORAGE_BUCKET")

	if sbURL != "" && sbKey != "" {
		if sbBucket == "" {
			sbBucket = "assets"
		}
		store = images.NewSupabaseStore(sbURL, sbBucket, sbKey)
	} else {
		store = images.NewFileStore("./storage/assets", "/api/v1/assets/")
	}

	imageService := images.NewService(store, imgAdapter, nil)
	imageHandler := images.NewHandler(imageService)

	// Tất cả feature routes dùng cùng cơ chế xác thực và identity context.
	router.Route("/api/v1", func(r chi.Router) {
		if authenticate != nil {
			r.Use(authenticate)
		}
		r.Use(httpapi.RequireUser)
		projects.NewHandler(projects.NewService(pool)).Routes(r)
		editing.NewHandler(editing.NewService(pool)).Routes(r)
		versions.NewHandler(versions.NewRepository(pool)).Routes(r)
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
