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

const (
	schemeHTTP  = "http"
	schemeHTTPS = "https"
	trueValue   = "true"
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

// NormalizeOrigin normalizes an origin or referer string (scheme://host or scheme://host:port).
// It rejects null, wildcard, userinfo, path, query, and fragment.
func NormalizeOrigin(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("empty origin")
	}
	if strings.EqualFold(raw, "null") {
		return "", errors.New("null origin rejected")
	}
	if strings.Contains(raw, "*") {
		return "", errors.New("wildcard origin rejected")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	if u.Scheme != schemeHTTP && u.Scheme != schemeHTTPS {
		return "", errors.New("invalid scheme")
	}
	if u.User != nil {
		return "", errors.New("credentials not allowed in origin")
	}
	if u.Path != "" && u.Path != "/" {
		return "", errors.New("path not allowed in origin")
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("query or fragment not allowed in origin")
	}
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return "", errors.New("empty host in origin")
	}
	scheme := strings.ToLower(u.Scheme)
	port := u.Port()
	if (scheme == schemeHTTP && port == "80") || (scheme == schemeHTTPS && port == "443") {
		port = ""
	}
	if port != "" {
		return scheme + "://" + host + ":" + port, nil
	}
	return scheme + "://" + host, nil
}

// CSRFProtectionWithConfig verifies that mutation requests (POST/PUT/DELETE/PATCH) have a trusted Origin or Referer.
func CSRFProtectionWithConfig(allowedOrigins []string, requireOrigin bool) func(http.Handler) http.Handler {
	allowedSet := make(map[string]struct{}, len(allowedOrigins))
	for _, o := range allowedOrigins {
		if norm, err := NormalizeOrigin(o); err == nil {
			allowedSet[norm] = struct{}{}
		} else {
			allowedSet[strings.TrimRight(strings.ToLower(o), "/")] = struct{}{}
		}
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.Method {
			case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
				origin, err := mutationOrigin(r)
				if err != nil {
					httpapi.Error(w, http.StatusForbidden, "forbidden", "Invalid request Origin.")
					return
				}
				if origin != "" {
					if _, allowed := allowedSet[origin]; !allowed {
						httpapi.Error(w, http.StatusForbidden, "forbidden", "Untrusted request Origin.")
						return
					}
				} else if requireOrigin || os.Getenv("REQUIRE_ORIGIN") == trueValue {
					httpapi.Error(w, http.StatusForbidden, "forbidden", "Missing Origin or Referer header.")
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// CSRFProtection verifies that mutation requests (POST/PUT/DELETE/PATCH) have a trusted Origin or Referer.
func CSRFProtection(allowedOrigins []string) func(http.Handler) http.Handler {
	return CSRFProtectionWithConfig(allowedOrigins, false)
}

// A malformed explicit Origin is rejected. An unusable Referer counts as missing.
func mutationOrigin(r *http.Request) (string, error) {
	if raw := r.Header.Get("Origin"); raw != "" {
		return NormalizeOrigin(raw)
	}
	if referer := r.Header.Get("Referer"); referer != "" {
		if parsed, err := url.Parse(referer); err == nil && parsed.Host != "" {
			if norm, err := NormalizeOrigin(parsed.Scheme + "://" + parsed.Host); err == nil {
				return norm, nil
			}
		}
	}
	return "", nil
}
