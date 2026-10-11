package main

import (
	"os"
	"path/filepath"
	"testing"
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
