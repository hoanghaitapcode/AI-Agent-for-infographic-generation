package images

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestWorkerConfigDefaults(t *testing.T) {
	want := WorkerConfig{
		Concurrency: 1, PollInterval: 500 * time.Millisecond, ReconcileInterval: 30 * time.Second,
		LeaseDuration: 180 * time.Second, RenewInterval: 15 * time.Second,
		ExecTimeout: 210 * time.Second, RetryWindow: 300 * time.Second,
	}
	for _, cfg := range []WorkerConfig{
		DefaultWorkerConfig(),
		NewJobWorker(nil, nil, nil, nil, nil, WorkerConfig{}).cfg,
	} {
		if !strings.HasPrefix(cfg.WorkerID, "worker-") || len(cfg.WorkerID) != len("worker-")+16 {
			t.Errorf("unexpected generated worker ID %q", cfg.WorkerID)
		}
		want.WorkerID = cfg.WorkerID
		if cfg != want {
			t.Errorf("got %+v, want %+v", cfg, want)
		}
	}
}

func TestWorkerConfigOverrides(t *testing.T) {
	custom := WorkerConfig{
		WorkerID: "existing", Concurrency: 4, PollInterval: time.Second, ReconcileInterval: time.Minute,
		LeaseDuration: time.Minute, RenewInterval: 5 * time.Second,
		ExecTimeout: 4 * time.Minute, RetryWindow: 6 * time.Minute,
	}
	if got := NewJobWorker(nil, nil, nil, nil, nil, custom).cfg; got != custom {
		t.Errorf("overrode caller settings: got %+v, want %+v", got, custom)
	}
	mixed := WorkerConfig{WorkerID: custom.WorkerID, Concurrency: -1, PollInterval: custom.PollInterval, LeaseDuration: -time.Second}
	want := DefaultWorkerConfig()
	want.WorkerID, want.PollInterval = custom.WorkerID, custom.PollInterval
	if got := NewJobWorker(nil, nil, nil, nil, nil, mixed).cfg; got != want {
		t.Errorf("unexpected defaults: got %+v, want %+v", got, want)
	}
}

type flakyEditCheckpoint struct {
	*MemoryRepository
	attempts int
}

func (r *flakyEditCheckpoint) SaveEditID(ctx context.Context, id, token, providerID string) error {
	r.attempts++
	if r.attempts < 3 {
		return errors.New("temporary checkpoint error")
	}
	return r.MemoryRepository.SaveEditID(ctx, id, token, providerID)
}

type interruptedEditor struct{ calls int }

func (*interruptedEditor) Execute(context.Context, GenerateRequest, string) (ImageResult, error) {
	return ImageResult{}, errors.New("unexpected generation")
}

func (e *interruptedEditor) Edit(_ context.Context, req GenerateRequest, _ string, _ []byte, _ string) (ImageResult, error) {
	e.calls++
	if req.SaveEditID != nil {
		if err := req.SaveEditID("original"); err != nil {
			return ImageResult{}, err
		}
	}
	return ImageResult{}, &ClassifiedError{Code: "provider_outcome_unknown"}
}

func TestEditCheckpointRetryAndResumeDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := t.Context()
		repo := &flakyEditCheckpoint{MemoryRepository: NewMemoryRepository()}
		store := NewFileStore(t.TempDir(), "/assets/")
		svc := NewService(store, nil, repo)
		var source bytes.Buffer
		if err := png.Encode(&source, image.NewRGBA(image.Rect(0, 0, 10, 10))); err != nil {
			t.Fatal(err)
		}
		asset, _, err := svc.UploadAsset(ctx, "", "project", source.Bytes(), "image/png", nil)
		if err != nil {
			t.Fatal(err)
		}
		job := &Job{
			ID: "edit", ProjectID: "project", Prompt: "Recolor",
			Kind: "edit_image", Status: "queued", ExecutionPhase: "reserved",
		}
		job.SourceAssetID = asset.ID
		if err := repo.CreateJob(ctx, job); err != nil {
			t.Fatal(err)
		}
		editor := &interruptedEditor{}
		worker := NewJobWorker(svc, repo, editor, store, nil, WorkerConfig{})
		run := func() *Job {
			t.Helper()
			if ok, err := worker.ProcessOne(ctx); err != nil || !ok {
				t.Fatalf("process edit: processed=%v err=%v", ok, err)
			}
			saved, err := repo.GetJobByID(ctx, job.ID)
			if err != nil {
				t.Fatal(err)
			}
			return saved
		}
		saved := run()
		if repo.attempts != 3 || editor.calls != 1 || saved.ProviderJobID != "original" || saved.ExecutionPhase != "edit_polling" || saved.DispatchedAt == nil {
			t.Fatalf("saves=%d calls=%d provider=%q phase=%q", repo.attempts, editor.calls, saved.ProviderJobID, saved.ExecutionPhase)
		}

		// Advance the virtual clock to the exact cutoff, including the time spent retrying.
		time.Sleep(time.Until(saved.DispatchedAt.Add(24 * time.Hour)))
		expired := run()
		if editor.calls != 1 || expired.Status != "failed" || expired.ErrorCode == nil || *expired.ErrorCode != "provider_outcome_unknown" {
			t.Fatalf("expired edit: calls=%d status=%s error=%v", editor.calls, expired.Status, expired.ErrorCode)
		}
	})
}
