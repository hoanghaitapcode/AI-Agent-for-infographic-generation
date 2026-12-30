package config_test

import (
	"errors"
	"strings"
	"testing"

	"infocraft.local/api/internal/platform/config"
)

func mockEnv(m map[string]string) func(string) string {
	return func(k string) string {
		return m[k]
	}
}

func TestMCPWebOrigin(t *testing.T) {
	env := map[string]string{
		"CORS_ALLOWED_ORIGINS":     "https://other.example,https://editor.example",
		"INFOCRAFT_MCP_WEB_ORIGIN": "https://EDITOR.example:443/",
	}
	cfg, err := config.LoadRuntimeConfig(mockEnv(env))
	if err != nil || cfg.MCPWebOrigin != "https://editor.example" {
		t.Fatalf("expected normalized explicit editor origin, got %q: %v", cfg.MCPWebOrigin, err)
	}
	for _, invalid := range []string{"https://outside.example", "https://editor.example/projects", "https://editor.example?secret=sentinel"} {
		env["INFOCRAFT_MCP_WEB_ORIGIN"] = invalid
		_, err := config.LoadRuntimeConfig(mockEnv(env))
		var field *config.ValidationError
		if !errors.As(err, &field) || field.Field != "INFOCRAFT_MCP_WEB_ORIGIN" || strings.Contains(err.Error(), "sentinel") {
			t.Fatalf("expected a redacted origin error, got %v", err)
		}
	}
}

func TestLoadRuntimeConfig_Defaults(t *testing.T) {
	cfg, err := config.LoadRuntimeConfig(mockEnv(nil))
	if err != nil {
		t.Fatalf("unexpected error with empty env: %v", err)
	}

	if cfg.AppEnv != config.EnvDevelopment {
		t.Errorf("expected AppEnv %q, got %q", config.EnvDevelopment, cfg.AppEnv)
	}
	if len(cfg.CORSAllowedOrigins) != 2 {
		t.Errorf("expected 2 default origins, got %v", cfg.CORSAllowedOrigins)
	}
	if cfg.RequireOrigin != false {
		t.Errorf("expected RequireOrigin false by default in dev, got true")
	}
	if cfg.CookieSecure != false {
		t.Errorf("expected CookieSecure false by default in dev, got true")
	}
	if cfg.ImageProviderMode != config.ProviderModeUnavailable {
		t.Errorf("expected ImageProviderMode %q when key missing and mock unset, got %q", config.ProviderModeUnavailable, cfg.ImageProviderMode)
	}
}

func TestLoadRuntimeConfig_DatabaseFallback(t *testing.T) {
	for _, tc := range []struct {
		name, fallback, devMode string
		want                    bool
	}{
		{"disabled by default", "", "", false},
		{"explicitly enabled", "true", "", true},
		{"numeric flag", "1", "", true},
		{"explicitly disabled", "false", "", false},
		{"development enabled", "", "true", true},
		{"development yes", "", "yes", true},
		{"development disabled", "", "false", false},
		{"development permits fallback", "false", "true", true},
		{"explicit flag permits fallback", "true", "false", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := config.LoadRuntimeConfig(mockEnv(map[string]string{
				"ALLOW_DB_FALLBACK": tc.fallback,
				"DEV_MODE":          tc.devMode,
			}))
			if err != nil {
				t.Fatal(err)
			}
			if cfg.AllowDBFallback != tc.want {
				t.Fatalf("AllowDBFallback = %v, want %v", cfg.AllowDBFallback, tc.want)
			}
		})
	}

	for _, field := range []string{"ALLOW_DB_FALLBACK", "DEV_MODE"} {
		t.Run("invalid "+field, func(t *testing.T) {
			env := map[string]string{"ALLOW_DB_FALLBACK": "true", "DEV_MODE": "true"}
			env[field] = "maybe"
			_, err := config.LoadRuntimeConfig(mockEnv(env))
			var invalid *config.ValidationError
			if !errors.As(err, &invalid) || invalid.Field != field {
				t.Fatalf("want validation error for %s, got %v", field, err)
			}
		})
	}
}

// R07-T02: Origin parser rejects wildcard, null, path, userinfo, invalid URL
func TestParseAndValidateOrigin(t *testing.T) {
	tests := []struct {
		name         string
		origin       string
		isProduction bool
		wantNorm     string
		wantErr      bool
	}{
		{"valid localhost http", "http://localhost:3000", false, "http://localhost:3000", false},
		{"valid localhost with trailing slash", "http://localhost:3000/", false, "http://localhost:3000", false},
		{"valid 127.0.0.1", "http://127.0.0.1:3000", false, "http://127.0.0.1:3000", false},
		{"valid https dev", "https://demo.infocraft.vn", false, "https://demo.infocraft.vn", false},
		{"valid https prod", "https://app.infocraft.vn", true, "https://app.infocraft.vn", false},
		{"valid https prod with custom port", "https://app.infocraft.vn:8443", true, "https://app.infocraft.vn:8443", false},
		{"strip default port 443", "https://app.infocraft.vn:443", true, "https://app.infocraft.vn", false},
		{"strip default port 80", "http://localhost:80", false, "http://localhost", false},
		{"reject null", "null", false, "", true},
		{"reject uppercase NULL", "NULL", false, "", true},
		{"reject wildcard asterisk", "*", false, "", true},
		{"reject subdomain wildcard", "https://*.infocraft.vn", false, "", true},
		{"reject userinfo credentials", "https://user:pass@infocraft.vn", false, "", true},
		{"reject user info only", "https://admin@infocraft.vn", false, "", true},
		{"reject path segment", "https://infocraft.vn/api", false, "", true},
		{"reject query param", "https://infocraft.vn?foo=bar", false, "", true},
		{"reject fragment", "https://infocraft.vn#section", false, "", true},
		{"reject empty string", "", false, "", true},
		{"reject invalid URL", "::not-a-valid-url", false, "", true},
		{"reject http in production", "http://infocraft.vn", true, "", true},
		{"reject ftp scheme", "ftp://infocraft.vn", false, "", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := config.ParseAndValidateOrigin(tt.origin, tt.isProduction)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ParseAndValidateOrigin(%q, %v) err = %v, wantErr = %v", tt.origin, tt.isProduction, err, tt.wantErr)
			}
			if !tt.wantErr && got != tt.wantNorm {
				t.Errorf("ParseAndValidateOrigin(%q, %v) = %q, want %q", tt.origin, tt.isProduction, got, tt.wantNorm)
			}
		})
	}
}

// R07-T03: mock=true + key; mock=false/unset + key
func TestImageProviderMode_WithKey(t *testing.T) {
	t.Run("mock=true with key prioritizes mock", func(t *testing.T) {
		cfg, err := config.LoadRuntimeConfig(mockEnv(map[string]string{
			"USE_MOCK_IMAGE_ADAPTER": "true",
			"GPTI2_API_KEY":          "sk-test-secret-key-12345",
		}))
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if cfg.ImageProviderMode != config.ProviderModeMock {
			t.Errorf("expected ImageProviderMode mock, got %s", cfg.ImageProviderMode)
		}
	})

	t.Run("mock=false with key selects real provider", func(t *testing.T) {
		cfg, err := config.LoadRuntimeConfig(mockEnv(map[string]string{
			"USE_MOCK_IMAGE_ADAPTER": "false",
			"GPTI2_API_KEY":          "sk-test-secret-key-12345",
		}))
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if cfg.ImageProviderMode != config.ProviderModeReal {
			t.Errorf("expected ImageProviderMode real, got %s", cfg.ImageProviderMode)
		}
	})

	t.Run("mock=unset with key selects real provider", func(t *testing.T) {
		cfg, err := config.LoadRuntimeConfig(mockEnv(map[string]string{
			"GPTI2_API_KEY": "sk-test-secret-key-12345",
		}))
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if cfg.ImageProviderMode != config.ProviderModeReal {
			t.Errorf("expected ImageProviderMode real, got %s", cfg.ImageProviderMode)
		}
	})
}

// R07-T04: missing key + mock=false/unset results in unavailable mode
func TestImageProviderMode_MissingKey(t *testing.T) {
	t.Run("missing key and mock unset", func(t *testing.T) {
		cfg, err := config.LoadRuntimeConfig(mockEnv(map[string]string{
			"GPTI2_API_KEY": "",
		}))
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if cfg.ImageProviderMode != config.ProviderModeUnavailable {
			t.Errorf("expected unavailable mode, got %s", cfg.ImageProviderMode)
		}
	})

	t.Run("missing key and mock false", func(t *testing.T) {
		cfg, err := config.LoadRuntimeConfig(mockEnv(map[string]string{
			"USE_MOCK_IMAGE_ADAPTER": "false",
			"GPTI2_API_KEY":          "",
		}))
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if cfg.ImageProviderMode != config.ProviderModeUnavailable {
			t.Errorf("expected unavailable mode, got %s", cfg.ImageProviderMode)
		}
	})
}

// R07-T05: bool invalid / production weak cookie / origin / fallback startup fails safe
func TestValidation_FailSafe(t *testing.T) {
	t.Run("invalid boolean fails startup without guessing false", func(t *testing.T) {
		for _, invalid := range []string{"maybe", "disabled", "enabled", "2", "none"} {
			_, err := config.LoadRuntimeConfig(mockEnv(map[string]string{
				"USE_MOCK_IMAGE_ADAPTER": invalid,
			}))
			if err == nil {
				t.Fatalf("expected error for invalid bool %q, got nil", invalid)
			}
			var valErr *config.ValidationError
			if !errors.As(err, &valErr) {
				t.Errorf("expected ValidationError, got %T: %v", err, err)
			}
		}
	})

	t.Run("production weak cookie secure rejected", func(t *testing.T) {
		_, err := config.LoadRuntimeConfig(mockEnv(map[string]string{
			"APP_ENV":              "production",
			"CORS_ALLOWED_ORIGINS": "https://app.infocraft.vn",
			"COOKIE_SECURE":        "false",
		}))
		if err == nil {
			t.Fatal("expected production with COOKIE_SECURE=false to fail")
		}
	})

	t.Run("production weak require origin rejected", func(t *testing.T) {
		_, err := config.LoadRuntimeConfig(mockEnv(map[string]string{
			"APP_ENV":              "production",
			"CORS_ALLOWED_ORIGINS": "https://app.infocraft.vn",
			"REQUIRE_ORIGIN":       "false",
		}))
		if err == nil {
			t.Fatal("expected production with REQUIRE_ORIGIN=false to fail")
		}
	})

	t.Run("production missing CORS allowlist rejected", func(t *testing.T) {
		_, err := config.LoadRuntimeConfig(mockEnv(map[string]string{
			"APP_ENV":              "production",
			"CORS_ALLOWED_ORIGINS": "",
		}))
		if err == nil {
			t.Fatal("expected production with empty CORS_ALLOWED_ORIGINS to fail")
		}
	})

	t.Run("production database fallback rejected", func(t *testing.T) {
		_, err := config.LoadRuntimeConfig(mockEnv(map[string]string{
			"APP_ENV":              "production",
			"CORS_ALLOWED_ORIGINS": "https://app.infocraft.vn",
			"ALLOW_DB_FALLBACK":    "true",
		}))
		var invalid *config.ValidationError
		if !errors.As(err, &invalid) || invalid.Field != "ALLOW_DB_FALLBACK" {
			t.Fatalf("expected production to reject database fallback, got %v", err)
		}
	})

	t.Run("production DEV_MODE fallback rejected", func(t *testing.T) {
		_, err := config.LoadRuntimeConfig(mockEnv(map[string]string{
			"APP_ENV":              "production",
			"CORS_ALLOWED_ORIGINS": "https://app.infocraft.vn",
			"DEV_MODE":             "true",
		}))
		var invalid *config.ValidationError
		if !errors.As(err, &invalid) || invalid.Field != "ALLOW_DB_FALLBACK" {
			t.Fatalf("expected production to reject DEV_MODE fallback, got %v", err)
		}
	})

	t.Run("validation error does not leak secret values", func(t *testing.T) {
		secretKey := "super-secret-api-key-999"
		_, err := config.LoadRuntimeConfig(mockEnv(map[string]string{
			"GPTI2_API_KEY":          secretKey,
			"USE_MOCK_IMAGE_ADAPTER": "invalid-bool",
		}))
		if err == nil {
			t.Fatal("expected error, got nil")
		}
		if strings.Contains(err.Error(), secretKey) {
			t.Fatalf("validation error leaked secret key: %s", err.Error())
		}
	})
}
