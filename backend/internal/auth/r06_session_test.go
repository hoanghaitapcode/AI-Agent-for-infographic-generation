package auth_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/auth"
	"infocraft.local/api/internal/platform/httpserver"
	"infocraft.local/api/internal/testutil"
)

type mockSessionRepo struct {
	mu          sync.Mutex
	lookupFunc  func(ctx context.Context, tokenHash string) (*auth.SessionUser, error)
	revokeFunc  func(ctx context.Context, tokenHash string) error
	lookupCalls int
	revokeCalls int
}

func (m *mockSessionRepo) Lookup(ctx context.Context, tokenHash string) (*auth.SessionUser, error) {
	m.mu.Lock()
	m.lookupCalls++
	fn := m.lookupFunc
	m.mu.Unlock()
	if fn != nil {
		return fn(ctx, tokenHash)
	}
	return nil, auth.ErrSessionNotFound
}

func (m *mockSessionRepo) Revoke(ctx context.Context, tokenHash string) error {
	m.mu.Lock()
	m.revokeCalls++
	fn := m.revokeFunc
	m.mu.Unlock()
	if fn != nil {
		return fn(ctx, tokenHash)
	}
	return nil
}

type errorResponse struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// R06-T01: missing/invalid/expired token returns 401 without leaking DB details
func TestR06_T01_MissingInvalidExpiredToken(t *testing.T) {
	mockRepo := &mockSessionRepo{
		lookupFunc: func(ctx context.Context, tokenHash string) (*auth.SessionUser, error) {
			return nil, auth.ErrSessionNotFound
		},
	}
	svc := auth.NewServiceWithSessionRepo(nil, mockRepo)
	handler := auth.NewHandler(svc)
	requireAuth := auth.RequireAuth(svc)

	protected := requireAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	t.Run("missing token returns 401 unauthenticated", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/v1/protected", nil)
		rec := httptest.NewRecorder()
		protected.ServeHTTP(rec, req)

		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", rec.Code)
		}
		var errResp errorResponse
		_ = json.Unmarshal(rec.Body.Bytes(), &errResp)
		if errResp.Error.Code != "unauthenticated" {
			t.Errorf("expected code unauthenticated, got %s", errResp.Error.Code)
		}
	})

	t.Run("invalid/expired token returns 401 unauthenticated without DB leak", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/v1/protected", nil)
		req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: "invalid-token-123"})
		rec := httptest.NewRecorder()
		protected.ServeHTTP(rec, req)

		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", rec.Code)
		}
		var errResp errorResponse
		_ = json.Unmarshal(rec.Body.Bytes(), &errResp)
		if errResp.Error.Code != "unauthenticated" {
			t.Errorf("expected code unauthenticated, got %s", errResp.Error.Code)
		}
		if strings.Contains(strings.ToLower(rec.Body.String()), "database") ||
			strings.Contains(strings.ToLower(rec.Body.String()), "sql") ||
			strings.Contains(strings.ToLower(rec.Body.String()), "pgx") {
			t.Errorf("DB details leaked in response: %s", rec.Body.String())
		}
	})

	t.Run("MeHandler returns 401 unauthenticated for invalid token", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/v1/auth/me", nil)
		req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: "non-existent-token"})
		rec := httptest.NewRecorder()
		handler.MeHandler(rec, req)

		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", rec.Code)
		}
		var errResp errorResponse
		_ = json.Unmarshal(rec.Body.Bytes(), &errResp)
		if errResp.Error.Code != "unauthenticated" {
			t.Errorf("expected code unauthenticated, got %s", errResp.Error.Code)
		}
	})
}

// R06-T02: disabled user returns same 401 account_disabled on /me and protected routes
func TestR06_T02_DisabledUserConsistency(t *testing.T) {
	mockRepo := &mockSessionRepo{
		lookupFunc: func(ctx context.Context, tokenHash string) (*auth.SessionUser, error) {
			return &auth.SessionUser{
				SessionID:   "sess-disabled",
				UserIDStr:   "11111111-1111-1111-1111-111111111111",
				Email:       "disabled@infocraft.test",
				DisplayName: "Disabled User",
				UserStatus:  "disabled",
			}, nil
		},
	}
	svc := auth.NewServiceWithSessionRepo(nil, mockRepo)
	handler := auth.NewHandler(svc)
	requireAuth := auth.RequireAuth(svc)

	protected := requireAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// Protected route check
	req1 := httptest.NewRequest("GET", "/api/v1/protected", nil)
	req1.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: "valid-token-disabled-user"})
	rec1 := httptest.NewRecorder()
	protected.ServeHTTP(rec1, req1)

	if rec1.Code != http.StatusUnauthorized {
		t.Fatalf("protected route expected 401, got %d", rec1.Code)
	}
	var errResp1 errorResponse
	_ = json.Unmarshal(rec1.Body.Bytes(), &errResp1)
	if errResp1.Error.Code != "account_disabled" {
		t.Errorf("protected route expected code account_disabled, got %s", errResp1.Error.Code)
	}

	// /me handler check
	req2 := httptest.NewRequest("GET", "/api/v1/auth/me", nil)
	req2.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: "valid-token-disabled-user"})
	rec2 := httptest.NewRecorder()
	handler.MeHandler(rec2, req2)

	if rec2.Code != http.StatusUnauthorized {
		t.Fatalf("/me route expected 401, got %d", rec2.Code)
	}
	var errResp2 errorResponse
	_ = json.Unmarshal(rec2.Body.Bytes(), &errResp2)
	if errResp2.Error.Code != "account_disabled" {
		t.Errorf("/me route expected code account_disabled, got %s", errResp2.Error.Code)
	}

	if errResp1.Error.Code != errResp2.Error.Code {
		t.Errorf("mismatch between protected route code (%s) and /me code (%s)", errResp1.Error.Code, errResp2.Error.Code)
	}
}

// R06-T03: pool nil / connection timeout / query unavailable returns 503 dependency_unavailable
func TestR06_T03_DependencyUnavailable(t *testing.T) {
	t.Run("nil query store with token returns 503", func(t *testing.T) {
		svc := auth.NewService(nil)
		requireAuth := auth.RequireAuth(svc)

		protected := requireAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))

		req := httptest.NewRequest("GET", "/api/v1/protected", nil)
		req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: "any-token"})
		rec := httptest.NewRecorder()
		protected.ServeHTTP(rec, req)

		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("expected 503, got %d", rec.Code)
		}
		var errResp errorResponse
		_ = json.Unmarshal(rec.Body.Bytes(), &errResp)
		if errResp.Error.Code != "dependency_unavailable" {
			t.Errorf("expected code dependency_unavailable, got %s", errResp.Error.Code)
		}
	})

	t.Run("connection timeout/canceled context returns 503", func(t *testing.T) {
		mockRepo := &mockSessionRepo{
			lookupFunc: func(ctx context.Context, tokenHash string) (*auth.SessionUser, error) {
				return nil, auth.ErrDependencyUnavailable
			},
		}
		svc := auth.NewServiceWithSessionRepo(nil, mockRepo)
		requireAuth := auth.RequireAuth(svc)

		protected := requireAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))

		req := httptest.NewRequest("GET", "/api/v1/protected", nil)
		req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: "any-token"})
		rec := httptest.NewRecorder()
		protected.ServeHTTP(rec, req)

		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("expected 503, got %d", rec.Code)
		}
		var errResp errorResponse
		_ = json.Unmarshal(rec.Body.Bytes(), &errResp)
		if errResp.Error.Code != "dependency_unavailable" {
			t.Errorf("expected code dependency_unavailable, got %s", errResp.Error.Code)
		}
	})
}

// R06-T04: unexpected repository error returns 500 safe internal_error with cause redacted
func TestR06_T04_UnexpectedRepositoryError(t *testing.T) {
	sensitiveDBMsg := "FATAL: password authentication failed for user superadmin on 10.0.0.1:5432"
	mockRepo := &mockSessionRepo{
		lookupFunc: func(ctx context.Context, tokenHash string) (*auth.SessionUser, error) {
			return nil, auth.ClassifyDBError(errors.New(sensitiveDBMsg))
		},
	}
	svc := auth.NewServiceWithSessionRepo(nil, mockRepo)
	requireAuth := auth.RequireAuth(svc)

	protected := requireAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest("GET", "/api/v1/protected", nil)
	req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: "some-token"})
	rec := httptest.NewRecorder()
	protected.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
	var errResp errorResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &errResp)
	if errResp.Error.Code != "internal_error" {
		t.Errorf("expected code internal_error, got %s", errResp.Error.Code)
	}
	if strings.Contains(rec.Body.String(), "superadmin") || strings.Contains(rec.Body.String(), "10.0.0.1") {
		t.Errorf("sensitive DB message leaked: %s", rec.Body.String())
	}
}

// R06-T05: logout valid/expired/missing token is idempotent 200 + cookie clear
func TestR06_T05_LogoutIdempotent(t *testing.T) {
	mockRepo := &mockSessionRepo{
		revokeFunc: func(ctx context.Context, tokenHash string) error {
			return nil
		},
	}
	svc := auth.NewServiceWithSessionRepo(nil, mockRepo)
	handler := auth.NewHandler(svc)

	assertClearedCookie := func(t *testing.T, rec *httptest.ResponseRecorder) {
		t.Helper()
		cookies := rec.Result().Cookies()
		var sessionCookie *http.Cookie
		for _, c := range cookies {
			if c.Name == auth.SessionCookieName {
				sessionCookie = c
				break
			}
		}
		if sessionCookie == nil {
			t.Fatalf("expected Set-Cookie header for %s", auth.SessionCookieName)
		}
		if sessionCookie.MaxAge > 0 {
			t.Errorf("expected MaxAge <= 0 for cookie clearance, got %d", sessionCookie.MaxAge)
		}
	}

	t.Run("logout with valid token returns 200 and clears cookie", func(t *testing.T) {
		req := httptest.NewRequest("POST", "/api/v1/auth/logout", nil)
		req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: "valid-token-xyz"})
		rec := httptest.NewRecorder()
		handler.LogoutHandler(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		assertClearedCookie(t, rec)
	})

	t.Run("logout with missing token returns 200 and clears cookie without DB access", func(t *testing.T) {
		revokeBefore := mockRepo.revokeCalls
		req := httptest.NewRequest("POST", "/api/v1/auth/logout", nil)
		rec := httptest.NewRecorder()
		handler.LogoutHandler(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		assertClearedCookie(t, rec)
		if mockRepo.revokeCalls != revokeBefore {
			t.Errorf("expected no DB revoke call when token is missing, calls: %d", mockRepo.revokeCalls-revokeBefore)
		}
	})

	t.Run("logout with non-existent/expired token returns 200 and clears cookie", func(t *testing.T) {
		mockRepo.revokeFunc = func(ctx context.Context, tokenHash string) error {
			return auth.ErrSessionNotFound
		}
		req := httptest.NewRequest("POST", "/api/v1/auth/logout", nil)
		req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: "expired-token-456"})
		rec := httptest.NewRecorder()
		handler.LogoutHandler(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		assertClearedCookie(t, rec)
	})
}

// R06-T06: revoke DB failure returns 503 keeping cookie; subsequent retry success clears cookie
func TestR06_T06_RevokeFailureThenRetry(t *testing.T) {
	failOnce := true
	mockRepo := &mockSessionRepo{
		revokeFunc: func(ctx context.Context, tokenHash string) error {
			if failOnce {
				return auth.ErrDependencyUnavailable
			}
			return nil
		},
	}
	svc := auth.NewServiceWithSessionRepo(nil, mockRepo)
	handler := auth.NewHandler(svc)

	// 1. First attempt fails with 503
	req1 := httptest.NewRequest("POST", "/api/v1/auth/logout", nil)
	req1.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: "sample-token-abc"})
	rec1 := httptest.NewRecorder()
	handler.LogoutHandler(rec1, req1)

	if rec1.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", rec1.Code)
	}

	// Must NOT send cookie clear header on failure
	for _, c := range rec1.Result().Cookies() {
		if c.Name == auth.SessionCookieName {
			t.Errorf("cookie must NOT be cleared when revoke fails with 503")
		}
	}

	// 2. Retry succeeds with 200 and clears cookie
	failOnce = false
	req2 := httptest.NewRequest("POST", "/api/v1/auth/logout", nil)
	req2.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: "sample-token-abc"})
	rec2 := httptest.NewRecorder()
	handler.LogoutHandler(rec2, req2)

	if rec2.Code != http.StatusOK {
		t.Fatalf("expected 200 on retry, got %d", rec2.Code)
	}
	cleared := false
	for _, c := range rec2.Result().Cookies() {
		if c.Name == auth.SessionCookieName && c.MaxAge <= 0 {
			cleared = true
			break
		}
	}
	if !cleared {
		t.Errorf("expected session cookie to be cleared on retry success")
	}
}

// R06-T07: /me via verified middleware avoids duplicate session lookup
func TestR06_T07_MeHandlerContextReuse(t *testing.T) {
	mockRepo := &mockSessionRepo{
		lookupFunc: func(ctx context.Context, tokenHash string) (*auth.SessionUser, error) {
			return &auth.SessionUser{
				SessionID:   "sess-single-lookup",
				UserIDStr:   "22222222-2222-2222-2222-222222222222",
				Email:       "reuse@infocraft.test",
				DisplayName: "Reuse Context",
				UserStatus:  "active",
			}, nil
		},
	}
	svc := auth.NewServiceWithSessionRepo(nil, mockRepo)
	handler := auth.NewHandler(svc)
	requireAuth := auth.RequireAuth(svc)

	pipeline := requireAuth(http.HandlerFunc(handler.MeHandler))

	req := httptest.NewRequest("GET", "/api/v1/auth/me", nil)
	req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: "token-for-reuse"})
	rec := httptest.NewRecorder()
	pipeline.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	if mockRepo.lookupCalls != 1 {
		t.Fatalf("expected exactly 1 repository lookup call, got %d", mockRepo.lookupCalls)
	}
}

// R06-T08: PostgreSQL integration test
func TestR06_T08_PostgreSQLIntegration(t *testing.T) {
	pool := testutil.Database(t)

	authService := auth.NewService(pool)
	server := httptest.NewServer(httpserver.New(pool, auth.RequireAuth(authService)))
	defer server.Close()

	client := server.Client()
	uniqueID := time.Now().UnixNano()
	email := "r06-" + testutil.ID(pgtype.UUID{Bytes: [16]byte{2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, byte(uniqueID % 256)}, Valid: true}) + "@infocraft.test"
	password := "Password123!"
	displayName := "R06 Tester"

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = pool.Exec(ctx, "DELETE FROM public.users WHERE email = $1", email)
	})

	// 1. Register
	reqBody, _ := json.Marshal(map[string]string{
		"email":       email,
		"password":    password,
		"displayName": displayName,
	})
	req, _ := http.NewRequest("POST", server.URL+"/api/v1/auth/register", strings.NewReader(string(reqBody)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://localhost:3000")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("register failed: %v", err)
	}
	defer resp.Body.Close()

	var sessionCookie *http.Cookie
	for _, c := range resp.Cookies() {
		if c.Name == auth.SessionCookieName {
			sessionCookie = c
			break
		}
	}
	if sessionCookie == nil {
		t.Fatalf("missing session cookie")
	}

	// 2. /me with valid cookie
	meReq, _ := http.NewRequest("GET", server.URL+"/api/v1/auth/me", nil)
	meReq.AddCookie(sessionCookie)
	meResp, err := client.Do(meReq)
	if err != nil {
		t.Fatalf("/me request failed: %v", err)
	}
	defer meResp.Body.Close()
	if meResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /me, got %d", meResp.StatusCode)
	}

	// 3. Logout with valid cookie
	logoutReq, _ := http.NewRequest("POST", server.URL+"/api/v1/auth/logout", nil)
	logoutReq.Header.Set("Origin", "http://localhost:3000")
	logoutReq.AddCookie(sessionCookie)
	logoutResp, err := client.Do(logoutReq)
	if err != nil {
		t.Fatalf("logout failed: %v", err)
	}
	defer logoutResp.Body.Close()
	if logoutResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on logout, got %d", logoutResp.StatusCode)
	}

	// Verify cookie cleared
	cleared := false
	for _, c := range logoutResp.Cookies() {
		if c.Name == auth.SessionCookieName && c.MaxAge <= 0 {
			cleared = true
			break
		}
	}
	if !cleared {
		t.Errorf("logout must clear session cookie")
	}

	// 4. Repeated logout with already-cleared / revoked token is idempotent 200
	repeatReq, _ := http.NewRequest("POST", server.URL+"/api/v1/auth/logout", nil)
	repeatReq.Header.Set("Origin", "http://localhost:3000")
	repeatReq.AddCookie(sessionCookie)
	repeatResp, err := client.Do(repeatReq)
	if err != nil {
		t.Fatalf("repeat logout failed: %v", err)
	}
	defer repeatResp.Body.Close()
	if repeatResp.StatusCode != http.StatusOK {
		t.Fatalf("expected idempotent 200 on repeat logout, got %d", repeatResp.StatusCode)
	}
}
