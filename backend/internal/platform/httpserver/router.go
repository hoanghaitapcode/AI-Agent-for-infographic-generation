package httpserver

import (
	"encoding/json"
	"net/http"
	"os"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/rs/cors"
	"infocraft.local/api/internal/generation"
	"infocraft.local/api/internal/images"
	"infocraft.local/api/internal/images/mock"
)

func New() http.Handler {
	router := chi.NewRouter()
	router.Use(middleware.RequestID, middleware.Logger, middleware.Recoverer)
	router.Use(middleware.Timeout(10 * time.Second))

	// Setup CORS
	corsMiddleware := cors.New(cors.Options{
		AllowedOrigins: []string{"http://localhost:3000", "http://127.0.0.1:3000"},
		AllowedMethods: []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders: []string{"Content-Type", "Authorization"},
	}).Handler
	router.Use(corsMiddleware)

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

	genHandler := generation.NewHandler()

	// Đăng ký nhóm /api/v1 routes
	router.Route("/api/v1", func(r chi.Router) {
		// Generation routes (Demo)
		r.Post("/analyze", genHandler.AnalyzeHandler)
		r.Post("/render", genHandler.RenderHandler)
		r.Get("/render", genHandler.RenderHandler) // for thumbnails
		r.Get("/export", genHandler.ExportHandler)
		r.Get("/suggest/templates", genHandler.SuggestTemplatesHandler)

		// Image/Asset routes
		r.Post("/assets/upload", imageHandler.UploadAssetHandler)
		r.Get("/assets/{id}", imageHandler.GetAssetHandler)
		r.Post("/images/generate", imageHandler.GenerateImageHandler) // Without project ID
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

