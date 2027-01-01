package images

import "context"

const (
	statusFailed    = "failed"
	statusSucceeded = "succeeded"
	statusQueued    = "queued"
	statusRunning   = "running"
	statusCancelled = "cancelled"
	statusDone      = "done"
)

// GenerateRequest đại diện cho yêu cầu tạo ảnh từ prompt hoặc ảnh tham chiếu.
type GenerateRequest struct {
	// OnAccepted checkpoints a paid submission before polling or downloading.
	OnAccepted func(string, *int64) error `json:"-"`
	// Only the worker may supply a saved edit ID. A resume must never POST.
	ResumeEditID     string             `json:"-"`
	SaveEditID       func(string) error `json:"-"`
	EditMask         []byte
	EditReferences   [][]byte
	Styled           bool
	Compiled         bool
	Prompt           string
	IllustrationOnly bool // Complete illustration prompt for a separate image layer.
	IdempotencyKey   string
	Reference        []byte // nil nếu không có ảnh tham chiếu
	Size             string // e.g. "1024x1024", "2560x1440"
	Quality          string // "low" | "medium" | "high"
}

// GenerateResult kết quả nhận được từ provider sinh ảnh.
type GenerateResult struct {
	ProviderJobID string
	Status        string // "queued" | "running" | "succeeded" | "failed" | "cancelled"
	ImageBytes    []byte // non-nil khi Status == "succeeded"
	Error         string
}

// ImageAdapter là contract duy nhất giữa hệ thống InfoCraft và provider sinh ảnh.
type ImageAdapter interface {
	Submit(ctx context.Context, req GenerateRequest) (GenerateResult, error)
	Poll(ctx context.Context, providerJobID string) (GenerateResult, error)
}
