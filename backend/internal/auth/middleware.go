package auth

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"strings"

	"infocraft.local/api/internal/platform/httpapi"
	"infocraft.local/api/internal/platform/identity"
)

type contextKey string

const (
	UserIDKey   contextKey = "userID"
	UserItemKey contextKey = "user"
)

// RequireAuth creates a middleware that validates session cookies against the database.
func RequireAuth(service *Service) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			rawToken := GetSessionToken(r)
			if rawToken == "" {
				httpapi.Error(w, http.StatusUnauthorized, "unauthenticated", "Authentication required.")
				return
			}

			user, userUUID, err := service.ValidateSession(r.Context(), rawToken)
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

			ctx := r.Context()
			// Set identity for feature APIs
			ctx = identity.WithUserID(ctx, userUUID)
			// Attach user details and legacy key for backward compatibility
			ctx = context.WithValue(ctx, UserIDKey, user.ID)
			ctx = context.WithValue(ctx, UserItemKey, user)

			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// UserFromContext retrieves the authenticated UserResponse from context if present.
func UserFromContext(ctx context.Context) (*UserResponse, bool) {
	u, ok := ctx.Value(UserItemKey).(*UserResponse)
	return u, ok && u != nil
}

// CSRFProtection verifies that mutation requests (POST/PUT/DELETE/PATCH) have a trusted Origin or Referer.
func CSRFProtection(allowedOrigins []string) func(http.Handler) http.Handler {
	allowedSet := make(map[string]struct{}, len(allowedOrigins))
	for _, o := range allowedOrigins {
		allowedSet[strings.TrimRight(strings.ToLower(o), "/")] = struct{}{}
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.Method {
			case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
				origin := strings.TrimRight(strings.ToLower(r.Header.Get("Origin")), "/")
				if origin == "" {
					// Fallback to Referer header if Origin is omitted
					if referer := r.Header.Get("Referer"); referer != "" {
						if parsed, err := url.Parse(referer); err == nil {
							origin = strings.ToLower(parsed.Scheme + "://" + parsed.Host)
						}
					}
				}

				if origin != "" {
					if _, allowed := allowedSet[origin]; !allowed {
						httpapi.Error(w, http.StatusForbidden, "forbidden", "Untrusted request Origin.")
						return
					}
				} else if os.Getenv("REQUIRE_ORIGIN") == "true" {
					httpapi.Error(w, http.StatusForbidden, "forbidden", "Missing Origin or Referer header.")
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}
