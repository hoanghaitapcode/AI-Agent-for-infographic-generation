package images

import (
	"strings"
	"testing"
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
