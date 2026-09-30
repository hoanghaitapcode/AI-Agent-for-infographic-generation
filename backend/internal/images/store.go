package images

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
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
	if strings.HasPrefix(storagePath, "http://") || strings.HasPrefix(storagePath, "https://") || strings.HasPrefix(storagePath, "/api/v1/assets/") {
		return storagePath
	}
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

// CloudinaryStore quản lý lưu trữ qua Cloudinary API.
type CloudinaryStore struct {
	CloudName    string
	APIKey       string
	APISecret    string
	UploadPreset string
	Folder       string
	HTTPClient   *http.Client
}

func NewCloudinaryStore(cloudName, apiKey, apiSecret, uploadPreset, folder string) *CloudinaryStore {
	if folder == "" {
		folder = "infographics"
	}
	return &CloudinaryStore{
		CloudName:    cloudName,
		APIKey:       apiKey,
		APISecret:    apiSecret,
		UploadPreset: uploadPreset,
		Folder:       folder,
		HTTPClient:   &http.Client{Timeout: 30 * time.Second},
	}
}

type cloudinaryUploadResp struct {
	PublicID  string `json:"public_id"`
	SecureURL string `json:"secure_url"`
	URL       string `json:"url"`
	Error     *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

func (c *CloudinaryStore) Save(ctx context.Context, contentHash, mimeType string, data []byte) (string, error) {
	const maxRetries = 3
	var lastErr error

	for attempt := 1; attempt <= maxRetries; attempt++ {
		url, err := c.saveOnce(ctx, contentHash, mimeType, data)
		if err == nil {
			if attempt > 1 {
				slog.Info("Cloudinary upload succeeded after retry", "attempt", attempt)
			}
			return url, nil
		}

		lastErr = err
		slog.Warn("Cloudinary upload attempt failed", "attempt", attempt, "maxRetries", maxRetries, "err", err)

		if attempt < maxRetries {
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(time.Duration(attempt) * 1200 * time.Millisecond):
			}
		}
	}

	return "", fmt.Errorf("cloudinary upload failed after %d attempts: %w", maxRetries, lastErr)
}

func (c *CloudinaryStore) saveOnce(ctx context.Context, contentHash, mimeType string, data []byte) (string, error) {
	if c.CloudName == "" {
		return "", fmt.Errorf("CLOUDINARY_CLOUD_NAME chưa được cấu hình")
	}

	endpoint := fmt.Sprintf("https://api.cloudinary.com/v1_1/%s/image/upload", c.CloudName)

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)

	// File byte payload (data URI)
	base64Data := base64.StdEncoding.EncodeToString(data)
	fileDataURI := fmt.Sprintf("data:%s;base64,%s", mimeType, base64Data)
	_ = writer.WriteField("file", fileDataURI)
	_ = writer.WriteField("folder", c.Folder)

	publicID := "img_" + contentHash[:16]
	_ = writer.WriteField("public_id", publicID)

	if c.APIKey != "" && c.APISecret != "" {
		// Signed upload (Ưu tiên dùng API Key & Secret để không bị lỗi unsigned preset)
		timestamp := fmt.Sprintf("%d", time.Now().Unix())
		_ = writer.WriteField("api_key", c.APIKey)
		_ = writer.WriteField("timestamp", timestamp)

		// Chuỗi ký Cloudinary: folder=xxx&public_id=yyy&timestamp=zzz{APISecret}
		sigStr := fmt.Sprintf("folder=%s&public_id=%s&timestamp=%s%s", c.Folder, publicID, timestamp, c.APISecret)
		hash := sha1.Sum([]byte(sigStr))
		signature := hex.EncodeToString(hash[:])
		_ = writer.WriteField("signature", signature)
	} else if c.UploadPreset != "" {
		// Unsigned upload
		_ = writer.WriteField("upload_preset", c.UploadPreset)
	} else {
		return "", fmt.Errorf("Cloudinary yêu cầu CLOUDINARY_UPLOAD_PRESET hoặc cặp CLOUDINARY_API_KEY & CLOUDINARY_API_SECRET")
	}

	_ = writer.Close()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, body)
	if err != nil {
		return "", fmt.Errorf("failed to create Cloudinary request: %w", err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("network error uploading to Cloudinary: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read Cloudinary response: %w", err)
	}

	var res cloudinaryUploadResp
	if jsonErr := json.Unmarshal(respBytes, &res); jsonErr == nil {
		if res.Error != nil && res.Error.Message != "" {
			return "", fmt.Errorf("Cloudinary Upload Error: %s", res.Error.Message)
		}
		if res.SecureURL != "" {
			return res.SecureURL, nil
		}
		if res.URL != "" {
			return res.URL, nil
		}
	}

	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("Cloudinary HTTP Error %d: %s", resp.StatusCode, string(respBytes))
	}

	return "", fmt.Errorf("Cloudinary upload failed: empty URL in response")
}

func (c *CloudinaryStore) Load(ctx context.Context, storagePath string) ([]byte, error) {
	// Nếu storagePath là asset cục bộ (/api/v1/assets/filename.png)
	if strings.HasPrefix(storagePath, "/api/v1/assets/") {
		filename := strings.TrimPrefix(storagePath, "/api/v1/assets/")
		localPath := filepath.Join("./storage/assets", filename)
		return os.ReadFile(localPath)
	}

	imgURL := c.URL(storagePath)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, imgURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("Cloudinary download error %d", resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

func (c *CloudinaryStore) URL(storagePath string) string {
	if strings.HasPrefix(storagePath, "http://") || strings.HasPrefix(storagePath, "https://") || strings.HasPrefix(storagePath, "/api/v1/assets/") {
		return storagePath
	}
	return fmt.Sprintf("https://res.cloudinary.com/%s/image/upload/%s", c.CloudName, storagePath)
}

// Ensure type safety
var _ AssetStore = (*FileStore)(nil)
var _ AssetStore = (*SupabaseStore)(nil)
var _ AssetStore = (*CloudinaryStore)(nil)

