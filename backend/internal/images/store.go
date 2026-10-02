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
	Save(ctx context.Context, projectID, contentHash, mimeType string, data []byte) (storagePath string, err error)
	Load(ctx context.Context, storagePath string) ([]byte, error)
	Delete(ctx context.Context, storagePath string) error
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
		baseURL = "/api/v1/assets/"
	}
	return &FileStore{
		BaseDir: baseDir,
		BaseURL: baseURL,
	}
}

func (f *FileStore) Save(ctx context.Context, projectID, contentHash, mimeType string, data []byte) (string, error) {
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

	var relativePath string
	if projectID != "" {
		relativePath = filepath.Join(projectID, contentHash+ext)
	} else {
		relativePath = contentHash + ext
	}

	// Normalise path separators to forward slash for storage_path column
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

	targetPath := filepath.Clean(filepath.Join(baseAbs, storagePath))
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
	targetPath := filepath.Clean(filepath.Join(baseAbs, storagePath))
	rel, err := filepath.Rel(baseAbs, targetPath)
	if err != nil || strings.HasPrefix(rel, "..") || rel == ".." {
		return fmt.Errorf("access denied: path traversal attempt detected")
	}
	_ = os.Remove(targetPath)
	return nil
}

func (f *FileStore) URL(storagePath string) string {
	return strings.TrimRight(f.BaseURL, "/") + "/" + strings.TrimLeft(storagePath, "/")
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

func (s *SupabaseStore) Save(ctx context.Context, projectID, contentHash, mimeType string, data []byte) (string, error) {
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

	storagePath := fmt.Sprintf("%s/%s%s", projectID, contentHash, ext)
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

func (s *SupabaseStore) Delete(ctx context.Context, storagePath string) error {
	url := fmt.Sprintf("%s/storage/v1/object/%s/%s", s.ProjectURL, s.Bucket, storagePath)
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+s.ServiceKey)
	resp, err := s.HTTPClient.Do(req)
	if err == nil {
		_ = resp.Body.Close()
	}
	return nil
}

func (s *SupabaseStore) URL(storagePath string) string {
	return fmt.Sprintf("%s/storage/v1/object/public/%s/%s", s.ProjectURL, s.Bucket, storagePath)
}

// Ensure type safety
var _ AssetStore = (*FileStore)(nil)
var _ AssetStore = (*SupabaseStore)(nil)
