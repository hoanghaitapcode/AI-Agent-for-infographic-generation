package auth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const defaultReturnPath = "/projects"

const (
	OAuthStateCookieName = "infocraft_oauth_state"
	DefaultAuthURLBase   = "https://accounts.google.com/o/oauth2/v2/auth"
	DefaultTokenURL      = "https://oauth2.googleapis.com/token"
	DefaultUserInfoURL   = "https://www.googleapis.com/oauth2/v3/userinfo"
	DefaultTokenInfoURL  = "https://oauth2.googleapis.com/tokeninfo"
)

var (
	ErrGoogleNotConfigured    = errors.New("google auth is not configured")
	ErrGoogleInvalidCode      = errors.New("invalid or expired google authorization code")
	ErrGoogleEmailNotVerified = errors.New("google email is not verified")
	ErrGoogleInvalidToken     = errors.New("invalid google token")
	ErrGoogleStateInvalid     = errors.New("invalid or expired oauth state")
)

// GoogleConfig holds OAuth configuration and endpoint overrides for testing.
type GoogleConfig struct {
	ClientID     string
	ClientSecret string
	RedirectURL  string
	AuthURLBase  string
	TokenURL     string
	UserInfoURL  string
	TokenInfoURL string
	HTTPClient   *http.Client
}

// GoogleUserInfo contains the normalized profile information from Google.
type GoogleUserInfo struct {
	Sub           string `json:"sub"`
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	Name          string `json:"name"`
	Picture       string `json:"picture"`
}

// OAuthStateData is the encrypted/encoded payload stored in the state cookie.
type OAuthStateData struct {
	State       string `json:"state"`
	Destination string `json:"destination"`
	RedirectURI string `json:"redirect_uri"`
}

func (c *GoogleConfig) httpClient() *http.Client {
	if c.HTTPClient != nil {
		return c.HTTPClient
	}
	return &http.Client{Timeout: 10 * time.Second}
}

// IsConfigured returns true if ClientID is configured.
func (c *GoogleConfig) IsConfigured() bool {
	return strings.TrimSpace(c.ClientID) != ""
}

// AuthURL generates the Google OAuth 2.0 authorization URL.
func (c *GoogleConfig) AuthURL(state, redirectURI string) string {
	base := c.AuthURLBase
	if base == "" {
		base = DefaultAuthURLBase
	}
	q := url.Values{}
	q.Set("client_id", c.ClientID)
	q.Set("redirect_uri", redirectURI)
	q.Set("response_type", "code")
	q.Set("scope", "openid email profile")
	q.Set("state", state)
	q.Set("access_type", "online")
	q.Set("prompt", "select_account")
	return base + "?" + q.Encode()
}

// GetRedirectURI determines the OAuth callback URL dynamically or from config.
func (c *GoogleConfig) GetRedirectURI(r *http.Request) string {
	if c.RedirectURL != "" {
		return c.RedirectURL
	}
	scheme := schemeHTTP
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), schemeHTTPS) {
		scheme = schemeHTTPS
	}
	host := r.Host
	if xfh := r.Header.Get("X-Forwarded-Host"); xfh != "" {
		host = xfh
	} else if ref := r.Header.Get("Referer"); ref != "" {
		if u, err := url.Parse(ref); err == nil && u.Host != "" {
			host = u.Host
			if u.Scheme != "" {
				scheme = u.Scheme
			}
		}
	}
	return fmt.Sprintf("%s://%s/api/v1/auth/google/callback", scheme, host)
}

// ExchangeCode exchanges an authorization code for tokens and fetches user profile.
func (c *GoogleConfig) ExchangeCode(ctx context.Context, code, redirectURI string) (*GoogleUserInfo, error) {
	if !c.IsConfigured() {
		return nil, ErrGoogleNotConfigured
	}
	if strings.TrimSpace(code) == "" {
		return nil, ErrGoogleInvalidCode
	}

	tokenURL := c.TokenURL
	if tokenURL == "" {
		tokenURL = DefaultTokenURL
	}

	form := url.Values{}
	form.Set("code", code)
	form.Set("client_id", c.ClientID)
	form.Set("client_secret", c.ClientSecret)
	form.Set("redirect_uri", redirectURI)
	form.Set("grant_type", "authorization_code")

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, fmt.Errorf("create token request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	client := c.httpClient()
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("token exchange request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read token response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: status %d: %s", ErrGoogleInvalidCode, resp.StatusCode, string(body))
	}

	var tokenResp struct {
		AccessToken string `json:"access_token"`
		TokenType   string `json:"token_type"`
		ExpiresIn   int    `json:"expires_in"`
		IDToken     string `json:"id_token"`
	}
	if err := json.Unmarshal(body, &tokenResp); err != nil {
		return nil, fmt.Errorf("decode token response: %w", err)
	}

	if tokenResp.AccessToken == "" {
		return nil, errors.New("empty access token in google response")
	}

	// Fetch user info with access token
	userInfoURL := c.UserInfoURL
	if userInfoURL == "" {
		userInfoURL = DefaultUserInfoURL
	}

	infoReq, err := http.NewRequestWithContext(ctx, http.MethodGet, userInfoURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create userinfo request: %w", err)
	}
	infoReq.Header.Set("Authorization", "Bearer "+tokenResp.AccessToken)

	infoResp, err := client.Do(infoReq)
	if err != nil {
		return nil, fmt.Errorf("userinfo request: %w", err)
	}
	defer infoResp.Body.Close()

	infoBody, err := io.ReadAll(infoResp.Body)
	if err != nil {
		return nil, fmt.Errorf("read userinfo response: %w", err)
	}

	if infoResp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("userinfo request failed with status %d: %s", infoResp.StatusCode, string(infoBody))
	}

	var rawInfo struct {
		Sub           string `json:"sub"`
		Email         string `json:"email"`
		EmailVerified any    `json:"email_verified"`
		Name          string `json:"name"`
		Picture       string `json:"picture"`
	}
	if err := json.Unmarshal(infoBody, &rawInfo); err != nil {
		return nil, fmt.Errorf("decode userinfo: %w", err)
	}

	verified := parseBoolFlexible(rawInfo.EmailVerified)
	if !verified {
		return nil, ErrGoogleEmailNotVerified
	}

	return &GoogleUserInfo{
		Sub:           rawInfo.Sub,
		Email:         strings.ToLower(strings.TrimSpace(rawInfo.Email)),
		EmailVerified: verified,
		Name:          strings.TrimSpace(rawInfo.Name),
		Picture:       strings.TrimSpace(rawInfo.Picture),
	}, nil
}

// VerifyIDToken verifies an ID token using Google's tokeninfo endpoint.
func (c *GoogleConfig) VerifyIDToken(ctx context.Context, idToken string) (*GoogleUserInfo, error) {
	if !c.IsConfigured() {
		return nil, ErrGoogleNotConfigured
	}
	if strings.TrimSpace(idToken) == "" {
		return nil, ErrGoogleInvalidToken
	}

	tokenInfoURL := c.TokenInfoURL
	if tokenInfoURL == "" {
		tokenInfoURL = DefaultTokenInfoURL
	}

	targetURL := tokenInfoURL + "?id_token=" + url.QueryEscape(idToken)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create tokeninfo request: %w", err)
	}

	client := c.httpClient()
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("tokeninfo request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read tokeninfo response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: status %d: %s", ErrGoogleInvalidToken, resp.StatusCode, string(body))
	}

	var rawInfo struct {
		Sub           string `json:"sub"`
		Email         string `json:"email"`
		EmailVerified any    `json:"email_verified"`
		Name          string `json:"name"`
		Picture       string `json:"picture"`
		Aud           string `json:"aud"`
	}
	if err := json.Unmarshal(body, &rawInfo); err != nil {
		return nil, fmt.Errorf("decode tokeninfo: %w", err)
	}

	if rawInfo.Aud != c.ClientID || strings.TrimSpace(rawInfo.Sub) == "" {
		return nil, ErrGoogleInvalidToken
	}

	verified := parseBoolFlexible(rawInfo.EmailVerified)
	if !verified {
		return nil, ErrGoogleEmailNotVerified
	}

	return &GoogleUserInfo{
		Sub:           rawInfo.Sub,
		Email:         strings.ToLower(strings.TrimSpace(rawInfo.Email)),
		EmailVerified: verified,
		Name:          strings.TrimSpace(rawInfo.Name),
		Picture:       strings.TrimSpace(rawInfo.Picture),
	}, nil
}

func parseBoolFlexible(val any) bool {
	switch v := val.(type) {
	case bool:
		return v
	case string:
		clean := strings.ToLower(strings.TrimSpace(v))
		return clean == trueValue || clean == "1"
	case float64:
		return v == 1
	default:
		return false
	}
}

// SafeDestination sanitizes an open redirect target to prevent open redirects.
func SafeDestination(dest string) string {
	dest = strings.TrimSpace(dest)
	if dest == "" {
		return defaultReturnPath
	}
	if !strings.HasPrefix(dest, "/") || strings.HasPrefix(dest, "//") || strings.HasPrefix(dest, "/\\") {
		return defaultReturnPath
	}
	if strings.ContainsAny(dest, "\r\n\t") {
		return defaultReturnPath
	}
	u, err := url.Parse(dest)
	if err != nil || u.Scheme != "" || u.Host != "" {
		return defaultReturnPath
	}
	return dest
}

// SetOAuthStateCookie stores the OAuth state data into a secure cookie.
func SetOAuthStateCookie(w http.ResponseWriter, r *http.Request, data OAuthStateData, secure bool) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	encoded := base64.RawURLEncoding.EncodeToString(raw)
	http.SetCookie(w, &http.Cookie{
		Name:     OAuthStateCookieName,
		Value:    encoded,
		Path:     "/",
		MaxAge:   600, // 10 minutes
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
	return nil
}

// GetOAuthStateCookie extracts and parses the OAuth state data from the request.
func GetOAuthStateCookie(r *http.Request) (*OAuthStateData, error) {
	c, err := r.Cookie(OAuthStateCookieName)
	if err != nil || c.Value == "" {
		return nil, ErrGoogleStateInvalid
	}
	raw, err := base64.RawURLEncoding.DecodeString(c.Value)
	if err != nil {
		return nil, ErrGoogleStateInvalid
	}
	var data OAuthStateData
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, ErrGoogleStateInvalid
	}
	return &data, nil
}

// ClearOAuthStateCookie clears the state cookie.
func ClearOAuthStateCookie(w http.ResponseWriter, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     OAuthStateCookieName,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}
