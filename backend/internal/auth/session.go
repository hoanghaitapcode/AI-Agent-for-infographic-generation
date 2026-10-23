package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"os"
	"time"
)

const (
	SessionCookieName = "infocraft_session"
	SessionTTL        = 7 * 24 * time.Hour
)

// GenerateToken creates a secure random raw token (32 bytes) and its SHA-256 hash in hex (64 chars).
func GenerateToken() (rawToken string, tokenHash string, err error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", "", err
	}
	rawToken = hex.EncodeToString(bytes)
	tokenHash = HashToken(rawToken)
	return rawToken, tokenHash, nil
}

// HashToken calculates the SHA-256 hex digest of a raw token.
func HashToken(rawToken string) string {
	sum := sha256.Sum256([]byte(rawToken))
	return hex.EncodeToString(sum[:])
}

// isCookieSecure checks whether the cookie should have the Secure flag.
func isCookieSecure(r *http.Request) bool {
	if os.Getenv("COOKIE_SECURE") == "true" {
		return true
	}
	if r != nil && r.TLS != nil {
		return true
	}
	return false
}

// SetSessionCookieWithSecure injects the HttpOnly session cookie into the ResponseWriter with explicit secure flag.
func SetSessionCookieWithSecure(w http.ResponseWriter, r *http.Request, rawToken string, expiresAt time.Time, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    rawToken,
		Path:     "/",
		Expires:  expiresAt,
		MaxAge:   int(time.Until(expiresAt).Seconds()),
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}

// SetSessionCookie injects the HttpOnly session cookie into the ResponseWriter.
func SetSessionCookie(w http.ResponseWriter, r *http.Request, rawToken string, expiresAt time.Time) {
	SetSessionCookieWithSecure(w, r, rawToken, expiresAt, isCookieSecure(r))
}

// ClearSessionCookieWithSecure sets MaxAge to -1 to instruct the browser to discard the cookie.
func ClearSessionCookieWithSecure(w http.ResponseWriter, r *http.Request, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}

// ClearSessionCookie sets MaxAge to -1 to instruct the browser to discard the cookie.
func ClearSessionCookie(w http.ResponseWriter, r *http.Request) {
	ClearSessionCookieWithSecure(w, r, isCookieSecure(r))
}

// GetSessionToken retrieves the raw token from the request cookie if present.
func GetSessionToken(r *http.Request) string {
	cookie, err := r.Cookie(SessionCookieName)
	if err != nil || cookie.Value == "" {
		return ""
	}
	return cookie.Value
}
