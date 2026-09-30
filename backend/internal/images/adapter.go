package images

import "context"

// GenerateRequest đại diện cho yêu cầu tạo ảnh từ prompt hoặc ảnh tham chiếu.
type GenerateRequest struct {
	Prompt         string
	Model          string
	Size           string
	Quality        string
	Background     string
	N              int
	IdempotencyKey string
	Reference      []byte // nil nếu không có ảnh tham chiếu
}

// GenerateResult kết quả nhận được từ provider sinh ảnh.
type GenerateResult struct {
	ProviderJobID string
	Status        string   // "pending" | "done" | "failed"
	ImageBytes    []byte   // non-nil khi Status == "done" (ảnh đầu tiên)
	ImagesBytes   [][]byte // Tất cả ảnh khi N >= 1
	Error         string
}

// ImageAdapter là contract duy nhất giữa hệ thống InfoCraft và provider sinh ảnh.
type ImageAdapter interface {
	Submit(ctx context.Context, req GenerateRequest) (GenerateResult, error)
	Poll(ctx context.Context, providerJobID string) (GenerateResult, error)
}
