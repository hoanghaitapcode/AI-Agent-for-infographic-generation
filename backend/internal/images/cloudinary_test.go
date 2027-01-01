package images

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

const cloudinaryTestURL = "https://res.cloudinary.com/demo/image/upload/v12345/infocraft/asset.png"

type cloudinaryResponse struct {
	name        string
	status      int
	body        string
	err         error
	wantBackend string
}

func TestCloudinaryStoreUpload(t *testing.T) {
	const (
		hash     = "0123456789abcdef0123"
		publicID = "project_0123456789abcdef"
		attempt  = "attempt-42"
	)
	data := []byte("\x89PNG\r\n\x1a\ntest-image-content")
	for _, tc := range []cloudinaryResponse{
		{name: "success", status: http.StatusOK, body: `{"secure_url":"` + cloudinaryTestURL + `"}`, wantBackend: "cloudinary"},
		{name: "server error", status: http.StatusInternalServerError, body: `{"error":{"message":"overloaded"}}`, wantBackend: "file"},
		{name: "network error", err: errors.New("offline"), wantBackend: "file"},
	} {
		t.Run("Save/"+tc.name, func(t *testing.T) {
			store := newTestCloudinaryStore(t, tc, publicID, data)
			path, err := store.Save(t.Context(), "project", hash, "image/png", data)
			if err != nil {
				t.Fatal(err)
			}
			checkCloudinaryStorage(t, store, tc.wantBackend, path, data)
		})
		t.Run("CreateCandidate/"+tc.name, func(t *testing.T) {
			store := newTestCloudinaryStore(t, tc, publicID+"_"+attempt, data)
			obj, err := store.CreateCandidate(t.Context(), "project", hash, "image/png", data, attempt)
			if err != nil {
				t.Fatal(err)
			}
			if obj.Backend != tc.wantBackend || obj.AttemptID != attempt {
				t.Fatalf("expected %s candidate owned by %s, got %+v", tc.wantBackend, attempt, obj)
			}
			checkCloudinaryStorage(t, store, tc.wantBackend, obj.StoragePath, data)
		})
	}
}

func newTestCloudinaryStore(t *testing.T, response cloudinaryResponse, publicID string, data []byte) *CloudinaryStore {
	t.Helper()
	fallback := NewFileStore(t.TempDir(), "/api/v1/assets/")
	store := NewCloudinaryStore(CloudinaryConfig{
		CloudName: "demo", APIKey: "test_key", APISecret: "test_secret",
	}, fallback)
	uploads := 0
	store.client.Transport = mockRoundTripper(func(req *http.Request) (*http.Response, error) {
		uploads++
		defer req.Body.Close()
		checkCloudinaryUpload(t, req, publicID, data)
		if response.err != nil {
			return nil, response.err
		}
		return &http.Response{StatusCode: response.status, Body: io.NopCloser(strings.NewReader(response.body))}, nil
	})
	t.Cleanup(func() {
		if uploads != 1 {
			t.Errorf("expected one upload, got %d", uploads)
		}
	})
	return store
}

func checkCloudinaryStorage(t *testing.T, store *CloudinaryStore, backend, path string, data []byte) {
	t.Helper()
	if backend == "cloudinary" {
		if path != cloudinaryTestURL || store.URL(path) != cloudinaryTestURL {
			t.Fatalf("expected CDN path and URL, got %q and %q", path, store.URL(path))
		}
		return
	}
	if !strings.HasPrefix(store.URL(path), "/api/v1/assets/") {
		t.Fatalf("expected local fallback URL, got %q", store.URL(path))
	}
	saved, err := store.fallback.Load(t.Context(), path)
	if err != nil || !bytes.Equal(saved, data) {
		t.Fatalf("fallback did not preserve the uploaded bytes: %v", err)
	}
}

func checkCloudinaryUpload(t *testing.T, req *http.Request, publicID string, data []byte) {
	t.Helper()
	if req.Method != http.MethodPost || req.URL.String() != "https://api.cloudinary.com/v1_1/demo/image/upload" {
		t.Fatalf("unexpected upload request: %s %s", req.Method, req.URL)
	}
	file, _, err := req.FormFile("file")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if got := req.FormValue("public_id"); got != publicID {
		t.Errorf("expected public ID %q, got %q", publicID, got)
	}
	uploaded, err := io.ReadAll(file)
	if err != nil || !bytes.Equal(uploaded, data) {
		t.Fatalf("unexpected multipart file content: %v", err)
	}
}
