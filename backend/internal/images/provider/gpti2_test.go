package provider_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"infocraft.local/api/internal/images"
	"infocraft.local/api/internal/images/provider"
	"infocraft.local/api/internal/layouts"
)

func TestPersonalGPTi2TrustedHTTPSStorageResult(t *testing.T) {
	var pngBuffer bytes.Buffer
	if err := png.Encode(&pngBuffer, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	for _, trusted := range []bool{true, false} {
		name := "blocked"
		if trusted {
			name = "allowlisted"
		}
		t.Run(name, func(t *testing.T) {
			var downloads int
			storage := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				downloads++
				if r.Method != http.MethodGet || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || r.URL.Query().Get("token") != "signed-fixture" {
					t.Error("unexpected storage authentication or lost signed query")
				}
				_, _ = w.Write(pngBuffer.Bytes())
			}))
			defer storage.Close()
			api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "Bearer personal-fixture" {
					t.Error("missing personal key on API request")
				}
				switch {
				case r.Method == http.MethodPost && r.URL.Path == "/v1/images/jobs":
					w.WriteHeader(http.StatusAccepted)
					_, _ = io.WriteString(w, `{"id":"job_fixture","status":"queued"}`)
				case r.Method == http.MethodGet && r.URL.Path == "/v1/images/jobs/job_fixture":
					_, _ = io.WriteString(w, `{"status":"succeeded","data":[{"url":"`+storage.URL+`/storage/v1/object/sign/results/image.png?token=signed-fixture"}]}`)
				default:
					t.Error("unexpected API request")
					http.NotFound(w, r)
				}
			}))
			defer api.Close()
			cfg := provider.Config{BaseURL: api.URL + "/v1", APIKey: "personal-fixture", HTTPClient: storage.Client()}
			if trusted {
				cfg.ResultOrigins = []string{storage.URL}
			}
			got, err := provider.NewPersonalGPTi2Adapter(cfg).Execute(context.Background(), images.GenerateRequest{Prompt: "fixture"}, "request-fixture")
			if trusted {
				if err != nil || !bytes.Equal(got.ImageBytes, pngBuffer.Bytes()) || downloads != 1 {
					t.Fatalf("trusted signed result not downloaded: %v", err)
				}
			} else {
				var classified *images.ClassifiedError
				if !errors.As(err, &classified) || classified.Code != "invalid_image_data" || downloads != 0 {
					t.Fatalf("unexpected result from untrusted origin: %v", err)
				}
			}
		})
	}
}

func TestStyledGenerationPayload(t *testing.T) {
	selection := layouts.Selection{LayoutID: "comic-strip", StyleID: "hand-drawn-edu"}
	prompt := selection.ProviderPrompt(strings.Repeat("ắ", 10_000))
	req := images.GenerateRequest{Prompt: prompt, Styled: true}
	for _, name := range []string{"gpti2", "openai"} {
		t.Run(name, func(t *testing.T) {
			sent := make(chan string, 1)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var payload struct{ Prompt string }
				if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
					t.Error(err)
				}
				sent <- payload.Prompt
				w.WriteHeader(http.StatusBadRequest)
			}))
			defer server.Close()
			cfg := provider.Config{APIKey: "test", BaseURL: server.URL, Model: "gpt-image-2", Timeout: 5 * time.Second}
			if name == "gpti2" {
				_, _ = provider.NewGPTi2Adapter(cfg).Execute(context.Background(), req, "test")
			} else {
				_, _ = provider.NewOpenAIAdapter(cfg).Submit(context.Background(), req)
			}
			select {
			case got := <-sent:
				for _, want := range []string{prompt, "Dialogue in speech bubbles", "Narration in caption boxes", "## Typography", "In-Image Language", "Proper Nouns:"} {
					if strings.Count(got, want) != 1 {
						t.Errorf("missing or duplicated directive %.40s", want)
					}
				}
				if strings.Contains(got, "Clean modern vector") {
					t.Error("default medium conflicts with hand-drawn style")
				}
			default:
				t.Fatal("no generation payload")
			}
		})
	}
}

func TestGPTi2Adapter_MissingKey(t *testing.T) {
	adapter := provider.NewGPTi2Adapter(provider.Config{
		APIKey: "",
	})

	res, err := adapter.Submit(context.Background(), images.GenerateRequest{
		Prompt: "Một chú mèo dễ thương",
	})

	if !errors.Is(err, provider.ErrProviderConfigMissing) {
		t.Fatalf("expected ErrProviderConfigMissing, got %v", err)
	}
	if res.Status != "failed" {
		t.Errorf("expected status failed, got %s", res.Status)
	}
}

func TestGPTi2Adapter_SuccessB64JSON(t *testing.T) {
	fakeImageBytes := []byte("\x89PNG\r\n\x1a\nfake-gpti2-png-bytes")
	fakeB64 := base64.StdEncoding.EncodeToString(fakeImageBytes)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sk-gpti2-test" {
			http.Error(w, `{"error":{"message":"Unauthorized","code":"invalid_api_key"}}`, http.StatusUnauthorized)
			return
		}
		if r.Method == http.MethodPost && r.URL.Path == "/images/jobs" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{
				"id": "job_test_1",
				"status": "queued",
				"price_vnd": 50
			}`))
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/images/jobs/job_test_1" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{
				"id": "job_test_1",
				"status": "succeeded",
				"data": [{"b64_json": "` + fakeB64 + `"}],
				"price_vnd": 50
			}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	adapter := provider.NewGPTi2Adapter(provider.Config{
		APIKey:  "sk-gpti2-test",
		BaseURL: server.URL,
		Timeout: 5 * time.Second,
	})

	submitRes, err := adapter.Submit(context.Background(), images.GenerateRequest{
		Prompt:         "Quy trình sản xuất cà phê",
		IdempotencyKey: "test-idemp-1",
	})

	if err != nil {
		t.Fatalf("expected submit success, got: %v", err)
	}
	if submitRes.Status != "queued" {
		t.Errorf("expected status queued, got %s", submitRes.Status)
	}

	// Poll until goroutine finishes
	var pollRes images.GenerateResult
	for i := 0; i < 20; i++ {
		time.Sleep(50 * time.Millisecond)
		pollRes, err = adapter.Poll(context.Background(), submitRes.ProviderJobID)
		if err == nil && (pollRes.Status == "succeeded" || pollRes.Status == "failed") {
			break
		}
	}

	if pollRes.Status != "succeeded" {
		t.Fatalf("expected poll status succeeded, got %s (err: %s)", pollRes.Status, pollRes.Error)
	}
	if string(pollRes.ImageBytes) != string(fakeImageBytes) {
		t.Errorf("expected decoded image bytes to match %q, got %q", fakeImageBytes, pollRes.ImageBytes)
	}
}

func TestGPTi2Adapter_InsufficientBalance402(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusPaymentRequired)
		_, _ = w.Write([]byte(`{"error":{"message":"Số dư không đủ","code":"insufficient_balance"}}`))
	}))
	defer server.Close()

	adapter := provider.NewGPTi2Adapter(provider.Config{
		APIKey:  "sk-valid-key",
		BaseURL: server.URL,
		Timeout: 5 * time.Second,
	})

	submitRes, err := adapter.Submit(context.Background(), images.GenerateRequest{
		Prompt:         "Test balance",
		IdempotencyKey: "test-idemp-402",
	})
	if err != nil {
		t.Fatalf("expected submit to return queued, got %v", err)
	}

	var pollRes images.GenerateResult
	for i := 0; i < 20; i++ {
		time.Sleep(50 * time.Millisecond)
		pollRes, err = adapter.Poll(context.Background(), submitRes.ProviderJobID)
		if err == nil && pollRes.Status == "failed" {
			break
		}
	}

	if pollRes.Status != "failed" {
		t.Fatalf("expected status failed, got %s", pollRes.Status)
	}
}

func TestGPTi2Adapter_ExecuteClassifiedErrors(t *testing.T) {
	tests := []struct {
		name          string
		statusCode    int
		headers       map[string]string
		responseBody  string
		expectedCode  string
		expectedRetry bool
	}{
		{
			name:         "401 invalid api key",
			statusCode:   http.StatusUnauthorized,
			responseBody: `{"error":{"message":"Invalid key provided","code":"invalid_api_key"}}`,
			expectedCode: "invalid_api_key",
		},
		{
			name:         "402 insufficient balance with breakdown",
			statusCode:   http.StatusPaymentRequired,
			responseBody: `{"error":{"message":"Số dư không đủ","code":"insufficient_balance"},"price_vnd":82,"price_breakdown":{"images_vnd":50,"long_prompt_vnd":32},"balance_vnd":10}`,
			expectedCode: "insufficient_balance",
		},
		{
			name:          "429 rate limit with retry after",
			statusCode:    http.StatusTooManyRequests,
			headers:       map[string]string{"Retry-After": "15"},
			responseBody:  `{"error":{"message":"Rate limit reached","code":"rate_limit_exceeded"}}`,
			expectedCode:  "rate_limit_exceeded",
			expectedRetry: true,
		},
		{
			name:          "503 server draining",
			statusCode:    http.StatusServiceUnavailable,
			responseBody:  `{"error":{"message":"Server is draining, restart in progress","code":"server_draining"}}`,
			expectedCode:  "server_draining",
			expectedRetry: true,
		},
		{
			name:         "400 invalid size",
			statusCode:   http.StatusBadRequest,
			responseBody: `{"error":{"message":"Size 999x999 not supported","code":"invalid_size"}}`,
			expectedCode: "invalid_size",
		},
		{
			name:         "400 image truncated",
			statusCode:   http.StatusBadRequest,
			responseBody: `{"error":{"message":"Image payload truncated","code":"image_truncated","image_index":2}}`,
			expectedCode: "image_truncated",
		},
		{
			name:         "524 cloudflare timeout",
			statusCode:   524,
			responseBody: `Cloudflare 524 A timeout occurred`,
			expectedCode: "provider_timeout",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				for k, v := range tc.headers {
					w.Header().Set(k, v)
				}
				w.WriteHeader(tc.statusCode)
				_, _ = w.Write([]byte(tc.responseBody))
			}))
			defer server.Close()

			adapter := provider.NewGPTi2Adapter(provider.Config{
				APIKey:  "sk-test-classified",
				BaseURL: server.URL,
				Timeout: 2 * time.Second,
			})

			// Test with English prompt
			_, err := adapter.Execute(context.Background(), images.GenerateRequest{
				Prompt: "A modern infographic showing renewable solar energy",
			}, "test-key-en")

			if err == nil {
				t.Fatalf("expected error, got nil")
			}
			var cErr *images.ClassifiedError
			if !errors.As(err, &cErr) {
				t.Fatalf("expected *images.ClassifiedError, got %T: %v", err, err)
			}
			if cErr.Code != tc.expectedCode {
				t.Errorf("expected code %q, got %q", tc.expectedCode, cErr.Code)
			}
			if cErr.Retryable != tc.expectedRetry {
				t.Errorf("expected retryable %v, got %v", tc.expectedRetry, cErr.Retryable)
			}

			// Test with Vietnamese prompt
			_, vnErr := adapter.Execute(context.Background(), images.GenerateRequest{
				Prompt: "Quy trình sản xuất cà phê từ nông trại tới bàn ăn",
			}, "test-key-vn")
			if vnErr == nil {
				t.Fatalf("expected error for VN prompt, got nil")
			}
			var cVnErr *images.ClassifiedError
			if !errors.As(vnErr, &cVnErr) {
				t.Fatalf("expected *images.ClassifiedError, got %T: %v", vnErr, vnErr)
			}
			if cVnErr.Code != tc.expectedCode {
				t.Errorf("expected VN code %q, got %q", tc.expectedCode, cVnErr.Code)
			}
		})
	}
}

func TestGPTi2Adapter_PromptLanguageSynchronization(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusPaymentRequired)
		_, _ = w.Write([]byte(`{"error":{"message":"Số dư không đủ","code":"insufficient_balance"}}`))
	}))
	defer server.Close()

	adapter := provider.NewGPTi2Adapter(provider.Config{
		APIKey:  "sk-test-sync",
		BaseURL: server.URL,
		Timeout: 2 * time.Second,
	})

	// 1. English prompt -> error message should be English
	_, enErr := adapter.Execute(context.Background(), images.GenerateRequest{
		Prompt: "A high-tech flowchart of renewable wind turbine systems",
	}, "k-en")
	var cEnErr *images.ClassifiedError
	if !errors.As(enErr, &cEnErr) {
		t.Fatalf("expected ClassifiedError, got %v", enErr)
	}
	if !strings.Contains(cEnErr.Message, "Insufficient GPTi2 account balance") {
		t.Errorf("expected English error message, got: %s", cEnErr.Message)
	}

	// 2. Vietnamese prompt -> error message should be Vietnamese
	_, vnErr := adapter.Execute(context.Background(), images.GenerateRequest{
		Prompt: "Quy trình tái chế rác thải sinh hoạt thành phân bón",
	}, "k-vn")
	var cVnErr *images.ClassifiedError
	if !errors.As(vnErr, &cVnErr) {
		t.Fatalf("expected ClassifiedError, got %v", vnErr)
	}
	if !strings.Contains(cVnErr.Message, "Số dư tài khoản GPTi2 không đủ") {
		t.Errorf("expected Vietnamese error message, got: %s", cVnErr.Message)
	}

	// 3. Content filter rejection with Vietnamese prompt -> clean Vietnamese message, no raw English
	filterServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"message":"Your prompt was rejected by the content filter, which did not report a category. Common causes: violent or sexual wording, real people, or copyrighted characters. Rephrase and try again.","code":"content_policy_violation"}}`))
	}))
	defer filterServer.Close()

	filterAdapter := provider.NewGPTi2Adapter(provider.Config{
		APIKey:  "sk-test-filter",
		BaseURL: filterServer.URL,
		Timeout: 2 * time.Second,
	})

	_, filterErr := filterAdapter.Execute(context.Background(), images.GenerateRequest{
		Prompt: "Vẽ một bức tranh nghệ thuật dân gian",
	}, "k-filter")
	var cFilterErr *images.ClassifiedError
	if !errors.As(filterErr, &cFilterErr) {
		t.Fatalf("expected ClassifiedError, got %v", filterErr)
	}
	if cFilterErr.Code != "content_policy_violation" {
		t.Errorf("expected content_policy_violation code, got: %s", cFilterErr.Code)
	}
	if strings.Contains(cFilterErr.Message, "Your prompt was rejected") {
		t.Errorf("expected translated Vietnamese message, but got raw English: %s", cFilterErr.Message)
	}
	if !strings.Contains(cFilterErr.Message, "bộ lọc an toàn nội dung từ chối") {
		t.Errorf("expected translated Vietnamese message, got: %s", cFilterErr.Message)
	}
}

func TestGPTi2Adapter_CustomSizeAndQuality(t *testing.T) {
	var capturedBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost && r.URL.Path == "/images/jobs" {
			body, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(body, &capturedBody)
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"id":"job_custom_1","status":"queued"}`))
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/images/jobs/job_custom_1" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"id":"job_custom_1","status":"succeeded","data":[{"b64_json":"iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="}]}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	adapter := provider.NewGPTi2Adapter(provider.Config{
		BaseURL: server.URL,
		APIKey:  "sk-test-custom-size-quality",
		Model:   "gpt-image-2",
		Size:    "1024x1024",
		Quality: "low",
	})

	// Submit with custom size (2560x1440 - 16:9 2K) and quality (medium)
	res, err := adapter.Execute(context.Background(), images.GenerateRequest{
		Prompt:         "Infographic về năng lượng mặt trời",
		IdempotencyKey: "key-custom-dim",
		Size:           "2560x1440",
		Quality:        "medium",
	}, "test-job-key")

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(res.ImageBytes) == 0 {
		t.Errorf("expected image bytes, got none")
	}
	if capturedBody["size"] != "2560x1440" {
		t.Errorf("expected size '2560x1440', got: %v", capturedBody["size"])
	}
	if capturedBody["quality"] != "medium" {
		t.Errorf("expected quality 'medium', got: %v", capturedBody["quality"])
	}
}

func TestCompiledImagePromptIsSentWithoutLegacyWrapping(t *testing.T) {
	const compiled = "IMAGE SPECIFICATIONS\nLanguage: vi\nTEXT LABELS\n120 hộ gia đình"
	for _, name := range []string{"gpti2", "openai"} {
		t.Run(name, func(t *testing.T) {
			sent := make(chan string, 1)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var payload struct{ Prompt string }
				if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
					t.Error(err)
				}
				sent <- payload.Prompt
				w.WriteHeader(http.StatusBadRequest)
			}))
			defer server.Close()
			cfg := provider.Config{APIKey: "fixture-key", BaseURL: server.URL, Model: "gpt-image-2", Timeout: 5 * time.Second}
			req := images.GenerateRequest{Prompt: compiled, Styled: true, Compiled: true}
			if name == "gpti2" {
				_, _ = provider.NewGPTi2Adapter(cfg).Execute(context.Background(), req, "fixture")
			} else {
				_, _ = provider.NewOpenAIAdapter(cfg).Submit(context.Background(), req)
			}
			select {
			case got := <-sent:
				if got != compiled {
					t.Fatalf("provider changed prepared prompt: %q", got)
				}
			default:
				t.Fatal("no generation payload")
			}
		})
	}
}
