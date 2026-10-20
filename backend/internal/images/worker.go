package images

import (
	"context"
	"log"
	"time"
)

// WorkerConfig cấu hình background worker.
type WorkerConfig struct {
	TickInterval time.Duration // mặc định 5 phút
	StaleTimeout time.Duration // mặc định 10 phút
}

func DefaultWorkerConfig() WorkerConfig {
	return WorkerConfig{
		TickInterval: 5 * time.Minute,
		StaleTimeout: 10 * time.Minute,
	}
}

// StartWorker chạy background goroutine xử lý:
// 1. Timeout stuck jobs (queued/running quá StaleTimeout)
// 2. Re-submit queued jobs chưa có provider_job_id
//
// Gọi cancel() của ctx để dừng worker.
func (s *Service) StartWorker(ctx context.Context, cfg WorkerConfig) {
	if cfg.TickInterval == 0 {
		cfg = DefaultWorkerConfig()
	}

	go func() {
		ticker := time.NewTicker(cfg.TickInterval)
		defer ticker.Stop()

		log.Printf("[ImageWorker] Started: tick=%v staleTimeout=%v", cfg.TickInterval, cfg.StaleTimeout)

		for {
			select {
			case <-ctx.Done():
				log.Printf("[ImageWorker] Stopped")
				return
			case <-ticker.C:
				s.workerTick(ctx, cfg)
			}
		}
	}()
}

func (s *Service) workerTick(ctx context.Context, cfg WorkerConfig) {
	// 1. Timeout stuck jobs
	s.timeoutStaleJobs(ctx, cfg.StaleTimeout)

	// 2. Retry queued jobs without provider_job_id (optional, defensive)
	s.retryOrphanedJobs(ctx)
}

func (s *Service) timeoutStaleJobs(ctx context.Context, staleTimeout time.Duration) {
	recoverer, ok := s.repo.(interface {
		RecoverStaleJobs(context.Context, time.Time) (int64, error)
	})
	if !ok {
		return
	}
	count, err := recoverer.RecoverStaleJobs(ctx, time.Now().Add(-staleTimeout))
	if err != nil {
		log.Printf("[ImageWorker] timeoutStaleJobs error: %v", err)
		return
	}
	if count > 0 {
		log.Printf("[ImageWorker] Timed out %d stale jobs", count)
	}
}

func (s *Service) retryOrphanedJobs(ctx context.Context) {
	// Interface check — chỉ DBRepository có GetNextQueuedJob
	type queuePoller interface {
		GetNextQueuedJob(context.Context) (*Job, error)
	}
	poller, ok := s.repo.(queuePoller)
	if !ok {
		return
	}

	// Xử lý tối đa 5 job/tick để tránh block quá lâu
	for i := 0; i < 5; i++ {
		job, err := poller.GetNextQueuedJob(ctx)
		if err != nil || job == nil {
			return
		}

		// Chỉ retry nếu job chưa có provider_job_id (submit bị fail trước đó)
		if job.ProviderJobID != "" {
			continue
		}

		log.Printf("[ImageWorker] Retrying orphaned job %s", job.ID)
		submitRes, err := s.adapter.Submit(ctx, GenerateRequest{
			Prompt:         job.Prompt,
			IdempotencyKey: job.IdempotencyKey,
		})
		if err != nil {
			job.Status = "failed"
			job.ErrorMessage = "retry failed: " + err.Error()
			job.UpdatedAt = time.Now()
			_ = s.repo.SaveJob(ctx, job)
			continue
		}
		job.ProviderJobID = submitRes.ProviderJobID
		job.Status = "running"
		job.UpdatedAt = time.Now()
		_ = s.repo.SaveJob(ctx, job)
	}
}
