package httpserver

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"infocraft.local/api/internal/images"
	"infocraft.local/api/internal/platform/config"
)

func TestPersonalGPTi2DownloadsSafeJobResultWithoutReposting(t *testing.T) {
	var img bytes.Buffer
	if err := png.Encode(&img, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"same-origin", "foreign-origin", "redirect"} {
		t.Run(mode, func(t *testing.T) {
			var posts, polls, downloads, foreign atomic.Int32
			target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { foreign.Add(1) }))
			defer target.Close()
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/v1/images/jobs":
					posts.Add(1)
					if r.Method != http.MethodPost || r.Header.Get("Authorization") != "Bearer fake-personal-key" {
						t.Error("incorrect submission")
					}
					w.WriteHeader(http.StatusAccepted)
					_, _ = w.Write([]byte(`{"id":"job_test","status":"queued"}`))
				case "/v1/images/jobs/job_test":
					polls.Add(1)
					asset := "/result"
					if mode == "foreign-origin" {
						asset = target.URL + "/result"
					}
					_, _ = w.Write([]byte(`{"id":"job_test","status":"succeeded","data":[{"url":"` + asset + `"}]}`))
				case "/result":
					downloads.Add(1)
					if r.Method != http.MethodGet || r.Header.Get("Authorization") != "" {
						t.Error("credential leaked to result URL")
					}
					if mode == "redirect" {
						http.Redirect(w, r, target.URL, http.StatusFound)
						return
					}
					_, _ = w.Write(img.Bytes())
				default:
					t.Error("unexpected request")
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()
			execute := privateGPTi2Executor(config.RuntimeConfig{GPTI2BaseURL: srv.URL + "/v1"})
			result, err := execute(context.Background(), "fake-personal-key", images.GenerateRequest{Prompt: "test"}, "request-1")
			if mode == "same-origin" {
				if err != nil || !bytes.Equal(result.ImageBytes, img.Bytes()) {
					t.Fatalf("result not recovered: %v", err)
				}
			} else {
				var classified *images.ClassifiedError
				if !errors.As(err, &classified) || classified.Code != "invalid_image_data" {
					t.Fatalf("unsafe result URL accepted: %v", err)
				}
			}
			if posts.Load() != 1 || polls.Load() != 1 || foreign.Load() != 0 || (mode == "foreign-origin" && downloads.Load() != 0) {
				t.Fatal("unexpected request count or unsafe download")
			}
		})
	}
}

func TestPersonalGPTi2AmbiguousOutcomeDoesNotFallback(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/v1/images/jobs" || r.Header.Get("Authorization") != "Bearer fake-personal-key" {
			t.Error("wrong operation or credential")
		}
		w.WriteHeader(http.StatusGatewayTimeout)
		_, _ = w.Write([]byte(`{"error":{"message":"fake-personal-key: use jobs endpoint"}}`))
	}))
	defer srv.Close()

	execute := privateGPTi2Executor(config.RuntimeConfig{GPTI2BaseURL: srv.URL + "/v1"})
	_, err := execute(context.Background(), "fake-personal-key", images.GenerateRequest{Prompt: "test brief"}, "request-1")
	var classified *images.ClassifiedError
	if !errors.As(err, &classified) || classified.Code != "provider_outcome_unknown" || strings.Contains(err.Error(), "fake-personal-key") {
		t.Fatalf("unexpected classification: %v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("requests=%d", calls.Load())
	}
}
