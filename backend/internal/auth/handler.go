package auth

import (
	"errors"
	"net/http"

	"infocraft.local/api/internal/platform/httpapi"
)

type RegisterRequest struct {
	Email       string `json:"email"`
	Password    string `json:"password"`
	DisplayName string `json:"displayName"`
}

type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type Handler struct {
	service      *Service
	cookieSecure bool
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) SetCookieSecure(secure bool) {
	h.cookieSecure = secure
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
		"message": "User registered successfully",
		"user":    user,
	})
}

// LoginHandler handles POST /api/v1/auth/login
func (h *Handler) LoginHandler(w http.ResponseWriter, r *http.Request) {
	var req LoginRequest
	if !httpapi.Decode(w, r, &req) {
		return
	}

	user, rawToken, expiresAt, err := h.service.Login(r.Context(), req.Email, req.Password)
	if err != nil {
		if errors.Is(err, ErrAccountDisabled) {
			httpapi.Error(w, http.StatusUnauthorized, "account_disabled", "Tài khoản của bạn đã bị vô hiệu hóa.")
			return
		}
		if errors.Is(err, ErrInvalidCredentials) {
			httpapi.Error(w, http.StatusUnauthorized, "invalid_credentials", "Email hoặc mật khẩu không chính xác.")
			return
		}
		httpapi.ServiceError(w, r, err)
		return
	}

	SetSessionCookieWithSecure(w, r, rawToken, expiresAt, h.isSecure(r))
	httpapi.JSON(w, http.StatusOK, map[string]any{
		"message": "Login successful",
		"user":    user,
	})
}

// MeHandler handles GET /api/v1/auth/me
func (h *Handler) MeHandler(w http.ResponseWriter, r *http.Request) {
	// Tận dụng verified context khi đã qua RequireAuth middleware, tránh query DB hai lần
	if user, ok := UserFromContext(r.Context()); ok {
		httpapi.JSON(w, http.StatusOK, map[string]any{
			"user": user,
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
		"user": user,
	})
}

// LogoutHandler handles POST /api/v1/auth/logout
func (h *Handler) LogoutHandler(w http.ResponseWriter, r *http.Request) {
	rawToken := GetSessionToken(r)
	if rawToken == "" {
		ClearSessionCookieWithSecure(w, r, h.isSecure(r))
		httpapi.JSON(w, http.StatusOK, map[string]any{
			"message": "Logged out successfully",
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
		"message": "Logged out successfully",
	})
}
