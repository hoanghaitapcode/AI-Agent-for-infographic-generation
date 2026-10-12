package images

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

// CloudinaryConfig cấu hình thông tin kết nối dịch vụ Cloudinary.
type CloudinaryConfig struct {
	CloudName string
	APIKey    string
	APISecret string
	Folder    string
	Timeout   time.Duration
}

// CloudinaryStore quản lý lưu trữ ảnh lên Cloudinary với cơ chế Fallback an toàn về FileStore cục bộ.
// Giải quyết triệt để rủi ro đường dẫn hỏng (broken image URL) khi Cloudinary gặp sự cố mạng hoặc vượt hạn mức.
type CloudinaryStore struct {
	cfg      CloudinaryConfig
	fallback AssetStore // FileStore local fallback
	client   *http.Client
}

// NewCloudinaryStore khởi tạo CloudinaryStore.
func NewCloudinaryStore(cfg CloudinaryConfig, fallback AssetStore) *CloudinaryStore {
	if cfg.Folder == "" {
		cfg.Folder = "infocraft"
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 30 * time.Second
	}
	return &CloudinaryStore{
		cfg:      cfg,
		fallback: fallback,
		client:   &http.Client{Timeout: cfg.Timeout},
	}
}

type cloudinaryUploadResponse struct {
	PublicID  string `json:"public_id"`
	SecureURL string `json:"secure_url"`
	Bytes     int64  `json:"bytes"`
	Format    string `json:"format"`
	Error     *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// Save tải ảnh lên Cloudinary. Nếu Cloudinary thất bại, tự động fallback sang local FileStore.
func (c *CloudinaryStore) Save(ctx context.Context, projectID, contentHash, mimeType string, data []byte) (string, error) {
	// 1. Thử upload lên Cloudinary nếu có đủ cấu hình
	if c.cfg.CloudName != "" && c.cfg.APIKey != "" && c.cfg.APISecret != "" {
		cloudinaryURL, err := c.uploadToCloudinary(ctx, projectID, contentHash, mimeType, data)
		if err == nil && cloudinaryURL != "" {
			log.Printf("[CloudinaryStore] Upload SUCCESS: url=%s", cloudinaryURL)
			return cloudinaryURL, nil
		}
		// Khi upload Cloudinary lỗi: Ghi log cảnh báo và kích hoạt Fallback ngay lập tức
		log.Printf("[CloudinaryStore] Upload FAILED: %v. Kích hoạt Fallback sang FileStore nội bộ.", err)
	}

	// 2. Fallback an toàn: Lưu vào FileStore nội bộ để đảm bảo ảnh LUÔN hiển thị được trên web
	if c.fallback != nil {
		return c.fallback.Save(ctx, projectID, contentHash, mimeType, data)
	}

	return "", fmt.Errorf("cloudinary upload failed and no fallback store configured")
}

func (c *CloudinaryStore) uploadToCloudinary(ctx context.Context, projectID, contentHash, mimeType string, data []byte) (string, error) {
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	publicID := fmt.Sprintf("%s_%s", projectID, contentHash[:16])

	// Chuẩn bị tham số để ký chữ ký số HMAC-SHA1 theo chuẩn Cloudinary API
	params := map[string]string{
		"folder":    c.cfg.Folder,
		"public_id": publicID,
		"timestamp": timestamp,
	}

	signature := c.signParams(params, c.cfg.APISecret)

	// Tạo multipart request body
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)

	// Ghi các trường form
	for k, v := range params {
		_ = writer.WriteField(k, v)
	}
	_ = writer.WriteField("api_key", c.cfg.APIKey)
	_ = writer.WriteField("signature", signature)

	// Ghi file bytes
	fileName := "asset.png"
	if strings.Contains(mimeType, "jpeg") || strings.Contains(mimeType, "jpg") {
		fileName = "asset.jpg"
	}
	part, err := writer.CreateFormFile("file", fileName)
	if err != nil {
		return "", fmt.Errorf("create form file failed: %w", err)
	}
	if _, err := io.Copy(part, bytes.NewReader(data)); err != nil {
		return "", fmt.Errorf("copy file bytes failed: %w", err)
	}
	_ = writer.Close()

	endpoint := fmt.Sprintf("https://api.cloudinary.com/v1_1/%s/image/upload", c.cfg.CloudName)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, body)
	if err != nil {
		return "", fmt.Errorf("create request failed: %w", err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())

	resp, err := c.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("cloudinary network error: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read response failed: %w", err)
	}

	var cResp cloudinaryUploadResponse
	if err := json.Unmarshal(respBytes, &cResp); err != nil {
		return "", fmt.Errorf("unmarshal response failed (status %d): %w", resp.StatusCode, err)
	}

	if resp.StatusCode != http.StatusOK {
		errMsg := fmt.Sprintf("HTTP %d", resp.StatusCode)
		if cResp.Error != nil && cResp.Error.Message != "" {
			errMsg = cResp.Error.Message
		}
		return "", fmt.Errorf("cloudinary upload rejected: %s", errMsg)
	}

	if cResp.SecureURL == "" {
		return "", fmt.Errorf("cloudinary response missing secure_url")
	}

	return cResp.SecureURL, nil
}

func (c *CloudinaryStore) signParams(params map[string]string, secret string) string {
	var keys []string
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var pairs []string
	for _, k := range keys {
		pairs = append(pairs, fmt.Sprintf("%s=%s", k, params[k]))
	}

	toSign := strings.Join(pairs, "&") + secret
	hash := sha1.Sum([]byte(toSign))
	return hex.EncodeToString(hash[:])
}

// Load tải bytes ảnh. Nếu storagePath là URL Cloudinary thì tải qua HTTP, ngược lại gọi Fallback.
func (c *CloudinaryStore) Load(ctx context.Context, storagePath string) ([]byte, error) {
	if strings.HasPrefix(storagePath, "http://") || strings.HasPrefix(storagePath, "https://") {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, storagePath, nil)
		if err != nil {
			return nil, err
		}
		resp, err := c.client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("failed to download from Cloudinary: %w", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("download from Cloudinary returned HTTP %d", resp.StatusCode)
		}
		return io.ReadAll(resp.Body)
	}

	if c.fallback != nil {
		return c.fallback.Load(ctx, storagePath)
	}

	return nil, fmt.Errorf("cannot load image from path: %s", storagePath)
}

// Delete xóa ảnh khỏi storage.
func (c *CloudinaryStore) Delete(ctx context.Context, storagePath string) error {
	if c.fallback != nil && !strings.HasPrefix(storagePath, "http://") && !strings.HasPrefix(storagePath, "https://") {
		return c.fallback.Delete(ctx, storagePath)
	}
	return nil
}

// URL trả về URL có thể truy cập của ảnh.
// Nếu là link Cloudinary (https://res.cloudinary.com/...) thì trả về trực tiếp CDN URL.
func (c *CloudinaryStore) URL(storagePath string) string {
	if strings.HasPrefix(storagePath, "http://") || strings.HasPrefix(storagePath, "https://") {
		return storagePath
	}
	if c.fallback != nil {
		return c.fallback.URL(storagePath)
	}
	return storagePath
}

// Đảm bảo CloudinaryStore tuân thủ AssetStore interface
var _ AssetStore = (*CloudinaryStore)(nil)
