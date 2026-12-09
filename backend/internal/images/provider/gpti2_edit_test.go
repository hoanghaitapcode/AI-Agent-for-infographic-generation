package provider_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"infocraft.local/api/internal/images"
	"infocraft.local/api/internal/images/provider"
)

func TestGPTi2EditUsesMultipartAndKeepsPrompt(t *testing.T) {
	const prompt = " Đổi nền sang xanh\nGiữ nguyên nội dung "
	source := []byte("\x89PNG\r\n\x1a\ntest-source")
	result := []byte("\x89PNG\r\n\x1a\ntest-result")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodPost || req.URL.Path != "/v1/images/edits" {
			t.Errorf("wrong edit request: %s %s", req.Method, req.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if got := req.Header.Get("Idempotency-Key"); got != "edit-key" {
			t.Errorf("wrong idempotency key: %q", got)
		}
		if got := req.Header.Get("Authorization"); got != "Bearer edit-secret" {
			t.Error("missing provider authentication")
		}
		if err := req.ParseMultipartForm(1 << 20); err != nil {
			t.Errorf("parse multipart: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		defer req.MultipartForm.RemoveAll()
		if got := req.FormValue("prompt"); got != prompt {
			t.Errorf("prompt changed: %q", got)
		}
		if req.FormValue("size") != "1536x1024" || req.FormValue("quality") != "medium" ||
			req.FormValue("model") != "gpt-image-2" || req.FormValue("n") != "1" {
			t.Errorf("wrong edit options: %v", req.MultipartForm.Value)
		}
		if len(req.MultipartForm.File) != 1 || len(req.MultipartForm.File["image[]"]) != 1 {
			t.Errorf("want one image[] file, got %v", req.MultipartForm.File)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		file, header, err := req.FormFile("image[]")
		if err != nil {
			t.Errorf("open source: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		data, err := io.ReadAll(file)
		file.Close()
		if err != nil || !bytes.Equal(data, source) || header.Header.Get("Content-Type") != "image/png" {
			t.Error("wrong source file in edit request")
		}
		fmt.Fprintf(w, `{"data":[{"b64_json":%q}],"price_vnd":110}`, base64.StdEncoding.EncodeToString(result))
	}))
	defer server.Close()

	adapter := provider.NewGPTi2Adapter(provider.Config{BaseURL: server.URL + "/v1", APIKey: "edit-secret"})
	got, err := adapter.Edit(context.Background(), images.GenerateRequest{
		Prompt: prompt, IdempotencyKey: "not-used", Size: "1536x1024", Quality: "medium",
	}, "edit-key", source, "image/png")
	if err != nil || !bytes.Equal(got.ImageBytes, result) || got.MIMEType != "image/png" || got.PriceVND != 110 {
		t.Fatalf("unexpected edit result: %#v, %v", got, err)
	}
}

func TestGPTi2EditPollsHighQualityJob(t *testing.T) {
	result := []byte("\x89PNG\r\n\x1a\nedited")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch req.Method + " " + req.URL.Path {
		case "POST /v1/images/jobs/edits":
			if req.Header.Get("Idempotency-Key") != "replayable-edit" {
				t.Error("missing fallback idempotency key")
			}
			w.WriteHeader(http.StatusAccepted)
			io.WriteString(w, `{"id":"job_1","status":"queued","price_vnd":170}`)
		case "GET /v1/images/jobs/job_1":
			if req.Header.Get("Authorization") != "Bearer edit-secret" {
				t.Error("missing polling authentication")
			}
			io.WriteString(w, `{"status":"succeeded","data":[{"url":"/media/job_1.png"}]}`)
		case "GET /media/job_1.png":
			if req.Header.Get("Authorization") != "" {
				t.Error("provider credential sent to the asset URL")
			}
			w.Write(result)
		default:
			t.Errorf("unexpected job request: %s %s", req.Method, req.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	adapter := provider.NewGPTi2Adapter(provider.Config{
		BaseURL: server.URL + "/v1", APIKey: "edit-secret", Timeout: 5 * time.Second, Quality: "high",
	})
	got, err := adapter.Edit(context.Background(), images.GenerateRequest{
		Prompt: "Edit the background", IdempotencyKey: "replayable-edit",
	}, "", result, "image/png")
	if err != nil || got.ProviderJobID != "job_1" || got.PriceVND != 170 || !bytes.Equal(got.ImageBytes, result) {
		t.Fatalf("unexpected high-quality result: %#v, %v", got, err)
	}
}

func TestGPTi2EditDoesNotExposeProviderDetailsOrRetryAnAmbiguousPost(t *testing.T) {
	cases := map[int]string{
		http.StatusUnauthorized:    "invalid_api_key",
		http.StatusGatewayTimeout:  "provider_outcome_unknown",
		http.StatusTooManyRequests: "rate_limit_exceeded",
	}
	for status, code := range cases {
		t.Run(code, func(t *testing.T) {
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				requests.Add(1)
				w.WriteHeader(status)
				io.WriteString(w, `{"error":{"message":"Untrusted details edit-secret"}}`)
			}))
			defer server.Close()
			adapter := provider.NewGPTi2Adapter(provider.Config{BaseURL: server.URL, APIKey: "edit-secret"})
			_, err := adapter.Edit(context.Background(), images.GenerateRequest{Prompt: "Edit"}, "edit-key", []byte("\x89PNG\r\n\x1a\nexample"), "image/png")
			var classified *images.ClassifiedError
			if !errors.As(err, &classified) || classified.Code != code || strings.Contains(err.Error(), "edit-secret") {
				t.Fatalf("unexpected error: %v", err)
			}
			if got := requests.Load(); got != 1 {
				t.Fatalf("want one POST, got %d", got)
			}
		})
	}
}
