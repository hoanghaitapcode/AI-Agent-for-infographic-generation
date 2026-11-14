package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"infocraft.local/api/internal/auth"
	"infocraft.local/api/internal/planning"
	"infocraft.local/api/internal/platform/config"
	"infocraft.local/api/internal/platform/database"
	"infocraft.local/api/internal/platform/httpserver"
	"infocraft.local/api/internal/platform/textprovider"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

func main() {
	if err := run(); err != nil {
		slog.Error("api stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	if err := loadDotEnv(); err != nil {
		return err
	}

	cfg, err := config.LoadRuntimeConfig(os.Getenv)
	if err != nil {
		return fmt.Errorf("configuration error: %w", err)
	}

	address := cfg.APIAddr

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	dbPool, err := setupDB(ctx, cfg.DatabaseURL, cfg.AllowDBFallback)
	if err != nil {
		return err
	}
	if dbPool != nil {
		defer dbPool.Close()
	}

	var provider textprovider.Provider
	if cfg.TextProvider == "mock" {
		provider = textprovider.LiteralMock{}
	}
	planningEnabled := flagEnabled("ENABLE_ARTICLE_PLANNING")
	analysisProvider := planningProvider()
	logPlanningCapability(planningEnabled, analysisProvider, cfg.ImageProviderMode, dbPool != nil)
	planningService := planning.NewService(dbPool, planningEnabled, analysisProvider)
	workerCtx, stopWorkers := context.WithCancel(ctx)
	var background sync.WaitGroup
	background.Go(func() { planningService.RunWorkers(workerCtx) })
	defer func() {
		stopWorkers()
		background.Wait()
	}()
	authService := auth.NewService(dbPool)
	router, worker := httpserver.NewRouterWithWorker(dbPool, auth.RequireAuth(authService), cfg, httpserver.Adapters{
		TextProvider: provider, PlanningService: planningService,
	})
	// The router connects batches to the image workflow, so the coordinator starts after it.
	background.Go(func() { planningService.RunBatchCoordinator(workerCtx) })
	if worker != nil {
		go func() {
			slog.Info("Starting background durable job worker")
			if err := worker.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
				slog.Error("Job worker stopped with error", "err", err)
			}
		}()
	}

	server := &http.Server{
		Addr: address, Handler: router,
		ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 60 * time.Second,
		WriteTimeout: 60 * time.Second, IdleTimeout: 120 * time.Second,
	}
	failed := make(chan error, 1)
	go func() { failed <- server.ListenAndServe() }()
	slog.Info("API listening", "address", address)
	select {
	case err := <-failed:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if worker != nil {
			worker.Stop()
		}
		return server.Shutdown(shutdownCtx)
	}
	return nil
}

func planningProvider() planning.AnalysisProvider {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("INFOCRAFT_PLANNING_TEXT_PROVIDER"))) {
	case "mock":
		if flagEnabled("DEV_MODE") {
			return planning.MockAnalysisProvider{}
		}
		slog.Warn("Planning mock requires DEV_MODE")
	case "real":
		provider, err := planning.NewGeminiAnalysisProvider(
			os.Getenv("INFOCRAFT_PLANNING_GEMINI_API_KEY"), os.Getenv("INFOCRAFT_PLANNING_GEMINI_MODEL"), 0,
		)
		if err == nil {
			return provider
		}
		slog.Warn("Planning Gemini provider configuration is invalid")
	}
	return nil
}

// logPlanningCapability makes the article-planning capability state visible at
// boot: a disabled flag or a missing analysis provider otherwise surfaces only
// as a hidden UI tab and a silently dead form.
func logPlanningCapability(enabled bool, analysisProvider planning.AnalysisProvider, imageProviderMode string, dbConnected bool) {
	providerMode := "none"
	if analysisProvider != nil {
		providerMode = analysisProvider.Mode()
	}
	effective := enabled && dbConnected
	slog.Info("planning capability",
		"planning_enabled", effective,
		"text_provider_mode", providerMode,
		"image_provider_mode", imageProviderMode,
	)
	if !enabled {
		slog.Warn("Article planning is disabled; the analysis tab will be hidden and saves will be rejected",
			"hint", "set ENABLE_ARTICLE_PLANNING=true in backend/.env and restart the API")
	} else if !dbConnected {
		slog.Warn("Article planning is enabled but no database is connected; the capability stays off",
			"hint", "check DATABASE_URL / ALLOW_DB_FALLBACK in backend/.env and restart the API")
	}
	if analysisProvider == nil {
		slog.Warn("Planning analysis text provider is unavailable; analysis jobs will be rejected",
			"hint", "set INFOCRAFT_PLANNING_TEXT_PROVIDER=real and INFOCRAFT_PLANNING_GEMINI_API_KEY in backend/.env and restart the API")
	}
}

func flagEnabled(name string) bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(name)))
	return v == "true" || v == "1" || v == "yes"
}

func loadDotEnv() error {
	workingDirectory, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("get working directory: %w", err)
	}

	for directory := workingDirectory; ; directory = filepath.Dir(directory) {
		for _, candidate := range []string{directory, filepath.Join(directory, "backend")} {
			module, err := os.ReadFile(filepath.Join(candidate, "go.mod"))
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return fmt.Errorf("locate backend module: %w", err)
			}
			fields := strings.Fields(string(module))
			if len(fields) < 2 || fields[0] != "module" || fields[1] != "infocraft.local/api" {
				continue
			}
			path := filepath.Join(candidate, ".env")
			if err := godotenv.Load(path); err != nil {
				if errors.Is(err, os.ErrNotExist) {
					return nil
				}
				return fmt.Errorf("load %s: %w", path, err)
			}
			slog.Info("Loaded backend environment", "path", path)
			return nil
		}
		parent := filepath.Dir(directory)
		if parent == directory {
			break
		}
	}
	return nil
}

// checkDBFallbackAllowed checks if dev/mock mode is explicitly enabled
// via ALLOW_DB_FALLBACK or DEV_MODE environment variables.
// Defaults to false to prevent unintended fallback outside local dev.
func checkDBFallbackAllowed() bool {
	return flagEnabled("ALLOW_DB_FALLBACK") || flagEnabled("DEV_MODE")
}

// setupDB initializes the database pool. If connection fails:
// - returns error if allowFallback is false (fail-fast, preventing unintended fallback)
// - returns nil, nil and logs warning if allowFallback is true (explicit dev/mock fallback mode)
func setupDB(ctx context.Context, dbURL string, allowFallback bool) (*pgxpool.Pool, error) {
	dbPool, err := database.Open(ctx, dbURL)
	if err != nil {
		if !allowFallback {
			return nil, fmt.Errorf("failed to connect to database: %w (server aborted to prevent unintended fallback; set ALLOW_DB_FALLBACK=true or DEV_MODE=true to allow fallback during local development)", err)
		}
		slog.Warn("Failed to connect to DB, continuing without it because dev/fallback mode is explicitly enabled (ALLOW_DB_FALLBACK=true or DEV_MODE=true)", "error", err)
		return nil, nil
	}
	return dbPool, nil
}
