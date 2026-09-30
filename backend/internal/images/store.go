package images

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// AssetStore là contract quản lý lưu trữ và truy xuất file byte của asset.
type AssetStore interface {
	Save(ctx context.Context, contentHash, mimeType string, data []byte) (storagePath string, err error)
	Load(ctx context.Context, storagePath string) ([]byte, error)
	URL(storagePath string) string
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
		baseURL = "/api/v1/assets/file/"
	}
	return &FileStore{
		BaseDir: baseDir,
		BaseURL: baseURL,
	}
}

func (f *FileStore) Save(ctx context.Context, contentHash, mimeType string, data []byte) (string, error) {
	ext := ".bin"
	switch mimeType {
	case "image/png":
		ext = ".png"
	case "image/jpeg", "image/jpg":
		ext = ".jpg"
	case "image/svg+xml":
		ext = ".svg"
	case "image/webp":
		ext = ".webp"
	}

	fileName := contentHash + ext
	filePath := filepath.Join(f.BaseDir, fileName)

	if err := os.MkdirAll(f.BaseDir, 0755); err != nil {
		return "", fmt.Errorf("failed to create storage dir: %w", err)
	}

	if err := os.WriteFile(filePath, data, 0644); err != nil {
		return "", fmt.Errorf("failed to write file: %w", err)
	}

	return fileName, nil
}

func (f *FileStore) Load(ctx context.Context, storagePath string) ([]byte, error) {
	filePath := filepath.Join(f.BaseDir, filepath.Clean(storagePath))
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to load file '%s': %w", storagePath, err)
	}
	return data, nil
}

func (f *FileStore) URL(storagePath string) string {
	return strings.TrimRight(f.BaseURL, "/") + "/" + storagePath
}

// SupabaseStore quản lý lưu trữ qua Supabase Storage REST API.
type SupabaseStore struct {
	ProjectURL string
	Bucket     string
	ServiceKey string
	HTTPClient *http.Client
}

func NewSupabaseStore(projectURL, bucket, serviceKey string) *SupabaseStore {
	return &SupabaseStore{
		ProjectURL: strings.TrimRight(projectURL, "/"),
		Bucket:     bucket,
		ServiceKey: serviceKey,
		HTTPClient: &http.Client{Timeout: 15 * time.Second},
	}
}

func (s *SupabaseStore) Save(ctx context.Context, contentHash, mimeType string, data []byte) (string, error) {
	ext := ".bin"
	switch mimeType {
	case "image/png":
		ext = ".png"
	case "image/jpeg", "image/jpg":
		ext = ".jpg"
	case "image/svg+xml":
		ext = ".svg"
	case "image/webp":
		ext = ".webp"
	}

	storagePath := fmt.Sprintf("assets/%s%s", contentHash, ext)
	url := fmt.Sprintf("%s/storage/v1/object/%s/%s", s.ProjectURL, s.Bucket, storagePath)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(data))
	if err != nil {
		return "", fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+s.ServiceKey)
	req.Header.Set("Content-Type", mimeType)
	req.Header.Set("x-upsert", "true")

	resp, err := s.HTTPClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to upload object to Supabase storage: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("supabase storage upload error (status %d): %s", resp.StatusCode, string(body))
	}

	return storagePath, nil
}

func (s *SupabaseStore) Load(ctx context.Context, storagePath string) ([]byte, error) {
	url := fmt.Sprintf("%s/storage/v1/object/%s/%s", s.ProjectURL, s.Bucket, storagePath)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+s.ServiceKey)

	resp, err := s.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to download object from Supabase storage: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("supabase storage download error (status %d): %s", resp.StatusCode, string(body))
	}

	return io.ReadAll(resp.Body)
}

func (s *SupabaseStore) URL(storagePath string) string {
	return fmt.Sprintf("%s/storage/v1/object/public/%s/%s", s.ProjectURL, s.Bucket, storagePath)
}

// Ensure type safety
var _ AssetStore = (*FileStore)(nil)
var _ AssetStore = (*SupabaseStore)(nil)
