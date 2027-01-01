package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"infocraft.local/api/internal/images"
)

const (
	statusFailed    = "failed"
	statusSucceeded = "succeeded"
	statusQueued    = "queued"
	statusRunning   = "running"
)

var (
	ErrProviderConfigMissing = errors.New("image provider configuration or API key missing")
	ErrRateLimitExceeded     = errors.New("rate limit exceeded (HTTP 429)")
	ErrProviderUnauthorized  = errors.New("invalid or unauthorized API key (HTTP 401)")
	ErrProviderFailure       = errors.New("image provider service error")
)

type Config struct {
	APIKey        string
	BaseURL       string
	ResultOrigins []string // Exact HTTPS origins for unauthenticated GPTi2 result downloads.
	Model         string
	Size          string
	Quality       string
	Timeout       time.Duration
	HTTPClient    *http.Client
}

func (c *Config) RedactKey() string {
	if c.APIKey == "" {
		return "[MISSING]"
	}
	if len(c.APIKey) <= 8 {
		return "sk-***"
	}
	return c.APIKey[:4] + "***" + c.APIKey[len(c.APIKey)-4:]
}

func (c *Config) EstimateCost() string {
	model := strings.ToLower(c.Model)
	if strings.Contains(model, "dall-e-3") {
		if c.Quality == "hd" {
			return "$0.080"
		}
		return "$0.040"
	}
	if strings.Contains(model, "dall-e-2") {
		return "$0.020"
	}
	return "$0.040 (estimated)"
}

type OpenAIAdapter struct {
	cfg   Config
	cache map[string]images.GenerateResult
}

// Keep the original job error text and cause while exposing the HTTP failure
// to callers without relying on the provider's wording.
type providerHTTPError struct {
	error
	status int
}

func (e providerHTTPError) Unwrap() error { return e.error }

func (e providerHTTPError) Is(target error) bool {
	return e.status == http.StatusServiceUnavailable && target == images.ErrDependencyUnavailable
}

func NewOpenAIAdapter(cfg Config) *OpenAIAdapter {
	if cfg.BaseURL == "" {
		cfg.BaseURL = "https://api.openai.com/v1"
	}
	if cfg.Model == "" {
		cfg.Model = "dall-e-3"
	}
	if cfg.Size == "" {
		cfg.Size = "1024x1024"
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 30 * time.Second
	}
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{Timeout: cfg.Timeout}
	}
	return &OpenAIAdapter{
		cfg:   cfg,
		cache: make(map[string]images.GenerateResult),
	}
}

type openAIRequest struct {
	Model          string `json:"model"`
	Prompt         string `json:"prompt"`
	N              int    `json:"n"`
	Size           string `json:"size"`
	ResponseFormat string `json:"response_format,omitempty"`
}

type openAIResponse struct {
	Created int64 `json:"created"`
	Data    []struct {
		URL     string `json:"url"`
		B64JSON string `json:"b64_json"`
	} `json:"data"`
	Error *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		Type    string `json:"type"`
	} `json:"error,omitempty"`
}

func (a *OpenAIAdapter) Submit(ctx context.Context, req images.GenerateRequest) (images.GenerateResult, error) {
	if strings.TrimSpace(a.cfg.APIKey) == "" {
		log.Printf("[RealImageProvider] Submit REJECTED: APIKey missing (redactedKey=%s)", a.cfg.RedactKey())
		return images.GenerateResult{
			Status: statusFailed,
			Error:  ErrProviderConfigMissing.Error(),
		}, ErrProviderConfigMissing
	}

	startTime := time.Now()
	formattedPrompt := req.Prompt
	if !req.Compiled {
		formattedPrompt = formatGenerationPrompt(req.Prompt, req.Styled)
	}
	payload := openAIRequest{
		Model:          a.cfg.Model,
		Prompt:         formattedPrompt,
		N:              1,
		Size:           a.cfg.Size,
		ResponseFormat: "url",
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return images.GenerateResult{Status: statusFailed, Error: err.Error()}, err
	}

	url := strings.TrimRight(a.cfg.BaseURL, "/") + "/images/generations"
	httpReq, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(bodyBytes))
	if err != nil {
		return images.GenerateResult{Status: statusFailed, Error: err.Error()}, err
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+a.cfg.APIKey)

	log.Printf("[RealImageProvider] Submit START: model=%s size=%s key=%s costEst=%s promptBytes=%d",
		a.cfg.Model, a.cfg.Size, a.cfg.RedactKey(), a.cfg.EstimateCost(), len(formattedPrompt))

	resp, err := a.cfg.HTTPClient.Do(httpReq)
	latency := time.Since(startTime)

	if err != nil {
		log.Printf("[RealImageProvider] Submit FAILED: error=%v latency=%v", err, latency)
		return images.GenerateResult{
			Status: statusFailed,
			Error:  fmt.Sprintf("provider request error: %v", err),
		}, fmt.Errorf("%w: %w", ErrProviderFailure, err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)

	if resp.StatusCode == http.StatusUnauthorized {
		log.Printf("[RealImageProvider] Submit FAILED: status=401 key=%s latency=%v", a.cfg.RedactKey(), latency)
		return images.GenerateResult{
			Status: statusFailed,
			Error:  "Invalid API key or unauthorized",
		}, ErrProviderUnauthorized
	}

	if resp.StatusCode == http.StatusTooManyRequests {
		log.Printf("[RealImageProvider] Submit FAILED: status=429 (Rate Limit Exceeded) latency=%v", latency)
		return images.GenerateResult{
			Status: statusFailed,
			Error:  "Rate limit or quota exceeded. Please try again later.",
		}, ErrRateLimitExceeded
	}

	if resp.StatusCode != http.StatusOK {
		var oaiErr openAIResponse
		_ = json.Unmarshal(respBody, &oaiErr)
		msg := "provider API error"
		if oaiErr.Error != nil && oaiErr.Error.Message != "" {
			msg = oaiErr.Error.Message
		}
		log.Printf("[RealImageProvider] Submit FAILED: status=%d error=%q latency=%v", resp.StatusCode, msg, latency)
		return images.GenerateResult{
			Status: statusFailed,
			Error:  msg,
		}, providerHTTPError{
			error:  fmt.Errorf("%w: HTTP %d - %s", ErrProviderFailure, resp.StatusCode, msg),
			status: resp.StatusCode,
		}
	}

	var oaiResp openAIResponse
	if err := json.Unmarshal(respBody, &oaiResp); err != nil || len(oaiResp.Data) == 0 {
		log.Printf("[RealImageProvider] Submit FAILED: invalid response envelope latency=%v", latency)
		return images.GenerateResult{
			Status: statusFailed,
			Error:  "Invalid response from OpenAI image API",
		}, fmt.Errorf("%w: invalid envelope", ErrProviderFailure)
	}

	imgURL := oaiResp.Data[0].URL
	log.Printf("[RealImageProvider] Submit SUCCESS: model=%s latency=%v imgURL=%s", a.cfg.Model, latency, imgURL)

	imgBytes, err := a.downloadImage(ctx, imgURL)
	if err != nil {
		log.Printf("[RealImageProvider] Download FAILED: url=%s err=%v", imgURL, err)
		return images.GenerateResult{
			Status: statusFailed,
			Error:  fmt.Sprintf("Failed to download generated image: %v", err),
		}, err
	}

	jobID := fmt.Sprintf("real-dalle-%d", time.Now().UnixNano())
	res := images.GenerateResult{
		ProviderJobID: jobID,
		Status:        statusSucceeded,
		ImageBytes:    imgBytes,
	}

	a.cache[jobID] = res
	return res, nil
}

func (a *OpenAIAdapter) Poll(ctx context.Context, providerJobID string) (images.GenerateResult, error) {
	if res, ok := a.cache[providerJobID]; ok {
		log.Printf("[RealImageProvider] Poll SUCCESS: jobID=%s status=%s bytesLen=%d", providerJobID, res.Status, len(res.ImageBytes))
		return res, nil
	}
	return images.GenerateResult{
		ProviderJobID: providerJobID,
		Status:        statusFailed,
		Error:         "job not found in provider cache",
	}, errors.New("job not found")
}

func (a *OpenAIAdapter) downloadImage(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := a.cfg.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, providerHTTPError{
			error:  fmt.Errorf("HTTP GET image returned status %d", resp.StatusCode),
			status: resp.StatusCode,
		}
	}
	return io.ReadAll(resp.Body)
}
