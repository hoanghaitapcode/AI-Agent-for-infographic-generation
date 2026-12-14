package auth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"infocraft.local/api/internal/testutil"
)

func TestGoogleIdentityRequiresPasswordToLinkExistingAccount(t *testing.T) {
	pool := testutil.Database(t)
	ctx := context.Background()
	service := NewService(pool)
	stamp := time.Now().UnixNano()
	email := fmt.Sprintf("google-link-%d@infocraft.test", stamp)
	otherEmail := fmt.Sprintf("google-new-%d@infocraft.test", stamp)
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, "DELETE FROM public.users WHERE email IN ($1, $2)", email, otherEmail)
	})
	const password = "Existing password 123"
	local, _, _, err := service.Register(ctx, email, password, "Local user")
	if err != nil {
		t.Fatal(err)
	}
	info := GoogleUserInfo{Sub: fmt.Sprintf("google-%d", stamp), Email: email, EmailVerified: true, Name: "Google user"}
	newInfo := GoogleUserInfo{Sub: info.Sub + "-new", Email: otherEmail, EmailVerified: true, Name: "New Google user"}
	other, _, _, err := service.LoginOrRegisterOAuth(ctx, newInfo)
	if err != nil || other == nil || other.ID == local.ID {
		t.Fatalf("new independent Google account: user=%+v err=%v", other, err)
	}

	google := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"aud": "test-google-client", "sub": info.Sub, "email": info.Email,
			"email_verified": true, "name": info.Name,
		})
	}))
	defer google.Close()
	handler := NewHandler(service)
	handler.SetGoogleConfig(GoogleConfig{
		ClientID: "test-google-client", ClientSecret: "test-google-secret",
		TokenInfoURL: google.URL, HTTPClient: google.Client(),
	})
	googleRes := httptest.NewRecorder()
	handler.GoogleTokenHandler(googleRes, httptest.NewRequest(http.MethodPost, "/api/v1/auth/google",
		strings.NewReader(`{"idToken":"verified-google-token"}`)))
	if googleRes.Code != http.StatusConflict || !strings.Contains(googleRes.Body.String(), "account_link_required") {
		t.Fatalf("email match must require linking: %d %s", googleRes.Code, googleRes.Body.String())
	}
	var proof *http.Cookie
	for _, cookie := range googleRes.Result().Cookies() {
		if cookie.Name == SessionCookieName {
			t.Fatal("email match issued a session before password verification")
		}
		if cookie.Name == googleLinkCookie {
			proof = cookie
		}
	}
	if proof == nil || !proof.HttpOnly || proof.MaxAge <= 0 {
		t.Fatal("expected short-lived HttpOnly link proof")
	}
	login := func(password string, cookie *http.Cookie) *httptest.ResponseRecorder {
		body, _ := json.Marshal(LoginRequest{Email: email, Password: password, LinkGoogle: true})
		request := httptest.NewRequest(http.MethodPost, googleLinkPath, strings.NewReader(string(body)))
		if cookie != nil {
			request.AddCookie(cookie)
		}
		response := httptest.NewRecorder()
		handler.LoginHandler(response, request)
		return response
	}
	if response := login(password, nil); response.Code != http.StatusConflict {
		t.Fatalf("password alone linked Google: %d", response.Code)
	}
	if response := login("wrong password", proof); response.Code != http.StatusUnauthorized {
		t.Fatalf("wrong password linked Google: %d", response.Code)
	}
	if response := login(password, proof); response.Code != http.StatusOK {
		t.Fatalf("valid Google proof and password could not link: %d %s", response.Code, response.Body.String())
	}

	info.Email = otherEmail // The subject decides which account is authenticated.
	linked, token, _, err := service.LoginOrRegisterOAuth(ctx, info)
	if err != nil || linked == nil || linked.ID != local.ID || token == "" {
		t.Fatalf("linked Google login did not return the original account: user=%+v err=%v", linked, err)
	}
	info.Email, info.Sub = email, info.Sub+"-different"
	if _, token, _, err := service.LoginOrRegisterOAuth(ctx, info); !errors.Is(err, ErrOAuthLinkRequired) || token != "" {
		t.Fatalf("unlinked subject was accepted by email: %v", err)
	}
}

func TestGoogleLinkProofRejectsTamperingAndExpiry(t *testing.T) {
	handler := NewHandler(nil)
	handler.SetGoogleConfig(GoogleConfig{ClientID: "test-id", ClientSecret: "test-secret"})
	info := GoogleUserInfo{Sub: "test-user", Email: "test@infocraft.test", EmailVerified: true}
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, googleLinkPath, nil)
	if err := handler.setGoogleLinkProof(response, request, info); err != nil {
		t.Fatal(err)
	}
	cookie := response.Result().Cookies()[0]
	request.AddCookie(cookie)
	if proof, err := handler.readGoogleLinkProof(request); err != nil || proof.Subject != info.Sub {
		t.Fatalf("valid proof did not verify: %v", err)
	}
	request = httptest.NewRequest(http.MethodPost, googleLinkPath, nil)
	cookie.Value = "a" + cookie.Value
	request.AddCookie(cookie)
	if _, err := handler.readGoogleLinkProof(request); !errors.Is(err, errGoogleLinkProof) {
		t.Fatalf("tampered proof accepted: %v", err)
	}
	expired, err := json.Marshal(googleLinkProof{
		Subject: info.Sub, Email: info.Email, Expires: time.Now().Add(-time.Minute).Unix(),
	})
	if err != nil {
		t.Fatal(err)
	}
	payload := base64.RawURLEncoding.EncodeToString(expired)
	cookie.Value = payload + "." + base64.RawURLEncoding.EncodeToString(googleLinkMAC("test-secret", payload))
	request = httptest.NewRequest(http.MethodPost, googleLinkPath, nil)
	request.AddCookie(cookie)
	if _, err := handler.readGoogleLinkProof(request); !errors.Is(err, errGoogleLinkProof) {
		t.Fatalf("expired proof accepted: %v", err)
	}
}
