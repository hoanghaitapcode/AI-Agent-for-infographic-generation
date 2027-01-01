package mcp

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"infocraft.local/api/internal/auth"
	"infocraft.local/api/internal/platform/dbgen"
	"infocraft.local/api/internal/platform/httpapi"
	"infocraft.local/api/internal/platform/identity"
)

type Token struct {
	owner   pgtype.UUID
	digest  []byte
	expires time.Time
}

// ParseTokens reads scoped staging credentials. Only token digests are configured.
func ParseTokens(raw string) ([]Token, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	var entries []struct {
		UserID  string    `json:"userId"`
		SHA256  string    `json:"sha256"`
		Expires time.Time `json:"expiresAt"`
	}
	if err := json.Unmarshal([]byte(raw), &entries); err != nil || len(entries) == 0 {
		return nil, errors.New("INFOCRAFT_MCP_TOKENS must be a nonempty JSON array of token bindings")
	}
	tokens := make([]Token, 0, len(entries))
	for _, entry := range entries {
		var owner pgtype.UUID
		digest, err := hex.DecodeString(entry.SHA256)
		if owner.Scan(entry.UserID) != nil || !owner.Valid || err != nil || len(digest) != sha256.Size || entry.Expires.IsZero() {
			return nil, errors.New("INFOCRAFT_MCP_TOKENS entries require userId, sha256 and expiresAt")
		}
		for _, token := range tokens {
			if subtle.ConstantTimeCompare(digest, token.digest) == 1 {
				return nil, errors.New("INFOCRAFT_MCP_TOKENS contains a duplicate token digest")
			}
		}
		tokens = append(tokens, Token{owner: owner, digest: digest, expires: entry.Expires})
	}
	return tokens, nil
}

func Authenticate(queries *dbgen.Queries, tokens []Token, origins []string, integrations Integrations) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if supplied := r.Header.Values("Origin"); len(supplied) != 0 {
				origin, err := auth.NormalizeOrigin(supplied[0])
				allowed := false
				for _, candidate := range origins {
					normalized, normalizeErr := auth.NormalizeOrigin(candidate)
					allowed = allowed || (normalizeErr == nil && origin == normalized)
				}
				if len(supplied) != 1 || err != nil || !allowed {
					httpapi.Error(w, http.StatusForbidden, "forbidden", "Untrusted MCP origin.")
					return
				}
			}
			owner, err := bearerOwner(r, tokens, integrations)
			if err != nil {
				httpapi.Error(w, http.StatusServiceUnavailable, "dependency_unavailable", "Unable to verify MCP bearer token.")
				return
			}
			if owner.Valid {
				active, err := queries.MCPAccountActive(r.Context(), owner)
				if err != nil {
					httpapi.Error(w, http.StatusServiceUnavailable, "dependency_unavailable", "Unable to verify MCP account.")
					return
				}
				if active {
					next.ServeHTTP(w, r.WithContext(identity.WithUserID(r.Context(), owner)))
					return
				}
			}
			w.Header().Set("WWW-Authenticate", `Bearer realm="InfoCraft MCP"`)
			httpapi.Error(w, http.StatusUnauthorized, "unauthenticated", "A valid MCP bearer token is required.")
		})
	}
}

func bearerOwner(r *http.Request, tokens []Token, integrations Integrations) (pgtype.UUID, error) {
	var owner pgtype.UUID
	fields := strings.Fields(r.Header.Get("Authorization"))
	if len(r.Header.Values("Authorization")) != 1 || len(fields) != 2 || !strings.EqualFold(fields[0], "Bearer") {
		return owner, nil
	}
	if integrations.VerifyBearer != nil {
		return integrations.VerifyBearer(r.Context(), fields[1])
	}
	digest := sha256.Sum256([]byte(fields[1]))
	now := time.Now()
	for _, token := range tokens {
		if subtle.ConstantTimeCompare(digest[:], token.digest) == 1 && now.Before(token.expires) {
			owner = token.owner
		}
	}
	return owner, nil
}
