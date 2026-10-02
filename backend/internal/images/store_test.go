package images_test

import (
	"context"
	"path/filepath"
	"testing"

	"infocraft.local/api/internal/images"
)

func TestFileStore_SaveAndLoad(t *testing.T) {
	tmpDir := t.TempDir()
	store := images.NewFileStore(tmpDir, "/api/v1/assets/")
	ctx := context.Background()

	projectID := "11111111-1111-1111-1111-111111111111"
	hash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	mimeType := "image/png"
	data := []byte("fake-png-binary-data")

	storagePath, err := store.Save(ctx, projectID, hash, mimeType, data)
	if err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	expectedPath := filepath.ToSlash(filepath.Join(projectID, hash+".png"))
	if storagePath != expectedPath {
		t.Errorf("expected storagePath '%s', got '%s'", expectedPath, storagePath)
	}

	loadedData, err := store.Load(ctx, storagePath)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	if string(loadedData) != string(data) {
		t.Errorf("expected loaded data to match saved data")
	}

	expectedURL := "/api/v1/assets/" + storagePath
	if store.URL(storagePath) != expectedURL {
		t.Errorf("expected URL '%s', got '%s'", expectedURL, store.URL(storagePath))
	}

	// Test Path Traversal Protection
	_, errPathTraversal := store.Load(ctx, "../../../etc/passwd")
	if errPathTraversal == nil {
		t.Errorf("expected error when path traversal is attempted")
	}
}
