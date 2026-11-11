package images

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"time"
)

var (
	ErrInvalidImage            = errors.New("corrupt or truncated image data")
	ErrImageDimensionsExceeded = errors.New("image dimensions exceed allowed limits")
	ErrDependencyUnavailable   = errors.New("image decoding capacity reached, please retry")
	ErrMetadataTooLarge        = errors.New("metadata exceeds limit")
)

// ValidationLimits cấu hình các giới hạn upload và decode hình ảnh theo đặc tả S6.
type ValidationLimits struct {
	MaxBodyBytes     int64
	MaxFileBytes     int64
	MaxMetadataBytes int64
	MaxDimension     int
	MaxPixels        uint64
	MaxConcurrency   int
	DecodeTimeout    time.Duration
}

// DefaultLimits trả về cấu hình giới hạn mặc định theo đặc tả S6:
// Body 11 MiB, File 10 MiB, Metadata 64 KiB, Dimensions <=8192, Pixels <=16M, Semaphore <=2, Timeout <=5s.
func DefaultLimits() ValidationLimits {
	return ValidationLimits{
		MaxBodyBytes:     11 * 1024 * 1024, // 11 MiB
		MaxFileBytes:     10 * 1024 * 1024, // 10 MiB
		MaxMetadataBytes: 64 * 1024,        // 64 KiB
		MaxDimension:     8192,             // <= 8192 mỗi chiều
		MaxPixels:        16_000_000,       // <= 16M pixels
		MaxConcurrency:   2,                // decode semaphore <= 2
		DecodeTimeout:    5 * time.Second,  // wait timeout <= 5s
	}
}

// ValidatedImage chứa kết quả kiểm tra hình ảnh hợp lệ.
type ValidatedImage struct {
	Bytes  []byte
	MIME   string
	Width  int
	Height int
	Hash   string
}

// ImageValidator quản lý việc kiểm tra hình ảnh với semaphore giới hạn concurrency.
type ImageValidator struct {
	limits ValidationLimits
	sem    chan struct{}
}

// NewImageValidator khởi tạo ImageValidator với cấu hình giới hạn.
func NewImageValidator(limits ValidationLimits) *ImageValidator {
	if limits.MaxConcurrency <= 0 {
		limits.MaxConcurrency = 2
	}
	return &ImageValidator{
		limits: limits,
		sem:    make(chan struct{}, limits.MaxConcurrency),
	}
}

// Limits trả về giới hạn cấu hình hiện tại.
func (v *ImageValidator) Limits() ValidationLimits {
	return v.limits
}

// ValidateImage kiểm tra toàn diện dữ liệu ảnh: magic bytes, dimensions, pixel count, full decode qua semaphore.
// Hàm hoàn toàn không thực hiện network hay DB operations.
func (v *ImageValidator) ValidateImage(ctx context.Context, boundedBytes []byte) (*ValidatedImage, error) {
	if len(boundedBytes) == 0 {
		return nil, ErrInvalidMediaType
	}

	if v.limits.MaxFileBytes > 0 && int64(len(boundedBytes)) > v.limits.MaxFileBytes {
		return nil, ErrFileTooLarge
	}

	// Kiểm tra magic bytes canonical (PNG hoặc JPEG)
	// Header/extension từ client chỉ là hint, không chứng minh hợp lệ.
	isPNG := bytes.HasPrefix(boundedBytes, []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'})
	isJPEG := len(boundedBytes) >= 3 && boundedBytes[0] == 0xff && boundedBytes[1] == 0xd8 && boundedBytes[2] == 0xff

	if !isPNG && !isJPEG {
		return nil, ErrInvalidMediaType
	}

	// DecodeConfig cho dimensions và kiểm tra header
	cfg, format, err := image.DecodeConfig(bytes.NewReader(boundedBytes))
	if err != nil {
		return nil, ErrInvalidImage
	}

	if (isPNG && format != "png") || (isJPEG && format != "jpeg") {
		return nil, ErrInvalidMediaType
	}

	// Kiểm tra positive geometry
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, ErrInvalidImage
	}

	// Geometry bounds: width <= maxDimension && height <= maxDimension
	if v.limits.MaxDimension > 0 && (cfg.Width > v.limits.MaxDimension || cfg.Height > v.limits.MaxDimension) {
		return nil, ErrImageDimensionsExceeded
	}

	// Pixel count bounds (overflow-safe)
	if v.limits.MaxPixels > 0 {
		totalPixels := uint64(cfg.Width) * uint64(cfg.Height)
		if totalPixels > v.limits.MaxPixels {
			return nil, ErrImageDimensionsExceeded
		}
	}

	// Full decode trong semaphore <= 2 với wait <= 5s
	timeout := v.limits.DecodeTimeout
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	timeoutCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	select {
	case v.sem <- struct{}{}:
		defer func() { <-v.sem }()
	case <-timeoutCtx.Done():
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, ErrDependencyUnavailable
	}

	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	var decodeErr error
	if format == "png" {
		_, decodeErr = png.Decode(bytes.NewReader(boundedBytes))
	} else if format == "jpeg" {
		_, decodeErr = jpeg.Decode(bytes.NewReader(boundedBytes))
	}
	if decodeErr != nil {
		return nil, ErrInvalidImage
	}

	canonicalMIME := "image/" + format
	hashBytes := sha256.Sum256(boundedBytes)
	contentHash := hex.EncodeToString(hashBytes[:])

	return &ValidatedImage{
		Bytes:  boundedBytes,
		MIME:   canonicalMIME,
		Width:  cfg.Width,
		Height: cfg.Height,
		Hash:   contentHash,
	}, nil
}

var defaultValidator = NewImageValidator(DefaultLimits())

// ValidateImage là hàm package-level kiểm tra ảnh độc lập (không network/DB).
func ValidateImage(boundedBytes []byte) (*ValidatedImage, error) {
	return defaultValidator.ValidateImage(context.Background(), boundedBytes)
}
