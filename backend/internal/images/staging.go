package images

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var (
	ErrStagingCorrupt  = errors.New("staged image data corrupted or hash mismatch")
	ErrStagingNotFound = errors.New("staged image not found")
	ErrInvalidReceipt  = errors.New("invalid staging receipt")
)

// StagingReceipt lưu lại bằng chứng durable staging trước khi finalize.
type StagingReceipt struct {
	Backend   string    `json:"backend"`
	Key       string    `json:"key"`
	Hash      string    `json:"hash"`
	MIMEType  string    `json:"mimeType"`
	SizeBytes int64     `json:"sizeBytes"`
	CreatedAt time.Time `json:"createdAt"`
}

func (r StagingReceipt) String() string {
	b, _ := json.Marshal(r)
	return string(b)
}

func ParseStagingReceipt(raw string) (StagingReceipt, error) {
	var r StagingReceipt
	if err := json.Unmarshal([]byte(raw), &r); err != nil {
		return r, fmt.Errorf("%w: %v", ErrInvalidReceipt, err)
	}
	if r.Key == "" || r.Hash == "" || r.SizeBytes <= 0 {
		return r, fmt.Errorf("%w: missing required fields", ErrInvalidReceipt)
	}
	return r, nil
}

// StagingStore quản lý lưu trữ tạm thời nhưng bền vững (durable staging) cho kết quả sinh ảnh.
type StagingStore interface {
	BackendName() string
	Stage(ctx context.Context, jobID, leaseToken string, data []byte, mimeType string) (StagingReceipt, error)
	Load(ctx context.Context, receipt StagingReceipt) ([]byte, error)
	Delete(ctx context.Context, receipt StagingReceipt) error
}

// FileStagingStore lưu staged result trên filesystem bền vững (volume/disk).
type FileStagingStore struct {
	baseDir string
}

func NewFileStagingStore(baseDir string) *FileStagingStore {
	if baseDir == "" {
		baseDir = "./storage/staging"
	}
	_ = os.MkdirAll(baseDir, 0755)
	return &FileStagingStore{baseDir: baseDir}
}

func (s *FileStagingStore) BackendName() string {
	return "filestore"
}

func (s *FileStagingStore) Stage(ctx context.Context, jobID, leaseToken string, data []byte, mimeType string) (StagingReceipt, error) {
	if len(data) == 0 {
		return StagingReceipt{}, errors.New("cannot stage empty data")
	}

	ext := ".bin"
	if strings.Contains(mimeType, "png") {
		ext = ".png"
	} else if strings.Contains(mimeType, "jpeg") || strings.Contains(mimeType, "jpg") {
		ext = ".jpg"
	}

	sum := sha256.Sum256(data)
	hashHex := hex.EncodeToString(sum[:])

	safeJobID := sanitizePathSegment(jobID)
	safeToken := sanitizePathSegment(leaseToken)
	relKey := fmt.Sprintf("%s_%s%s", safeJobID, safeToken, ext)
	fullPath := filepath.Join(s.baseDir, relKey)

	dir := filepath.Dir(fullPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return StagingReceipt{}, fmt.Errorf("failed to create staging dir: %w", err)
	}

	tmpPath := fmt.Sprintf("%s.tmp.%d", fullPath, time.Now().UnixNano())
	if err := os.WriteFile(tmpPath, data, 0644); err != nil {
		return StagingReceipt{}, fmt.Errorf("failed to write staging tmp file: %w", err)
	}

	if err := os.Rename(tmpPath, fullPath); err != nil {
		_ = os.Remove(tmpPath)
		return StagingReceipt{}, fmt.Errorf("failed to commit staged file: %w", err)
	}

	return StagingReceipt{
		Backend:   s.BackendName(),
		Key:       relKey,
		Hash:      hashHex,
		MIMEType:  mimeType,
		SizeBytes: int64(len(data)),
		CreatedAt: time.Now().UTC(),
	}, nil
}

func (s *FileStagingStore) Load(ctx context.Context, receipt StagingReceipt) ([]byte, error) {
	if receipt.Key == "" || strings.Contains(receipt.Key, "..") {
		return nil, ErrInvalidReceipt
	}

	fullPath := filepath.Join(s.baseDir, filepath.Clean(receipt.Key))
	data, err := os.ReadFile(fullPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrStagingNotFound
		}
		return nil, fmt.Errorf("failed to read staged file: %w", err)
	}

	if int64(len(data)) != receipt.SizeBytes {
		return nil, fmt.Errorf("%w: size mismatch (expected %d, got %d)", ErrStagingCorrupt, receipt.SizeBytes, len(data))
	}

	sum := sha256.Sum256(data)
	actualHash := hex.EncodeToString(sum[:])
	if !strings.EqualFold(actualHash, receipt.Hash) {
		return nil, fmt.Errorf("%w: hash mismatch (expected %s, got %s)", ErrStagingCorrupt, receipt.Hash, actualHash)
	}

	return data, nil
}

func (s *FileStagingStore) Delete(ctx context.Context, receipt StagingReceipt) error {
	if receipt.Key == "" || strings.Contains(receipt.Key, "..") {
		return ErrInvalidReceipt
	}
	fullPath := filepath.Join(s.baseDir, filepath.Clean(receipt.Key))
	err := os.Remove(fullPath)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("failed to delete staged file: %w", err)
	}
	return nil
}

func sanitizePathSegment(s string) string {
	invalidChars := []string{":", "/", "\\", "*", "?", "\"", "<", ">", "|"}
	res := s
	for _, c := range invalidChars {
		res = strings.ReplaceAll(res, c, "_")
	}
	return res
}
