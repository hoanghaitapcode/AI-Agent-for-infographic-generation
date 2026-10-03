package auth_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/auth"
	"infocraft.local/api/internal/platform/httpserver"
	"infocraft.local/api/internal/testutil"
)

func TestValidateRegisterInput(t *testing.T) {
	tests := []struct {
		name        string
		email       string
		password    string
		displayName string
		wantErr     bool
	}{
		{"valid", "user@example.com", "password123", "Demo User", false},
		{"valid trim & lowercase", "  User@Example.COM  ", "password123", "  Demo User  ", false},
		{"invalid email empty", "", "password123", "Demo User", true},
		{"invalid email format", "not-an-email", "password123", "Demo User", true},
		{"invalid short password", "user@example.com", "short", "Demo User", true},
		{"invalid empty display name", "user@example.com", "password123", "   ", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cleanEmail, cleanName, err := auth.ValidateRegisterInput(tt.email, tt.password, tt.displayName)
			if (err != nil) != tt.wantErr {
				t.Fatalf("expected error: %v, got: %v", tt.wantErr, err)
			}
			if !tt.wantErr {
				if cleanEmail == "" || cleanName == "" {
					t.Fatalf("unexpected empty cleaned fields")
				}
			}
		})
	}
}

func TestGenerateAndHashToken(t *testing.T) {
	rawToken, tokenHash, err := auth.GenerateToken()
	if err != nil {
		t.Fatalf("generate token: %v", err)
	}
	if len(rawToken) != 64 {
		t.Errorf("expected 64 chars raw token hex, got %d", len(rawToken))
	}
	if len(tokenHash) != 64 {
		t.Errorf("expected 64 chars token hash hex, got %d", len(tokenHash))
	}
	if auth.HashToken(rawToken) != tokenHash {
		t.Errorf("HashToken mismatch with generated hash")
	}
}

func TestCSRFProtectionMiddleware(t *testing.T) {
	allowedOrigins := []string{"http://localhost:3000"}
	csrfMiddleware := auth.CSRFProtection(allowedOrigins)

	dummyHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	handler := csrfMiddleware(dummyHandler)

	t.Run("GET mutation bypasses CSRF", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/v1/anything", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("expected 200, got %d", rec.Code)
		}
	})

	t.Run("POST with trusted Origin succeeds", func(t *testing.T) {
		req := httptest.NewRequest("POST", "/api/v1/anything", nil)
		req.Header.Set("Origin", "http://localhost:3000")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("expected 200, got %d", rec.Code)
		}
	})

	t.Run("POST with untrusted Origin returns 403 Forbidden", func(t *testing.T) {
		req := httptest.NewRequest("POST", "/api/v1/anything", nil)
		req.Header.Set("Origin", "https://malicious-site.com")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("expected 403, got %d", rec.Code)
		}

		var body map[string]map[string]string
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("json parse error: %v", err)
		}
		if body["error"]["code"] != "forbidden" {
			t.Errorf("expected code forbidden, got %v", body["error"]["code"])
		}
	})

	t.Run("POST with trusted Referer succeeds", func(t *testing.T) {
		req := httptest.NewRequest("POST", "/api/v1/anything", nil)
		req.Header.Set("Referer", "http://localhost:3000/dashboard/projects")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("expected 200, got %d", rec.Code)
		}
	})

	t.Run("POST in strict mode without Origin returns 403", func(t *testing.T) {
		t.Setenv("REQUIRE_ORIGIN", "true")
		req := httptest.NewRequest("POST", "/api/v1/anything", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("expected 403, got %d", rec.Code)
		}
	})
}

func TestAuthPostgreSQLFlow(t *testing.T) {
	pool := testutil.Database(t)

	authService := auth.NewService(pool)
	server := httptest.NewServer(httpserver.New(pool, auth.RequireAuth(authService)))
	defer server.Close()

	client := server.Client()
	uniqueID := time.Now().UnixNano()
	email := "test-" + testutil.ID(pgtype.UUID{Bytes: [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, byte(uniqueID % 256)}, Valid: true}) + "@infocraft.test"
	password := "StrongPassword123!"
	displayName := "Test User Auth"

	// Cleanup user on test exit
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = pool.Exec(ctx, "DELETE FROM public.users WHERE email = $1", email)
	})

	// 1. Register new user
	t.Run("Register creates user and sets session cookie", func(t *testing.T) {
		reqBody, _ := json.Marshal(map[string]string{
			"email":       email,
			"password":    password,
			"displayName": displayName,
		})
		req, _ := http.NewRequest("POST", server.URL+"/api/v1/auth/register", bytes.NewReader(reqBody))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "http://localhost:3000")

		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("register request: %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("expected 201, got %d", resp.StatusCode)
		}

		var res struct {
			Message string            `json:"message"`
			User    auth.UserResponse `json:"user"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
			t.Fatalf("decode register response: %v", err)
		}
		if res.User.Email != email || res.User.DisplayName != displayName {
			t.Errorf("mismatched user: %+v", res.User)
		}

		// Verify cookie
		cookies := resp.Cookies()
		var sessionCookie *http.Cookie
		for _, c := range cookies {
			if c.Name == auth.SessionCookieName {
				sessionCookie = c
				break
			}
		}
		if sessionCookie == nil || sessionCookie.Value == "" {
			t.Fatalf("missing session cookie in register response")
		}
		if !sessionCookie.HttpOnly {
			t.Errorf("session cookie must be HttpOnly")
		}

		// Verify DB contains password hash and token hash (not plain text)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		var pwdHash string
		err = pool.QueryRow(ctx, "SELECT password_hash FROM public.users WHERE email = $1", email).Scan(&pwdHash)
		if err != nil {
			t.Fatalf("query password hash: %v", err)
		}
		if pwdHash == password || len(pwdHash) < 20 {
			t.Errorf("password must be securely hashed, got: %s", pwdHash)
		}

		var sessionCount int
		tokenHash := auth.HashToken(sessionCookie.Value)
		err = pool.QueryRow(ctx, "SELECT count(*) FROM public.sessions WHERE token_hash = $1", tokenHash).Scan(&sessionCount)
		if err != nil || sessionCount != 1 {
			t.Errorf("expected 1 session matching token hash, got %d (err: %v)", sessionCount, err)
		}
	})

	// 2. Register duplicate email returns 409 Conflict
	t.Run("Register duplicate email returns 409", func(t *testing.T) {
		reqBody, _ := json.Marshal(map[string]string{
			"email":       email,
			"password":    "AnotherPass123!",
			"displayName": "Duplicate Email",
		})
		req, _ := http.NewRequest("POST", server.URL+"/api/v1/auth/register", bytes.NewReader(reqBody))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "http://localhost:3000")

		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("register req: %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusConflict {
			t.Errorf("expected 409 for duplicate email, got %d", resp.StatusCode)
		}
	})

	// 3. Login wrong password returns 401
	t.Run("Login wrong password returns 401", func(t *testing.T) {
		reqBody, _ := json.Marshal(map[string]string{
			"email":    email,
			"password": "WrongPassword123!",
		})
		req, _ := http.NewRequest("POST", server.URL+"/api/v1/auth/login", bytes.NewReader(reqBody))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "http://localhost:3000")

		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("login req: %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("expected 401 for wrong password, got %d", resp.StatusCode)
		}
	})

	// 4. Disabled seed account cannot login (AC 5)
	t.Run("Disabled seed account returns 401", func(t *testing.T) {
		// Test against the seed account in db/seed.sql or a disabled account
		reqBody, _ := json.Marshal(map[string]string{
			"email":    "seed@infocraft.local",
			"password": "disabled-seed-account-no-login",
		})
		req, _ := http.NewRequest("POST", server.URL+"/api/v1/auth/login", bytes.NewReader(reqBody))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "http://localhost:3000")

		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("login req: %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("expected 401 for disabled seed account, got %d", resp.StatusCode)
		}
	})

	// 5. Successful login returns cookie and /me responds
	var validCookie *http.Cookie
	t.Run("Login success and GET /me returns user info", func(t *testing.T) {
		reqBody, _ := json.Marshal(map[string]string{
			"email":    email,
			"password": password,
		})
		req, _ := http.NewRequest("POST", server.URL+"/api/v1/auth/login", bytes.NewReader(reqBody))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "http://localhost:3000")

		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("login req: %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200, got %d", resp.StatusCode)
		}

		for _, c := range resp.Cookies() {
			if c.Name == auth.SessionCookieName {
				validCookie = c
				break
			}
		}
		if validCookie == nil {
			t.Fatalf("expected session cookie from login")
		}

		// Call GET /api/v1/auth/me
		meReq, _ := http.NewRequest("GET", server.URL+"/api/v1/auth/me", nil)
		meReq.AddCookie(validCookie)

		meResp, err := client.Do(meReq)
		if err != nil {
			t.Fatalf("me req: %v", err)
		}
		defer meResp.Body.Close()

		if meResp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200 for /me, got %d", meResp.StatusCode)
		}

		var meResult struct {
			User auth.UserResponse `json:"user"`
		}
		if err := json.NewDecoder(meResp.Body).Decode(&meResult); err != nil {
			t.Fatalf("decode me response: %v", err)
		}
		if meResult.User.Email != email {
			t.Errorf("expected email %s, got %s", email, meResult.User.Email)
		}
	})

	// 6. Logout invalidates session
	t.Run("Logout clears cookie and invalidates session in DB", func(t *testing.T) {
		if validCookie == nil {
			t.Skip("validCookie is nil")
		}

		logoutReq, _ := http.NewRequest("POST", server.URL+"/api/v1/auth/logout", nil)
		logoutReq.AddCookie(validCookie)
		logoutReq.Header.Set("Origin", "http://localhost:3000")

		logoutResp, err := client.Do(logoutReq)
		if err != nil {
			t.Fatalf("logout req: %v", err)
		}
		defer logoutResp.Body.Close()

		if logoutResp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200 for logout, got %d", logoutResp.StatusCode)
		}

		// Subsequent /me with the same cookie must be 401
		meReq, _ := http.NewRequest("GET", server.URL+"/api/v1/auth/me", nil)
		meReq.AddCookie(validCookie)

		meResp, err := client.Do(meReq)
		if err != nil {
			t.Fatalf("me req: %v", err)
		}
		defer meResp.Body.Close()

		if meResp.StatusCode != http.StatusUnauthorized {
			t.Errorf("expected 401 after logout, got %d", meResp.StatusCode)
		}
	})
}
