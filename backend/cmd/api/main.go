package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"infocraft.local/api/internal/auth"
	"infocraft.local/api/internal/platform/database"
	"infocraft.local/api/internal/platform/httpserver"
)

func main() {
	if err := run(); err != nil {
		slog.Error("api stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	address := os.Getenv("API_ADDR")
	if address == "" {
		address = "127.0.0.1:18080"
	}

	// Initialize cookie store
	auth.InitSession()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// 1. Create a timeout context (5 seconds) for DB initialization
	dbCtx, cancelDB := context.WithTimeout(ctx, 5*time.Second)
	defer cancelDB()

	// 2. Retrieve the Database URL from environment variables
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		// Default for local
		dbURL = "postgres://infocraft:infocraft_local@localhost:5433/infocraft?sslmode=disable"
	}

	// 3. Initialize the connection pool using the timeout context
	dbPool, err := database.NewPool(dbCtx, dbURL)
	if err != nil {
		// Print log instead of terminating the server
		slog.Warn("Failed to connect to DB, continuing without it (dev mode)", "error", err)
	} else {
		// Ensure the pool closed
		defer dbPool.Close()
	}

	// 4. Create HTTP server with refined timeouts
	server := &http.Server{
		Addr: address, Handler: httpserver.New(),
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
