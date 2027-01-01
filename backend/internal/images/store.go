package images

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// OwnedObject chứa thông tin định danh và quyền sở hữu của một candidate object được tạo trong storage.
type OwnedObject struct {
	StoragePath string `json:"storagePath"`
	Backend     string `json:"backend"`
	AttemptID   string `json:"attemptId"`
}

// AssetStore là contract quản lý lưu trữ và truy xuất file byte của asset.
type AssetStore interface {
	Save(ctx context.Context, projectID, contentHash, mimeType string, data []byte) (storagePath string, err error)
	CreateCandidate(ctx context.Context, projectID, contentHash, mimeType string, data []byte, attemptID string) (OwnedObject, error)
	Load(ctx context.Context, storagePath string) ([]byte, error)
	Delete(ctx context.Context, storagePath string) error
	DeleteOwned(ctx context.Context, obj OwnedObject) error
	URL(storagePath string) string
}

func getExtension(mimeType string) string {
	switch mimeType {
	case "image/png":
		return ".png"
	case "image/jpeg", "image/jpg":
		return ".jpg"
	case "image/svg+xml":
		return ".svg"
	case "image/webp":
		return ".webp"
	default:
		return ".bin"
	}
}

// FileStore lưu trữ asset ở hệ thống file cục bộ.
type FileStore struct {
	BaseDir string
	BaseURL string
}

func NewFileStore(baseDir, baseURL string) *FileStore {
	if baseDir == "" {
		baseDir = "./storage/assets"
	}
	if baseURL == "" {
		baseURL = "/api/v1/assets/"
	}
	return &FileStore{
		BaseDir: baseDir,
		BaseURL: baseURL,
	}
}

func (f *FileStore) CreateCandidate(ctx context.Context, projectID, contentHash, mimeType string, data []byte, attemptID string) (OwnedObject, error) {
	ext := getExtension(mimeType)
	var relativePath string
	if projectID != "" {
		relativePath = filepath.Join(projectID, contentHash, attemptID+ext)
	} else {
		relativePath = filepath.Join(contentHash, attemptID+ext)
	}

	storagePath := filepath.ToSlash(relativePath)
	fullPath := filepath.Join(f.BaseDir, relativePath)

	dir := filepath.Dir(fullPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return OwnedObject{}, fmt.Errorf("failed to create storage dir: %w", err)
	}

	// Viết ra temp file riêng và đổi tên nguyên tử để tránh dirty reads
	tmpFile := filepath.Join(dir, fmt.Sprintf(".tmp_%s_%d", attemptID, time.Now().UnixNano()))
	if err := os.WriteFile(tmpFile, data, 0644); err != nil {
		return OwnedObject{}, fmt.Errorf("failed to write candidate temp file: %w", err)
	}

	if err := os.Rename(tmpFile, fullPath); err != nil {
		_ = os.Remove(tmpFile)
		return OwnedObject{}, fmt.Errorf("failed to commit candidate file atomically: %w", err)
	}

	return OwnedObject{
		StoragePath: storagePath,
		Backend:     "file",
		AttemptID:   attemptID,
	}, nil
}

func (f *FileStore) Save(ctx context.Context, projectID, contentHash, mimeType string, data []byte) (string, error) {
	ext := getExtension(mimeType)

	var relativePath string
	if projectID != "" {
		relativePath = filepath.Join(projectID, contentHash+ext)
	} else {
		relativePath = contentHash + ext
	}

	storagePath := filepath.ToSlash(relativePath)
	fullPath := filepath.Join(f.BaseDir, relativePath)

	dir := filepath.Dir(fullPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", fmt.Errorf("failed to create storage dir: %w", err)
	}

	if err := os.WriteFile(fullPath, data, 0644); err != nil {
		return "", fmt.Errorf("failed to write file: %w", err)
	}

	return storagePath, nil
}

func (f *FileStore) Load(ctx context.Context, storagePath string) ([]byte, error) {
	baseAbs, err := filepath.Abs(f.BaseDir)
	if err != nil {
		return nil, fmt.Errorf("invalid base storage dir: %w", err)
	}

	cleanPath := strings.TrimPrefix(storagePath, f.BaseURL)
	cleanPath = strings.TrimLeft(cleanPath, "/")

	targetPath := filepath.Clean(filepath.Join(baseAbs, cleanPath))
	rel, err := filepath.Rel(baseAbs, targetPath)
	if err != nil || strings.HasPrefix(rel, "..") || rel == ".." {
		return nil, fmt.Errorf("access denied: path traversal attempt detected")
	}

	data, err := os.ReadFile(targetPath)
	if err != nil {
		return nil, fmt.Errorf("failed to load file '%s': %w", storagePath, err)
	}
	return data, nil
}

func (f *FileStore) Delete(ctx context.Context, storagePath string) error {
	baseAbs, err := filepath.Abs(f.BaseDir)
	if err != nil {
		return err
	}
	cleanPath := strings.TrimPrefix(storagePath, f.BaseURL)
	cleanPath = strings.TrimLeft(cleanPath, "/")
	targetPath := filepath.Clean(filepath.Join(baseAbs, cleanPath))
	rel, err := filepath.Rel(baseAbs, targetPath)
	if err != nil || strings.HasPrefix(rel, "..") || rel == ".." {
		return fmt.Errorf("access denied: path traversal attempt detected")
	}
	if err := os.Remove(targetPath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("failed to delete file '%s': %w", storagePath, err)
	}
	return nil
}

func (f *FileStore) DeleteOwned(ctx context.Context, obj OwnedObject) error {
	baseAbs, err := filepath.Abs(f.BaseDir)
	if err != nil {
		return fmt.Errorf("invalid base storage dir: %w", err)
	}
	cleanPath := strings.TrimPrefix(obj.StoragePath, f.BaseURL)
	cleanPath = strings.TrimLeft(cleanPath, "/")
	targetPath := filepath.Clean(filepath.Join(baseAbs, cleanPath))
	rel, err := filepath.Rel(baseAbs, targetPath)
	if err != nil || strings.HasPrefix(rel, "..") || rel == ".." {
		return fmt.Errorf("access denied: path traversal attempt detected")
	}
	if err := os.Remove(targetPath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("failed to delete owned file '%s': %w", obj.StoragePath, err)
	}
	return nil
}

func (f *FileStore) URL(storagePath string) string {
	return strings.TrimRight(f.BaseURL, "/") + "/" + strings.TrimLeft(storagePath, "/")
}

// Ensure type safety
var _ AssetStore = (*FileStore)(nil)
