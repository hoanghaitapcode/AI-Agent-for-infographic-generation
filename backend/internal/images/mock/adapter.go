package mock

import (
	"context"
	"fmt"
	"os"
	"time"

	"infocraft.local/api/internal/images"
)

const defaultPlaceholderPath = "testdata/placeholder.png"

// MockAdapter trả về ảnh placeholder tĩnh, giả lập giao tiếp với GPTi2.
type MockAdapter struct {
	PlaceholderPath string
}

// NewMockAdapter khởi tạo MockAdapter với đường dẫn file placeholder tùy chọn.
func NewMockAdapter(placeholderPath string) *MockAdapter {
	if placeholderPath == "" {
		placeholderPath = defaultPlaceholderPath
	}
	return &MockAdapter{
		PlaceholderPath: placeholderPath,
	}
}

func (m *MockAdapter) Submit(ctx context.Context, req images.GenerateRequest) (images.GenerateResult, error) {
	// Giả lập async: trả "queued" ngay với providerJobID
	key := req.IdempotencyKey
	if key == "" {
		key = "default"
	}
	jobID := fmt.Sprintf("mock-%s-%d", key, time.Now().UnixMilli())
	return images.GenerateResult{
		ProviderJobID: jobID,
		Status:        "queued",
	}, nil
}

func (m *MockAdapter) Poll(ctx context.Context, providerJobID string) (images.GenerateResult, error) {
	path := m.PlaceholderPath
	if path == "" {
		path = defaultPlaceholderPath
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return images.GenerateResult{
			ProviderJobID: providerJobID,
			Status:        "failed",
			Error:         fmt.Sprintf("mock adapter error reading placeholder: %v", err),
		}, nil
	}
	return images.GenerateResult{
		ProviderJobID: providerJobID,
		Status:        "succeeded",
		ImageBytes:    data,
	}, nil
}

func (m *MockAdapter) Execute(ctx context.Context, req images.GenerateRequest, providerKey string) (images.ImageResult, error) {
	path := m.PlaceholderPath
	if path == "" {
		path = defaultPlaceholderPath
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return images.ImageResult{}, fmt.Errorf("mock adapter error reading placeholder: %w", err)
	}
	key := providerKey
	if key == "" {
		key = req.IdempotencyKey
	}
	return images.ImageResult{
		ProviderJobID: fmt.Sprintf("mock-%s", key),
		ImageBytes:    data,
		MIMEType:      "image/png",
	}, nil
}

// Đảm bảo MockAdapter tuân thủ interface images.ImageAdapter
var _ images.ImageAdapter = (*MockAdapter)(nil)

func (m *MockAdapter) Edit(ctx context.Context, req images.GenerateRequest, providerKey string, _ []byte, _ string) (images.ImageResult, error) {
	return m.Execute(ctx, req, providerKey)
}
