package mock_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"infocraft.local/api/internal/images"
	"infocraft.local/api/internal/images/mock"
)

func TestMockAdapter_SubmitAndPoll(t *testing.T) {
	// Tạo file tmp placeholder cho test
	tmpDir := t.TempDir()
	placeholderFile := filepath.Join(tmpDir, "test_placeholder.png")
	expectedBytes := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01")
	if err := os.WriteFile(placeholderFile, expectedBytes, 0644); err != nil {
		t.Fatalf("failed to write test placeholder: %v", err)
	}

	adapter := mock.NewMockAdapter(placeholderFile)
	ctx := context.Background()

	// 1. Submit
	req := images.GenerateRequest{
		Prompt:         "Infographic step 1 illustration",
		IdempotencyKey: "test-key-123",
	}
	resSubmit, err := adapter.Submit(ctx, req)
	if err != nil {
		t.Fatalf("Submit returned unexpected error: %v", err)
	}
	if resSubmit.Status != "queued" && resSubmit.Status != "running" {
		t.Errorf("expected status 'queued' or 'running', got '%s'", resSubmit.Status)
	}
	if !strings.HasPrefix(resSubmit.ProviderJobID, "mock-test-key-123") {
		t.Errorf("expected ProviderJobID to start with 'mock-test-key-123', got '%s'", resSubmit.ProviderJobID)
	}

	// 2. Poll
	resPoll, err := adapter.Poll(ctx, resSubmit.ProviderJobID)
	if err != nil {
		t.Fatalf("Poll returned unexpected error: %v", err)
	}
	if resPoll.Status != "succeeded" {
		t.Errorf("expected status 'succeeded', got '%s'", resPoll.Status)
	}
	if string(resPoll.ImageBytes) != string(expectedBytes) {
		t.Errorf("expected image bytes to match placeholder content")
	}
}

func TestMockAdapter_PollFileNotFound(t *testing.T) {
	adapter := mock.NewMockAdapter("/invalid/path/to/nonexistent.png")
	ctx := context.Background()

	resPoll, err := adapter.Poll(ctx, "mock-123")
	if err != nil {
		t.Fatalf("Poll returned unexpected error: %v", err)
	}
	if resPoll.Status != "failed" {
		t.Errorf("expected status 'failed', got '%s'", resPoll.Status)
	}
	if resPoll.Error == "" {
		t.Errorf("expected error message when file not found")
	}
}
