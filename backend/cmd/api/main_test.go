package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoadDotEnvFromRepositoryDirectories(t *testing.T) {
	for _, directory := range []string{".", "backend", "backend/cmd/api", "frontend"} {
		t.Run(directory, func(t *testing.T) {
			root := t.TempDir()
			writeEnvFixture(t, root, "backend/go.mod", "module infocraft.local/api\n")
			writeEnvFixture(t, root, "backend/.env", "INFOCRAFT_ENV_TEST=backend\n")
			writeEnvFixture(t, root, ".env", "INFOCRAFT_ENV_TEST=repository\n")
			writeEnvFixture(t, root, "frontend/.env", "INFOCRAFT_ENV_TEST=frontend\n")
			cwd := filepath.Join(root, filepath.FromSlash(directory))
			if err := os.MkdirAll(cwd, 0755); err != nil {
				t.Fatal(err)
			}
			t.Chdir(cwd)
			t.Setenv("INFOCRAFT_ENV_TEST", "")
			if err := os.Unsetenv("INFOCRAFT_ENV_TEST"); err != nil {
				t.Fatal(err)
			}
			if err := loadDotEnv(); err != nil {
				t.Fatal(err)
			}
			if got := os.Getenv("INFOCRAFT_ENV_TEST"); got != "backend" {
				t.Fatalf("loaded %q, want backend", got)
			}
		})
	}
}

func TestLoadDotEnvPreservesShellEnvironment(t *testing.T) {
	root := t.TempDir()
	writeEnvFixture(t, root, "go.mod", "module infocraft.local/api\n")
	writeEnvFixture(t, root, ".env", "INFOCRAFT_ENV_TEST=file\n")
	t.Chdir(root)
	t.Setenv("INFOCRAFT_ENV_TEST", "shell")
	if err := loadDotEnv(); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("INFOCRAFT_ENV_TEST"); got != "shell" {
		t.Fatalf("loaded %q, want shell", got)
	}
}

func TestLoadDotEnvMissingFileDoesNotLoadParentEnvironment(t *testing.T) {
	root := t.TempDir()
	writeEnvFixture(t, root, "backend/go.mod", "module infocraft.local/api\n")
	writeEnvFixture(t, root, ".env", "INFOCRAFT_ENV_TEST=unrelated\n")
	t.Chdir(filepath.Join(root, "backend"))
	t.Setenv("INFOCRAFT_ENV_TEST", "")
	if err := os.Unsetenv("INFOCRAFT_ENV_TEST"); err != nil {
		t.Fatal(err)
	}
	if err := loadDotEnv(); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("INFOCRAFT_ENV_TEST"); got != "" {
		t.Fatalf("unexpected parent environment: %q", got)
	}
}

func TestLoadDotEnvRejectsMalformedFile(t *testing.T) {
	root := t.TempDir()
	writeEnvFixture(t, root, "go.mod", "module infocraft.local/api\n")
	writeEnvFixture(t, root, ".env", "INFOCRAFT_ENV_TEST=\"unterminated\n")
	t.Chdir(root)
	if err := loadDotEnv(); err == nil {
		t.Fatal("expected malformed environment file to fail")
	}
}

func writeEnvFixture(t *testing.T, root, name, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestCheckDBFallbackAllowed(t *testing.T) {
	for _, tc := range []struct {
		name     string
		envKey   string
		envVal   string
		expected bool
	}{
		{"default is false", "", "", false},
		{"ALLOW_DB_FALLBACK=true", "ALLOW_DB_FALLBACK", "true", true},
		{"ALLOW_DB_FALLBACK=1", "ALLOW_DB_FALLBACK", "1", true},
		{"ALLOW_DB_FALLBACK=false", "ALLOW_DB_FALLBACK", "false", false},
		{"DEV_MODE=true", "DEV_MODE", "true", true},
		{"DEV_MODE=yes", "DEV_MODE", "yes", true},
		{"DEV_MODE=false", "DEV_MODE", "false", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("ALLOW_DB_FALLBACK", "")
			t.Setenv("DEV_MODE", "")
			if tc.envKey != "" {
				t.Setenv(tc.envKey, tc.envVal)
			}
			if got := checkDBFallbackAllowed(); got != tc.expected {
				t.Fatalf("checkDBFallbackAllowed() = %v, want %v", got, tc.expected)
			}
		})
	}
}

func TestSetupDBRejectsFailureWhenFallbackNotAllowed(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	invalidURL := "postgres://user:pass@127.0.0.1:59999/dbname?sslmode=disable"
	pool, err := setupDB(ctx, invalidURL, false)
	if err == nil {
		if pool != nil {
			pool.Close()
		}
		t.Fatal("expected setupDB to fail fast when allowFallback is false")
	}
	if pool != nil {
		t.Fatal("expected nil pool on failure")
	}
}

func TestSetupDBAllowsFailureWhenFallbackEnabled(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	invalidURL := "postgres://user:pass@127.0.0.1:59999/dbname?sslmode=disable"
	pool, err := setupDB(ctx, invalidURL, true)
	if err != nil {
		t.Fatalf("expected setupDB to allow failure without error, got: %v", err)
	}
	if pool != nil {
		t.Fatal("expected nil pool on fallback")
	}
}

func TestR07_T08_DBStartupFailFastRegression(t *testing.T) {
	// 1. In production, config forbids ALLOW_DB_FALLBACK
	t.Run("production forbids db fallback", func(t *testing.T) {
		t.Setenv("APP_ENV", "production")
		t.Setenv("CORS_ALLOWED_ORIGINS", "https://example.com")
		t.Setenv("ALLOW_DB_FALLBACK", "true")
		t.Setenv("COOKIE_SECURE", "true")
		t.Setenv("REQUIRE_ORIGIN", "true")
		err := run()
		if err == nil {
			t.Fatal("expected run() to fail in production with ALLOW_DB_FALLBACK=true")
		}
	})

	// 2. Fail-fast behavior is preserved when fallback is disabled
	t.Run("fail fast on bad db when fallback disabled", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		invalidURL := "postgres://user:pass@127.0.0.1:59999/dbname?sslmode=disable"
		pool, err := setupDB(ctx, invalidURL, false)
		if err == nil {
			if pool != nil {
				pool.Close()
			}
			t.Fatal("expected setupDB to fail fast")
		}
	})
}

