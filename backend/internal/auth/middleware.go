package auth

import (
	"context"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/platform/httpapi"
	"infocraft.local/api/internal/platform/identity"
)

// Define a custom type for the context key to avoid key collisions with other packages
type contextKey string

const UserIDKey contextKey = "userID"

// RequireAuth is a middleware that enforces authentication.
// Any route wrapped with this middleware requires a valid session cookie.
func RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 1. Retrieve the session cookie
		session, _ := Store.Get(r, "infocraft_session")

		// 2. Check if the userID exists in the session
		userID, ok := session.Values["userID"]
		if !ok {
			// If not found or invalid, return 401 Unauthorized
			httpapi.Error(w, http.StatusUnauthorized, "unauthenticated", "Authentication required.")
			return
		}

		// 3. If valid, attach the userID to the Request Context.
		// Attach both legacy UserIDKey and platform identity UUID for feature handlers.
		ctx := context.WithValue(r.Context(), UserIDKey, userID)
		var userUUID pgtype.UUID
		switch v := userID.(type) {
		case string:
			_ = userUUID.Scan(v)
		case pgtype.UUID:
			userUUID = v
		}
		if userUUID.Valid && userUUID.Bytes != [16]byte{} {
			ctx = identity.WithUserID(ctx, userUUID)
		}

		reqWithCtx := r.WithContext(ctx)

		// 4. Pass the modified request to the next handler in the chain
		next.ServeHTTP(w, reqWithCtx)
	})
}
