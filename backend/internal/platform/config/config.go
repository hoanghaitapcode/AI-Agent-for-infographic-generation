package config

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"slices"
	"strings"
)

// AppEnv constants
const (
	EnvDevelopment = "development"
	EnvTest        = "test"
	EnvProduction  = "production"
)

// ImageProviderMode constants
const (
	ProviderModeMock        = "mock"
	ProviderModeReal        = "real"
	ProviderModeUnavailable = "unavailable"
)

// ValidationError represents a configuration validation failure.
// It redacts secrets and values to avoid leaking sensitive information into logs.
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("config validation error: field %q: %s", e.Field, e.Message)
}

// RuntimeConfig represents the validated runtime configuration for InfoCraft API.
type RuntimeConfig struct {
	AppEnv              string   // "development" | "test" | "production"
	APIAddr             string   // e.g. "127.0.0.1:18080"
	DatabaseURL         string   // PostgreSQL connection string
	CORSAllowedOrigins  []string // Normalized exact origins
	MCPWebOrigin        string   // Explicit editor origin, otherwise use the first allowed origin.
	MCPGeminiPlanning   bool
	RequireOrigin       bool   // Whether mutation requests require Origin/Referer
	CookieSecure        bool   // Whether session cookies have Secure flag
	UseMockImageAdapter bool   // Explicit mock flag
	ImageProviderMode   string // "mock" | "real" | "unavailable"
	AllowDBFallback     bool   // Whether to allow startup if DB is down (rejected in production)

	// Asset and Provider settings
	AssetStorageDir           string
	GPTI2APIKey               string
	GPTI2BaseURL              string
	GPTI2ResultOrigins        []string // Exact HTTPS origins trusted for signed result downloads.
	GPTI2Model                string
	GPTI2Quality              string
	GPTI2Size                 string
	TextProvider              string
	GeminiAPIKey              string
	GeminiModel               string
	ImageBYOKBatchEnabled     bool // turn on only after old batch coordinators have drained
	StudioStylesEnabled       bool
	BatchStylesEnabled        bool
	ImageBYOKEnabled          bool // admit new personal jobs only; existing jobs still drain
	ImageCredentialKeyVersion string
	ImageCredentialKeys       map[string]string
	OpenAIImageModel          string
	GeminiImageModel          string
	CloudinaryCloudName       string
	CloudinaryAPIKey          string
	CloudinaryAPISecret       string
	CloudinaryFolder          string

	// Google OAuth settings
	GoogleClientID     string
	GoogleClientSecret string
	RecoveryResendKey  string
	RecoveryMailFrom   string
	GoogleRedirectURL  string
}

// ParseBool parses boolean values supporting true/false, 1/0, yes/no case-insensitively.
// If val is empty, it returns the provided defaultVal.
// If val is non-empty and not recognized, it returns an error.
func ParseBool(fieldName, val string, defaultVal bool) (bool, error) {
	clean := strings.ToLower(strings.TrimSpace(val))
	if clean == "" {
		return defaultVal, nil
	}
	switch clean {
	case "true", "1", "yes":
		return true, nil
	case "false", "0", "no":
		return false, nil
	default:
		return false, &ValidationError{
			Field:   fieldName,
			Message: "must be a valid boolean (true/false, 1/0, yes/no)",
		}
	}
}

// ParseAndValidateOrigin parses, validates, and normalizes an origin string.
// It rejects wildcard, null, userinfo, path, query, fragment, and invalid schemes.
// In production, scheme must be HTTPS.
func ParseAndValidateOrigin(raw string, isProduction bool) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", &ValidationError{Field: "CORS_ALLOWED_ORIGINS", Message: "origin cannot be empty"}
	}
	if strings.EqualFold(raw, "null") {
		return "", &ValidationError{Field: "CORS_ALLOWED_ORIGINS", Message: "origin cannot be null"}
	}
	if strings.Contains(raw, "*") {
		return "", &ValidationError{Field: "CORS_ALLOWED_ORIGINS", Message: "wildcard origin is not allowed"}
	}

	u, err := url.Parse(raw)
	if err != nil {
		return "", &ValidationError{Field: "CORS_ALLOWED_ORIGINS", Message: "invalid origin URL syntax"}
	}

	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", &ValidationError{Field: "CORS_ALLOWED_ORIGINS", Message: "scheme must be http or https"}
	}
	if isProduction && scheme != "https" {
		return "", &ValidationError{Field: "CORS_ALLOWED_ORIGINS", Message: "production origins must use https"}
	}

	if u.User != nil {
		return "", &ValidationError{Field: "CORS_ALLOWED_ORIGINS", Message: "origin cannot contain credentials or userinfo"}
	}

	if u.Path != "" && u.Path != "/" {
		return "", &ValidationError{Field: "CORS_ALLOWED_ORIGINS", Message: "origin cannot contain a path"}
	}

	if u.RawQuery != "" || u.Fragment != "" {
		return "", &ValidationError{Field: "CORS_ALLOWED_ORIGINS", Message: "origin cannot contain query or fragment"}
	}

	host := strings.ToLower(u.Hostname())
	if host == "" {
		return "", &ValidationError{Field: "CORS_ALLOWED_ORIGINS", Message: "origin host cannot be empty"}
	}

	port := u.Port()
	if (scheme == "http" && port == "80") || (scheme == "https" && port == "443") {
		port = ""
	}

	if port != "" {
		return fmt.Sprintf("%s://%s:%s", scheme, host, port), nil
	}
	return fmt.Sprintf("%s://%s", scheme, host), nil
}

// DefaultRuntimeConfig returns standard development defaults.
func DefaultRuntimeConfig() RuntimeConfig {
	return RuntimeConfig{
		AppEnv:              EnvDevelopment,
		APIAddr:             "127.0.0.1:18080",
		DatabaseURL:         "postgres://infocraft:infocraft_local@localhost:5433/infocraft?sslmode=disable",
		CORSAllowedOrigins:  []string{"http://localhost:3000", "http://127.0.0.1:3000"},
		RequireOrigin:       false,
		CookieSecure:        false,
		UseMockImageAdapter: false,
		ImageProviderMode:   ProviderModeUnavailable,
		AllowDBFallback:     false,
		AssetStorageDir:     "./storage/assets",
		TextProvider:        "mock",
	}
}

// LoadRuntimeConfig parses and validates environment variables.
// If env is nil, os.Getenv is used.
func LoadRuntimeConfig(env func(string) string) (RuntimeConfig, error) {
	if env == nil {
		env = os.Getenv
	}

	cfg := RuntimeConfig{}

	// 1. APP_ENV
	appEnv := strings.ToLower(strings.TrimSpace(env("APP_ENV")))
	if appEnv == "" {
		appEnv = EnvDevelopment
	}
	switch appEnv {
	case EnvDevelopment, EnvTest, EnvProduction:
		cfg.AppEnv = appEnv
	default:
		return cfg, &ValidationError{
			Field:   "APP_ENV",
			Message: fmt.Sprintf("unsupported environment %q (must be development, test, or production)", appEnv),
		}
	}
	isProd := cfg.AppEnv == EnvProduction

	// 2. API_ADDR
	apiAddr := strings.TrimSpace(env("API_ADDR"))
	if apiAddr == "" {
		apiAddr = "127.0.0.1:18080"
	}
	cfg.APIAddr = apiAddr

	// 3. DATABASE_URL
	dbURL := strings.TrimSpace(env("DATABASE_URL"))
	if dbURL == "" {
		dbURL = "postgres://infocraft:infocraft_local@localhost:5433/infocraft?sslmode=disable"
	}
	cfg.DatabaseURL = dbURL

	// 4. CORS_ALLOWED_ORIGINS
	corsRaw := strings.TrimSpace(env("CORS_ALLOWED_ORIGINS"))
	if corsRaw == "" {
		if isProd {
			return cfg, &ValidationError{
				Field:   "CORS_ALLOWED_ORIGINS",
				Message: "mandatory nonempty allowlist in production",
			}
		}
		// Dev / test default origins
		cfg.CORSAllowedOrigins = []string{"http://localhost:3000", "http://127.0.0.1:3000"}
	} else {
		parts := strings.Split(corsRaw, ",")
		seen := make(map[string]struct{}, len(parts))
		for _, p := range parts {
			trimmed := strings.TrimSpace(p)
			if trimmed == "" {
				continue
			}
			normalized, err := ParseAndValidateOrigin(trimmed, isProd)
			if err != nil {
				return cfg, err
			}
			if _, exists := seen[normalized]; !exists {
				seen[normalized] = struct{}{}
				cfg.CORSAllowedOrigins = append(cfg.CORSAllowedOrigins, normalized)
			}
		}
		if isProd && len(cfg.CORSAllowedOrigins) == 0 {
			return cfg, &ValidationError{
				Field:   "CORS_ALLOWED_ORIGINS",
				Message: "mandatory nonempty allowlist in production",
			}
		}
	}

	if raw := strings.TrimSpace(env("INFOCRAFT_MCP_WEB_ORIGIN")); raw != "" {
		origin, err := ParseAndValidateOrigin(raw, isProd)
		if err != nil || !slices.Contains(cfg.CORSAllowedOrigins, origin) {
			return cfg, &ValidationError{
				Field:   "INFOCRAFT_MCP_WEB_ORIGIN",
				Message: "must be a valid web origin listed in CORS_ALLOWED_ORIGINS",
			}
		}
		cfg.MCPWebOrigin = origin
	}

	// 5. REQUIRE_ORIGIN
	defaultRequireOrigin := false
	if isProd {
		defaultRequireOrigin = true
	}
	requireOrigin, err := ParseBool("REQUIRE_ORIGIN", env("REQUIRE_ORIGIN"), defaultRequireOrigin)
	if err != nil {
		return cfg, err
	}
	if isProd && !requireOrigin {
		return cfg, &ValidationError{
			Field:   "REQUIRE_ORIGIN",
			Message: "must not be disabled in production",
		}
	}
	cfg.RequireOrigin = requireOrigin

	// 6. COOKIE_SECURE
	defaultCookieSecure := false
	if isProd {
		defaultCookieSecure = true
	}
	cookieSecure, err := ParseBool("COOKIE_SECURE", env("COOKIE_SECURE"), defaultCookieSecure)
	if err != nil {
		return cfg, err
	}
	if isProd && !cookieSecure {
		return cfg, &ValidationError{
			Field:   "COOKIE_SECURE",
			Message: "must be true in production",
		}
	}
	cfg.CookieSecure = cookieSecure

	// 7. ALLOW_DB_FALLBACK / DEV_MODE
	allowFallbackRaw := env("ALLOW_DB_FALLBACK")
	devModeRaw := env("DEV_MODE")

	var allowFallbackVal bool
	if allowFallbackRaw != "" {
		v, err := ParseBool("ALLOW_DB_FALLBACK", allowFallbackRaw, false)
		if err != nil {
			return cfg, err
		}
		allowFallbackVal = v
	}
	if devModeRaw != "" {
		v, err := ParseBool("DEV_MODE", devModeRaw, false)
		if err != nil {
			return cfg, err
		}
		allowFallbackVal = allowFallbackVal || v
	}

	if isProd && allowFallbackVal {
		return cfg, &ValidationError{
			Field:   "ALLOW_DB_FALLBACK",
			Message: "database fallback is not allowed in production",
		}
	}
	cfg.AllowDBFallback = allowFallbackVal

	// 8. USE_MOCK_IMAGE_ADAPTER & ImageProviderMode
	useMock, err := ParseBool("USE_MOCK_IMAGE_ADAPTER", env("USE_MOCK_IMAGE_ADAPTER"), false)
	if err != nil {
		return cfg, err
	}
	cfg.UseMockImageAdapter = useMock

	cfg.GPTI2APIKey = strings.TrimSpace(env("GPTI2_API_KEY"))
	cfg.GPTI2BaseURL = strings.TrimSpace(env("GPTI2_BASE_URL"))
	if raw := strings.TrimSpace(env("GPTI2_RESULT_ORIGINS")); raw != "" {
		for _, entry := range strings.Split(raw, ",") {
			origin, originErr := ParseAndValidateOrigin(entry, true)
			if originErr != nil {
				return cfg, &ValidationError{Field: "GPTI2_RESULT_ORIGINS", Message: "must contain exact HTTPS origins without paths, credentials or wildcards"}
			}
			cfg.GPTI2ResultOrigins = append(cfg.GPTI2ResultOrigins, origin)
		}
	}
	cfg.GPTI2Model = strings.TrimSpace(env("GPTI2_MODEL"))
	cfg.GPTI2Quality = strings.TrimSpace(env("GPTI2_QUALITY"))
	cfg.GPTI2Size = strings.TrimSpace(env("GPTI2_SIZE"))

	if cfg.UseMockImageAdapter {
		cfg.ImageProviderMode = ProviderModeMock
	} else if cfg.GPTI2APIKey != "" {
		cfg.ImageProviderMode = ProviderModeReal
	} else {
		cfg.ImageProviderMode = ProviderModeUnavailable
	}

	// 9. Other optional provider & storage settings
	assetDir := strings.TrimSpace(env("ASSET_STORAGE_DIR"))
	if assetDir == "" {
		assetDir = "./storage/assets"
	}
	cfg.AssetStorageDir = assetDir

	cfg.TextProvider = strings.TrimSpace(env("INFOCRAFT_TEXT_PROVIDER"))
	if cfg.TextProvider == "" {
		cfg.TextProvider = "mock"
	}

	cfg.GeminiAPIKey = strings.TrimSpace(env("GEMINI_API_KEY"))
	cfg.GeminiModel = strings.TrimSpace(env("GEMINI_MODEL"))
	cfg.MCPGeminiPlanning, err = ParseBool("INFOCRAFT_MCP_GEMINI_PLANNING", env("INFOCRAFT_MCP_GEMINI_PLANNING"), false)
	if err != nil {
		return cfg, err
	}
	cfg.OpenAIImageModel = strings.TrimSpace(env("OPENAI_IMAGE_MODEL"))
	cfg.GeminiImageModel = strings.TrimSpace(env("GEMINI_IMAGE_MODEL"))
	cfg.ImageBYOKEnabled, err = ParseBool("IMAGE_BYOK_ENABLED", env("IMAGE_BYOK_ENABLED"), false)
	if err != nil {
		return cfg, err
	}
	cfg.StudioStylesEnabled, err = ParseBool("IMAGE_STYLES_ENABLED", env("IMAGE_STYLES_ENABLED"), true)
	if err != nil {
		return cfg, err
	}
	cfg.BatchStylesEnabled, err = ParseBool("BATCH_STYLES_ENABLED", env("BATCH_STYLES_ENABLED"), true)
	if err != nil {
		return cfg, err
	}
	cfg.ImageBYOKBatchEnabled, err = ParseBool("IMAGE_BYOK_BATCH_ENABLED", env("IMAGE_BYOK_BATCH_ENABLED"), false)
	if err != nil {
		return cfg, err
	}
	cfg.ImageCredentialKeyVersion = strings.TrimSpace(env("IMAGE_CREDENTIAL_KEY_VERSION"))
	keyring := strings.TrimSpace(env("IMAGE_CREDENTIAL_KEYS"))
	if keyring != "" || cfg.ImageCredentialKeyVersion != "" {
		if cfg.ImageCredentialKeyVersion == "" || json.Unmarshal([]byte(keyring), &cfg.ImageCredentialKeys) != nil {
			return cfg, &ValidationError{Field: "IMAGE_CREDENTIAL_KEYS", Message: "configure a versioned JSON keyring and active key version"}
		}
		if _, ok := cfg.ImageCredentialKeys[cfg.ImageCredentialKeyVersion]; !ok {
			return cfg, &ValidationError{Field: "IMAGE_CREDENTIAL_KEYS", Message: "active key version is missing"}
		}
		for _, key := range cfg.ImageCredentialKeys {
			raw, err := base64.StdEncoding.Strict().DecodeString(key)
			if err != nil {
				raw, err = base64.RawStdEncoding.Strict().DecodeString(key)
			}
			if err != nil || len(raw) != 32 {
				return cfg, &ValidationError{Field: "IMAGE_CREDENTIAL_KEYS", Message: "keys must be 32-byte standard-base64 values"}
			}
		}
	}

	cfg.CloudinaryCloudName = strings.TrimSpace(env("CLOUDINARY_CLOUD_NAME"))
	cfg.CloudinaryAPIKey = strings.TrimSpace(env("CLOUDINARY_API_KEY"))
	cfg.CloudinaryAPISecret = strings.TrimSpace(env("CLOUDINARY_API_SECRET"))
	cfg.CloudinaryFolder = strings.TrimSpace(env("CLOUDINARY_FOLDER"))

	cfg.GoogleClientID = strings.TrimSpace(env("GOOGLE_CLIENT_ID"))
	cfg.GoogleClientSecret = strings.TrimSpace(env("GOOGLE_CLIENT_SECRET"))
	cfg.RecoveryResendKey = strings.TrimSpace(env("AUTH_RECOVERY_RESEND_API_KEY"))
	cfg.RecoveryMailFrom = strings.TrimSpace(env("AUTH_RECOVERY_MAIL_FROM"))
	cfg.GoogleRedirectURL = strings.TrimSpace(env("GOOGLE_REDIRECT_URL"))

	return cfg, nil
}
