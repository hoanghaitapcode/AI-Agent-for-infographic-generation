package images_test

import (
	"context"
	"testing"

	"infocraft.local/api/internal/images"
)

func TestFileStore_SaveAndLoad(t *testing.T) {
	tmpDir := t.TempDir()
	store := images.NewFileStore(tmpDir, "/api/v1/assets/file/")
	ctx := context.Background()

	hash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	mimeType := "image/png"
	data := []byte("fake-png-binary-data")

	storagePath, err := store.Save(ctx, hash, mimeType, data)
	if err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	if storagePath != hash+".png" {
		t.Errorf("expected storagePath '%s.png', got '%s'", hash, storagePath)
	}

	loadedData, err := store.Load(ctx, storagePath)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	if string(loadedData) != string(data) {
		t.Errorf("expected loaded data to match saved data")
	}

	expectedURL := "/api/v1/assets/file/" + storagePath
	if store.URL(storagePath) != expectedURL {
		t.Errorf("expected URL '%s', got '%s'", expectedURL, store.URL(storagePath))
	}
}
