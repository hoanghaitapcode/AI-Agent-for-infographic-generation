package auth

import (
	"net/http"

	"infocraft.local/api/internal/platform/httpapi"
)

func InitSession() {}

func LoginHandler(w http.ResponseWriter, r *http.Request) {
	httpapi.Error(w, http.StatusNotImplemented, "not_implemented", "Auth service pending integration")
}

func MeHandler(w http.ResponseWriter, r *http.Request) {
	httpapi.Error(w, http.StatusNotImplemented, "not_implemented", "Auth service pending integration")
}

func LogoutHandler(w http.ResponseWriter, r *http.Request) {
	httpapi.Error(w, http.StatusNotImplemented, "not_implemented", "Auth service pending integration")
}

func RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
	})
}
