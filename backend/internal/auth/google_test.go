package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestSafeDestination(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"", "/projects"},
		{"/projects", "/projects"},
		{"/editor/123", "/editor/123"},
		{"/editor?tab=layers", "/editor?tab=layers"},
		{"//evil.com", "/projects"},
		{"//evil.com/path", "/projects"},
		{"/\\evil.com", "/projects"},
		{"https://evil.com", "/projects"},
		{"http://evil.com", "/projects"},
		{"javascript:alert(1)", "/projects"},
		{"/path\r\nevil", "/projects"},
	}

	for _, tc := range tests {
		got := SafeDestination(tc.input)
		if got != tc.expected {
			t.Errorf("SafeDestination(%q) = %q, want %q", tc.input, got, tc.expected)
		}
	}
}

func TestGoogleAuth_NotConfigured(t *testing.T) {
	service := NewService(nil)
	handler := NewHandler(service)
	// googleCfg is empty

	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/google", nil)
	rec := httptest.NewRecorder()

	handler.GoogleLoginHandler(rec, req)

	if rec.Code != http.StatusFound {
		t.Fatalf("expected status 302, got %d", rec.Code)
	}
	loc := rec.Header().Get("Location")
	if loc != "/login?error=google_not_configured" {
		t.Errorf("unexpected redirect location: %s", loc)
	}
}

func TestGoogleAuth_LoginRedirect(t *testing.T) {
	service := NewService(nil)
	handler := NewHandler(service)
	handler.SetGoogleConfig(GoogleConfig{
		ClientID:     "test-client-id.apps.googleusercontent.com",
		ClientSecret: "test-secret",
		RedirectURL:  "http://localhost:3000/api/v1/auth/google/callback",
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/google?dest=/editor/abc", nil)
	rec := httptest.NewRecorder()

	handler.GoogleLoginHandler(rec, req)

	if rec.Code != http.StatusFound {
		t.Fatalf("expected status 302, got %d", rec.Code)
	}

	// Verify cookie
	cookies := rec.Result().Cookies()
	var stateCookie *http.Cookie
	for _, c := range cookies {
		if c.Name == OAuthStateCookieName {
			stateCookie = c
			break
		}
	}
	if stateCookie == nil {
		t.Fatalf("expected cookie %s to be set", OAuthStateCookieName)
	}

	// Verify redirect URL
	loc := rec.Header().Get("Location")
	u, err := url.Parse(loc)
	if err != nil {
		t.Fatalf("failed to parse redirect URL: %v", err)
	}
	if u.Host != "accounts.google.com" {
		t.Errorf("expected host accounts.google.com, got %s", u.Host)
	}
	q := u.Query()
	if q.Get("client_id") != "test-client-id.apps.googleusercontent.com" {
		t.Errorf("unexpected client_id: %s", q.Get("client_id"))
	}
	if q.Get("redirect_uri") != "http://localhost:3000/api/v1/auth/google/callback" {
		t.Errorf("unexpected redirect_uri: %s", q.Get("redirect_uri"))
	}
	if q.Get("state") == "" {
		t.Error("expected non-empty state param")
	}
}

func TestGoogleAuth_Callback_Error(t *testing.T) {
	service := NewService(nil)
	handler := NewHandler(service)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/google/callback?error=access_denied", nil)
	rec := httptest.NewRecorder()

	handler.GoogleCallbackHandler(rec, req)

	if rec.Code != http.StatusFound {
		t.Fatalf("expected status 302, got %d", rec.Code)
	}
	if rec.Header().Get("Location") != "/login?error=google_cancelled" {
		t.Errorf("unexpected location: %s", rec.Header().Get("Location"))
	}
}

func TestGoogleAuth_Callback_StateMismatch(t *testing.T) {
	service := NewService(nil)
	handler := NewHandler(service)
	handler.SetGoogleConfig(GoogleConfig{
		ClientID:     "test-client-id",
		ClientSecret: "test-secret",
	})

	// Missing state cookie
	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/google/callback?code=foo&state=bar", nil)
	rec := httptest.NewRecorder()

	handler.GoogleCallbackHandler(rec, req)

	if rec.Code != http.StatusFound {
		t.Fatalf("expected status 302, got %d", rec.Code)
	}
	if rec.Header().Get("Location") != "/login?error=google_state_mismatch" {
		t.Errorf("unexpected location: %s", rec.Header().Get("Location"))
	}
}

func TestGoogleConfig_ExchangeCode_And_VerifyIDToken(t *testing.T) {
	// Create mock Google server
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			if r.Method != http.MethodPost {
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token": "mock-access-token-123",
				"token_type":   "Bearer",
				"expires_in":   3600,
				"id_token":     "mock-id-token",
			})
		case "/userinfo":
			authHeader := r.Header.Get("Authorization")
			if authHeader != "Bearer mock-access-token-123" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"sub":            "google-user-123",
				"email":          "testuser@gmail.com",
				"email_verified": true,
				"name":           "Test User",
				"picture":        "https://example.com/pic.jpg",
			})
		case "/tokeninfo":
			idToken := r.URL.Query().Get("id_token")
			if idToken != "valid-id-token" {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":"invalid_token"}`))
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"sub":            "google-user-123",
				"email":          "testuser@gmail.com",
				"email_verified": "true",
				"name":           "Test User",
				"aud":            "my-client-id",
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer mockServer.Close()

	cfg := GoogleConfig{
		ClientID:     "my-client-id",
		ClientSecret: "my-client-secret",
		TokenURL:     mockServer.URL + "/token",
		UserInfoURL:  mockServer.URL + "/userinfo",
		TokenInfoURL: mockServer.URL + "/tokeninfo",
		HTTPClient:   mockServer.Client(),
	}

	ctx := context.Background()

	// 1. Test ExchangeCode
	info, err := cfg.ExchangeCode(ctx, "mock-code", "http://localhost:3000/callback")
	if err != nil {
		t.Fatalf("ExchangeCode failed: %v", err)
	}
	if info.Email != "testuser@gmail.com" {
		t.Errorf("expected email testuser@gmail.com, got %s", info.Email)
	}
	if info.Name != "Test User" {
		t.Errorf("expected name Test User, got %s", info.Name)
	}
	if !info.EmailVerified {
		t.Error("expected email to be verified")
	}

	// 2. Test VerifyIDToken valid
	tokenInfo, err := cfg.VerifyIDToken(ctx, "valid-id-token")
	if err != nil {
		t.Fatalf("VerifyIDToken failed: %v", err)
	}
	if tokenInfo.Email != "testuser@gmail.com" {
		t.Errorf("expected email testuser@gmail.com, got %s", tokenInfo.Email)
	}

	// 3. Test VerifyIDToken invalid
	_, err = cfg.VerifyIDToken(ctx, "invalid-token")
	if err == nil {
		t.Fatal("expected error for invalid token, got nil")
	}
	if !strings.Contains(err.Error(), "invalid google token") {
		t.Errorf("expected ErrGoogleInvalidToken, got %v", err)
	}
}
