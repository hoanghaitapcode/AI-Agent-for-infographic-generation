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
		// GPTi2 docs khuyến nghị timeout client ít nhất 120s vì hệ thống có thể xếp hàng
		cfg.Timeout = 120 * time.Second
	}
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{Timeout: cfg.Timeout}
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

func (a *GPTi2Adapter) executeGeneration(jobID string, req images.GenerateRequest) {
	ctx, cancel := context.WithTimeout(context.Background(), a.cfg.Timeout)
	defer cancel()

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
		a.setResult(jobID, images.GenerateResult{
			ProviderJobID: jobID,
			Status:        "failed",
			Error:         fmt.Sprintf("marshal request failed: %v", err),
		})
		return
	}

	url := strings.TrimRight(a.cfg.BaseURL, "/") + "/images/generations"
	httpReq, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(bodyBytes))
	if err != nil {
		a.setResult(jobID, images.GenerateResult{
			ProviderJobID: jobID,
			Status:        "failed",
			Error:         fmt.Sprintf("create request failed: %v", err),
		})
		return
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+a.cfg.APIKey)
	if req.IdempotencyKey != "" {
		httpReq.Header.Set("Idempotency-Key", req.IdempotencyKey)
	}

	log.Printf("[GPTi2Adapter] Generating image: model=%s quality=%s size=%s key=%s prompt=%q",
		a.cfg.Model, a.cfg.Quality, a.cfg.Size, a.cfg.RedactKey(), req.Prompt)

	resp, err := a.cfg.HTTPClient.Do(httpReq)
	if err != nil {
		log.Printf("[GPTi2Adapter] HTTP request error: %v", err)
		a.setResult(jobID, images.GenerateResult{
			ProviderJobID: jobID,
			Status:        "failed",
			Error:         fmt.Sprintf("GPTi2 network error: %v", err),
		})
		return
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		a.setResult(jobID, images.GenerateResult{
			ProviderJobID: jobID,
			Status:        "failed",
			Error:         fmt.Sprintf("read response failed: %v", err),
		})
		return
	}

	if resp.StatusCode == http.StatusPaymentRequired {
		log.Printf("[GPTi2Adapter] Insufficient balance: 402")
		a.setResult(jobID, images.GenerateResult{
			ProviderJobID: jobID,
			Status:        "failed",
			Error:         ErrGPTi2InsufficientBalance.Error(),
		})
		return
	}

	if resp.StatusCode == http.StatusUnauthorized {
		log.Printf("[GPTi2Adapter] Unauthorized: 401")
		a.setResult(jobID, images.GenerateResult{
			ProviderJobID: jobID,
			Status:        "failed",
			Error:         ErrProviderUnauthorized.Error(),
		})
		return
	}

	if resp.StatusCode == http.StatusTooManyRequests {
		log.Printf("[GPTi2Adapter] Rate limit exceeded: 429")
		a.setResult(jobID, images.GenerateResult{
			ProviderJobID: jobID,
			Status:        "failed",
			Error:         ErrRateLimitExceeded.Error(),
		})
		return
	}

	if resp.StatusCode != http.StatusOK {
		var gErr gpti2Response
		_ = json.Unmarshal(respBytes, &gErr)
		errMsg := fmt.Sprintf("GPTi2 API error HTTP %d", resp.StatusCode)
		if gErr.Error != nil && gErr.Error.Message != "" {
			errMsg = fmt.Sprintf("GPTi2 error: %s (%s)", gErr.Error.Message, gErr.Error.Code)
		}
		log.Printf("[GPTi2Adapter] Non-200 response: %s", errMsg)
		a.setResult(jobID, images.GenerateResult{
			ProviderJobID: jobID,
			Status:        "failed",
			Error:         errMsg,
		})
		return
	}

	var gResp gpti2Response
	if err := json.Unmarshal(respBytes, &gResp); err != nil || len(gResp.Data) == 0 {
		a.setResult(jobID, images.GenerateResult{
			ProviderJobID: jobID,
			Status:        "failed",
			Error:         "Invalid response envelope from GPTi2",
		})
		return
	}

	item := gResp.Data[0]
	var imgBytes []byte
	if item.B64JSON != "" {
		decoded, err := base64.StdEncoding.DecodeString(item.B64JSON)
		if err != nil {
			a.setResult(jobID, images.GenerateResult{
				ProviderJobID: jobID,
				Status:        "failed",
				Error:         fmt.Sprintf("Failed to decode base64 image: %v", err),
			})
			return
		}
		imgBytes = decoded
	} else if item.URL != "" {
		downloaded, err := a.downloadImage(ctx, item.URL)
		if err != nil {
			a.setResult(jobID, images.GenerateResult{
				ProviderJobID: jobID,
				Status:        "failed",
				Error:         fmt.Sprintf("Failed to download image from URL: %v", err),
			})
			return
		}
		imgBytes = downloaded
	} else {
		a.setResult(jobID, images.GenerateResult{
			ProviderJobID: jobID,
			Status:        "failed",
			Error:         "No image data returned in GPTi2 response",
		})
		return
	}

	log.Printf("[GPTi2Adapter] Generation SUCCESS: jobID=%s bytesLen=%d priceVND=%d", jobID, len(imgBytes), gResp.PriceVND)
	a.setResult(jobID, images.GenerateResult{
		ProviderJobID: jobID,
		Status:        "succeeded",
		ImageBytes:    imgBytes,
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
