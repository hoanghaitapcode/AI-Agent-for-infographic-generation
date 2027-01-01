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

const (
	codeContentPolicyViolation = "content_policy_violation"
	codeImageTruncated         = "image_truncated"
	codeImagesTooLarge         = "images_too_large"
	codeInsufficientBalance    = "insufficient_balance"
	codeInvalidAPIKey          = "invalid_api_key"
	codeInvalidImage           = "invalid_image"
	codeInvalidQuality         = "invalid_quality"
	codeInvalidSize            = "invalid_size"
	codePromptTooLong          = "prompt_too_long"
	codeTooManyJobs            = "too_many_jobs"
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

const gpti2PublicBase = "https://gpti2.store/v1"

// Generation, single-source edits and estimates use the same defaults.
func (cfg *Config) gpti2Defaults() {
	if cfg.Model == "" {
		cfg.Model = "gpt-image-2"
	}
	if cfg.Size == "" {
		cfg.Size = "1024x1024"
	}
	if cfg.Quality == "" {
		cfg.Quality = "low"
	}
}

// NewGPTi2Adapter khởi tạo adapter cho GPTi2 Store.
func NewGPTi2Adapter(cfg Config) *GPTi2Adapter {
	cfg.gpti2Defaults()
	if cfg.BaseURL == "" {
		cfg.BaseURL = gpti2PublicBase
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
			Status: statusFailed,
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
		Status:        statusRunning,
	}
	a.mu.Unlock()

	// Chạy tạo ảnh ngầm trong goroutine để tránh chặn HTTP request hoặc bị Chi timeout 10s
	go a.executeGeneration(jobID, req)

	return images.GenerateResult{
		ProviderJobID: jobID,
		Status:        statusQueued,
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
			Code:      images.CodeProviderUnavailable,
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
	if !req.Compiled && !req.IllustrationOnly {
		formattedPrompt = formatGenerationPrompt(req.Prompt, req.Styled)
	}
	payload := gpti2Request{
		Model:      a.cfg.Model,
		Prompt:     formattedPrompt,
		Size:       size,
		Quality:    quality,
		Background: "opaque",
		N:          1,
	}

	// Luôn đi qua endpoint bất đồng bộ /images/jobs cho mọi mức quality (low/medium/high)
	// để tránh lỗi edge timeout / HTTP/2 GOAWAY (~60s) trên endpoint đồng bộ /images/generations.
	return a.executeAsyncJob(ctx, req, payload, key, jobID)
}

type gpti2JobResponse struct {
	Model    string `json:"model"`
	ID       string `json:"id"`
	Status   string `json:"status"`
	PriceVND *int64 `json:"price_vnd,omitempty"`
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
			Code:      images.CodeProviderError,
			Message:   fmt.Sprintf("marshal request failed: %v", err),
			Retryable: false,
		}
	}

	url := strings.TrimRight(a.cfg.BaseURL, "/") + "/images/jobs"
	httpReq, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(bodyBytes))
	if err != nil {
		return images.ImageResult{}, &images.ClassifiedError{
			Code:      images.CodeProviderError,
			Message:   fmt.Sprintf("create job request failed: %v", err),
			Retryable: false,
		}
	}

	httpReq.GetBody = nil // Never replay a paid POST after a transport failure.
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+a.cfg.APIKey)
	if key != "" {
		httpReq.Header.Set("Idempotency-Key", key)
	}

	a.diagnostic("[GPTi2Adapter] Submitting async image job: model=%s quality=%s size=%s key=%s",
		payload.Model, payload.Quality, payload.Size, a.cfg.RedactKey())

	client := *a.cfg.HTTPClient
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := client.Do(httpReq)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || (ctx.Err() != nil && errors.Is(ctx.Err(), context.DeadlineExceeded)) {
			return images.ImageResult{}, &images.ClassifiedError{
				Code:      images.CodeProviderTimeout,
				Message:   "GPTi2 request timed out",
				Retryable: false,
				Err:       err,
			}
		}
		return images.ImageResult{}, &images.ClassifiedError{
			Code:      images.CodeProviderUnavailable,
			Message:   fmt.Sprintf("GPTi2 network error: %v", err),
			Retryable: false,
			Err:       err,
		}
	}
	defer resp.Body.Close()

	respBytes, err := a.responseBody(resp.Body)
	if err != nil {
		return images.ImageResult{}, &images.ClassifiedError{
			Code:      images.CodeProviderError,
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
			Code:      images.CodeProviderError,
			Message:   "Invalid response from GPTi2 jobs endpoint",
			Retryable: false,
		}
	}

	if req.OnAccepted != nil {
		if err := req.OnAccepted(jobResp.ID, jobResp.PriceVND); err != nil {
			return images.ImageResult{}, err
		}
	}
	if jobResp.Status == statusSucceeded {
		return a.decodeAsyncJobImage(ctx, jobResp, jobResp.PriceVND, jobResp.ID, jobID)
	}
	if jobResp.Status == statusFailed {
		return images.ImageResult{}, failedJobError(req.Prompt, respBytes)
	}

	return a.pollGeneration(ctx, &client, jobResp, req.Prompt, jobID)
}

func invalidJobIDRune(r rune) bool {
	return !(r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_')
}

func (a *GPTi2Adapter) pollGeneration(ctx context.Context, client *http.Client, jobResp gpti2JobResponse, prompt, jobID string) (images.ImageResult, error) {
	providerJobID := jobResp.ID
	if strings.IndexFunc(providerJobID, invalidJobIDRune) >= 0 {
		return images.ImageResult{}, &images.ClassifiedError{Code: images.CodeProviderOutcomeUnknown, Message: "Image provider outcome is unknown"}
	}
	pollURL := fmt.Sprintf("%s/images/jobs/%s", strings.TrimRight(a.cfg.BaseURL, "/"), providerJobID)
	a.diagnostic("[GPTi2Adapter] Async job queued: id=%s. Polling for results...", providerJobID)

	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		statusResp, pBytes, ok := a.readJobStatus(ctx, client, pollURL)
		if ok {
			if statusResp.ID != "" && statusResp.ID != providerJobID {
				return images.ImageResult{}, &images.ClassifiedError{Code: images.CodeProviderOutcomeUnknown, Message: "Provider returned a different job."}
			}
			if statusResp.Model == "" {
				statusResp.Model = jobResp.Model
			}
			switch statusResp.Status {
			case statusSucceeded:
				return a.decodeAsyncJobImage(ctx, statusResp, jobResp.PriceVND, providerJobID, jobID)
			case statusFailed:
				return images.ImageResult{}, failedJobError(prompt, pBytes)
			}
		}

		select {
		case <-ctx.Done():
			return images.ImageResult{}, &images.ClassifiedError{
				Code:      images.CodeProviderTimeout,
				Message:   "Yêu cầu tạo ảnh quá thời gian chờ.",
				Retryable: false,
				Err:       ctx.Err(),
			}
		case <-ticker.C:
		}
	}
}

// A failed status read is transient. Only the caller controls the polling deadline.
func (a *GPTi2Adapter) readJobStatus(ctx context.Context, client *http.Client, pollURL string) (gpti2JobResponse, []byte, bool) {
	var status gpti2JobResponse
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, pollURL, nil)
	if err != nil {
		return status, nil, false
	}
	req.Header.Set("Authorization", "Bearer "+a.cfg.APIKey)
	resp, err := client.Do(req)
	if err != nil {
		return status, nil, false
	}
	data, _ := a.responseBody(resp.Body)
	resp.Body.Close()
	ok := resp.StatusCode == http.StatusOK && json.Unmarshal(data, &status) == nil
	return status, data, ok
}

func (a *GPTi2Adapter) decodeAsyncJobImage(ctx context.Context, statusResp gpti2JobResponse, submitted *int64, providerJobID, jobID string) (images.ImageResult, error) {
	if statusResp.Error != nil {
		return images.ImageResult{}, &images.ClassifiedError{Code: images.CodeProviderOutcomeUnknown, Message: "Conflicting image result."}
	}
	var imgBytes []byte
	var decodeErr error
	if len(statusResp.Data) > 0 {
		if statusResp.Data[0].B64JSON != "" {
			imgBytes, decodeErr = base64.StdEncoding.DecodeString(statusResp.Data[0].B64JSON)
		} else if statusResp.Data[0].URL != "" {
			if a.personalBilling {
				// Only download from the API origin or explicitly trusted HTTPS
				// storage origins, without credentials or redirects.
				imgBytes, decodeErr = downloadGPTi2ResultImage(ctx, a.cfg.HTTPClient, a.cfg.BaseURL, a.cfg.ResultOrigins, statusResp.Data[0].URL, images.DefaultLimits().MaxFileBytes)
			} else {
				imgBytes, _ = a.downloadImage(ctx, statusResp.Data[0].URL)
			}
		}
	}
	if len(imgBytes) == 0 || decodeErr != nil || (a.personalBilling && int64(len(imgBytes)) > images.DefaultLimits().MaxFileBytes) {
		return images.ImageResult{ActualProviderJobID: providerJobID, ProviderModel: statusResp.Model, SubmittedPriceVND: submitted, FinalPriceVND: statusResp.PriceVND}, &images.ClassifiedError{
			Code:      images.CodeInvalidImageData,
			Message:   "Dữ liệu ảnh trả về từ GPTi2 rỗng",
			Retryable: false,
		}
	}
	price := displayPrice(statusResp.PriceVND, submitted)
	a.diagnostic("[GPTi2Adapter] Async job SUCCESS: id=%s bytesLen=%d priceVND=%d", providerJobID, len(imgBytes), price)
	return images.ImageResult{
		ProviderJobID: jobID,
		ImageBytes:    imgBytes,
		MIMEType:      mimePNG,
		PriceVND:      price, ActualProviderJobID: providerJobID, ProviderModel: statusResp.Model, SubmittedPriceVND: submitted, FinalPriceVND: statusResp.PriceVND,
	}, nil
}

func (a *GPTi2Adapter) executeGeneration(jobID string, req images.GenerateRequest) {
	ctx, cancel := context.WithTimeout(context.Background(), a.cfg.Timeout)
	defer cancel()

	res, err := a.Execute(ctx, req, jobID)
	if err != nil {
		a.setResult(jobID, images.GenerateResult{
			ProviderJobID: jobID,
			Status:        statusFailed,
			Error:         err.Error(),
		})
		return
	}

	a.setResult(jobID, images.GenerateResult{
		ProviderJobID: res.ProviderJobID,
		Status:        statusSucceeded,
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
		Status:        statusFailed,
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

// GPTi2 supplies a detail for some failures. Keep localized fallbacks for
// empty responses and preserve which errors may include upstream details.
type gpti2Message struct{ vi, en string }

func (m gpti2Message) text(vietnamese bool) string {
	if vietnamese {
		return m.vi
	}
	return m.en
}

func classifyGPTi2HTTPError(prompt string, resp *http.Response, respBytes []byte) *images.ClassifiedError {
	var body gpti2Response
	_ = json.Unmarshal(respBytes, &body)
	var code, detail string
	var index int
	if body.Error != nil {
		code = strings.TrimSpace(body.Error.Code)
		detail = strings.TrimSpace(body.Error.Message)
		index = body.Error.ImageIndex
	}
	vi := isVietnameseText(prompt)
	switch resp.StatusCode {
	case http.StatusBadRequest:
		return gpti2BadRequest(code, detail, index, vi)
	case http.StatusUnauthorized:
		msg := (gpti2Message{"Khóa API GPTi2 không hợp lệ hoặc đã hết hạn (invalid_api_key).", "Invalid or expired GPTi2 API key (invalid_api_key)."}).text(vi)
		if !vi && detail != "" {
			msg = fmt.Sprintf("Invalid GPTi2 API key: %s", detail)
		}
		return &images.ClassifiedError{Code: codeInvalidAPIKey, Message: msg, Err: ErrProviderUnauthorized}
	case http.StatusPaymentRequired:
		msg := (gpti2Message{"Số dư tài khoản GPTi2 không đủ để tạo ảnh (insufficient_balance).", "Insufficient GPTi2 account balance to generate image (insufficient_balance)."}).text(vi)
		if detail != "" {
			msg = fmt.Sprintf((gpti2Message{"Số dư tài khoản GPTi2 không đủ: %s", "Insufficient GPTi2 account balance: %s"}).text(vi), detail)
		} else if price := body.PriceBreakdown; price != nil && body.PriceVND > 0 {
			format := (gpti2Message{"Số dư tài khoản GPTi2 không đủ. Lượt này tốn %dđ (ảnh: %dđ, phụ thu mô tả dài: %dđ), số dư hiện tại: %dđ.",
				"Insufficient GPTi2 account balance. This request requires %d VND (image: %d VND, long prompt surcharge: %d VND), current balance: %d VND."}).text(vi)
			msg = fmt.Sprintf(format, body.PriceVND, price.ImagesVND, price.LongPromptVND, body.BalanceVND)
		}
		return &images.ClassifiedError{Code: codeInsufficientBalance, Message: msg, Err: ErrGPTi2InsufficientBalance}
	case http.StatusTooManyRequests:
		if code != codeTooManyJobs {
			code = "rate_limit_exceeded"
		}
		msg := (gpti2Message{"Đã vượt quá hạn mức yêu cầu GPTi2 (RPM hoặc số đơn đang chạy). Hệ thống đang quá tải, vui lòng thử lại sau.",
			"GPTi2 rate limit exceeded (RPM or concurrent jobs). System is busy, please try again later."}).text(vi)
		if retry := resp.Header.Get("Retry-After"); retry != "" {
			msg = fmt.Sprintf((gpti2Message{"Đã vượt quá hạn mức GPTi2 (RPM hoặc số đơn đang chạy). Vui lòng thử lại sau %s giây.",
				"GPTi2 rate limit exceeded (RPM or concurrent jobs). Please retry after %s seconds."}).text(vi), retry)
		} else if detail != "" {
			msg = fmt.Sprintf((gpti2Message{"Đã vượt quá hạn mức GPTi2: %s", "GPTi2 rate limit exceeded: %s"}).text(vi), detail)
		}
		return &images.ClassifiedError{Code: code, Message: msg, Retryable: true, Err: ErrRateLimitExceeded}
	case http.StatusServiceUnavailable:
		if code == "server_draining" || strings.Contains(strings.ToLower(detail), "draining") {
			msg := (gpti2Message{"Máy chủ tạo ảnh GPTi2 đang khởi động lại (server_draining). Vui lòng thử lại sau ~15 giây.",
				"GPTi2 image generation server is restarting (server_draining). Please try again in ~15 seconds."}).text(vi)
			return &images.ClassifiedError{Code: "server_draining", Message: msg, Retryable: true}
		}
		msg := (gpti2Message{"Dịch vụ tạo ảnh GPTi2 tạm thời không khả dụng (HTTP 503). Vui lòng thử lại sau.",
			"GPTi2 image generation service is temporarily unavailable (HTTP 503). Please try again later."}).text(vi)
		if detail != "" {
			msg = fmt.Sprintf((gpti2Message{"Dịch vụ GPTi2 tạm thời không khả dụng: %s", "GPTi2 service temporarily unavailable: %s"}).text(vi), detail)
		}
		return &images.ClassifiedError{Code: images.CodeProviderUnavailable, Message: msg, Retryable: true}
	case 524, http.StatusGatewayTimeout:
		msg := (gpti2Message{"Yêu cầu tạo ảnh quá thời gian chờ (Cloudflare timeout 100s). Với ảnh độ phân giải cao hoặc kích thước lớn, vui lòng giảm kích thước/chất lượng hoặc thử lại.",
			"Image generation request timed out (Cloudflare 100s timeout). For high-resolution or large images, please reduce size/quality or try again."}).text(vi)
		return &images.ClassifiedError{Code: images.CodeProviderTimeout, Message: msg}
	default:
		msg := fmt.Sprintf((gpti2Message{"Lỗi từ nhà cung cấp GPTi2 (HTTP %d)", "Error from GPTi2 provider (HTTP %d)"}).text(vi), resp.StatusCode)
		if detail != "" {
			msg = fmt.Sprintf((gpti2Message{"Lỗi từ GPTi2 (HTTP %d): %s", "GPTi2 provider error (HTTP %d): %s"}).text(vi), resp.StatusCode, detail)
		}
		return &images.ClassifiedError{Code: images.CodeProviderError, Message: msg}
	}
}

var gpti2InputErrors = map[string]struct{ fallback, withDetail gpti2Message }{
	codeInvalidSize: {
		fallback:   gpti2Message{"Kích thước ảnh không hợp lệ.", "Invalid image dimensions."},
		withDetail: gpti2Message{"Kích thước ảnh không hợp lệ: %s", "Invalid image dimensions: %s"},
	},
	codeInvalidQuality: {
		fallback:   gpti2Message{"Chất lượng ảnh không hợp lệ (chỉ hỗ trợ low, medium, high).", "Invalid image quality (only low, medium, high are supported)."},
		withDetail: gpti2Message{"Chất lượng ảnh không hợp lệ: %s", "Invalid image quality: %s"},
	},
	codeInvalidImage: {
		fallback:   gpti2Message{"Ảnh tham chiếu không hợp lệ hoặc bị lỗi.", "Reference image is invalid or corrupt."},
		withDetail: gpti2Message{"Ảnh tham chiếu không hợp lệ: %s", "Invalid reference image: %s"},
	},
	"too_many_images": {
		fallback:   gpti2Message{"Số lượng ảnh tham chiếu vượt quá giới hạn cho phép.", "Number of reference images exceeds the allowed limit."},
		withDetail: gpti2Message{"Số lượng ảnh vượt quá giới hạn: %s", "Too many reference images: %s"},
	},
	codeImagesTooLarge: {
		fallback:   gpti2Message{"Tổng dung lượng ảnh tham chiếu vượt quá giới hạn cho phép.", "Total payload size of reference images exceeds the allowed limit."},
		withDetail: gpti2Message{"Dung lượng ảnh vượt quá giới hạn: %s", "Reference images too large: %s"},
	},
	codePromptTooLong: {
		fallback:   gpti2Message{"Mô tả ảnh vượt quá giới hạn tối đa 12.000 token.", "Image prompt exceeds the maximum limit of 12,000 tokens."},
		withDetail: gpti2Message{"Mô tả ảnh quá dài: %s", "Prompt too long: %s"},
	},
}

func gpti2BadRequest(code, detail string, index int, vi bool) *images.ClassifiedError {
	if entry, ok := gpti2InputErrors[code]; ok {
		msg := entry.fallback.text(vi)
		if detail != "" {
			msg = fmt.Sprintf(entry.withDetail.text(vi), detail)
		}
		return &images.ClassifiedError{Code: code, Message: msg}
	}
	if code == codeImageTruncated {
		msg := (gpti2Message{"Ảnh tham chiếu bị cắt cụt hoặc không đọc được.", "Reference image is truncated or unreadable."}).text(vi)
		if index > 0 {
			msg = fmt.Sprintf((gpti2Message{"Ảnh tham chiếu số %d bị cắt cụt hoặc không đọc được.", "Reference image #%d is truncated or unreadable."}).text(vi), index)
		}
		if detail != "" {
			msg += " " + detail
		}
		return &images.ClassifiedError{Code: code, Message: msg}
	}
	lower, lowerCode := strings.ToLower(detail), strings.ToLower(code)
	switch {
	case strings.Contains(lower, "longer than"), strings.Contains(lower, "synchronously"), strings.Contains(lower, "/images/jobs"), strings.Contains(lowerCode, "async_required"):
		msg := (gpti2Message{"Ảnh chất lượng Cao (High) hoặc kích thước lớn cần nhiều thời gian xử lý hơn. Bạn vui lòng thử chọn chất lượng Cân bằng (Medium) hoặc Tiêu chuẩn (Low) để tạo nhanh hơn.",
			"High quality image generation takes longer than usual. Please select Medium or Low quality for faster results."}).text(vi)
		return &images.ClassifiedError{Code: images.CodeProviderTimeout, Message: msg}
	case strings.Contains(lowerCode, "policy"), strings.Contains(lower, "content filter"):
		msg := (gpti2Message{"Mô tả của bạn đã bị bộ lọc an toàn nội dung từ chối. Các nguyên nhân phổ biến: từ ngữ bạo lực, nhạy cảm, tên người thật hoặc nhân vật có bản quyền. Vui lòng điều chỉnh lại câu mô tả và thử lại.",
			"Your prompt was rejected by the content filter. Common causes: violent or sexual wording, real people, or copyrighted characters. Rephrase and try again."}).text(vi)
		if !vi && detail != "" {
			msg = fmt.Sprintf("Prompt violates the image provider's safety policy: %s", detail)
		}
		return &images.ClassifiedError{Code: codeContentPolicyViolation, Message: msg}
	default:
		msg := (gpti2Message{"Yêu cầu tạo ảnh không hợp lệ. Vui lòng kiểm tra lại câu mô tả hoặc kích thước ảnh.", "Invalid image generation request. Please check your prompt and options."}).text(vi)
		if detail != "" && !strings.Contains(detail, "POST") && (!vi || (!strings.Contains(lower, "invalid") && !strings.Contains(detail, "curl"))) {
			msg = fmt.Sprintf((gpti2Message{"Yêu cầu tạo ảnh không hợp lệ: %s", "Invalid image generation request: %s"}).text(vi), detail)
		}
		return &images.ClassifiedError{Code: "invalid_request", Message: msg}
	}
}

// Đảm bảo tuân thủ interface images.ImageAdapter
var _ images.ImageAdapter = (*GPTi2Adapter)(nil)

func failedJobError(prompt string, data []byte) *images.ClassifiedError {
	return classifyGPTi2HTTPError(prompt, &http.Response{StatusCode: http.StatusBadRequest, Header: make(http.Header)}, data)
}
