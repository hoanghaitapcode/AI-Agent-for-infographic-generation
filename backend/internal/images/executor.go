package images

import (
	"context"
	"errors"
	"fmt"
	"time"
)

const (
	CodeProviderOutcomeUnknown = "provider_outcome_unknown"
	CodeProviderUnavailable    = "provider_unavailable"
	CodeProviderTimeout        = "provider_timeout"
	CodeInvalidImageData       = "invalid_image_data"
	CodeProviderError          = "provider_error"
	CodeInvalidSourceImage     = "invalid_source_image"
)

// ClassifiedError phân loại lỗi từ provider theo Contract S4/S8
type ClassifiedError struct {
	Code      string
	Message   string
	Retryable bool
	Err       error
}

func (e *ClassifiedError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("%s: %v", e.Message, e.Err)
	}
	return e.Message
}

func (e *ClassifiedError) Unwrap() error {
	return e.Err
}

// ImageResult kết quả thô trả về từ Executor
type ImageResult struct {
	// A local request ID and the submission estimate are not settlement evidence.
	ActualProviderJobID              string
	ProviderModel                    string
	SubmittedPriceVND, FinalPriceVND *int64
	ProviderJobID                    string
	ImageBytes                       []byte
	MIMEType                         string
	PriceVND                         int
}

// Executor là seam thực thi gọi provider sinh ảnh (đồng bộ hoặc quản lý timeout)
type Executor interface {
	Execute(ctx context.Context, req GenerateRequest, providerKey string) (ImageResult, error)
}

// EditExecutor sends one source image and an edit prompt to the provider.
type EditExecutor interface {
	Edit(ctx context.Context, req GenerateRequest, providerKey string, source []byte, sourceMIME string) (ImageResult, error)
}

// AdapterExecutor biến ImageAdapter cũ thành Executor
type AdapterExecutor struct {
	adapter      ImageAdapter
	pollInterval time.Duration
}

func NewAdapterExecutor(adapter ImageAdapter) *AdapterExecutor {
	return &AdapterExecutor{
		adapter:      adapter,
		pollInterval: 250 * time.Millisecond,
	}
}

func (e *AdapterExecutor) Execute(ctx context.Context, req GenerateRequest, providerKey string) (ImageResult, error) {
	if e.adapter == nil {
		return ImageResult{}, &ClassifiedError{
			Code:      CodeProviderUnavailable,
			Message:   "Image generation adapter is nil",
			Retryable: false,
		}
	}

	if exec, ok := e.adapter.(Executor); ok {
		return exec.Execute(ctx, req, providerKey)
	}

	req.IdempotencyKey = providerKey
	res, err := e.adapter.Submit(ctx, req)
	if err != nil {
		return ImageResult{}, err
	}

	if len(res.ImageBytes) > 0 {
		return ImageResult{
			ProviderJobID: res.ProviderJobID,
			ImageBytes:    res.ImageBytes,
			MIMEType:      "image/png",
		}, nil
	}

	ticker := time.NewTicker(e.pollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ImageResult{}, &ClassifiedError{
				Code:      CodeProviderTimeout,
				Message:   "Image generation timed out waiting for provider response",
				Retryable: false,
				Err:       ctx.Err(),
			}
		case <-ticker.C:
			pollRes, err := e.adapter.Poll(ctx, res.ProviderJobID)
			if err != nil {
				return ImageResult{}, err
			}
			if (pollRes.Status == statusSucceeded || pollRes.Status == statusDone) && len(pollRes.ImageBytes) > 0 {
				return ImageResult{
					ProviderJobID: res.ProviderJobID,
					ImageBytes:    pollRes.ImageBytes,
					MIMEType:      "image/png",
				}, nil
			}
			if pollRes.Status == statusFailed {
				return ImageResult{}, &ClassifiedError{
					Code:      CodeProviderError,
					Message:   pollRes.Error,
					Retryable: false,
				}
			}
			if pollRes.Status == statusCancelled {
				return ImageResult{}, errors.New("generation cancelled")
			}
		}
	}
}
