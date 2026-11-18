package provider

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"infocraft.local/api/internal/images"
)

var (
	ErrGPTi2InsufficientBalance = errors.New("số dư tài khoản GPTi2 không đủ (HTTP 402 Insufficient Balance)")
)

// GPTi2Adapter kết nối API https://gpti2.store để sinh ảnh bằng mô hình gpt-image-2.
type GPTi2Adapter struct {
	cfg  Config
	mu   sync.RWMutex
	jobs map[string]images.GenerateResult
}

// NewGPTi2Adapter khởi tạo adapter cho GPTi2 Store.
// Mặc định cố định quality: "low" (50đ/ảnh) để tiết kiệm chi phí thử nghiệm.
func NewGPTi2Adapter(cfg Config) *GPTi2Adapter {
	if cfg.BaseURL == "" {
		cfg.BaseURL = "https://gpti2.store/v1"
	}
	if cfg.Model == "" {
		cfg.Model = "gpt-image-2"
	}
	if cfg.Size == "" {
		cfg.Size = "1024x1024"
	}
	if cfg.Quality == "" {
		cfg.Quality = "low" // 50đ/ảnh theo yêu cầu test
	}
	if cfg.Timeout == 0 {
		// GPTi2 docs khuyến nghị timeout client ít nhất 120s vì hệ thống có thể xếp hàng.
		// Cộng thêm dự phòng cho hàng đợi và thời gian tải body ảnh về.
		cfg.Timeout = 180 * time.Second
	}
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{
			Timeout: cfg.Timeout,
			Transport: &http.Transport{
				// Kết nối/TLS hỏng phải fail nhanh và tất định; riêng thời gian chờ
				// provider sinh ảnh giữ nguyên theo Client.Timeout (ResponseHeaderTimeout = 0).
				DialContext:           (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
				TLSHandshakeTimeout:   10 * time.Second,
				ResponseHeaderTimeout: 0,
				ForceAttemptHTTP2:     true,
			},
		}
	}
	return &GPTi2Adapter{
		cfg:  cfg,
		jobs: make(map[string]images.GenerateResult),
	}
}

type gpti2Request struct {
	Model      string `json:"model"`
	Prompt     string `json:"prompt"`
	Size       string `json:"size"`
	Quality    string `json:"quality"`
	Background string `json:"background"`
	N          int    `json:"n"`
}

type gpti2Response struct {
	Model string `json:"model"`
	Data  []struct {
		B64JSON string `json:"b64_json"`
		URL     string `json:"url"`
	} `json:"data"`
	PriceVND int `json:"price_vnd,omitempty"`
	Error    *struct {
		Message string `json:"message"`
		Type    string `json:"type"`
		Code    string `json:"code"`
	} `json:"error,omitempty"`
}

func (a *GPTi2Adapter) Submit(ctx context.Context, req images.GenerateRequest) (images.GenerateResult, error) {
	if strings.TrimSpace(a.cfg.APIKey) == "" {
		log.Printf("[GPTi2Adapter] Submit REJECTED: APIKey missing (redactedKey=%s)", a.cfg.RedactKey())
		return images.GenerateResult{
			Status: "failed",
			Error:  ErrProviderConfigMissing.Error(),
		}, ErrProviderConfigMissing
	}

	key := req.IdempotencyKey
	if key == "" {
		key = fmt.Sprintf("req-%d", time.Now().UnixNano())
	}
	jobID := fmt.Sprintf("gpti2-%s", key)

	a.mu.Lock()
	a.jobs[jobID] = images.GenerateResult{
		ProviderJobID: jobID,
		Status:        "running",
	}
	a.mu.Unlock()

	// Chạy tạo ảnh ngầm trong goroutine để tránh chặn HTTP request hoặc bị Chi timeout 10s
	go a.executeGeneration(jobID, req)

	return images.GenerateResult{
		ProviderJobID: jobID,
		Status:        "queued",
	}, nil
}

func (a *GPTi2Adapter) setResult(jobID string, res images.GenerateResult) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.jobs[jobID] = res
}

func (a *GPTi2Adapter) Execute(ctx context.Context, req images.GenerateRequest, providerKey string) (images.ImageResult, error) {
	if strings.TrimSpace(a.cfg.APIKey) == "" {
		log.Printf("[GPTi2Adapter] Execute REJECTED: APIKey missing (redactedKey=%s)", a.cfg.RedactKey())
		return images.ImageResult{}, &images.ClassifiedError{
			Code:      "provider_unavailable",
			Message:   ErrProviderConfigMissing.Error(),
			Retryable: false,
		}
	}

	key := providerKey
	if key == "" {
		key = req.IdempotencyKey
	}
	if key == "" {
		key = fmt.Sprintf("req-%d", time.Now().UnixNano())
	}
	jobID := fmt.Sprintf("gpti2-%s", key)

	payload := gpti2Request{
		Model:      a.cfg.Model,
		Prompt:     req.Prompt,
		Size:       a.cfg.Size,
		Quality:    a.cfg.Quality, // "low" = 50đ/ảnh
		Background: "opaque",
		N:          1,
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return images.ImageResult{}, &images.ClassifiedError{
			Code:      "provider_error",
			Message:   fmt.Sprintf("marshal request failed: %v", err),
			Retryable: false,
		}
	}

	url := strings.TrimRight(a.cfg.BaseURL, "/") + "/images/generations"
	httpReq, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(bodyBytes))
	if err != nil {
		return images.ImageResult{}, &images.ClassifiedError{
			Code:      "provider_error",
			Message:   fmt.Sprintf("create request failed: %v", err),
			Retryable: false,
		}
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+a.cfg.APIKey)
	if key != "" {
		httpReq.Header.Set("Idempotency-Key", key)
	}

	log.Printf("[GPTi2Adapter] Generating image synchronously: model=%s quality=%s size=%s key=%s prompt=%q",
		a.cfg.Model, a.cfg.Quality, a.cfg.Size, a.cfg.RedactKey(), req.Prompt)

	resp, err := a.cfg.HTTPClient.Do(httpReq)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || (ctx.Err() != nil && errors.Is(ctx.Err(), context.DeadlineExceeded)) {
			return images.ImageResult{}, &images.ClassifiedError{
				Code:      "provider_timeout",
				Message:   "GPTi2 request timed out",
				Retryable: false,
				Err:       err,
			}
		}
		return images.ImageResult{}, &images.ClassifiedError{
			Code:      "provider_unavailable",
			Message:   fmt.Sprintf("GPTi2 network error: %v", err),
			Retryable: false,
			Err:       err,
		}
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return images.ImageResult{}, &images.ClassifiedError{
			Code:      "provider_error",
			Message:   fmt.Sprintf("read response failed: %v", err),
			Retryable: false,
		}
	}

	if resp.StatusCode == http.StatusPaymentRequired {
		log.Printf("[GPTi2Adapter] Insufficient balance: 402")
		return images.ImageResult{}, &images.ClassifiedError{
			Code:      "insufficient_balance",
			Message:   ErrGPTi2InsufficientBalance.Error(),
			Retryable: false,
		}
	}

	if resp.StatusCode == http.StatusUnauthorized {
		log.Printf("[GPTi2Adapter] Unauthorized: 401")
		return images.ImageResult{}, &images.ClassifiedError{
			Code:      "provider_unavailable",
			Message:   ErrProviderUnauthorized.Error(),
			Retryable: false,
		}
	}

	if resp.StatusCode == http.StatusTooManyRequests {
		log.Printf("[GPTi2Adapter] Rate limit exceeded: 429")
		return images.ImageResult{}, &images.ClassifiedError{
			Code:      "rate_limit_exceeded",
			Message:   ErrRateLimitExceeded.Error(),
			Retryable: false,
		}
	}

	if resp.StatusCode != http.StatusOK {
		var gErr gpti2Response
		_ = json.Unmarshal(respBytes, &gErr)
		errMsg := fmt.Sprintf("GPTi2 API error HTTP %d", resp.StatusCode)
		code := "provider_error"
		if gErr.Error != nil && gErr.Error.Message != "" {
			errMsg = fmt.Sprintf("GPTi2 error: %s (%s)", gErr.Error.Message, gErr.Error.Code)
			if strings.Contains(strings.ToLower(gErr.Error.Code), "policy") || strings.Contains(strings.ToLower(gErr.Error.Message), "content filter") {
				code = "content_policy_violation"
			}
		}
		log.Printf("[GPTi2Adapter] Non-200 response: %s", errMsg)
		return images.ImageResult{}, &images.ClassifiedError{
			Code:      code,
			Message:   errMsg,
			Retryable: false,
		}
	}

	var gResp gpti2Response
	if err := json.Unmarshal(respBytes, &gResp); err != nil || len(gResp.Data) == 0 {
		return images.ImageResult{}, &images.ClassifiedError{
			Code:      "invalid_image_data",
			Message:   "Invalid response envelope from GPTi2",
			Retryable: false,
		}
	}

	item := gResp.Data[0]
	var imgBytes []byte
	if item.B64JSON != "" {
		decoded, err := base64.StdEncoding.DecodeString(item.B64JSON)
		if err != nil {
			return images.ImageResult{}, &images.ClassifiedError{
				Code:      "invalid_image_data",
				Message:   fmt.Sprintf("Failed to decode base64 image: %v", err),
				Retryable: false,
			}
		}
		imgBytes = decoded
	} else if item.URL != "" {
		downloaded, err := a.downloadImage(ctx, item.URL)
		if err != nil {
			return images.ImageResult{}, &images.ClassifiedError{
				Code:      "provider_unavailable",
				Message:   fmt.Sprintf("Failed to download image from URL: %v", err),
				Retryable: false,
			}
		}
		imgBytes = downloaded
	} else {
		return images.ImageResult{}, &images.ClassifiedError{
			Code:      "invalid_image_data",
			Message:   "No image data returned in GPTi2 response",
			Retryable: false,
		}
	}

	log.Printf("[GPTi2Adapter] Generation SUCCESS: jobID=%s bytesLen=%d priceVND=%d", jobID, len(imgBytes), gResp.PriceVND)
	return images.ImageResult{
		ProviderJobID: jobID,
		ImageBytes:    imgBytes,
		MIMEType:      "image/png",
		PriceVND:      gResp.PriceVND,
	}, nil
}

func (a *GPTi2Adapter) executeGeneration(jobID string, req images.GenerateRequest) {
	ctx, cancel := context.WithTimeout(context.Background(), a.cfg.Timeout)
	defer cancel()

	res, err := a.Execute(ctx, req, jobID)
	if err != nil {
		a.setResult(jobID, images.GenerateResult{
			ProviderJobID: jobID,
			Status:        "failed",
			Error:         err.Error(),
		})
		return
	}

	a.setResult(jobID, images.GenerateResult{
		ProviderJobID: res.ProviderJobID,
		Status:        "succeeded",
		ImageBytes:    res.ImageBytes,
	})
}

func (a *GPTi2Adapter) Poll(ctx context.Context, providerJobID string) (images.GenerateResult, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()

	if res, ok := a.jobs[providerJobID]; ok {
		return res, nil
	}
	return images.GenerateResult{
		ProviderJobID: providerJobID,
		Status:        "failed",
		Error:         "job not found in provider cache",
	}, errors.New("job not found")
}

func (a *GPTi2Adapter) downloadImage(ctx context.Context, url string) ([]byte, error) {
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
		return nil, fmt.Errorf("HTTP GET image returned status %d", resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

// Đảm bảo tuân thủ interface images.ImageAdapter
var _ images.ImageAdapter = (*GPTi2Adapter)(nil)
