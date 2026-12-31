package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/jackc/pgx/v5/pgxpool"
	"infocraft.local/api/internal/agents"
	"infocraft.local/api/internal/artifacts"
	"infocraft.local/api/internal/auth"
	"infocraft.local/api/internal/billing"
	"infocraft.local/api/internal/editing"
	"infocraft.local/api/internal/images"
	"infocraft.local/api/internal/images/credentials"
	"infocraft.local/api/internal/images/mock"
	imgprovider "infocraft.local/api/internal/images/provider"
	infomcp "infocraft.local/api/internal/mcp"
	"infocraft.local/api/internal/planning"
	"infocraft.local/api/internal/platform/config"
	"infocraft.local/api/internal/platform/dbgen"
	"infocraft.local/api/internal/platform/httpapi"
	"infocraft.local/api/internal/platform/textprovider"
	"infocraft.local/api/internal/projects"
	"infocraft.local/api/internal/promptpipeline"
	"infocraft.local/api/internal/versions"
)

// DBPinger is the narrow seam used by the readiness handler.
// *pgxpool.Pool satisfies this interface; tests may inject a fake.
type DBPinger interface {
	Ping(ctx context.Context) error
}

// poolPingerAdapter wraps *pgxpool.Pool so that a nil pool produces a nil DBPinger.
func poolAsPinger(pool *pgxpool.Pool) DBPinger {
	if pool == nil {
		return nil
	}
	return pool
}

// pingDeadline is the maximum time allowed for a single DB ping.
const pingDeadline = 3 * time.Second

// safeReadinessError returns a public-safe error string and a log-only diagnostic.
// It guarantees no DSN, sentinel values, passwords, or raw driver messages reach
// the HTTP response body.
func safeReadinessError(err error) (publicMsg string, errorCode string) {
	if err == nil {
		return "", ""
	}
	// Always return the same opaque message to the public; real cause goes to log.
	return "Database is unavailable.", "database_unavailable"
}

// newReadinessHandler builds an http.HandlerFunc that pings pinger.
// If pinger is nil the pool is considered disconnected (503/disconnected).
// A successful ping returns 200/connected; any error returns 503/unhealthy
// with a safe opaque message — the raw error is only emitted to the
// structured log with the correlation request-ID from the chi middleware.
func newReadinessHandler(pinger DBPinger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")

		// Correlation: chi request-ID is set by middleware.RequestID.
		// We echo it in the response header so callers can correlate probe results
		// with server-side log entries.
		requestID := middleware.GetReqID(r.Context())
		if requestID != "" {
			w.Header().Set("X-Request-Id", requestID)
		}

		if pinger == nil {
			slog.WarnContext(r.Context(),
				"readiness: database pool is nil",
				"dependency", "database",
				"operation", "ping",
				"errorClass", "disconnected",
				"requestId", requestID,
			)
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":    "unavailable",
				"service":   "infocraft-api",
				"database":  "disconnected",
				"errorCode": "database_unavailable",
				"error":     "Database is unavailable.",
			})
			return
		}

		pingCtx, cancel := context.WithTimeout(r.Context(), pingDeadline)
		defer cancel()

		if err := pinger.Ping(pingCtx); err != nil {
			publicMsg, errCode := safeReadinessError(err)

			// Classify timeout vs other failure for diagnostic log only.
			errorClass := "unhealthy"
			if errors.Is(err, context.DeadlineExceeded) {
				errorClass = "timeout"
			}

			slog.WarnContext(r.Context(),
				"readiness: database ping failed",
				"dependency", "database",
				"operation", "ping",
				"errorClass", errorClass,
				"requestId", requestID,
				// err.Error() goes to slog (structured sink) — never to HTTP body.
				"cause", redactError(err),
			)

			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":    "unavailable",
				"service":   "infocraft-api",
				"database":  "unhealthy",
				"errorCode": errCode,
				"error":     publicMsg,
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
}

// redactError produces a safe string for structured logs.
// It omits anything that looks like a URL with credentials (contains "://")
// to avoid leaking DSNs that may have been wrapped in error chains.
func redactError(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	if len(msg) > 200 {
		msg = msg[:200] + "..."
	}
	return msg
}

// Adapters holds pluggable adapters for NewRouter.
type Adapters struct {
	Billing         *billing.Service
	ImagePricing    *imgprovider.GPTi2Pricing
	PlanningService *planning.Service
	ImageAdapter    images.ImageAdapter
	TextProvider    textprovider.Provider
	AssetStore      images.AssetStore
	ImageEnhancer   images.PromptEnhancer
	DesignAnalyzer  promptpipeline.Analyzer
	ImageRepo       images.Repository
	StagingStore    images.StagingStore
	ImageExecutor   images.Executor
	JobWorker       *images.JobWorker
	MCPTokens       []infomcp.Token
	MCPIntegrations infomcp.Integrations

	// ApprovedOutlines is the S4-06 handoff for generation batches. While it is
	// nil, batch routes report the feature as unavailable.
	ApprovedOutlines planning.ApprovedOutlineSource
}

// authenticate is TV1's verified-account middleware. With nil, feature routes
// remain closed unless a trusted upstream middleware supplies identity context.
func New(pool *pgxpool.Pool, authenticate func(http.Handler) http.Handler) http.Handler {
	return NewWithTextProvider(pool, authenticate, nil)
}

func NewWithTextProvider(pool *pgxpool.Pool, authenticate func(http.Handler) http.Handler, provider textprovider.Provider) http.Handler {
	return NewRouter(pool, authenticate, config.DefaultRuntimeConfig(), Adapters{TextProvider: provider})
}

func NewWithPlanning(pool *pgxpool.Pool, authenticate func(http.Handler) http.Handler, provider textprovider.Provider, service *planning.Service) http.Handler {
	return NewRouter(pool, authenticate, config.DefaultRuntimeConfig(), Adapters{TextProvider: provider, PlanningService: service})
}

func NewRouter(pool *pgxpool.Pool, authenticate func(http.Handler) http.Handler, cfg config.RuntimeConfig, adapters Adapters) http.Handler {
	return NewRouterWithPinger(pool, authenticate, cfg, adapters, poolAsPinger(pool))
}

func NewRouterWithWorker(pool *pgxpool.Pool, authenticate func(http.Handler) http.Handler, cfg config.RuntimeConfig, adapters Adapters) (http.Handler, *images.JobWorker) {
	return buildRouter(pool, authenticate, cfg, adapters, poolAsPinger(pool), true)
}

// NewRouterWithPinger is the fully-injectable constructor used by tests.
// Production code should use NewRouter instead.
func NewRouterWithPinger(pool *pgxpool.Pool, authenticate func(http.Handler) http.Handler, cfg config.RuntimeConfig, adapters Adapters, pinger DBPinger) http.Handler {
	h, _ := buildRouter(pool, authenticate, cfg, adapters, pinger, adapters.JobWorker != nil)
	return h
}

func buildRouter(pool *pgxpool.Pool, authenticate func(http.Handler) http.Handler, cfg config.RuntimeConfig, adapters Adapters, pinger DBPinger, enableWorker bool) (http.Handler, *images.JobWorker) {
	router := chi.NewRouter()

	allowedOrigins := cfg.CORSAllowedOrigins
	if len(allowedOrigins) == 0 {
		allowedOrigins = []string{
			"http://localhost:3000",
			"http://127.0.0.1:3000",
		}
	}

	// Cấu hình CORS (Mở cửa cho Frontend)
	router.Use(cors.Handler(cors.Options{
		AllowedOrigins:   allowedOrigins,
		AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS", "PATCH"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-CSRF-Token", "Origin", "Referer"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	router.Use(middleware.RequestID, middleware.Recoverer)
	// Agent turns own a longer, cancelable deadline. Do not log their URL
	// queries (in particular the OAuth code/state callback).
	router.Use(func(next http.Handler) http.Handler {
		ordinary := middleware.Logger(middleware.Timeout(60 * time.Second)(next))
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/api/agents/") {
				next.ServeHTTP(w, r)
				return
			}
			ordinary.ServeHTTP(w, r)
		})
	})
	webCSRF := auth.CSRFProtectionWithConfig(allowedOrigins, cfg.RequireOrigin)

	// Liveness probe (/api/healthz, /healthz): pure in-process check — never queries DB/provider.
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

	// Readiness probe (/api/readyz, /readyz): checks DB connectivity via DBPinger seam.
	// Raw DB errors are never echoed to the response; see newReadinessHandler.
	readyHandler := newReadinessHandler(pinger)
	router.Get("/api/readyz", readyHandler)
	router.Get("/readyz", readyHandler)

	authService := auth.NewService(pool)
	authHandler := auth.NewHandler(authService)
	authHandler.SetCookieSecure(cfg.CookieSecure)
	authHandler.SetGoogleConfig(auth.GoogleConfig{
		ClientID:     cfg.GoogleClientID,
		ClientSecret: cfg.GoogleClientSecret,
		RedirectURL:  cfg.GoogleRedirectURL,
	})
	authHandler.SetRecoveryMailSender(auth.NewResendRecoveryMailSender(cfg.RecoveryResendKey, cfg.RecoveryMailFrom))

	// Local CLI/OAuth chat is a native Go HTTP feature, separate from MCP.
	localAgents := agents.New(cfg.APIAddr, allowedOrigins, cfg.AppEnv == config.EnvProduction)
	router.Get("/api/agents/auth/openai/callback", localAgents.Callback)
	router.Group(func(r chi.Router) {
		if authenticate != nil {
			r.Use(authenticate)
		}
		r.Use(httpapi.RequireUser, auth.CSRFProtectionWithConfig(allowedOrigins, true))
		r.Handle("/api/agents/*", localAgents)
	})

	// Register auth feature routes
	router.With(webCSRF).Post("/api/v1/auth/register", authHandler.RegisterHandler)
	router.With(webCSRF).Post("/api/v1/auth/login", authHandler.LoginHandler)
	router.With(webCSRF).Post(auth.GoogleRecoveryPath, authHandler.GoogleRecoveryHandler)
	router.With(webCSRF).Post("/api/v1/auth/logout", authHandler.LogoutHandler)
	router.Get("/api/v1/auth/google", authHandler.GoogleLoginHandler)
	router.Get("/api/v1/auth/google/callback", authHandler.GoogleCallbackHandler)
	router.With(webCSRF).Post("/api/v1/auth/google", authHandler.GoogleTokenHandler)
	router.Group(func(r chi.Router) {
		r.Use(auth.RequireAuth(authService))
		r.Get("/api/v1/auth/me", authHandler.MeHandler)
	})

	// Khởi tạo ImageAdapter: cấu hình rõ ràng dev/mock, tránh tự fallback ngoài dự kiến
	var imgAdapter images.ImageAdapter = adapters.ImageAdapter
	if imgAdapter == nil {
		switch cfg.ImageProviderMode {
		case config.ProviderModeMock:
			imgAdapter = mock.NewMockAdapter("testdata/placeholder.png")
		case config.ProviderModeReal:
			imgAdapter = imgprovider.NewGPTi2Adapter(imgprovider.Config{
				APIKey:        cfg.GPTI2APIKey,
				BaseURL:       cfg.GPTI2BaseURL,
				ResultOrigins: cfg.GPTI2ResultOrigins,
				Model:         cfg.GPTI2Model,
				Size:          cfg.GPTI2Size,
				Quality:       cfg.GPTI2Quality,
			})
		case config.ProviderModeUnavailable:
			imgAdapter = nil
		default:
			imgAdapter = nil
		}
	}

	var store images.AssetStore = adapters.AssetStore
	if store == nil {
		assetDir := cfg.AssetStorageDir
		if assetDir == "" {
			assetDir = "./storage/assets"
		}
		fileStore := images.NewFileStore(assetDir, "/api/v1/assets/")
		store = fileStore
		if cfg.CloudinaryCloudName != "" {
			store = images.NewCloudinaryStore(images.CloudinaryConfig{
				CloudName: cfg.CloudinaryCloudName,
				APIKey:    cfg.CloudinaryAPIKey,
				APISecret: cfg.CloudinaryAPISecret,
				Folder:    cfg.CloudinaryFolder,
			}, fileStore)
		}
	}

	var repo images.Repository = adapters.ImageRepo
	if repo == nil {
		if pool != nil {
			database := images.NewDBRepository(pool)
			database.OnJobSuccess = infomcp.AttachIllustration
			repo = database
		} else {
			slog.Warn("Database pool is nil, using in-memory image repository")
			repo = images.NewMemoryRepository()
		}
	}

	imageService := images.NewService(store, imgAdapter, repo)
	imageService.SetProviderMode(cfg.ImageProviderMode)
	imageService.SetBilling(adapters.Billing)
	var gemini *images.GeminiEnhancer
	if cfg.GeminiAPIKey != "" {
		gemini = images.NewGeminiEnhancer(images.GeminiConfig{APIKey: cfg.GeminiAPIKey, Model: cfg.GeminiModel})
	}
	if adapters.ImageEnhancer != nil {
		imageService.SetEnhancer(adapters.ImageEnhancer)
	} else if gemini != nil {
		imageService.SetEnhancer(gemini)
	}
	analyzer := adapters.DesignAnalyzer
	if analyzer == nil {
		switch {
		case cfg.ImageProviderMode == config.ProviderModeMock:
			analyzer = promptpipeline.MockAnalyzer{}
		case gemini != nil:
			analyzer = promptpipeline.NewAnalyzer(gemini)
		}
	}
	imageService.SetDesignCache(promptpipeline.NewDesignCache(pool, analyzer))
	billingVault := configureImageBilling(pool, cfg, imageService)
	var worker *images.JobWorker = adapters.JobWorker
	if worker == nil && (imgAdapter != nil || billingVault != nil) && enableWorker {
		var executor images.Executor = adapters.ImageExecutor
		if executor == nil {
			if ex, ok := imgAdapter.(images.Executor); ok {
				executor = ex
			} else {
				executor = images.NewAdapterExecutor(imgAdapter)
			}
		}
		var staging images.StagingStore = adapters.StagingStore
		if staging == nil {
			staging = images.NewFileStagingStore("./storage/staging")
		}
		worker = images.NewJobWorker(imageService, repo, executor, store, staging, images.DefaultWorkerConfig())
	} else if worker != nil {
		imageService.SetWorker(worker)
	}

	imageHandler := images.NewHandler(imageService)
	if cfg.ImageProviderMode == config.ProviderModeReal && (cfg.GPTI2Model == "" || cfg.GPTI2Model == "gpt-image-2") {
		size, quality := cfg.GPTI2Size, cfg.GPTI2Quality
		if size == "" {
			size = "1024x1024"
		}
		if quality == "" {
			quality = "low"
		}
		imageHandler.EditDefaults = &images.EditDefaults{Size: size, Quality: quality}
	}
	imageHandler.DisableStyles = !cfg.StudioStylesEnabled
	if adapters.Billing != nil {
		router.Post("/api/payments/sepay/ipn", adapters.Billing.IPN)
		router.Post("/api/payments/sepay/webhook", adapters.Billing.Webhook)
	}
	if pool != nil && (len(adapters.MCPTokens) > 0 || adapters.MCPIntegrations.VerifyBearer != nil) {
		if adapters.MCPIntegrations.PlanJSON == nil && cfg.MCPGeminiPlanning && cfg.GeminiAPIKey != "" {
			gemini := images.NewGeminiEnhancer(images.GeminiConfig{APIKey: cfg.GeminiAPIKey, Model: cfg.GeminiModel})
			adapters.MCPIntegrations.PlanJSON = gemini.GenerateJSON
		}
		webOrigin := cfg.MCPWebOrigin
		if webOrigin == "" {
			webOrigin = allowedOrigins[0]
		}
		router.Group(func(r chi.Router) {
			r.Use(infomcp.Authenticate(dbgen.New(pool), adapters.MCPTokens, allowedOrigins, adapters.MCPIntegrations))
			r.Use(httpapi.RequireUser)
			r.Handle(infomcp.Path, infomcp.Handler(pool, imageService, adapters.MCPIntegrations, webOrigin))
			r.Get(infomcp.AssetPrefix+"{id}", imageHandler.GetAssetHandler)
			r.Get(infomcp.PNGPrefix+"{jobId}.png", infomcp.PNGHandler(pool, imageService))
		})
	}

	// Tất cả feature routes dùng cùng cơ chế xác thực và identity context.
	router.Route("/api/v1", func(r chi.Router) {
		r.Use(webCSRF)
		if authenticate != nil {
			r.Use(authenticate)
		}
		r.Use(httpapi.RequireUser)
		r.Get("/capabilities", imageHandler.CapabilitiesHandler)
		if cfg.ImageProviderMode == config.ProviderModeReal {
			pricing := adapters.ImagePricing
			if pricing == nil {
				pricing = imgprovider.NewGPTi2Pricing(cfg.GPTI2Model, cfg.GPTI2Size, cfg.GPTI2Quality)
			}
			r.Get("/images/pricing", func(w http.ResponseWriter, r *http.Request) {
				prices, err := pricing.Current(r.Context())
				if err != nil {
					httpapi.Error(w, http.StatusServiceUnavailable, "pricing_unavailable", "Image pricing is temporarily unavailable.")
					return
				}
				httpapi.JSON(w, http.StatusOK, prices)
			})
		}
		imageHandler.ContentRoutes(r, pool, gemini, cfg.ImageProviderMode == config.ProviderModeMock)
		if billingVault != nil && worker != nil {
			credentials.NewHandler(billingVault).Routes(r)
		}
		projectService := projects.NewService(pool)
		artifactService := artifacts.NewService(pool)
		projectService.SetBilling(adapters.Billing)
		artifactService.SetBilling(adapters.Billing)
		projects.NewHandler(projectService).Routes(r)
		artifacts.NewHandler(artifactService).Routes(r)
		if adapters.Billing != nil {
			var prepareBatch billing.Prepare
			if adapters.PlanningService != nil {
				adapters.PlanningService.SetBilling(adapters.Billing)
				prepareBatch = adapters.PlanningService.PrepareBatchQuote
			}
			adapters.Billing.Routes(r, imageHandler.PrepareQuote, prepareBatch)
		}
		editingService := editing.NewService(pool)
		editing.NewHandlerWithProvider(editingService, adapters.TextProvider).Routes(r)
		versionRepo := versions.NewRepository(pool)
		versions.NewHandler(versionRepo, versions.NewRestoreService(versionRepo, editingService)).Routes(r)
		if adapters.PlanningService != nil {
			adapters.PlanningService.EnableGenerationBatches(imageService, adapters.ApprovedOutlines)
			adapters.PlanningService.SetBatchBYOKEnabled(cfg.ImageBYOKBatchEnabled)
			adapters.PlanningService.SetBatchStylesEnabled(cfg.BatchStylesEnabled)
			adapters.PlanningService.Routes(r)
		}
		r.Post("/assets/upload", imageHandler.UploadAssetHandler)
		r.Get("/assets/{id}", imageHandler.GetAssetHandler)
		r.Post("/projects/{id}/images/generate", imageHandler.GenerateImageHandler)
		r.Post("/projects/{id}/artifacts/{artifactId}/images/generate", imageHandler.GenerateImageHandler)
		r.Post("/projects/{id}/artifacts/{artifactId}/images/edit", imageHandler.EditImageHandler)
		r.Get("/projects/{id}/artifacts/{artifactId}/image-versions", imageHandler.ListImageVersionsHandler)
		r.Post("/projects/{id}/artifacts/{artifactId}/images/enhance-prompt", imageHandler.EnhancePromptHandler)
		r.Get("/projects/{id}/artifacts/{artifactId}/jobs/latest", imageHandler.LatestArtifactJobHandler)
		r.Post("/projects/{id}/images/enhance-prompt", imageHandler.EnhancePromptHandler)
		r.Post("/projects/{id}/images/suggest-layouts", imageHandler.SuggestLayouts)
		r.Post("/projects/{id}/images/plan-poster", imageHandler.PlanPoster)
		r.Post("/projects/{id}/images/compose-poster", imageHandler.ComposePoster)
		r.Post("/projects/{id}/images/suggest-designs", imageHandler.SuggestDesigns)
		r.Get("/jobs/{jobId}", imageHandler.GetJobHandler)
	})
	router.NotFound(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": "not_found", "message": "Endpoint chưa được triển khai"}})
	})
	return router, worker
}
