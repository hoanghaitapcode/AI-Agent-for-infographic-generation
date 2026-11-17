package database

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	connectTimeout    = 10 * time.Second
	maxConnectionAge  = 30 * time.Minute
	maxConnectionIdle = 5 * time.Minute
	healthCheckPeriod = time.Minute
)

func ParseConfig(databaseURL string) (*pgxpool.Config, error) {
	databaseURL = strings.TrimSpace(databaseURL)
	if databaseURL == "" {
		return nil, errors.New("DATABASE_URL is required")
	}

	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse DATABASE_URL: %w", err)
	}
	config.MaxConns = 5
	config.MinConns = 0
	config.MaxConnLifetime = maxConnectionAge
	config.MaxConnIdleTime = maxConnectionIdle
	config.HealthCheckPeriod = healthCheckPeriod
	config.ConnConfig.ConnectTimeout = connectTimeout
	if config.ConnConfig.Port == 6543 || strings.Contains(databaseURL, ":6543") {
		// Port 6543 is typically PgBouncer in transaction pooling mode (e.g. Supabase pooler).
		// Disable statement cache to prevent SQLSTATE 26000 / 42P05 prepared statement collisions across connections.
		config.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeExec
		config.ConnConfig.StatementCacheCapacity = 0
	}
	return config, nil
}

func Open(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	config, err := ParseConfig(databaseURL)
	if err != nil {
		return nil, err
	}

	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("create database pool: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return pool, nil
}
