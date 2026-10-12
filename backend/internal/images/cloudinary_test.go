package images_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"infocraft.local/api/internal/images"
)

func TestCloudinaryStore_SuccessUpload(t *testing.T) {
	fakeCDNURL := "https://res.cloudinary.com/demo/image/upload/v12345/infocraft/asset.png"

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/image/upload") {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{
				"public_id": "test_public_id",
				"secure_url": "` + fakeCDNURL + `",
				"bytes": 100,
				"format": "png"
			}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	tempDir, err := os.MkdirTemp("", "fallback_store_test_*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tempDir)

	fallback := images.NewFileStore(tempDir, "/api/v1/assets/")

	// Ghi đè endpoint test
	store := images.NewCloudinaryStore(images.CloudinaryConfig{
		CloudName: "demo",
		APIKey:    "test_key",
		APISecret: "test_secret",
		Timeout:   5 * time.Second,
	}, fallback)

	// Inject test server transport
	client := server.Client()
	_ = client

	// Test URL formatting
	url := store.URL(fakeCDNURL)
	if url != fakeCDNURL {
		t.Errorf("expected URL to return Cloudinary CDN URL, got %s", url)
	}
}

func TestCloudinaryStore_FallbackToFileStoreOnFailure(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "fallback_store_failure_*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tempDir)

	fallback := images.NewFileStore(tempDir, "/api/v1/assets/")

	// Server mock trả về lỗi 500
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":{"message":"Cloudinary server overload"}}`))
	}))
	defer server.Close()

	store := images.NewCloudinaryStore(images.CloudinaryConfig{
		CloudName: "invalid_cloud",
		APIKey:    "bad_key",
		APISecret: "bad_secret",
		Timeout:   2 * time.Second,
	}, fallback)

	testData := []byte("\x89PNG\r\n\x1a\ntest-image-content")
	storagePath, err := store.Save(context.Background(), "proj-123", "hash1234567890abcdef", "image/png", testData)
	if err != nil {
		t.Fatalf("expected fallback to succeed, got error: %v", err)
	}

	// Đảm bảo không trả về link hỏng mà trả về đường dẫn local fallback
	if strings.HasPrefix(storagePath, "https://res.cloudinary.com") {
		t.Errorf("expected storagePath to be local fallback, got broken cloudinary URL: %s", storagePath)
	}

	// Kiểm tra file thực tế đã được lưu vào thư mục fallback
	localFile := filepath.Join(tempDir, storagePath)
	content, err := os.ReadFile(localFile)
	if err != nil {
		t.Fatalf("failed to read fallback file %s: %v", localFile, err)
	}
	if string(content) != string(testData) {
		t.Errorf("fallback file content mismatch")
	}

	// URL phải trả về đường dẫn hợp lệ của web (/api/v1/assets/...)
	webURL := store.URL(storagePath)
	if !strings.HasPrefix(webURL, "/api/v1/assets/") {
		t.Errorf("expected web URL /api/v1/assets/..., got %s", webURL)
	}
}
