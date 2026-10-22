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

func (s *SupabaseStore) CreateCandidate(ctx context.Context, projectID, contentHash, mimeType string, data []byte, attemptID string) (OwnedObject, error) {
	ext := getExtension(mimeType)
	var storagePath string
	if projectID != "" {
		storagePath = fmt.Sprintf("%s/%s/%s%s", projectID, contentHash, attemptID, ext)
	} else {
		storagePath = fmt.Sprintf("%s/%s%s", contentHash, attemptID, ext)
	}
	url := fmt.Sprintf("%s/storage/v1/object/%s/%s", s.ProjectURL, s.Bucket, storagePath)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(data))
	if err != nil {
		return OwnedObject{}, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+s.ServiceKey)
	req.Header.Set("Content-Type", mimeType)
	req.Header.Set("x-upsert", "false") // Không ghi đè candidate đã có

	resp, err := s.HTTPClient.Do(req)
	if err != nil {
		return OwnedObject{}, fmt.Errorf("failed to upload object to Supabase storage: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(resp.Body)
		return OwnedObject{}, fmt.Errorf("supabase storage upload error (status %d): %s", resp.StatusCode, string(body))
	}

	return OwnedObject{
		StoragePath: storagePath,
		Backend:     "supabase",
		AttemptID:   attemptID,
	}, nil
}

func (s *SupabaseStore) Save(ctx context.Context, projectID, contentHash, mimeType string, data []byte) (string, error) {
	ext := getExtension(mimeType)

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
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 && resp.StatusCode != http.StatusNotFound {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("supabase storage delete error (status %d): %s", resp.StatusCode, string(body))
	}
	return nil
}

func (s *SupabaseStore) DeleteOwned(ctx context.Context, obj OwnedObject) error {
	return s.Delete(ctx, obj.StoragePath)
}

func (s *SupabaseStore) URL(storagePath string) string {
	return fmt.Sprintf("%s/storage/v1/object/public/%s/%s", s.ProjectURL, s.Bucket, storagePath)
}

// Ensure type safety
var _ AssetStore = (*FileStore)(nil)
var _ AssetStore = (*SupabaseStore)(nil)
