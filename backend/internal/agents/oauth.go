package agents

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

const issuer = "https://auth.openai.com"
const resource = "https://api.openai.com/v1"
const scopes = "openid profile email offline_access resource.invoke chatgpt.tokens.use.direct"

var clientPattern = regexp.MustCompile("^oaiapp_[A-Za-z0-9_-]{1,255}$")

type oauthDiagnostic struct {
	Stage      string `json:"stage"`
	Code       string `json:"code"`
	Message    string `json:"message"`
	HTTPStatus int    `json:"httpStatus,omitempty"`
}

func (d *oauthDiagnostic) Error() string { return d.Message }
func oauthErr(stage, code, msg string) *oauthDiagnostic {
	return &oauthDiagnostic{Stage: stage, Code: code, Message: msg}
}

type Credential struct {
	Access, Refresh, Client, Subject, Email string
	Scopes                                  []string
	Expires                                 time.Time
}

func (c *Credential) plan() bool {
	return c != nil && contains(c.Scopes, "resource.invoke") && contains(c.Scopes, "chatgpt.tokens.use.direct")
}

// Opaque identifier for UI connection continuity; never include tokens,
// email or raw verified subject in chat history.
func (c *Credential) connectionID() string {
	if c == nil {
		return ""
	}
	return digest([]string{"oauth-connection-v1", c.Client, c.Subject})
}

type OAuthAccount struct {
	Credential      *Credential
	Client, Subject string
	Diagnostic      *oauthDiagnostic
	Recovery        *Pending
	Models          []M
	Generation      uint64
}
type Pending struct {
	User, Verifier, Nonce, Redirect, Client, Subject string
	Expires                                          time.Time
	Retry                                            bool
	Generation                                       uint64
}
type OAuth struct {
	mu         sync.Mutex
	accounts   map[string]*OAuthAccount
	pending    map[string]Pending
	host       string
	root       string
	http       *http.Client
	legacyHost string
}

func newOAuth(root string) *OAuth {
	return &OAuth{accounts: map[string]*OAuthAccount{}, pending: map[string]Pending{}, root: root, http: &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}
func randomString() string {
	b := make([]byte, 32)
	if _, e := rand.Read(b); e != nil {
		panic("secure randomness unavailable")
	}
	return base64.RawURLEncoding.EncodeToString(b)
}
func (o *OAuth) account(user string) *OAuthAccount {
	a := o.accounts[user]
	if a == nil {
		a = &OAuthAccount{}
		// A backend restart requires OAuth sign-in again, but not a new
		// registration or CODEX_HOME for the same verified account.
		var saved struct{ Client, Subject string }
		if b, e := os.ReadFile(o.registrationPath(user)); e == nil && len(b) <= 4096 && json.Unmarshal(b, &saved) == nil && clientPattern.MatchString(saved.Client) && saved.Subject != "" {
			a.Client, a.Subject = saved.Client, saved.Subject
		}
		o.accounts[user] = a
	}
	return a
}
func (o *OAuth) registrationPath(user string) string {
	return filepath.Join(o.root, "oauth-registrations", digest(user)+".json")
}
func (o *OAuth) status(user string) M {
	o.mu.Lock()
	defer o.mu.Unlock()
	a := o.account(user)
	var email any
	if a.Credential != nil {
		email = a.Credential.Email
	}
	return M{"connected": a.Credential != nil, "planEnabled": a.Credential.plan(), "email": email, "connectionId": a.Credential.connectionID(), "mode": "local-oss-oauth", "lastAuthError": a.Diagnostic, "retryAvailable": a.Recovery != nil && time.Now().Before(a.Recovery.Expires)}
}
func (o *OAuth) hostID() string {
	if o.host != "" {
		return o.host
	}
	_ = os.MkdirAll(o.root, 0700)
	p := filepath.Join(o.root, "host-id")
	if b, e := os.ReadFile(p); e == nil && regexp.MustCompile("^urn:uuid:[a-f0-9-]{36}$").MatchString(strings.TrimSpace(string(b))) {
		o.host = strings.TrimSpace(string(b))
		return o.host
	}
	if o.legacyHost != "" {
		if b, e := os.ReadFile(o.legacyHost); e == nil && len(b) < 128 && regexp.MustCompile("^urn:uuid:[a-f0-9-]{36}$").MatchString(strings.TrimSpace(string(b))) {
			o.host = strings.TrimSpace(string(b))
			_ = os.WriteFile(p, []byte(o.host), 0600)
			return o.host
		}
	}
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 15) | 64
	b[8] = (b[8] & 63) | 128
	o.host = fmt.Sprintf("urn:uuid:%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
	_ = os.WriteFile(p, []byte(o.host), 0600)
	return o.host
}
func (o *OAuth) authorize(user, redirect string, newAccount bool) (string, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	a := o.account(user)
	a.Diagnostic = nil
	for k, v := range o.pending {
		if time.Now().After(v.Expires) {
			delete(o.pending, k)
		}
	}
	if len(o.pending) >= 10 {
		return "", errors.New("Too many pending sign-ins. Try again later.")
	}
	state := randomString()
	p := Pending{User: user, Verifier: randomString(), Nonce: randomString(), Redirect: redirect, Expires: time.Now().Add(10 * time.Minute), Generation: a.Generation}
	if !newAccount {
		p.Client = a.Client
		p.Subject = a.Subject
		if r := a.Recovery; r != nil && r.Redirect == redirect && time.Now().Before(r.Expires) {
			p.Client = r.Client
			p.Subject = r.Subject
			p.Retry = true
		}
	}
	a.Recovery = nil
	o.pending[state] = p
	hash := sha256.Sum256([]byte(p.Verifier))
	q := url.Values{"client_id": {first(p.Client, "dynamic_agent_client")}, "ext_agent_host_id": {o.hostID()}, "redirect_uri": {redirect}, "response_type": {"code"}, "scope": {scopes}, "resource": {resource}, "state": {state}, "nonce": {p.Nonce}, "code_challenge_method": {"S256"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(hash[:])}}
	if p.Client == "" {
		q.Set("agent_name_hint", "InfoCraft VI")
	} else if !p.Retry && a.Credential != nil && !a.Credential.plan() {
		q.Set("prompt", "consent")
	}
	return issuer + "/api/accounts/authorize?" + q.Encode(), nil
}

var knownOAuth = []string{"access_denied", "invalid_grant", "invalid_client", "invalid_request", "invalid_scope", "unauthorized_client", "unsupported_grant_type", "server_error", "temporarily_unavailable", "login_required", "consent_required", "interaction_required", "3p_delegated_access_policy_denied", "invalid_refresh_token", "token_expired", "refresh_token_expired", "refresh_token_invalidated", "refresh_token_reused", "subscription_sharing_user_not_eligible", "subscription_sharing_usage_limit_exceeded", "chatpass_v2_scope_not_authorized", "chatpass_v2_invalid_authorization_context"}

func safeOAuthCode(s, fallback string) string {
	if contains(knownOAuth, s) {
		return s
	}
	return fallback
}
func (o *OAuth) json(ctx context.Context, stage, endpoint string, form url.Values, bearer string) (M, error) {
	method := "GET"
	var body io.Reader
	if form != nil {
		method = "POST"
		body = strings.NewReader(form.Encode())
	}
	req, e := http.NewRequestWithContext(ctx, method, endpoint, body)
	if e != nil {
		return nil, oauthErr(stage, "invalid_request", "Invalid OAuth request.")
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	res, e := o.http.Do(req)
	if e != nil {
		return nil, oauthErr(stage, "network_error", "Unable to reach the OpenAI OAuth endpoint.")
	}
	defer res.Body.Close()
	b, e := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if e != nil {
		return nil, oauthErr(stage, "network_error", "Unable to read the OpenAI OAuth response.")
	}
	m := parse(b)
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		code := safeOAuthCode(first(str(obj(m["error"])["code"]), str(m["error_code"]), str(m["code"]), str(m["error"])), "http_error")
		return nil, &oauthDiagnostic{stage, code, fmt.Sprintf("OpenAI OAuth endpoint returned HTTP %d.", res.StatusCode), res.StatusCode}
	}
	if m == nil {
		return nil, oauthErr(stage, "invalid_json", "OpenAI returned invalid JSON.")
	}
	return m, nil
}
func trustedEndpoint(s string) bool {
	u, e := url.Parse(s)
	return e == nil && u.Scheme == "https" && u.Host == "auth.openai.com" && u.User == nil && u.Fragment == ""
}
func (o *OAuth) metadata(ctx context.Context) (M, error) {
	m, e := o.json(ctx, "discovery", issuer+"/.well-known/openid-configuration", nil, "")
	if e != nil {
		return nil, e
	}
	if m["issuer"] != issuer {
		return nil, oauthErr("discovery", "issuer_mismatch", "Invalid OAuth discovery issuer.")
	}
	return m, nil
}
func (o *OAuth) token(ctx context.Context, form url.Values) (M, error) {
	stage := "token_exchange"
	if form.Get("grant_type") == "refresh_token" {
		stage = "token_refresh"
	}
	return o.json(ctx, stage, issuer+"/api/accounts/oauth/token", form, "")
}
func decodePart(p string) []byte { b, _ := base64.RawURLEncoding.DecodeString(p); return b }
func (o *OAuth) validateID(ctx context.Context, jwt, client, nonce string) (M, error) {
	parts := strings.Split(jwt, ".")
	if len(parts) != 3 || len(jwt) > 64<<10 {
		return nil, oauthErr("id_token", "invalid_format", "Invalid ID token format.")
	}
	head := parse(decodePart(parts[0]))
	claims := parse(decodePart(parts[1]))
	if head["alg"] != "RS256" || str(head["kid"]) == "" || claims == nil {
		return nil, oauthErr("id_token", "unsupported_algorithm", "Unsupported ID token algorithm or format.")
	}
	meta, e := o.metadata(ctx)
	if e != nil {
		return nil, e
	}
	endpoint := str(meta["jwks_uri"])
	if !trustedEndpoint(endpoint) {
		return nil, oauthErr("discovery", "untrusted_endpoint", "Invalid OAuth discovery endpoint.")
	}
	keys, e := o.json(ctx, "jwks", endpoint, nil, "")
	if e != nil {
		return nil, e
	}
	valid := false
	hash := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	for _, v := range arr(keys["keys"]) {
		k := obj(v)
		if k["kid"] != head["kid"] || k["kty"] != "RSA" || (str(k["use"]) != "" && k["use"] != "sig") {
			continue
		}
		n := new(big.Int).SetBytes(decodePart(str(k["n"])))
		ex := new(big.Int).SetBytes(decodePart(str(k["e"])))
		if n.BitLen() < 2048 || n.BitLen() > 8192 || !ex.IsInt64() || ex.Int64() < 3 || ex.Int64() > 2147483647 {
			continue
		}
		pk := &rsa.PublicKey{N: n, E: int(ex.Int64())}
		if rsa.VerifyPKCS1v15(pk, crypto.SHA256, hash[:], decodePart(parts[2])) == nil {
			valid = true
			break
		}
	}
	if !valid {
		return nil, oauthErr("id_token", "signature_invalid", "ID token signature verification failed.")
	}
	if claims["iss"] != issuer {
		return nil, oauthErr("id_token", "issuer_mismatch", "ID token issuer failed verification.")
	}
	aud := arr(claims["aud"])
	if aud == nil {
		aud = []any{claims["aud"]}
	}
	found := false
	for _, v := range aud {
		if v == client {
			found = true
		}
	}
	if !found || (len(aud) > 1 && claims["azp"] != client) {
		return nil, oauthErr("id_token", "audience_mismatch", "ID token audience failed verification.")
	}
	now := float64(time.Now().Unix())
	exp, ok := claims["exp"].(float64)
	nbf, _ := claims["nbf"].(float64)
	if !ok || exp <= now || nbf > now+30 {
		return nil, oauthErr("id_token", "token_time_invalid", "ID token expired or clock is invalid.")
	}
	if claims["nonce"] != nonce {
		return nil, oauthErr("id_token", "nonce_mismatch", "ID token nonce failed verification.")
	}
	if str(claims["sub"]) == "" {
		return nil, oauthErr("id_token", "missing_subject", "ID token has no verified subject.")
	}
	return claims, nil
}
func tokenFields(m M, old *Credential) (*Credential, error) {
	access := str(m["access_token"])
	expires, ok := m["expires_in"].(float64)
	if access == "" || !ok || expires <= 0 || expires > 31536000 || !strings.EqualFold(str(m["token_type"]), "bearer") {
		return nil, oauthErr("token_exchange", "invalid_token_response", "Invalid OAuth token response.")
	}
	c := &Credential{}
	if old != nil {
		*c = *old
	}
	c.Access = access
	c.Expires = time.Now().Add(time.Duration(expires) * time.Second)
	if refresh := str(m["refresh_token"]); refresh != "" {
		c.Refresh = refresh
	}
	if sc, ok := m["scope"].(string); ok {
		c.Scopes = strings.Fields(sc)
	}
	return c, nil
}
func (o *OAuth) callback(ctx context.Context, q url.Values) error {
	o.mu.Lock()
	p, ok := o.pending[q.Get("state")]
	delete(o.pending, q.Get("state"))
	o.mu.Unlock()
	if !ok || time.Now().After(p.Expires) {
		return oauthErr("state", "invalid_or_expired_state", "Invalid or expired OAuth state. Start again.")
	}
	fail := func(e error) error {
		o.mu.Lock()
		defer o.mu.Unlock()
		a := o.account(p.User)
		if a.Generation == p.Generation {
			var d *oauthDiagnostic
			if errors.As(e, &d) {
				a.Diagnostic = d
			} else {
				a.Diagnostic = oauthErr("callback", "unexpected_error", "Unexpected OAuth callback failure.")
			}
		}
		return e
	}
	if v := q.Get("iss"); v != "" && v != issuer {
		return fail(oauthErr("authorization", "issuer_mismatch", "OAuth response issuer failed verification."))
	}
	if v := q.Get("error"); v != "" {
		return fail(oauthErr("authorization", safeOAuthCode(v, "authorization_denied"), "OAuth authorization or consent was declined or failed."))
	}
	client := first(p.Client, q.Get("client_id"))
	if q.Get("code") == "" || !clientPattern.MatchString(client) || (p.Client != "" && q.Get("client_id") != "" && p.Client != q.Get("client_id")) {
		return fail(oauthErr("registration", "incomplete_registration", "Incomplete OAuth registration or unexpected client ID."))
	}
	m, e := o.token(ctx, url.Values{"grant_type": {"authorization_code"}, "client_id": {client}, "code": {q.Get("code")}, "code_verifier": {p.Verifier}, "redirect_uri": {p.Redirect}, "resource": {resource}})
	if e != nil {
		var d *oauthDiagnostic
		if errors.As(e, &d) && d.Code == "invalid_grant" && !p.Retry {
			o.mu.Lock()
			a := o.account(p.User)
			if a.Generation == p.Generation {
				a.Recovery = &Pending{Client: client, Subject: p.Subject, Redirect: p.Redirect, Expires: time.Now().Add(10 * time.Minute)}
			}
			o.mu.Unlock()
		}
		return fail(e)
	}
	c, e := tokenFields(m, nil)
	if e != nil {
		return fail(e)
	}
	claims, e := o.validateID(ctx, str(m["id_token"]), client, p.Nonce)
	if e != nil {
		return fail(e)
	}
	if p.Subject != "" && claims["sub"] != p.Subject {
		return fail(oauthErr("identity", "account_changed", "Account changed during reauthorization."))
	}
	c.Client = client
	c.Subject = str(claims["sub"])
	c.Email = first(str(claims["email"]), "ChatGPT account")
	o.mu.Lock()
	defer o.mu.Unlock()
	a := o.account(p.User)
	if a.Generation != p.Generation {
		return errors.New("OAuth account changed.")
	}
	// Persist only the registration identifier and verified subject. Tokens
	// remain memory-only and are renewed by the official sign-in flow.
	if e := writePrivateJSON(o.registrationPath(p.User), struct{ Client, Subject string }{client, c.Subject}); e != nil {
		return errors.New("Unable to save ChatGPT account registration.")
	}
	a.Generation++
	a.Credential = c
	a.Client = client
	a.Subject = c.Subject
	a.Models = nil
	a.Recovery = nil
	a.Diagnostic = nil
	if !c.plan() {
		a.Diagnostic = oauthErr("token_scopes", "plan_permission_missing", "Identity verified, but permission to use the ChatGPT plan was not granted.")
	}
	return nil
}
func (o *OAuth) access(ctx context.Context, user string) (*Credential, error) {
	// Serialize refresh against reauthorization/disconnect for a single credential.
	o.mu.Lock()
	defer o.mu.Unlock()
	a := o.account(user)
	c := a.Credential
	if c == nil {
		return nil, errors.New("Connect ChatGPT first.")
	}
	if !c.plan() {
		return nil, errors.New("ChatGPT plan usage permission was not granted.")
	}
	if time.Until(c.Expires) > time.Minute {
		return c, nil
	}
	if c.Refresh == "" {
		return nil, errors.New("Session expired. Reconnect ChatGPT.")
	}
	m, e := o.token(ctx, url.Values{"grant_type": {"refresh_token"}, "client_id": {c.Client}, "refresh_token": {c.Refresh}, "resource": {resource}})
	if e != nil {
		return nil, e
	}
	next, e := tokenFields(m, c)
	if e != nil {
		return nil, e
	}
	a.Credential = next
	if !next.plan() {
		a.Diagnostic = oauthErr("token_scopes", "plan_permission_missing", "ChatGPT plan usage permission was not granted.")
		return nil, a.Diagnostic
	}
	return next, nil
}
func (o *OAuth) models(ctx context.Context, user string) ([]M, error) {
	c, e := o.access(ctx, user)
	if e != nil {
		return nil, e
	}
	m, e := o.json(ctx, "models", resource+"/models", nil, c.Access)
	if e != nil {
		return nil, e
	}
	rows := arr(m["models"])
	if rows == nil {
		return nil, errors.New("Unexpected ChatGPT model catalog.")
	}
	out := []M{}
	for _, v := range rows {
		r := obj(v)
		id := str(r["slug"])
		if r["visibility"] == "list" && optionPattern.MatchString(id) {
			out = append(out, M{"id": id, "name": first(str(r["display_name"]), id)})
		}
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	a := o.account(user)
	if a.Credential != c {
		return nil, errors.New("OAuth account changed.")
	}
	a.Models = out
	return out, nil
}
func (o *OAuth) forModel(ctx context.Context, user, model string) (*Credential, error) {
	o.mu.Lock()
	models := o.account(user).Models
	o.mu.Unlock()
	var e error
	if len(models) == 0 {
		models, e = o.models(ctx, user)
		if e != nil {
			return nil, e
		}
	}
	for _, m := range models {
		if m["id"] == model {
			return o.access(ctx, user)
		}
	}
	return nil, errors.New("Select an available model for your connected account.")
}
func (o *OAuth) disconnect(ctx context.Context, user string) M {
	o.mu.Lock()
	a := o.account(user)
	c := a.Credential
	a.Credential = nil
	a.Generation++
	a.Models = nil
	a.Diagnostic = nil
	a.Recovery = nil
	for k, p := range o.pending {
		if p.User == user {
			delete(o.pending, k)
		}
	}
	o.mu.Unlock()
	if c == nil || c.Refresh == "" {
		return M{"revoked": nil}
	}
	meta, e := o.metadata(ctx)
	if e != nil {
		return M{"revoked": false}
	}
	endpoint := str(meta["revocation_endpoint"])
	if !trustedEndpoint(endpoint) {
		return M{"revoked": false}
	}
	req, e := http.NewRequestWithContext(ctx, "POST", endpoint, strings.NewReader(url.Values{"token": {c.Refresh}, "token_type_hint": {"refresh_token"}, "client_id": {c.Client}}.Encode()))
	if e != nil {
		return M{"revoked": false}
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r, e := o.http.Do(req)
	if e != nil {
		return M{"revoked": false}
	}
	r.Body.Close()
	return M{"revoked": r.StatusCode >= 200 && r.StatusCode < 300}
}
