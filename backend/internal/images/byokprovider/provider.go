// Package byokprovider calls image providers with a credential scoped to one operation.
package byokprovider

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxImageBytes    = 12 << 20
	maxImagePixels   = 64_000_000
	maxResponseBytes = 20 << 20
	MaxPromptBytes   = 64 << 10
	maxErrorBytes    = 64 << 10
	defaultTimeout   = 3 * time.Minute
)

type Options struct {
	EditMask       []byte
	EditReferences [][]byte
	Prompt         string
	// Size and Quality are OpenAI options; AspectRatio and ImageSize are Gemini options.
	Size, Quality          string
	AspectRatio, ImageSize string
}

type Image struct {
	Bytes []byte
	MIME  string
}

type Result = Image

type Adapter interface {
	Generate(context.Context, string, Options) (Result, error)
	Edit(context.Context, string, Options, Image) (Result, error)
}

type ErrorCode string

const (
	InvalidConfig   ErrorCode = "provider_config_invalid"
	InvalidRequest  ErrorCode = "invalid_request"
	InvalidAPIKey   ErrorCode = "invalid_api_key"
	QuotaExceeded   ErrorCode = "insufficient_balance"
	RateLimited     ErrorCode = "rate_limit_exceeded"
	ContentRejected ErrorCode = "content_policy_violation"
	Unavailable     ErrorCode = "provider_unavailable"
	OutcomeUnknown  ErrorCode = "provider_outcome_unknown"
	NoImage         ErrorCode = "provider_no_image"
	InvalidImage    ErrorCode = "invalid_image"
	ResponseTooBig  ErrorCode = "provider_response_too_large"
	Cancelled       ErrorCode = "cancelled"
)

// ProviderError exposes only a stable code. Never attach the upstream error,
// request, response body, URL, key, or prompt.
type ProviderError struct{ code ErrorCode }

func (e *ProviderError) Error() string   { return string(e.code) }
func (e *ProviderError) Code() ErrorCode { return e.code }

func Code(err error) ErrorCode {
	if err == nil {
		return ""
	}
	var target *ProviderError
	if errors.As(err, &target) {
		return target.Code()
	}
	return OutcomeUnknown
}

func failure(code ErrorCode) error { return &ProviderError{code: code} }

type transport struct {
	baseURL, model string
	client         *http.Client
}

func newTransport(model, baseURL, defaultBase string, client *http.Client) (transport, error) {
	model = strings.TrimSpace(model)
	if model == "" {
		return transport{}, failure(InvalidConfig)
	}
	if baseURL == "" {
		baseURL = defaultBase
	}
	u, err := url.Parse(baseURL)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" ||
		(u.Scheme != "https" && !(u.Scheme == "http" && loopback(u.Hostname()))) {
		return transport{}, failure(InvalidConfig)
	}
	// Use an immutable copy; never mutate the supplied client. Prevent redirects
	// from forwarding credentials or resubmitting POST bodies.
	var copyClient http.Client
	if client != nil {
		copyClient = *client
	}
	copyClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	if copyClient.Timeout <= 0 {
		copyClient.Timeout = defaultTimeout
	}
	return transport{strings.TrimRight(u.String(), "/"), model, &copyClient}, nil
}

func loopback(host string) bool {
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func validateCall(ctx context.Context, key string, o Options) error {
	if ctx.Err() != nil {
		return failure(Cancelled)
	}
	if len(key) == 0 || len(key) > 4096 {
		return failure(InvalidAPIKey)
	}
	for i := range len(key) {
		if key[i] < 0x21 || key[i] > 0x7e {
			return failure(InvalidAPIKey)
		}
	}
	if strings.TrimSpace(o.Prompt) == "" || len(o.Prompt) > MaxPromptBytes || !utf8.ValidString(o.Prompt) {
		return failure(InvalidRequest)
	}
	return nil
}

func imageMIME(b []byte) string {
	if len(b) == 0 || len(b) > maxImageBytes {
		return ""
	}
	switch mime := http.DetectContentType(b); mime {
	case "image/png", "image/jpeg":
		cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
		if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > maxImagePixels/cfg.Height {
			return ""
		}
		return mime
	default:
		return ""
	}
}

func validSource(source Image) bool {
	mime := imageMIME(source.Bytes)
	return mime != "" && (source.MIME == "" || mime == source.MIME)
}

func imageResult(encoded, claimed string) (Result, error) {
	if encoded == "" {
		return Result{}, failure(NoImage)
	}
	if len(encoded) > base64.StdEncoding.EncodedLen(maxImageBytes) {
		return Result{}, failure(ResponseTooBig)
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return Result{}, failure(InvalidImage)
	}
	if len(raw) > maxImageBytes {
		return Result{}, failure(ResponseTooBig)
	}
	detected := imageMIME(raw)
	if detected == "" || (claimed != "" && detected != claimed) {
		return Result{}, failure(InvalidImage)
	}
	return Result{Bytes: raw, MIME: detected}, nil
}

func (t transport) post(ctx context.Context, endpoint, keyHeader, keyValue, contentType, revision string, body []byte) ([]byte, error) {
	if ctx.Err() != nil {
		return nil, failure(Cancelled)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.baseURL+endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, failure(InvalidConfig)
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Accept", "application/json")
	req.Header.Set(keyHeader, keyValue)
	if revision != "" {
		req.Header.Set("Api-Revision", revision)
	}
	// No body replay or idempotency header. A network error after attempting
	// dispatch is deliberately ambiguous and must not cause another charge.
	req.GetBody = nil
	res, err := t.client.Do(req)
	if err != nil {
		return nil, failure(OutcomeUnknown)
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		limited, _ := io.ReadAll(io.LimitReader(res.Body, maxErrorBytes))
		return nil, failure(statusCode(res.StatusCode, limited))
	}
	limited, err := io.ReadAll(io.LimitReader(res.Body, maxResponseBytes+1))
	if err != nil {
		return nil, failure(OutcomeUnknown)
	}
	if len(limited) > maxResponseBytes {
		return nil, failure(ResponseTooBig)
	}
	return limited, nil
}

func statusCode(status int, body []byte) ErrorCode {
	var wire struct {
		Error struct {
			Code    json.RawMessage `json:"code"`
			Details []struct {
				Reason string `json:"reason"`
			} `json:"details"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &wire)
	var code string
	_ = json.Unmarshal(wire.Error.Code, &code)
	switch code {
	case "invalid_api_key":
		return InvalidAPIKey
	case "insufficient_quota", "billing_hard_limit_reached":
		return QuotaExceeded
	case "content_policy_violation", "moderation_blocked":
		return ContentRejected
	}
	for _, detail := range wire.Error.Details {
		if detail.Reason == "API_KEY_INVALID" {
			return InvalidAPIKey
		}
	}
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return InvalidAPIKey
	case status == http.StatusPaymentRequired:
		return QuotaExceeded
	case status == http.StatusTooManyRequests:
		return RateLimited
	case status == http.StatusRequestTimeout || status >= 500:
		return OutcomeUnknown
	case status >= 400 && status < 500:
		return InvalidRequest
	default:
		return Unavailable
	}
}
