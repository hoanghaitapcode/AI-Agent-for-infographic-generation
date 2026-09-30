package gpti2

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"infocraft.local/api/internal/images"
)

const (
	DefaultBaseURL = "https://gpti2.store/v1"
	DefaultModel   = "gpt-image-2"
)

// Config chứa thông số cấu hình adapter GPTi2Store.
type Config struct {
	BaseURL    string
	APIKey     string
	Model      string
	Size       string
	Quality    string
	Background string
	HTTPClient *http.Client
}

// Adapter giao tiếp trực tiếp với API của GPTi2Store (https://gpti2.store/v1).
type Adapter struct {
	baseURL    string
	apiKey     string
	model      string
	size       string
	quality    string
	background string
	httpClient *http.Client
}

// NewAdapter khởi tạo GPTi2Store Adapter.
func NewAdapter(apiKey string, baseURL string) *Adapter {
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	baseURL = strings.TrimSuffix(baseURL, "/")

	return &Adapter{
		baseURL:    baseURL,
		apiKey:     apiKey,
		model:      DefaultModel,
		size:       "1024x1024",
		quality:    "low", // 50đ/ảnh (bậc rẻ nhất)
		background: "opaque",
		httpClient: &http.Client{
			Timeout: 120 * time.Second, // Theo khuyến nghị docs: timeout tối thiểu 120s
		},
	}
}

// NewAdapterWithConfig khởi tạo Adapter với cấu hình đầy đủ.
func NewAdapterWithConfig(cfg Config) *Adapter {
	if cfg.BaseURL == "" {
		cfg.BaseURL = DefaultBaseURL
	}
	cfg.BaseURL = strings.TrimSuffix(cfg.BaseURL, "/")

	if cfg.Model == "" {
		cfg.Model = DefaultModel
	}
	if cfg.Size == "" {
		cfg.Size = "1024x1024"
	}
	if cfg.Quality == "" {
		cfg.Quality = "low" // 50đ/ảnh (bậc rẻ nhất)
	}
	if cfg.Background == "" {
		cfg.Background = "opaque"
	}
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{
			Timeout: 120 * time.Second,
		}
	}

	return &Adapter{
		baseURL:    cfg.BaseURL,
		apiKey:     cfg.APIKey,
		model:      cfg.Model,
		size:       cfg.Size,
		quality:    cfg.Quality,
		background: cfg.Background,
		httpClient: cfg.HTTPClient,
	}
}

type generationReq struct {
	Model      string `json:"model"`
	Prompt     string `json:"prompt"`
	Size       string `json:"size,omitempty"`
	Quality    string `json:"quality,omitempty"`
	Background string `json:"background,omitempty"`
	N          int    `json:"n"`
}

type imageDataItem struct {
	B64JSON string `json:"b64_json,omitempty"`
	URL     string `json:"url,omitempty"`
}

type apiErrorResponse struct {
	Error struct {
		Message string `json:"message"`
		Type    string `json:"type"`
		Code    string `json:"code"`
	} `json:"error"`
}

type generationResponse struct {
	Model    string          `json:"model"`
	Data     []imageDataItem `json:"data"`
	Usage    map[string]any  `json:"usage,omitempty"`
	PriceVnd int64           `json:"price_vnd,omitempty"`
	ID       string          `json:"id,omitempty"`
	Status   string          `json:"status,omitempty"`
}

func (a *Adapter) Submit(ctx context.Context, req images.GenerateRequest) (images.GenerateResult, error) {
	if a.apiKey == "" {
		return images.GenerateResult{
			Status: "failed",
			Error:  "GPTI2_API_KEY chưa được cấu hình. Vui lòng cung cấp API key để tạo ảnh thật.",
		}, nil
	}

	model := a.model
	if req.Model != "" {
		model = req.Model
	}
	size := a.size
	if req.Size != "" {
		size = req.Size
	}
	quality := a.quality
	if req.Quality != "" {
		quality = req.Quality
	}
	background := a.background
	if req.Background != "" {
		background = req.Background
	}
	n := 1
	if req.N > 0 {
		n = req.N
	}

	payload := generationReq{
		Model:      model,
		Prompt:     req.Prompt,
		Size:       size,
		Quality:    quality,
		Background: background,
		N:          n,
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return images.GenerateResult{}, fmt.Errorf("failed to marshal generation request: %w", err)
	}

	endpoint := fmt.Sprintf("%s/images/jobs", a.baseURL)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return images.GenerateResult{}, fmt.Errorf("failed to create request: %w", err)
	}

	httpReq.Header.Set("Authorization", fmt.Sprintf("Bearer %s", a.apiKey))
	httpReq.Header.Set("Content-Type", "application/json")
	if req.IdempotencyKey != "" {
		httpReq.Header.Set("Idempotency-Key", req.IdempotencyKey)
	}

	resp, err := a.httpClient.Do(httpReq)
	if err != nil {
		return images.GenerateResult{}, fmt.Errorf("network error calling GPTi2 API: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return images.GenerateResult{}, fmt.Errorf("failed to read GPTi2 response body: %w", err)
	}

	if resp.StatusCode >= 400 {
		var errResp apiErrorResponse
		if jsonErr := json.Unmarshal(respBytes, &errResp); jsonErr == nil && errResp.Error.Message != "" {
			return images.GenerateResult{
				Status: "failed",
				Error:  fmt.Sprintf("GPTi2 API Error (%d): %s", resp.StatusCode, errResp.Error.Message),
			}, nil
		}
		return images.GenerateResult{
			Status: "failed",
			Error:  fmt.Sprintf("GPTi2 API HTTP Error %d: %s", resp.StatusCode, string(respBytes)),
		}, nil
	}

	// 202 Accepted hoac 200 OK (Async job response)
	var asyncResp generationResponse
	if jsonErr := json.Unmarshal(respBytes, &asyncResp); jsonErr == nil && asyncResp.ID != "" {
		return images.GenerateResult{
			ProviderJobID: asyncResp.ID,
			Status:        "pending",
		}, nil
	}

	// 200 OK (Sync image response)
	var genResp generationResponse
	if err := json.Unmarshal(respBytes, &genResp); err != nil {
		return images.GenerateResult{}, fmt.Errorf("failed to decode generation response: %w", err)
	}

	if len(genResp.Data) > 0 {
		var allBytes [][]byte
		for _, imgItem := range genResp.Data {
			if imgItem.B64JSON != "" {
				b, err := base64.StdEncoding.DecodeString(imgItem.B64JSON)
				if err == nil {
					allBytes = append(allBytes, b)
				}
			} else if imgItem.URL != "" {
				b, err := a.downloadImage(ctx, imgItem.URL)
				if err == nil {
					allBytes = append(allBytes, b)
				}
			}
		}
		if len(allBytes) > 0 {
			return images.GenerateResult{
				Status:      "done",
				ImageBytes:  allBytes[0],
				ImagesBytes: allBytes,
			}, nil
		}
	}

	// Nếu trả về job ID trong body 200
	if genResp.ID != "" {
		return images.GenerateResult{
			ProviderJobID: genResp.ID,
			Status:        "pending",
		}, nil
	}

	return images.GenerateResult{
		Status: "failed",
		Error:  "GPTi2 API returned empty image data",
	}, nil
}

type jobPollResponse struct {
	ID     string          `json:"id"`
	Status string          `json:"status"` // "queued", "running", "succeeded", "failed"
	Data   []imageDataItem `json:"data,omitempty"`
	Error  any             `json:"error,omitempty"`
}

func (a *Adapter) Poll(ctx context.Context, providerJobID string) (images.GenerateResult, error) {
	if a.apiKey == "" {
		return images.GenerateResult{
			ProviderJobID: providerJobID,
			Status:        "failed",
			Error:         "GPTI2_API_KEY chưa được cấu hình",
		}, nil
	}

	endpoint := fmt.Sprintf("%s/images/jobs/%s", a.baseURL, providerJobID)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return images.GenerateResult{}, fmt.Errorf("failed to create poll request: %w", err)
	}

	httpReq.Header.Set("Authorization", fmt.Sprintf("Bearer %s", a.apiKey))

	resp, err := a.httpClient.Do(httpReq)
	if err != nil {
		return images.GenerateResult{}, fmt.Errorf("network error polling GPTi2 job: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return images.GenerateResult{}, fmt.Errorf("failed to read GPTi2 poll body: %w", err)
	}

	if resp.StatusCode >= 400 {
		var errResp apiErrorResponse
		if jsonErr := json.Unmarshal(respBytes, &errResp); jsonErr == nil && errResp.Error.Message != "" {
			return images.GenerateResult{
				ProviderJobID: providerJobID,
				Status:        "failed",
				Error:         errResp.Error.Message,
			}, nil
		}
		return images.GenerateResult{
			ProviderJobID: providerJobID,
			Status:        "failed",
			Error:         fmt.Sprintf("GPTi2 Poll HTTP Error %d: %s", resp.StatusCode, string(respBytes)),
		}, nil
	}

	var pollResp jobPollResponse
	if err := json.Unmarshal(respBytes, &pollResp); err != nil {
		return images.GenerateResult{}, fmt.Errorf("failed to decode poll response: %w", err)
	}

	switch pollResp.Status {
	case "succeeded":
		if len(pollResp.Data) > 0 {
			var allBytes [][]byte
			for _, item := range pollResp.Data {
				if item.B64JSON != "" {
					b, err := base64.StdEncoding.DecodeString(item.B64JSON)
					if err == nil {
						allBytes = append(allBytes, b)
					}
				} else if item.URL != "" {
					b, err := a.downloadImage(ctx, item.URL)
					if err == nil {
						allBytes = append(allBytes, b)
					}
				}
			}
			if len(allBytes) > 0 {
				return images.GenerateResult{
					ProviderJobID: providerJobID,
					Status:        "done",
					ImageBytes:    allBytes[0],
					ImagesBytes:   allBytes,
				}, nil
			}
		}
		return images.GenerateResult{
			ProviderJobID: providerJobID,
			Status:        "failed",
			Error:         "Job succeeded but returned no image data",
		}, nil

	case "failed":
		errMsg := "Image generation job failed"
		if pollResp.Error != nil {
			errMsg = fmt.Sprintf("Job failed: %v", pollResp.Error)
		}
		return images.GenerateResult{
			ProviderJobID: providerJobID,
			Status:        "failed",
			Error:         errMsg,
		}, nil

	default: // "queued", "running"
		return images.GenerateResult{
			ProviderJobID: providerJobID,
			Status:        "pending",
		}, nil
	}
}

func (a *Adapter) downloadImage(ctx context.Context, imgURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, imgURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := a.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("failed to download image, status code: %d", resp.StatusCode)
	}

	return io.ReadAll(resp.Body)
}

// Đảm bảo Adapter tuân thủ interface images.ImageAdapter
var _ images.ImageAdapter = (*Adapter)(nil)
