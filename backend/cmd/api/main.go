package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"infocraft.local/api/internal/auth"
	"infocraft.local/api/internal/platform/database"
	"infocraft.local/api/internal/platform/httpserver"
	"infocraft.local/api/internal/platform/textprovider"

	"github.com/joho/godotenv"
)

func main() {
	if err := run(); err != nil {
		slog.Error("api stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("load .env: %w", err)
	}

	address := os.Getenv("API_ADDR")
	if address == "" {
		address = "127.0.0.1:18080"
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// 1. Create a timeout context (5 seconds) for DB initialization
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://infocraft:infocraft_local@localhost:5433/infocraft?sslmode=disable"
	}

	// 3. Initialize the connection pool
	dbPool, err := database.Open(ctx, dbURL)
	if err != nil {
		slog.Warn("Failed to connect to DB, continuing without it (dev mode)", "error", err)
	} else {
		defer dbPool.Close()
	}

	var provider textprovider.Provider
	if os.Getenv("INFOCRAFT_TEXT_PROVIDER") == "mock" {
		provider = textprovider.LiteralMock{}
	}
	authService := auth.NewService(dbPool)
	server := &http.Server{
		Addr: address, Handler: httpserver.NewWithTextProvider(dbPool, auth.RequireAuth(authService), provider),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second,
		WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second,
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
		return server.Shutdown(shutdownCtx)
	}
	return nil
}
