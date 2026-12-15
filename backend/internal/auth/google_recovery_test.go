package auth

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
	"infocraft.local/api/internal/platform/dbgen"
	"infocraft.local/api/internal/testutil"
)

func TestGoogleRecoveryPreservesLegacyAccountAndProject(t *testing.T) {
	pool := testutil.Database(t)
	ctx := context.Background()
	service := NewService(pool)
	stamp := time.Now().UnixNano()
	info := GoogleUserInfo{Sub: fmt.Sprintf("legacy-google-%d", stamp), Email: fmt.Sprintf("legacy-%d@infocraft.test", stamp), EmailVerified: true}

	// Match the old Google-only signup record, which stored a random password
	// hash and had no way to associate a Google subject with the user row.
	randomPassword := make([]byte, 32)
	if _, err := rand.Read(randomPassword); err != nil {
		t.Fatal(err)
	}
	hash, err := bcrypt.GenerateFromPassword(randomPassword, bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	legacy, err := service.queries.CreateUser(ctx, dbgen.CreateUserParams{
		Email: info.Email, PasswordHash: string(hash), DisplayName: "Legacy Google user", Status: "active",
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, "DELETE FROM public.projects WHERE owner_id = $1", legacy.ID)
		_, _ = pool.Exec(ctx, "DELETE FROM public.users WHERE id = $1", legacy.ID)
	})
	project, err := service.queries.CreateProject(ctx, dbgen.CreateProjectParams{OwnerID: legacy.ID, Name: "Project before migration"})
	if err != nil {
		t.Fatal(err)
	}
	if _, token, _, err := service.LoginOrRegisterOAuth(ctx, info); !errors.Is(err, ErrOAuthLinkRequired) || token != "" {
		t.Fatalf("a Google email match must require additional proof: %v", err)
	}
	_, previousSession, _, err := service.Login(ctx, info.Email, string(randomPassword))
	if err != nil {
		t.Fatal(err)
	}

	handler := NewHandler(service)
	handler.SetGoogleConfig(GoogleConfig{ClientSecret: "test-secret"})
	var sentCode string
	handler.SetRecoveryMailSender(func(_ context.Context, recipient, code string) error {
		if recipient != legacy.Email {
			t.Fatal("recovery must use the address on the existing account")
		}
		sentCode = code
		return nil
	})
	cookieFor := func(profile GoogleUserInfo) *http.Cookie {
		t.Helper()
		res := httptest.NewRecorder()
		if err := handler.setGoogleLinkProof(res, httptest.NewRequest(http.MethodGet, "/google/callback", nil), profile); err != nil {
			t.Fatal(err)
		}
		return res.Result().Cookies()[0]
	}
	request := func(cookie *http.Cookie, body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, GoogleRecoveryPath, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			req.AddCookie(cookie)
		}
		res := httptest.NewRecorder()
		handler.GoogleRecoveryHandler(res, req)
		if res.Code != want {
			t.Fatalf("status %d, want %d: %s", res.Code, want, res.Body)
		}
		return res
	}
	cookie := cookieFor(info)
	request(nil, `{"action":"send"}`, http.StatusConflict)
	sent := request(cookie, `{"action":"send"}`, http.StatusOK)
	if sentCode == "" || strings.Contains(sent.Body.String(), sentCode) {
		t.Fatal("the code must travel only by email")
	}
	request(cookie, `{"action":"send"}`, http.StatusTooManyRequests)
	request(cookie, fmt.Sprintf(`{"action":"verify","code":%q}`, strings.Repeat("0", 64)), http.StatusBadRequest)
	verify := fmt.Sprintf(`{"action":"verify","code":%q}`, sentCode)
	otherGoogle := info
	otherGoogle.Sub += "-other"
	request(cookieFor(otherGoogle), verify, http.StatusBadRequest)
	confirmed := request(cookie, verify, http.StatusOK)
	request(cookie, verify, http.StatusBadRequest)
	if _, _, err := service.ValidateSession(ctx, previousSession); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("recovery must revoke existing sessions: %v", err)
	}
	if _, _, _, err := service.Login(ctx, info.Email, string(randomPassword)); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("recovery must disable the previous password: %v", err)
	}

	var session string
	for _, c := range confirmed.Result().Cookies() {
		if c.Name == SessionCookieName {
			session = c.Value
		}
	}
	user, ownerID, err := service.ValidateSession(ctx, session)
	if err != nil || user.ID != testutil.ID(legacy.ID) || ownerID != legacy.ID {
		t.Fatalf("recovered session must identify the original user: %v", err)
	}
	owned, err := service.queries.GetProjectByIDAndOwner(ctx, dbgen.GetProjectByIDAndOwnerParams{ID: project.ID, OwnerID: ownerID})
	if err != nil || owned.ID != project.ID {
		t.Fatalf("original project must remain accessible: %v", err)
	}
	user, _, _, err = service.LoginOrRegisterOAuth(ctx, info)
	if err != nil || user.ID != testutil.ID(legacy.ID) {
		t.Fatalf("future sign-ins must resolve the original user by subject: %v", err)
	}
	if _, token, _, err := service.LoginOrRegisterOAuth(ctx, otherGoogle); !errors.Is(err, ErrOAuthLinkRequired) || token != "" {
		t.Fatalf("another Google subject cannot sign in by matching email: %v", err)
	}
}
