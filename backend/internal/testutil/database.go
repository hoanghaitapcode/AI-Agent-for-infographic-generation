// Package testutil supplies isolated records for opt-in PostgreSQL tests.
// It never migrates, truncates tables, or touches the development seed.
package testutil

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// RequireDatabase skips an entire integration test group before it starts subtests.
func RequireDatabase(t *testing.T) {
	t.Helper()
	if os.Getenv("TEST_DATABASE_URL") == "" {
		t.Skip("set TEST_DATABASE_URL to run PostgreSQL integration tests")
	}
}

func Database(t *testing.T) *pgxpool.Pool {
	t.Helper()
	RequireDatabase(t)
	url := os.Getenv("TEST_DATABASE_URL")
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal("invalid TEST_DATABASE_URL (details omitted to protect credentials)")
	}
	t.Cleanup(pool.Close)
	if err := pool.Ping(ctx); err != nil {
		t.Fatal("cannot reach TEST_DATABASE_URL (details omitted to protect credentials)")
	}
	return pool
}

func Owner(t *testing.T, pool *pgxpool.Pool) pgtype.UUID {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	var id pgtype.UUID
	err := pool.QueryRow(ctx, `INSERT INTO users (email, password_hash, display_name, status)
		VALUES ('test-' || gen_random_uuid()::text || '@infocraft.invalid',
		'disabled-integration-test-no-login', 'Integration test', 'disabled') RETURNING id`).Scan(&id)
	if err != nil {
		t.Fatalf("create test owner: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if _, err := pool.Exec(ctx, "DELETE FROM projects WHERE owner_id = $1", id); err != nil {
			t.Errorf("clean test projects: %v", err)
			return
		}
		if _, err := pool.Exec(ctx, "DELETE FROM users WHERE id = $1", id); err != nil {
			t.Errorf("clean test owner: %v", err)
		}
	})
	return id
}

func ID(id pgtype.UUID) string {
	value, _ := id.Value()
	return value.(string)
}
