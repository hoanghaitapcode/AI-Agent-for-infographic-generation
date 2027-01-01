package auth

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"infocraft.local/api/internal/platform/httpapi"
)

const (
	responseMessage = "message"
	responseUser    = "user"
	loginSuccess    = "Login successful"
)

type RegisterRequest struct {
	Email       string `json:"email"`
	Password    string `json:"password"`
	DisplayName string `json:"displayName"`
}

type LoginRequest struct {
	Email      string `json:"email"`
	Password   string `json:"password"`
	LinkGoogle bool   `json:"linkGoogle,omitempty"`
}

type Handler struct {
	service      *Service
	cookieSecure bool
	googleCfg    GoogleConfig
	recoveryMail RecoveryMailSender
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) SetCookieSecure(secure bool) {
	h.cookieSecure = secure
}

func (h *Handler) SetGoogleConfig(cfg GoogleConfig) {
	h.googleCfg = cfg
}

func (h *Handler) isSecure(r *http.Request) bool {
	return h.cookieSecure || isCookieSecure(r)
}

// RegisterHandler handles POST /api/v1/auth/register
func (h *Handler) RegisterHandler(w http.ResponseWriter, r *http.Request) {
	var req RegisterRequest
	if !httpapi.Decode(w, r, &req) {
		return
	}

	user, rawToken, expiresAt, err := h.service.Register(r.Context(), req.Email, req.Password, req.DisplayName)
	if err != nil {
		if errors.Is(err, ErrEmailExists) {
			httpapi.Error(w, http.StatusConflict, "email_exists", "Email này đã được sử dụng.")
			return
		}
		if errors.Is(err, ErrInvalidInput) {
			httpapi.Error(w, http.StatusBadRequest, "invalid_input", err.Error())
			return
		}
		httpapi.ServiceError(w, r, err)
		return
	}

	SetSessionCookieWithSecure(w, r, rawToken, expiresAt, h.isSecure(r))
	httpapi.JSON(w, http.StatusCreated, map[string]any{
		responseMessage: "User registered successfully",
		responseUser:    user,
	})
}

// LoginHandler handles POST /api/v1/auth/login
func (h *Handler) LoginHandler(w http.ResponseWriter, r *http.Request) {
	var req LoginRequest
	if !httpapi.Decode(w, r, &req) {
		return
	}

	var link *googleLinkProof
	if req.LinkGoogle {
		var err error
		link, err = h.readGoogleLinkProof(r)
		if err != nil {
			h.clearGoogleLinkProof(w, r)
			httpapi.Error(w, http.StatusConflict, "google_link_expired", "Start again with Google to link this account.")
			return
		}
	}
	user, rawToken, expiresAt, err := h.service.login(r.Context(), req.Email, req.Password, link)
	if err != nil {
		if errors.Is(err, ErrAccountDisabled) {
			httpapi.Error(w, http.StatusUnauthorized, "account_disabled", "Tài khoản của bạn đã bị vô hiệu hóa.")
			return
		}
		if errors.Is(err, ErrInvalidCredentials) {
			httpapi.Error(w, http.StatusUnauthorized, "invalid_credentials", "Email hoặc mật khẩu không chính xác.")
			return
		}
		if errors.Is(err, ErrGoogleLinkEmailMismatch) || errors.Is(err, ErrGoogleIdentityConflict) {
			httpapi.Error(w, http.StatusConflict, "google_link_conflict", "The verified Google account cannot be linked to this account.")
			return
		}
		httpapi.ServiceError(w, r, err)
		return
	}

	if link != nil {
		h.clearGoogleLinkProof(w, r)
	}
	SetSessionCookieWithSecure(w, r, rawToken, expiresAt, h.isSecure(r))
	httpapi.JSON(w, http.StatusOK, map[string]any{
		responseMessage: loginSuccess,
		responseUser:    user,
	})
}

// MeHandler handles GET /api/v1/auth/me
func (h *Handler) MeHandler(w http.ResponseWriter, r *http.Request) {
	// Tận dụng verified context khi đã qua RequireAuth middleware, tránh query DB hai lần
	if user, ok := UserFromContext(r.Context()); ok {
		httpapi.JSON(w, http.StatusOK, map[string]any{
			responseUser: user,
		})
		return
	}

	rawToken := GetSessionToken(r)
	if rawToken == "" {
		httpapi.Error(w, http.StatusUnauthorized, "unauthenticated", "Authentication required.")
		return
	}

	user, _, err := h.service.ValidateSession(r.Context(), rawToken)
	if err != nil {
		if errors.Is(err, ErrAccountDisabled) {
			httpapi.Error(w, http.StatusUnauthorized, "account_disabled", "Tài khoản của bạn đã bị vô hiệu hóa.")
			return
		}
		if errors.Is(err, ErrDependencyUnavailable) {
			httpapi.Error(w, http.StatusServiceUnavailable, "dependency_unavailable", "Dịch vụ xác thực tạm thời không khả dụng, vui lòng thử lại sau.")
			return
		}
		if errors.Is(err, ErrUnauthenticated) {
			httpapi.Error(w, http.StatusUnauthorized, "unauthenticated", "Authentication required.")
			return
		}
		httpapi.ServiceError(w, r, err)
		return
	}

	httpapi.JSON(w, http.StatusOK, map[string]any{
		responseUser: user,
	})
}

// LogoutHandler handles POST /api/v1/auth/logout
func (h *Handler) LogoutHandler(w http.ResponseWriter, r *http.Request) {
	rawToken := GetSessionToken(r)
	if rawToken == "" {
		ClearSessionCookieWithSecure(w, r, h.isSecure(r))
		httpapi.JSON(w, http.StatusOK, map[string]any{
			responseMessage: "Logged out successfully",
		})
		return
	}

	if err := h.service.Logout(r.Context(), rawToken); err != nil {
		if errors.Is(err, ErrDependencyUnavailable) {
			httpapi.Error(w, http.StatusServiceUnavailable, "dependency_unavailable", "Dịch vụ xác thực tạm thời không khả dụng, vui lòng thử lại sau.")
			return
		}
		httpapi.ServiceError(w, r, err)
		return
	}

	ClearSessionCookieWithSecure(w, r, h.isSecure(r))
	httpapi.JSON(w, http.StatusOK, map[string]any{
		responseMessage: "Logged out successfully",
	})
}

type GoogleTokenRequest struct {
	IDToken    string `json:"idToken"`
	Credential string `json:"credential"`
}

// GoogleLoginHandler handles GET /api/v1/auth/google
func (h *Handler) GoogleLoginHandler(w http.ResponseWriter, r *http.Request) {
	loginURL := "/login"
	if !h.googleCfg.IsConfigured() {
		http.Redirect(w, r, loginURL+"?error=google_not_configured", http.StatusFound)
		return
	}

	stateBytes := make([]byte, 32)
	if _, err := rand.Read(stateBytes); err != nil {
		http.Redirect(w, r, loginURL+"?error=google_auth_failed", http.StatusFound)
		return
	}
	state := hex.EncodeToString(stateBytes)

	dest := SafeDestination(r.URL.Query().Get("dest"))
	redirectURI := h.googleCfg.GetRedirectURI(r)

	stateData := OAuthStateData{
		State:       state,
		Destination: dest,
		RedirectURI: redirectURI,
	}

	if err := SetOAuthStateCookie(w, r, stateData, h.isSecure(r)); err != nil {
		http.Redirect(w, r, loginURL+"?error=google_auth_failed", http.StatusFound)
		return
	}

	authURL := h.googleCfg.AuthURL(state, redirectURI)
	http.Redirect(w, r, authURL, http.StatusFound)
}

// GoogleCallbackHandler handles GET /api/v1/auth/google/callback
func (h *Handler) GoogleCallbackHandler(w http.ResponseWriter, r *http.Request) {
	secure := h.isSecure(r)
	loginURL := "/login"

	if errParam := r.URL.Query().Get("error"); errParam != "" {
		ClearOAuthStateCookie(w, secure)
		http.Redirect(w, r, loginURL+"?error=google_cancelled", http.StatusFound)
		return
	}

	code := r.URL.Query().Get("code")
	state := r.URL.Query().Get("state")
	if code == "" || state == "" {
		ClearOAuthStateCookie(w, secure)
		http.Redirect(w, r, loginURL+"?error=google_invalid_callback", http.StatusFound)
		return
	}

	stateData, err := GetOAuthStateCookie(r)
	if err != nil || stateData.State == "" || stateData.State != state {
		ClearOAuthStateCookie(w, secure)
		http.Redirect(w, r, loginURL+"?error=google_state_mismatch", http.StatusFound)
		return
	}
	ClearOAuthStateCookie(w, secure)

	if !h.googleCfg.IsConfigured() {
		http.Redirect(w, r, loginURL+"?error=google_not_configured", http.StatusFound)
		return
	}

	redirectURI := stateData.RedirectURI
	if redirectURI == "" {
		redirectURI = h.googleCfg.GetRedirectURI(r)
	}

	userInfo, err := h.googleCfg.ExchangeCode(r.Context(), code, redirectURI)
	if err != nil {
		http.Redirect(w, r, loginURL+"?error=google_exchange_failed", http.StatusFound)
		return
	}

	if !userInfo.EmailVerified || userInfo.Email == "" {
		http.Redirect(w, r, loginURL+"?error=google_email_unverified", http.StatusFound)
		return
	}

	_, rawToken, expiresAt, err := h.service.LoginOrRegisterOAuth(r.Context(), *userInfo)
	if err != nil {
		if errors.Is(err, ErrOAuthLinkRequired) {
			if err := h.setGoogleLinkProof(w, r, *userInfo); err != nil {
				http.Redirect(w, r, loginURL+"?error=google_auth_failed", http.StatusFound)
				return
			}
			next := url.QueryEscape(SafeDestination(stateData.Destination))
			http.Redirect(w, r, loginURL+"?error=account_link_required&next="+next, http.StatusFound)
			return
		}
		if errors.Is(err, ErrAccountDisabled) {
			http.Redirect(w, r, loginURL+"?error=account_disabled", http.StatusFound)
			return
		}
		http.Redirect(w, r, loginURL+"?error=auth_failed", http.StatusFound)
		return
	}

	SetSessionCookieWithSecure(w, r, rawToken, expiresAt, secure)
	dest := SafeDestination(stateData.Destination)
	http.Redirect(w, r, dest, http.StatusFound)
}

// GoogleTokenHandler handles POST /api/v1/auth/google
func (h *Handler) GoogleTokenHandler(w http.ResponseWriter, r *http.Request) {
	var req GoogleTokenRequest
	if !httpapi.Decode(w, r, &req) {
		return
	}
	token := req.IDToken
	if token == "" {
		token = req.Credential
	}
	if strings.TrimSpace(token) == "" {
		httpapi.Error(w, http.StatusBadRequest, "invalid_input", "Google ID token or credential is required.")
		return
	}

	userInfo, err := h.googleCfg.VerifyIDToken(r.Context(), token)
	if err != nil {
		httpapi.Error(w, http.StatusUnauthorized, "invalid_token", "Google token verification failed.")
		return
	}

	if !userInfo.EmailVerified || userInfo.Email == "" {
		httpapi.Error(w, http.StatusUnauthorized, "email_not_verified", "Google email is not verified.")
		return
	}

	user, rawToken, expiresAt, err := h.service.LoginOrRegisterOAuth(r.Context(), *userInfo)
	if err != nil {
		if errors.Is(err, ErrOAuthLinkRequired) {
			if err := h.setGoogleLinkProof(w, r, *userInfo); err != nil {
				httpapi.Error(w, http.StatusServiceUnavailable, "google_link_unavailable", "Google account linking is unavailable.")
				return
			}
			httpapi.Error(w, http.StatusConflict, "account_link_required", "Sign in with the existing account to link Google.")
			return
		}
		if errors.Is(err, ErrAccountDisabled) {
			httpapi.Error(w, http.StatusUnauthorized, "account_disabled", "Tài khoản của bạn đã bị vô hiệu hóa.")
			return
		}
		httpapi.ServiceError(w, r, err)
		return
	}

	SetSessionCookieWithSecure(w, r, rawToken, expiresAt, h.isSecure(r))
	httpapi.JSON(w, http.StatusOK, map[string]any{
		responseMessage: loginSuccess,
		responseUser:    user,
	})
}
