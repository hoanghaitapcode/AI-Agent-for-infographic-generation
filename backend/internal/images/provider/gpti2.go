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
	personalBilling bool
	cfg             Config
	mu              sync.RWMutex
	jobs            map[string]images.GenerateResult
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

// NewPersonalGPTi2Adapter isolates a credential to a single job. It does not
// use the legacy sync-to-async retry or emit provider diagnostics.
func NewPersonalGPTi2Adapter(cfg Config) *GPTi2Adapter {
	a := NewGPTi2Adapter(cfg)
	client := *a.cfg.HTTPClient
	client.CheckRedirect = func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }
	a.cfg.HTTPClient = &client
	a.personalBilling = true
	return a
}

func (a *GPTi2Adapter) diagnostic(format string, args ...any) {
	if !a.personalBilling {
		log.Printf(format, args...)
	}
}

func (a *GPTi2Adapter) responseBody(r io.Reader) ([]byte, error) {
	if !a.personalBilling {
		return io.ReadAll(r)
	}
	const limit = 20 << 20
	body, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil || len(body) > limit {
		return nil, errors.New("image provider response could not be read")
	}
	return body, nil
}

type gpti2Request struct {
	Model      string `json:"model"`
	Prompt     string `json:"prompt"`
	Size       string `json:"size"`
	Quality    string `json:"quality"`
	Background string `json:"background"`
	N          int    `json:"n"`
}

type gpti2ErrorDetail struct {
	Message    string `json:"message"`
	Type       string `json:"type"`
	Code       string `json:"code"`
	ImageIndex int    `json:"image_index,omitempty"`
}

type gpti2PriceBreakdown struct {
	ImagesVND     int `json:"images_vnd,omitempty"`
	LongPromptVND int `json:"long_prompt_vnd,omitempty"`
}

type gpti2Response struct {
	Model string `json:"model"`
	Data  []struct {
		B64JSON string `json:"b64_json"`
		URL     string `json:"url"`
	} `json:"data"`
	PriceVND       int                  `json:"price_vnd,omitempty"`
	PriceBreakdown *gpti2PriceBreakdown `json:"price_breakdown,omitempty"`
	BalanceVND     int                  `json:"balance_vnd,omitempty"`
	Error          *gpti2ErrorDetail    `json:"error,omitempty"`
	Expired        bool                 `json:"expired,omitempty"`
}

func (a *GPTi2Adapter) Submit(ctx context.Context, req images.GenerateRequest) (images.GenerateResult, error) {
	if strings.TrimSpace(a.cfg.APIKey) == "" {
		a.diagnostic("[GPTi2Adapter] Submit REJECTED: APIKey missing (redactedKey=%s)", a.cfg.RedactKey())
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
		a.diagnostic("[GPTi2Adapter] Execute REJECTED: APIKey missing (redactedKey=%s)", a.cfg.RedactKey())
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

	size := a.cfg.Size
	if req.Size != "" {
		size = req.Size
	}
	quality := a.cfg.Quality
	if req.Quality != "" {
		quality = req.Quality
	}

	formattedPrompt := req.Prompt
	if !req.IllustrationOnly {
		formattedPrompt = FormatInfographicPrompt(req.Prompt)
	}
	payload := gpti2Request{
		Model:      a.cfg.Model,
		Prompt:     formattedPrompt,
		Size:       size,
		Quality:    quality,
		Background: "opaque",
		N:          1,
	}

	// Chất lượng "high" luôn đi qua endpoint bất đồng bộ /images/jobs để tránh 100s edge timeout
	if strings.EqualFold(quality, "high") {
		return a.executeAsyncJob(ctx, req, payload, key, jobID)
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

	if a.personalBilling {
		httpReq.GetBody = nil
	} // do not replay a paid request
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+a.cfg.APIKey)
	if key != "" {
		httpReq.Header.Set("Idempotency-Key", key)
	}

	a.diagnostic("[GPTi2Adapter] Generating image synchronously: model=%s quality=%s size=%s key=%s prompt=%q",
		a.cfg.Model, quality, size, a.cfg.RedactKey(), formattedPrompt)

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

	respBytes, err := a.responseBody(resp.Body)
	if err != nil {
		return images.ImageResult{}, &images.ClassifiedError{
			Code:      "provider_error",
			Message:   fmt.Sprintf("read response failed: %v", err),
			Retryable: false,
		}
	}

	if resp.StatusCode != http.StatusOK {
		var gErr gpti2Response
		_ = json.Unmarshal(respBytes, &gErr)
		errMsg := ""
		if gErr.Error != nil {
			errMsg = strings.ToLower(gErr.Error.Message)
		}
		// Tự động chuyển sang endpoint bất đồng bộ /images/jobs nếu GPTi2 yêu cầu do timeout hoặc cỡ ảnh
		if !a.personalBilling && !req.IllustrationOnly && (strings.Contains(errMsg, "longer than") || strings.Contains(errMsg, "synchronously") || strings.Contains(errMsg, "jobs") || strings.Contains(errMsg, "async_required")) {
			a.diagnostic("[GPTi2Adapter] Auto-falling back to async jobs endpoint: %s", errMsg)
			return a.executeAsyncJob(ctx, req, payload, key, jobID)
		}

		cErr := classifyGPTi2HTTPError(req.Prompt, resp, respBytes)
		a.diagnostic("[GPTi2Adapter] Non-200 response (%d): code=%s message=%s", resp.StatusCode, cErr.Code, cErr.Message)
		return images.ImageResult{}, cErr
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
	} else if item.URL != "" && !a.personalBilling {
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

	a.diagnostic("[GPTi2Adapter] Generation SUCCESS: jobID=%s bytesLen=%d priceVND=%d", jobID, len(imgBytes), gResp.PriceVND)
	return images.ImageResult{
		ProviderJobID: jobID,
		ImageBytes:    imgBytes,
		MIMEType:      "image/png",
		PriceVND:      gResp.PriceVND,
	}, nil
}

type gpti2JobResponse struct {
	ID       string `json:"id"`
	Status   string `json:"status"`
	PriceVND int    `json:"price_vnd,omitempty"`
	Data     []struct {
		B64JSON string `json:"b64_json"`
		URL     string `json:"url"`
	} `json:"data,omitempty"`
	Error *gpti2ErrorDetail `json:"error,omitempty"`
}

func (a *GPTi2Adapter) executeAsyncJob(ctx context.Context, req images.GenerateRequest, payload gpti2Request, key, jobID string) (images.ImageResult, error) {
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return images.ImageResult{}, &images.ClassifiedError{
			Code:      "provider_error",
			Message:   fmt.Sprintf("marshal request failed: %v", err),
			Retryable: false,
		}
	}

	url := strings.TrimRight(a.cfg.BaseURL, "/") + "/images/jobs"
	httpReq, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(bodyBytes))
	if err != nil {
		return images.ImageResult{}, &images.ClassifiedError{
			Code:      "provider_error",
			Message:   fmt.Sprintf("create job request failed: %v", err),
			Retryable: false,
		}
	}

	if a.personalBilling {
		httpReq.GetBody = nil
	} // do not replay a paid request
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+a.cfg.APIKey)
	if key != "" {
		httpReq.Header.Set("Idempotency-Key", key)
	}

	a.diagnostic("[GPTi2Adapter] Submitting async image job: model=%s quality=%s size=%s key=%s",
		payload.Model, payload.Quality, payload.Size, a.cfg.RedactKey())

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

	respBytes, err := a.responseBody(resp.Body)
	if err != nil {
		return images.ImageResult{}, &images.ClassifiedError{
			Code:      "provider_error",
			Message:   fmt.Sprintf("read job response failed: %v", err),
			Retryable: false,
		}
	}

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusAccepted {
		cErr := classifyGPTi2HTTPError(req.Prompt, resp, respBytes)
		a.diagnostic("[GPTi2Adapter] Non-200 job response (%d): code=%s message=%s", resp.StatusCode, cErr.Code, cErr.Message)
		return images.ImageResult{}, cErr
	}

	var jobResp gpti2JobResponse
	if err := json.Unmarshal(respBytes, &jobResp); err != nil || jobResp.ID == "" {
		return images.ImageResult{}, &images.ClassifiedError{
			Code:      "provider_error",
			Message:   "Invalid response from GPTi2 jobs endpoint",
			Retryable: false,
		}
	}

	providerJobID := jobResp.ID
	if a.personalBilling && strings.IndexFunc(providerJobID, func(r rune) bool {
		return !(r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_')
	}) >= 0 {
		return images.ImageResult{}, &images.ClassifiedError{Code: "provider_outcome_unknown", Message: "Image provider outcome is unknown"}
	}
	pollURL := fmt.Sprintf("%s/images/jobs/%s", strings.TrimRight(a.cfg.BaseURL, "/"), providerJobID)
	a.diagnostic("[GPTi2Adapter] Async job queued: id=%s. Polling for results...", providerJobID)

	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return images.ImageResult{}, &images.ClassifiedError{
				Code:      "provider_timeout",
				Message:   "Yêu cầu tạo ảnh quá thời gian chờ.",
				Retryable: false,
				Err:       ctx.Err(),
			}
		case <-ticker.C:
			pollReq, err := http.NewRequestWithContext(ctx, "GET", pollURL, nil)
			if err != nil {
				continue
			}
			pollReq.Header.Set("Authorization", "Bearer "+a.cfg.APIKey)
			pResp, err := a.cfg.HTTPClient.Do(pollReq)
			if err != nil {
				continue
			}
			pBytes, _ := a.responseBody(pResp.Body)
			pResp.Body.Close()

			if pResp.StatusCode != http.StatusOK {
				continue
			}

			var statusResp gpti2JobResponse
			if err := json.Unmarshal(pBytes, &statusResp); err != nil {
				continue
			}

			switch statusResp.Status {
			case "succeeded":
				var imgBytes []byte
				if len(statusResp.Data) > 0 {
					if statusResp.Data[0].B64JSON != "" {
						imgBytes, _ = base64.StdEncoding.DecodeString(statusResp.Data[0].B64JSON)
					} else if statusResp.Data[0].URL != "" && !a.personalBilling {
						imgBytes, _ = a.downloadImage(ctx, statusResp.Data[0].URL)
					}
				}
				if len(imgBytes) == 0 {
					return images.ImageResult{}, &images.ClassifiedError{
						Code:      "invalid_image_data",
						Message:   "Dữ liệu ảnh trả về từ GPTi2 rỗng",
						Retryable: false,
					}
				}
				price := statusResp.PriceVND
				if price == 0 {
					price = jobResp.PriceVND
				}
				a.diagnostic("[GPTi2Adapter] Async job SUCCESS: id=%s bytesLen=%d priceVND=%d", providerJobID, len(imgBytes), price)
				return images.ImageResult{
					ProviderJobID: jobID,
					ImageBytes:    imgBytes,
					MIMEType:      "image/png",
					PriceVND:      price,
				}, nil

			case "failed":
				fakeResp := &http.Response{StatusCode: http.StatusBadRequest, Header: make(http.Header)}
				return images.ImageResult{}, classifyGPTi2HTTPError(req.Prompt, fakeResp, pBytes)
			}
		}
	}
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

func isVietnameseText(text string) bool {
	for _, r := range text {
		switch r {
		case 'à', 'á', 'ả', 'ã', 'ạ', 'ă', 'ằ', 'ắ', 'ẳ', 'ẵ', 'ặ', 'â', 'ầ', 'ấ', 'ẩ', 'ẫ', 'ậ',
			'è', 'é', 'ẻ', 'ẽ', 'ẹ', 'ê', 'ề', 'ế', 'ể', 'ễ', 'ệ',
			'ì', 'í', 'ỉ', 'ĩ', 'ị',
			'ò', 'ó', 'ỏ', 'õ', 'ọ', 'ô', 'ồ', 'ố', 'ổ', 'ỗ', 'ộ', 'ơ', 'ờ', 'ớ', 'ở', 'ỡ', 'ợ',
			'ù', 'ú', 'ủ', 'ũ', 'ụ', 'ư', 'ừ', 'ứ', 'ử', 'ữ', 'ự',
			'ỳ', 'ý', 'ỷ', 'ỹ', 'ỵ',
			'đ', 'Đ',
			'À', 'Á', 'Ả', 'Ã', 'Ạ', 'Ă', 'Ằ', 'Ắ', 'Ẳ', 'Ẵ', 'Ặ', 'Â', 'Ầ', 'Ấ', 'Ẩ', 'Ẫ', 'Ậ',
			'È', 'É', 'Ẻ', 'Ẽ', 'Ẹ', 'Ê', 'Ề', 'Ế', 'Ể', 'Ễ', 'Ệ',
			'Ì', 'Í', 'Ỉ', 'Ĩ', 'Ị',
			'Ò', 'Ó', 'Ỏ', 'Õ', 'Ọ', 'Ô', 'Ồ', 'Ố', 'Ổ', 'Ỗ', 'Ộ', 'Ơ', 'Ờ', 'Ớ', 'Ở', 'Ỡ', 'Ợ',
			'Ù', 'Ú', 'Ủ', 'Ũ', 'Ụ', 'Ư', 'Ừ', 'Ứ', 'Ử', 'Ữ', 'Ự',
			'Ỳ', 'Ý', 'Ỷ', 'Ỹ', 'Ỵ':
			return true
		}
	}

	lower := strings.ToLower(text)
	words := strings.Fields(lower)
	vnWordMap := map[string]bool{
		"tao": true, "anh": true, "hinh": true, "quy": true, "trinh": true,
		"cua": true, "va": true, "cho": true, "voi": true, "trong": true,
		"khong": true, "duoc": true, "ve": true, "nguoi": true, "nay": true,
	}
	matches := 0
	for _, w := range words {
		w = strings.Trim(w, ".,!?:;\"'()[]{}")
		if vnWordMap[w] {
			matches++
			if matches >= 2 {
				return true
			}
		}
	}

	return false
}

func classifyGPTi2HTTPError(prompt string, resp *http.Response, respBytes []byte) *images.ClassifiedError {
	var gErr gpti2Response
	_ = json.Unmarshal(respBytes, &gErr)

	var errCode string
	var errMsg string
	var imgIndex int
	if gErr.Error != nil {
		errCode = strings.TrimSpace(gErr.Error.Code)
		errMsg = strings.TrimSpace(gErr.Error.Message)
		imgIndex = gErr.Error.ImageIndex
	}

	isVN := isVietnameseText(prompt)

	switch resp.StatusCode {
	case http.StatusUnauthorized: // 401
		var msg string
		if isVN {
			msg = "Khóa API GPTi2 không hợp lệ hoặc đã hết hạn (invalid_api_key)."
		} else {
			msg = "Invalid or expired GPTi2 API key (invalid_api_key)."
			if errMsg != "" {
				msg = fmt.Sprintf("Invalid GPTi2 API key: %s", errMsg)
			}
		}
		return &images.ClassifiedError{
			Code:      "invalid_api_key",
			Message:   msg,
			Retryable: false,
			Err:       ErrProviderUnauthorized,
		}

	case http.StatusPaymentRequired: // 402
		var msg string
		if isVN {
			msg = "Số dư tài khoản GPTi2 không đủ để tạo ảnh (insufficient_balance)."
			if errMsg != "" {
				msg = fmt.Sprintf("Số dư tài khoản GPTi2 không đủ: %s", errMsg)
			} else if gErr.PriceBreakdown != nil && gErr.PriceVND > 0 {
				msg = fmt.Sprintf("Số dư tài khoản GPTi2 không đủ. Lượt này tốn %dđ (ảnh: %dđ, phụ thu mô tả dài: %dđ), số dư hiện tại: %dđ.",
					gErr.PriceVND, gErr.PriceBreakdown.ImagesVND, gErr.PriceBreakdown.LongPromptVND, gErr.BalanceVND)
			}
		} else {
			msg = "Insufficient GPTi2 account balance to generate image (insufficient_balance)."
			if errMsg != "" {
				msg = fmt.Sprintf("Insufficient GPTi2 account balance: %s", errMsg)
			} else if gErr.PriceBreakdown != nil && gErr.PriceVND > 0 {
				msg = fmt.Sprintf("Insufficient GPTi2 account balance. This request requires %d VND (image: %d VND, long prompt surcharge: %d VND), current balance: %d VND.",
					gErr.PriceVND, gErr.PriceBreakdown.ImagesVND, gErr.PriceBreakdown.LongPromptVND, gErr.BalanceVND)
			}
		}
		return &images.ClassifiedError{
			Code:      "insufficient_balance",
			Message:   msg,
			Retryable: false,
			Err:       ErrGPTi2InsufficientBalance,
		}

	case http.StatusTooManyRequests: // 429
		retryAfter := resp.Header.Get("Retry-After")
		code := "rate_limit_exceeded"
		if errCode == "too_many_jobs" {
			code = "too_many_jobs"
		}
		var msg string
		if isVN {
			msg = "Đã vượt quá hạn mức yêu cầu GPTi2 (RPM hoặc số đơn đang chạy). Hệ thống đang quá tải, vui lòng thử lại sau."
			if retryAfter != "" {
				msg = fmt.Sprintf("Đã vượt quá hạn mức GPTi2 (RPM hoặc số đơn đang chạy). Vui lòng thử lại sau %s giây.", retryAfter)
			} else if errMsg != "" {
				msg = fmt.Sprintf("Đã vượt quá hạn mức GPTi2: %s", errMsg)
			}
		} else {
			msg = "GPTi2 rate limit exceeded (RPM or concurrent jobs). System is busy, please try again later."
			if retryAfter != "" {
				msg = fmt.Sprintf("GPTi2 rate limit exceeded (RPM or concurrent jobs). Please retry after %s seconds.", retryAfter)
			} else if errMsg != "" {
				msg = fmt.Sprintf("GPTi2 rate limit exceeded: %s", errMsg)
			}
		}
		return &images.ClassifiedError{
			Code:      code,
			Message:   msg,
			Retryable: true,
			Err:       ErrRateLimitExceeded,
		}

	case http.StatusServiceUnavailable: // 503
		if errCode == "server_draining" || strings.Contains(strings.ToLower(errMsg), "draining") {
			var msg string
			if isVN {
				msg = "Máy chủ tạo ảnh GPTi2 đang khởi động lại (server_draining). Vui lòng thử lại sau ~15 giây."
			} else {
				msg = "GPTi2 image generation server is restarting (server_draining). Please try again in ~15 seconds."
			}
			return &images.ClassifiedError{
				Code:      "server_draining",
				Message:   msg,
				Retryable: true,
			}
		}
		var msg string
		if isVN {
			msg = "Dịch vụ tạo ảnh GPTi2 tạm thời không khả dụng (HTTP 503). Vui lòng thử lại sau."
			if errMsg != "" {
				msg = fmt.Sprintf("Dịch vụ GPTi2 tạm thời không khả dụng: %s", errMsg)
			}
		} else {
			msg = "GPTi2 image generation service is temporarily unavailable (HTTP 503). Please try again later."
			if errMsg != "" {
				msg = fmt.Sprintf("GPTi2 service temporarily unavailable: %s", errMsg)
			}
		}
		return &images.ClassifiedError{
			Code:      "provider_unavailable",
			Message:   msg,
			Retryable: true,
		}

	case 524, http.StatusGatewayTimeout: // 524 Cloudflare timeout, 504
		var msg string
		if isVN {
			msg = "Yêu cầu tạo ảnh quá thời gian chờ (Cloudflare timeout 100s). Với ảnh độ phân giải cao hoặc kích thước lớn, vui lòng giảm kích thước/chất lượng hoặc thử lại."
		} else {
			msg = "Image generation request timed out (Cloudflare 100s timeout). For high-resolution or large images, please reduce size/quality or try again."
		}
		return &images.ClassifiedError{
			Code:      "provider_timeout",
			Message:   msg,
			Retryable: false,
		}

	case http.StatusBadRequest: // 400
		switch errCode {
		case "invalid_size":
			var msg string
			if isVN {
				msg = "Kích thước ảnh không hợp lệ."
				if errMsg != "" {
					msg = fmt.Sprintf("Kích thước ảnh không hợp lệ: %s", errMsg)
				}
			} else {
				msg = "Invalid image dimensions."
				if errMsg != "" {
					msg = fmt.Sprintf("Invalid image dimensions: %s", errMsg)
				}
			}
			return &images.ClassifiedError{Code: "invalid_size", Message: msg, Retryable: false}

		case "invalid_quality":
			var msg string
			if isVN {
				msg = "Chất lượng ảnh không hợp lệ (chỉ hỗ trợ low, medium, high)."
				if errMsg != "" {
					msg = fmt.Sprintf("Chất lượng ảnh không hợp lệ: %s", errMsg)
				}
			} else {
				msg = "Invalid image quality (only low, medium, high are supported)."
				if errMsg != "" {
					msg = fmt.Sprintf("Invalid image quality: %s", errMsg)
				}
			}
			return &images.ClassifiedError{Code: "invalid_quality", Message: msg, Retryable: false}

		case "image_truncated":
			var msg string
			if isVN {
				msg = "Ảnh tham chiếu bị cắt cụt hoặc không đọc được."
				if imgIndex > 0 {
					msg = fmt.Sprintf("Ảnh tham chiếu số %d bị cắt cụt hoặc không đọc được.", imgIndex)
				}
				if errMsg != "" {
					msg += " " + errMsg
				}
			} else {
				msg = "Reference image is truncated or unreadable."
				if imgIndex > 0 {
					msg = fmt.Sprintf("Reference image #%d is truncated or unreadable.", imgIndex)
				}
				if errMsg != "" {
					msg += " " + errMsg
				}
			}
			return &images.ClassifiedError{Code: "image_truncated", Message: msg, Retryable: false}

		case "invalid_image":
			var msg string
			if isVN {
				msg = "Ảnh tham chiếu không hợp lệ hoặc bị lỗi."
				if errMsg != "" {
					msg = fmt.Sprintf("Ảnh tham chiếu không hợp lệ: %s", errMsg)
				}
			} else {
				msg = "Reference image is invalid or corrupt."
				if errMsg != "" {
					msg = fmt.Sprintf("Invalid reference image: %s", errMsg)
				}
			}
			return &images.ClassifiedError{Code: "invalid_image", Message: msg, Retryable: false}

		case "too_many_images":
			var msg string
			if isVN {
				msg = "Số lượng ảnh tham chiếu vượt quá giới hạn cho phép."
				if errMsg != "" {
					msg = fmt.Sprintf("Số lượng ảnh vượt quá giới hạn: %s", errMsg)
				}
			} else {
				msg = "Number of reference images exceeds the allowed limit."
				if errMsg != "" {
					msg = fmt.Sprintf("Too many reference images: %s", errMsg)
				}
			}
			return &images.ClassifiedError{Code: "too_many_images", Message: msg, Retryable: false}

		case "images_too_large":
			var msg string
			if isVN {
				msg = "Tổng dung lượng ảnh tham chiếu vượt quá giới hạn cho phép."
				if errMsg != "" {
					msg = fmt.Sprintf("Dung lượng ảnh vượt quá giới hạn: %s", errMsg)
				}
			} else {
				msg = "Total payload size of reference images exceeds the allowed limit."
				if errMsg != "" {
					msg = fmt.Sprintf("Reference images too large: %s", errMsg)
				}
			}
			return &images.ClassifiedError{Code: "images_too_large", Message: msg, Retryable: false}

		case "prompt_too_long":
			var msg string
			if isVN {
				msg = "Mô tả ảnh vượt quá giới hạn tối đa 12.000 token."
				if errMsg != "" {
					msg = fmt.Sprintf("Mô tả ảnh quá dài: %s", errMsg)
				}
			} else {
				msg = "Image prompt exceeds the maximum limit of 12,000 tokens."
				if errMsg != "" {
					msg = fmt.Sprintf("Prompt too long: %s", errMsg)
				}
			}
			return &images.ClassifiedError{Code: "prompt_too_long", Message: msg, Retryable: false}

		default:
			code := "invalid_request"
			var msg string
			if strings.Contains(strings.ToLower(errMsg), "longer than") || strings.Contains(strings.ToLower(errMsg), "synchronously") || strings.Contains(strings.ToLower(errMsg), "/images/jobs") || strings.Contains(strings.ToLower(errCode), "async_required") {
				code = "provider_timeout"
				if isVN {
					msg = "Ảnh chất lượng Cao (High) hoặc kích thước lớn cần nhiều thời gian xử lý hơn. Bạn vui lòng thử chọn chất lượng Cân bằng (Medium) hoặc Tiêu chuẩn (Low) để tạo nhanh hơn."
				} else {
					msg = "High quality image generation takes longer than usual. Please select Medium or Low quality for faster results."
				}
			} else if strings.Contains(strings.ToLower(errCode), "policy") || strings.Contains(strings.ToLower(errMsg), "content filter") {
				code = "content_policy_violation"
				if isVN {
					msg = "Mô tả của bạn đã bị bộ lọc an toàn nội dung từ chối. Các nguyên nhân phổ biến: từ ngữ bạo lực, nhạy cảm, tên người thật hoặc nhân vật có bản quyền. Vui lòng điều chỉnh lại câu mô tả và thử lại."
				} else {
					if errMsg != "" {
						msg = fmt.Sprintf("Prompt violates the image provider's safety policy: %s", errMsg)
					} else {
						msg = "Your prompt was rejected by the content filter. Common causes: violent or sexual wording, real people, or copyrighted characters. Rephrase and try again."
					}
				}
			} else {
				if isVN {
					if errMsg != "" && !strings.Contains(strings.ToLower(errMsg), "invalid") && !strings.Contains(errMsg, "POST") && !strings.Contains(errMsg, "curl") {
						msg = fmt.Sprintf("Yêu cầu tạo ảnh không hợp lệ: %s", errMsg)
					} else {
						msg = "Yêu cầu tạo ảnh không hợp lệ. Vui lòng kiểm tra lại câu mô tả hoặc kích thước ảnh."
					}
				} else {
					if errMsg != "" && !strings.Contains(errMsg, "POST") {
						msg = fmt.Sprintf("Invalid image generation request: %s", errMsg)
					} else {
						msg = "Invalid image generation request. Please check your prompt and options."
					}
				}
			}
			return &images.ClassifiedError{Code: code, Message: msg, Retryable: false}
		}

	default:
		code := "provider_error"
		var msg string
		if isVN {
			msg = fmt.Sprintf("Lỗi từ nhà cung cấp GPTi2 (HTTP %d)", resp.StatusCode)
			if errMsg != "" {
				msg = fmt.Sprintf("Lỗi từ GPTi2 (HTTP %d): %s", resp.StatusCode, errMsg)
			}
		} else {
			msg = fmt.Sprintf("Error from GPTi2 provider (HTTP %d)", resp.StatusCode)
			if errMsg != "" {
				msg = fmt.Sprintf("GPTi2 provider error (HTTP %d): %s", resp.StatusCode, errMsg)
			}
		}
		return &images.ClassifiedError{
			Code:      code,
			Message:   msg,
			Retryable: false,
		}
	}
}

// Đảm bảo tuân thủ interface images.ImageAdapter
var _ images.ImageAdapter = (*GPTi2Adapter)(nil)
