package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
)

const (
	googleLinkCookie = "infocraft_google_link"
	googleLinkPath   = "/api/v1/auth/login"
	googleLinkTTL    = 5 * time.Minute
)

var errGoogleLinkProof = errors.New("missing, invalid or expired Google link proof")

type googleLinkProof struct {
	Subject string `json:"sub"`
	Email   string `json:"email"`
	Expires int64  `json:"exp"`
	Nonce   string `json:"nonce"`
}

func googleLinkMAC(secret, payload string) []byte {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte("infocraft.google-link.v1\x00"))
	_, _ = mac.Write([]byte(payload))
	return mac.Sum(nil)
}

func (h *Handler) setGoogleLinkProof(w http.ResponseWriter, r *http.Request, info GoogleUserInfo) error {
	if h.googleCfg.ClientSecret == "" || !info.EmailVerified || info.Email == "" || info.Sub == "" {
		return errGoogleLinkProof
	}
	expires := time.Now().Add(googleLinkTTL)
	nonce, _, err := GenerateToken()
	if err != nil {
		return err
	}
	data, err := json.Marshal(googleLinkProof{
		Subject: info.Sub, Email: strings.ToLower(strings.TrimSpace(info.Email)), Expires: expires.Unix(), Nonce: nonce,
	})
	if err != nil {
		return err
	}
	payload := base64.RawURLEncoding.EncodeToString(data)
	signature := base64.RawURLEncoding.EncodeToString(googleLinkMAC(h.googleCfg.ClientSecret, payload))
	http.SetCookie(w, &http.Cookie{
		Name: googleLinkCookie, Value: payload + "." + signature, Path: googleLinkPath,
		Expires: expires, MaxAge: int(googleLinkTTL.Seconds()), HttpOnly: true,
		Secure: h.isSecure(r), SameSite: http.SameSiteLaxMode,
	})
	return nil
}

func (h *Handler) readGoogleLinkProof(r *http.Request) (*googleLinkProof, error) {
	cookie, err := r.Cookie(googleLinkCookie)
	if err != nil || h.googleCfg.ClientSecret == "" {
		return nil, errGoogleLinkProof
	}
	payload, encodedMAC, ok := strings.Cut(cookie.Value, ".")
	signature, err := base64.RawURLEncoding.DecodeString(encodedMAC)
	if !ok || err != nil || !hmac.Equal(signature, googleLinkMAC(h.googleCfg.ClientSecret, payload)) {
		return nil, errGoogleLinkProof
	}
	data, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return nil, errGoogleLinkProof
	}
	var proof googleLinkProof
	if err := json.Unmarshal(data, &proof); err != nil || proof.Subject == "" || proof.Email == "" || proof.Expires <= time.Now().Unix() {
		return nil, errGoogleLinkProof
	}
	return &proof, nil
}

func (h *Handler) clearGoogleLinkProof(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name: googleLinkCookie, Path: googleLinkPath, MaxAge: -1, HttpOnly: true,
		Secure: h.isSecure(r), SameSite: http.SameSiteLaxMode,
	})
}
