package provider_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/png"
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
		if req.Method != http.MethodPost || req.URL.Path != "/v1/images/jobs/edits" {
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
	if err != nil || got.ProviderJobID != "job_1" || got.PriceVND != 170 || got.FinalPriceVND != nil || got.SubmittedPriceVND == nil || *got.SubmittedPriceVND != 170 || !bytes.Equal(got.ImageBytes, result) {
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

func TestGPTi2EditResultMatchesWorkerLimits(t *testing.T) {
	limit := int(images.DefaultLimits().MaxFileBytes)
	maxPNG := editPNGWithSize(t, limit)
	oversizePNG := editPNGWithSize(t, limit+1)
	webpHeader := []byte("RIFF\x10\x00\x00\x00WEBPVP8 ")
	if mime := http.DetectContentType(webpHeader); mime != "image/webp" {
		t.Fatalf("test result must be identified as WebP, got %s", mime)
	}

	cases := []struct {
		name   string
		result []byte
		asURL  bool
		ok     bool
	}{
		{name: "inline PNG exactly at worker cap", result: maxPNG, ok: true},
		{name: "inline PNG one byte too large", result: oversizePNG},
		{name: "downloaded PNG one byte too large", result: oversizePNG, asURL: true},
		{name: "WebP is not a worker output format", result: webpHeader},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				if tc.asURL && req.Method == http.MethodGet && req.URL.Path == "/result" {
					_, _ = w.Write(tc.result)
					return
				}
				if req.Method != http.MethodPost || req.URL.Path != "/images/jobs/edits" {
					http.NotFound(w, req)
					return
				}
				if tc.asURL {
					_, _ = io.WriteString(w, `{"data":[{"url":"/result"}]}`)
				} else {
					_, _ = fmt.Fprintf(w, `{"data":[{"b64_json":%q}]}`, base64.StdEncoding.EncodeToString(tc.result))
				}
			}))
			defer server.Close()
			adapter := provider.NewGPTi2Adapter(provider.Config{BaseURL: server.URL, APIKey: "edit-secret"})
			got, err := adapter.Edit(context.Background(), images.GenerateRequest{Prompt: "Edit"}, "edit-key", []byte("\x89PNG\r\n\x1a\nexample"), "image/png")
			if !tc.ok {
				var classified *images.ClassifiedError
				if !errors.As(err, &classified) || classified.Code != "invalid_image_data" || len(got.ImageBytes) != 0 {
					t.Fatalf("expected invalid_image_data with no returned image, got %d bytes (%v)", len(got.ImageBytes), err)
				}
				return
			}
			if err != nil || len(got.ImageBytes) != limit || got.MIMEType != "image/png" {
				t.Fatalf("expected PNG at exactly %d bytes, got %d (%v)", limit, len(got.ImageBytes), err)
			}
			validator := images.NewImageValidator(images.DefaultLimits())
			if _, err := validator.ValidateImage(context.Background(), got.ImageBytes); err != nil {
				t.Fatalf("worker validator rejected accepted result: %v", err)
			}
		})
	}
}

// Insert a valid ancillary PNG chunk, keeping the image itself tiny while
// testing exact encoded file sizes without real provider images.
func editPNGWithSize(t *testing.T, size int) []byte {
	t.Helper()
	var base bytes.Buffer
	if err := png.Encode(&base, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	const framing = 12
	dataSize := size - base.Len() - framing
	if dataSize < len("fixture\x00") {
		t.Fatalf("test PNG cannot be padded to %d bytes", size)
	}
	chunk := make([]byte, 4+dataSize)
	copy(chunk, "tEXtfixture\x00")
	for i := len("tEXtfixture\x00"); i < len(chunk); i++ {
		chunk[i] = 'a'
	}
	var encoded bytes.Buffer
	encoded.Grow(size)
	encoded.Write(base.Bytes()[:base.Len()-framing])
	encoded.Write(binary.BigEndian.AppendUint32(nil, uint32(dataSize)))
	encoded.Write(chunk)
	encoded.Write(binary.BigEndian.AppendUint32(nil, crc32.ChecksumIEEE(chunk)))
	encoded.Write(base.Bytes()[base.Len()-framing:])
	return encoded.Bytes()
}

func TestPersonalGPTi2HighEditRechecksRevocationAndNeverReposts(t *testing.T) {
	for _, revoke := range []bool{false, true} {
		t.Run(fmt.Sprintf("revoked=%t", revoke), func(t *testing.T) {
			const key = "personal-fixture"
			img := []byte("\x89PNG\r\n\x1a\nfixture")
			var posts, polls, downloads, keyChecks atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				switch req.Method + " " + req.URL.Path {
				case "POST /v1/images/jobs/edits":
					posts.Add(1)
					if req.Header.Get("Authorization") != "Bearer "+key {
						t.Error("submission did not use personal credentials")
					}
					w.WriteHeader(http.StatusAccepted)
					io.WriteString(w, `{"id":"job_1","status":"queued"}`)
				case "GET /v1/images/jobs/job_1":
					polls.Add(1)
					if req.Header.Get("Authorization") != "Bearer "+key {
						t.Error("polling did not use the resolved personal credential")
					}
					if revoke {
						io.WriteString(w, `{"id":"job_1","status":"running"}`)
					} else {
						io.WriteString(w, `{"status":"succeeded","data":[{"url":"/media/edit.png"}]}`)
					}
				case "GET /media/edit.png":
					downloads.Add(1)
					if req.Header.Get("Authorization") != "" {
						t.Error("the image download received the API key")
					}
					w.Write(img)
				default:
					t.Errorf("unexpected %s %s", req.Method, req.URL.Path)
					http.NotFound(w, req)
				}
			}))
			defer server.Close()

			a := provider.NewPersonalGPTi2Adapter(provider.Config{
				BaseURL: server.URL + "/v1", HTTPClient: server.Client(), APIKey: key, Quality: "high", Timeout: 5 * time.Second,
			})
			got, err := a.EditWithPollKey(context.Background(), images.GenerateRequest{Prompt: "Change the background"}, "edit-dedupe", img, "image/png", func(context.Context) (string, error) {
				if keyChecks.Add(1) == 2 && revoke {
					return "", errors.New("fixture key revoked")
				}
				return key, nil
			})
			if revoke {
				var classified *images.ClassifiedError
				if !errors.As(err, &classified) || classified.Code != "provider_outcome_unknown" || keyChecks.Load() != 2 || downloads.Load() != 0 {
					t.Fatalf("revoked edit did not stop polling with uncertain outcome: %v", err)
				}
			} else if err != nil || !bytes.Equal(got.ImageBytes, img) || keyChecks.Load() != 1 || downloads.Load() != 1 {
				t.Fatalf("same-host URL output was not recovered: %v", err)
			}
			if posts.Load() != 1 || polls.Load() != 1 {
				t.Fatalf("wanted one submit and one poll; got %d and %d", posts.Load(), polls.Load())
			}
		})
	}
}

func TestGPTi2EditTimeoutDoesNotResubmit(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"error":{"type":"upstream_timeout","message":"private"}}`)
	}))
	defer server.Close()
	adapter := provider.NewGPTi2Adapter(provider.Config{BaseURL: server.URL + "/v1", APIKey: "test"})
	_, err := adapter.Edit(context.Background(), images.GenerateRequest{Prompt: "test"}, "test", []byte("\x89PNG\r\n\x1a\nbase"), "image/png")
	var classified *images.ClassifiedError
	if !errors.As(err, &classified) || classified.Code != "provider_outcome_unknown" || calls.Load() != 1 || strings.Contains(err.Error(), "private") {
		t.Fatalf("expected one submission with uncertain outcome, got %v", err)
	}
}

func TestGPTi2SeparateReferences(t *testing.T) {
	inputs := [][]byte{[]byte("\x89PNG\r\n\x1a\nbase"), []byte("\x89PNG\r\n\x1a\nhead"), []byte("\x89PNG\r\n\x1a\nfeet")}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Error(err)
			return
		}
		defer r.MultipartForm.RemoveAll()
		files := r.MultipartForm.File["image[]"]
		prompt := r.FormValue("prompt")
		if prompt != "Use input image 2 only for region 6. Use input image 3 only for region 2." || r.URL.Path != "/v1/images/jobs/edits" {
			t.Error("missing image mapping")
		}
		if len(files) != 3 {
			t.Error("expected base plus two files")
			return
		}
		for i, h := range files {
			f, err := h.Open()
			if err != nil {
				t.Error(err)
				return
			}
			data, _ := io.ReadAll(f)
			f.Close()
			if !bytes.Equal(data, inputs[i]) {
				t.Errorf("incorrect file %d", i)
			}
		}
		fmt.Fprintf(w, `{"data":[{"b64_json":%q}],"price_vnd":230}`, base64.StdEncoding.EncodeToString(inputs[0]))
	}))
	defer server.Close()
	adapter := provider.NewGPTi2Adapter(provider.Config{BaseURL: server.URL + "/v1", APIKey: "test"})
	got, err := adapter.Edit(context.Background(), images.GenerateRequest{Prompt: "Use input image 2 only for region 6. Use input image 3 only for region 2.", EditReferences: inputs[1:]}, "test", inputs[0], "image/png")
	if err != nil || got.PriceVND != 230 {
		t.Fatal(err, got.PriceVND)
	}
}

func TestPaidEditResumeUsesOnlyFinalReceipt(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/images/jobs/saved_1" {
			t.Errorf("unexpected request on resume: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		fmt.Fprintf(w, `{"status":"succeeded","model":"gpt-image-2","price_vnd":119,"data":[{"b64_json":%q}]}`, base64.StdEncoding.EncodeToString([]byte("\x89PNG\r\n\x1a\nedited")))
	}))
	defer server.Close()
	adapter := provider.NewGPTi2Adapter(provider.Config{BaseURL: server.URL + "/v1", APIKey: "test"})
	got, err := adapter.Edit(context.Background(), images.GenerateRequest{Prompt: "Edit", ResumeEditID: "saved_1",
		OnAccepted: func(string, *int64) error { t.Fatal("submitted twice"); return nil },
	}, "key", nil, "")
	if err != nil || got.ActualProviderJobID != "saved_1" || got.ProviderModel != "gpt-image-2" ||
		got.SubmittedPriceVND != nil || got.FinalPriceVND == nil || *got.FinalPriceVND != 119 {
		t.Fatalf("unexpected resumed receipt: %+v, %v", got, err)
	}
}
