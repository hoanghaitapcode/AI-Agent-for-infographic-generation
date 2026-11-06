package httpserver

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/jackc/pgx/v5/pgxpool"
	"infocraft.local/api/internal/artifacts"
	"infocraft.local/api/internal/auth"
	"infocraft.local/api/internal/editing"
	"infocraft.local/api/internal/images"
	"infocraft.local/api/internal/images/mock"
	imgprovider "infocraft.local/api/internal/images/provider"
	"infocraft.local/api/internal/planning"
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
	return NewWithPlanning(pool, authenticate, provider, nil)
}

func NewWithPlanning(pool *pgxpool.Pool, authenticate func(http.Handler) http.Handler, provider textprovider.Provider, planningService *planning.Service) http.Handler {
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
	router.Use(middleware.Timeout(60 * time.Second))
	router.Use(auth.CSRFProtection(allowedOrigins))

	// Liveness probe (/api/healthz, /healthz): checks if the HTTP server process is running and responsive
	healthHandler := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"status":  "ok",
			"service": "infocraft-api",
		})
	}
	router.Get("/api/healthz", healthHandler)
	router.Get("/healthz", healthHandler)

	// Readiness probe (/api/readyz, /readyz): verifies DB connectivity and returns 503 when not ready
	readyHandler := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")

		if pool == nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":   "unavailable",
				"service":  "infocraft-api",
				"database": "disconnected",
				"error":    "database pool is not initialized",
			})
			return
		}

		pingCtx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()

		if err := pool.Ping(pingCtx); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":   "unavailable",
				"service":  "infocraft-api",
				"database": "unhealthy",
				"error":    err.Error(),
			})
			return
		}

		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":   "ready",
			"service":  "infocraft-api",
			"database": "connected",
		})
	}
	router.Get("/api/readyz", readyHandler)
	router.Get("/readyz", readyHandler)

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

	// Khởi tạo ImageAdapter: cấu hình rõ ràng dev/mock, tránh tự fallback ngoài dự kiến
	var imgAdapter images.ImageAdapter
	useMockImage := strings.ToLower(strings.TrimSpace(os.Getenv("USE_MOCK_IMAGE_ADAPTER")))
	if useMockImage == "true" || useMockImage == "1" {
		imgAdapter = mock.NewMockAdapter("testdata/placeholder.png")
	} else if gpti2Key := os.Getenv("GPTI2_API_KEY"); gpti2Key != "" {
		imgAdapter = imgprovider.NewGPTi2Adapter(imgprovider.Config{
			APIKey:  gpti2Key,
			BaseURL: os.Getenv("GPTI2_BASE_URL"),
			Model:   os.Getenv("GPTI2_MODEL"), // mặc định gpt-image-2
			Size:    "1024x1024",
			Quality: "low", // cố định mức 50đ để test theo yêu cầu
		})
	} else {
		slog.Warn("GPTI2_API_KEY is not configured, falling back to MockAdapter")
		imgAdapter = mock.NewMockAdapter("testdata/placeholder.png")
	}

	assetDir := os.Getenv("ASSET_STORAGE_DIR")
	if assetDir == "" {
		assetDir = "./storage/assets"
	}
	fileStore := images.NewFileStore(assetDir, "/api/v1/assets/")

	var store images.AssetStore = fileStore
	if cloudName := os.Getenv("CLOUDINARY_CLOUD_NAME"); cloudName != "" {
		store = images.NewCloudinaryStore(images.CloudinaryConfig{
			CloudName: cloudName,
			APIKey:    os.Getenv("CLOUDINARY_API_KEY"),
			APISecret: os.Getenv("CLOUDINARY_API_SECRET"),
			Folder:    os.Getenv("CLOUDINARY_FOLDER"),
		}, fileStore)
	}

	var repo images.Repository
	if pool != nil {
		repo = images.NewDBRepository(pool)
	} else {
		slog.Warn("Database pool is nil, using in-memory image repository")
		repo = images.NewMemoryRepository()
	}

	imageService := images.NewService(store, imgAdapter, repo)
	if geminiKey := os.Getenv("GEMINI_API_KEY"); geminiKey != "" {
		geminiModel := os.Getenv("GEMINI_MODEL")
		imageService.SetEnhancer(images.NewGeminiEnhancer(images.GeminiConfig{
			APIKey: geminiKey,
			Model:  geminiModel,
		}))
	}
	imageHandler := images.NewHandler(imageService)

	// Tất cả feature routes dùng cùng cơ chế xác thực và identity context.
	router.Route("/api/v1", func(r chi.Router) {
		if authenticate != nil {
			r.Use(authenticate)
		}
		r.Use(httpapi.RequireUser)
		projects.NewHandler(projects.NewService(pool)).Routes(r)
		artifacts.NewHandler(artifacts.NewService(pool)).Routes(r)
		editingService := editing.NewService(pool)
		editing.NewHandlerWithProvider(editingService, provider).Routes(r)
		versionRepo := versions.NewRepository(pool)
		versions.NewHandler(versionRepo, versions.NewRestoreService(versionRepo, editingService)).Routes(r)
		if planningService != nil {
			planningService.Routes(r)
		}
		r.Post("/assets/upload", imageHandler.UploadAssetHandler)
		r.Get("/assets/{id}", imageHandler.GetAssetHandler)
		r.Post("/projects/{id}/images/generate", imageHandler.GenerateImageHandler)
		r.Post("/projects/{id}/artifacts/{artifactId}/images/generate", imageHandler.GenerateImageHandler)
		r.Post("/projects/{id}/artifacts/{artifactId}/images/enhance-prompt", imageHandler.EnhancePromptHandler)
		r.Get("/projects/{id}/artifacts/{artifactId}/jobs/latest", imageHandler.LatestArtifactJobHandler)
		r.Post("/projects/{id}/images/enhance-prompt", imageHandler.EnhancePromptHandler)
		r.Get("/jobs/{jobId}", imageHandler.GetJobHandler)
	})
	router.NotFound(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": "not_found", "message": "Endpoint chưa được triển khai"}})
	})
	return router
}
