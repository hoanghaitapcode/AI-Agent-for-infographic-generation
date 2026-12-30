package images

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"
)

type WorkerConfig struct {
	WorkerID          string
	Concurrency       int
	PollInterval      time.Duration
	ReconcileInterval time.Duration
	LeaseDuration     time.Duration // default 180s
	RenewInterval     time.Duration // default 15s
	ExecTimeout       time.Duration // default 210s — phải lớn hơn provider client timeout (180s)
	RetryWindow       time.Duration // default 300s
}

const defaultReconcileInterval = 30 * time.Second

// These execution phases are persisted in jobs and used to claim work.
const (
	phaseReserved    = "reserved"
	phaseDispatching = "dispatching"
	phaseEditPolling = "edit_polling"
	phaseFinalizing  = "finalizing"
)

const (
	editResumeMaxAge          = 24 * time.Hour
	editCheckpointTimeout     = 8 * time.Second
	editCheckpointMaxAttempts = 3
	editCheckpointRetryDelay  = 250 * time.Millisecond
	editLeaseReleaseTimeout   = 3 * time.Second
	editResumeLeaseDuration   = 10 * time.Second
)

// JobWorker quản lý vòng đời thực thi job sinh ảnh nền (durable background execution).
type JobWorker struct {
	service   *Service
	repo      Repository
	executor  Executor
	store     AssetStore
	staging   StagingStore
	cfg       WorkerConfig
	validator *ImageValidator
	trigger   chan struct{}
	mu        sync.Mutex
	running   bool
	stopCh    chan struct{}
	wg        sync.WaitGroup
}

func DefaultWorkerConfig() WorkerConfig {
	return WorkerConfig{}.withDefaults()
}

func (cfg WorkerConfig) withDefaults() WorkerConfig {
	if cfg.Concurrency <= 0 {
		cfg.Concurrency = 1
	}
	if cfg.LeaseDuration <= 0 {
		cfg.LeaseDuration = 180 * time.Second
	}
	if cfg.RenewInterval <= 0 {
		cfg.RenewInterval = 15 * time.Second
	}
	if cfg.ExecTimeout <= 0 {
		cfg.ExecTimeout = 210 * time.Second
	}
	if cfg.RetryWindow <= 0 {
		cfg.RetryWindow = 300 * time.Second
	}
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = 500 * time.Millisecond
	}
	if cfg.ReconcileInterval <= 0 {
		cfg.ReconcileInterval = defaultReconcileInterval
	}
	if cfg.WorkerID == "" {
		idBytes := make([]byte, 8)
		_, _ = rand.Read(idBytes)
		cfg.WorkerID = "worker-" + hex.EncodeToString(idBytes)
	}
	return cfg
}

func NewJobWorker(service *Service, repo Repository, executor Executor, store AssetStore, staging StagingStore, cfg WorkerConfig) *JobWorker {
	w := &JobWorker{
		service:   service,
		repo:      repo,
		executor:  executor,
		store:     store,
		staging:   staging,
		cfg:       cfg.withDefaults(),
		validator: NewImageValidator(DefaultLimits()),
		trigger:   make(chan struct{}, 100),
		stopCh:    make(chan struct{}),
	}
	if service != nil {
		service.SetWorker(w)
	}
	return w
}

// Notify đánh thức worker ngay lập tức khi có job mới được đưa vào hàng đợi.
func (w *JobWorker) Notify() {
	select {
	case w.trigger <- struct{}{}:
	default:
	}
}

// ProcessOne xử lý một job khả dụng (dùng cho tests hoặc step-by-step runner).
func (w *JobWorker) ProcessOne(ctx context.Context) (bool, error) {
	job, err := w.repo.ClaimJob(ctx, w.cfg.WorkerID, w.cfg.LeaseDuration)
	if err != nil {
		return false, err
	}
	if job == nil {
		return false, nil
	}

	return true, w.processClaimedJob(ctx, job)
}

func (w *JobWorker) processClaimedJob(ctx context.Context, job *Job) error {
	leaseToken := w.cfg.WorkerID
	if job.LeaseToken != nil && *job.LeaseToken != "" {
		leaseToken = *job.LeaseToken
	}

	// 1. Khởi chạy heartbeat gia hạn lease (180s lease, renew mỗi 15s)
	heartbeatCtx, cancelHeartbeat := context.WithCancel(ctx)
	defer cancelHeartbeat()

	go func() {
		ticker := time.NewTicker(w.cfg.RenewInterval)
		defer ticker.Stop()
		for {
			select {
			case <-heartbeatCtx.Done():
				return
			case <-ticker.C:
				renewed, err := w.repo.RenewJobLease(heartbeatCtx, job.ID, leaseToken, w.cfg.LeaseDuration)
				if err != nil || !renewed {
					slog.Warn("Job lease renewal stopped or failed", "jobId", job.ID, "leaseToken", leaseToken, "err", err)
					return
				}
			}
		}
	}()

	// 2. State machine
	resuming := job.ExecutionPhase == phaseEditPolling
	if resuming || job.ExecutionPhase == phaseReserved {
		if resuming && (job.Kind != JobKindEdit || job.ProviderJobID == "" || job.DispatchedAt == nil || time.Since(*job.DispatchedAt) >= editResumeMaxAge) {
			_, err := w.repo.FinalizeJobFailure(ctx, job.ID, leaseToken, "provider_outcome_unknown", "Cannot recover the original GPTi2 edit.")
			return err
		}
		req, err := prepareImageRequest(ctx, w.service, job)
		if err == nil && job.paid != nil {
			err = w.preparePaidDispatch(ctx, job, &req)
		}
		if err != nil {
			var failure *ClassifiedError
			if !errors.As(err, &failure) {
				return err
			}
			_, finishErr := w.repo.FinalizeJobFailure(ctx, job.ID, leaseToken, failure.Code, failure.Message)
			return finishErr
		}
		checkpointed := resuming
		if resuming {
			req.ResumeEditID = job.ProviderJobID
		} else {
			// CAS transition: reserved -> dispatching trước khi gọi provider
			claimed, err := w.repo.TransitionJobToDispatching(ctx, job.ID, leaseToken)
			if err != nil {
				return fmt.Errorf("failed to transition to dispatching: %w", err)
			}
			if !claimed {
				return errors.New("lease token fencing rejected transition to dispatching")
			}
		}
		if job.Kind == JobKindEdit && !resuming {
			req.SaveEditID = func(id string) error {
				// Keep the receipt even when shutdown cancels the worker mid-response.
				saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), editCheckpointTimeout)
				defer cancel()
				var err error
				for attempt := 0; attempt < editCheckpointMaxAttempts; attempt++ {
					err = w.repo.SaveEditID(saveCtx, job.ID, leaseToken, id)
					if err == nil {
						checkpointed = true
						return nil
					}
					select {
					case <-saveCtx.Done():
						return err
					case <-time.After(editCheckpointRetryDelay):
					}
				}
				return err
			}
		}

		// Gọi Executor với deadline độc lập (210s, bọc ngoài provider timeout 180s)
		execCtx, cancelExec := context.WithTimeout(ctx, w.cfg.ExecTimeout)
		defer cancelExec()

		private := job.isBYOK()
		execRes, execErr := w.executePreparedJob(execCtx, job, req)
		fail := func(code, message string) error {
			if job.paid != nil {
				if repo, ok := w.repo.(*DBRepository); ok {
					_, err := repo.finalizeFailure(ctx, job.ID, leaseToken, code, "Paid image execution failed.", &execRes)
					return err
				}
			}
			_, err := w.repo.FinalizeJobFailure(ctx, job.ID, leaseToken, code, message)
			return err
		}

		if execErr != nil {
			// A saved provider ID is recoverable after this lease expires. The
			// next worker enters edit_polling and may only GET the original job.
			var failure *ClassifiedError
			if checkpointed && (execCtx.Err() != nil || (errors.As(execErr, &failure) &&
				(failure.Code == "provider_outcome_unknown" || failure.Code == "source_image_unavailable"))) {
				cancelHeartbeat()
				// Let a fresh worker resume soon, even on graceful shutdown.
				releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), editLeaseReleaseTimeout)
				defer cancel()
				_, _ = w.repo.RenewJobLease(releaseCtx, job.ID, leaseToken, editResumeLeaseDuration)
				return nil
			}
			if private {
				// Execution-time failures are sanitized before storage.
				// Finalize as terminal; ambiguous outcomes are not enqueued again.
				var e *ClassifiedError
				code := "provider_outcome_unknown"
				if errors.As(execErr, &e) && e != nil {
					code = e.Code
				}
				safe := safeBYOKFailure(code)
				slog.Warn("Personal image job failed", "jobId", job.ID, "errorCode", safe.Code)
				_, finishErr := w.repo.FinalizeJobFailure(ctx, job.ID, leaseToken, safe.Code, safe.Message)
				return finishErr
			}
			var cErr *ClassifiedError
			code := "provider_error"
			if errors.As(execErr, &cErr) {
				code = cErr.Code
			} else if errors.Is(execErr, context.DeadlineExceeded) || errors.Is(execCtx.Err(), context.DeadlineExceeded) {
				code = "provider_timeout"
			}
			return fail(code, execErr.Error())
		}

		// Validate bytes trước khi stage
		valRes, valErr := w.validator.ValidateImage(ctx, execRes.ImageBytes)
		if valErr != nil {
			if private {
				slog.Warn("Personal image result validation failed", "jobId", job.ID, "errorCode", "invalid_image_data", "validation", valErr.Error())
			}
			return fail("invalid_image_data", "Provider output validation failed: "+valErr.Error())
		}

		// Ghi durable staging
		receipt, stageErr := w.staging.Stage(ctx, job.ID, leaseToken, execRes.ImageBytes, valRes.MIME)
		if stageErr != nil {
			if private {
				slog.Warn("Personal image staging failed", "jobId", job.ID, "errorCode", "staging_failed")
			}
			if err := fail("staging_failed", "Failed to stage result: "+stageErr.Error()); err != nil {
				return err
			}
			return stageErr
		}

		// Checkpoint staging receipt vào DB (chuyển sang 'finalizing')
		receiptStr := receipt.String()
		var staged bool
		var stageDBErr error
		if job.paid != nil {
			staged, stageDBErr = w.repo.(*DBRepository).stagePaidJobResult(ctx, job.ID, leaseToken, receiptStr, execRes)
		} else {
			staged, stageDBErr = w.repo.StageJobResult(ctx, job.ID, leaseToken, receiptStr, execRes.ProviderJobID)
		}
		if stageDBErr != nil || !staged {
			slog.Warn("Failed to checkpoint staging receipt in DB", "jobId", job.ID, "err", stageDBErr)
			return stageDBErr
		}

		job.ExecutionPhase = phaseFinalizing
		job.StagedResultRef = &receiptStr
	}

	// 3. Finalizing: có durable receipt -> xuất bản asset và commit succeeded
	if job.ExecutionPhase == phaseFinalizing && job.StagedResultRef != nil && *job.StagedResultRef != "" {
		receipt, parseErr := ParseStagingReceipt(*job.StagedResultRef)
		if parseErr != nil {
			_, _ = w.repo.FinalizeJobFailure(ctx, job.ID, leaseToken, "invalid_staging_receipt", parseErr.Error())
			return nil
		}

		// Kiểm tra window retry (300s)
		if receipt.CreatedAt.Add(w.cfg.RetryWindow).Before(time.Now().UTC()) {
			// Quá thời gian retry window mà chưa commit thành công -> terminal failed
			_, _ = w.repo.FinalizeJobFailure(ctx, job.ID, leaseToken, "result_persistence_failed", "Failed to finalize job within retry window")
			return nil
		}

		imageBytes, loadErr := w.staging.Load(ctx, receipt)
		if loadErr != nil {
			if errors.Is(loadErr, ErrStagingCorrupt) {
				_, _ = w.repo.FinalizeJobFailure(ctx, job.ID, leaseToken, "invalid_image_data", loadErr.Error())
			} else {
				_, _ = w.repo.FinalizeJobFailure(ctx, job.ID, leaseToken, "staged_data_lost", loadErr.Error())
			}
			return nil
		}

		// Publish asset bằng cơ chế R02
		prompt := job.Prompt
		asset, _, uploadErr := w.service.UploadAssetWithSource(ctx, "", job.ProjectID, imageBytes, receipt.MIMEType, &prompt, "generated")
		if uploadErr != nil {
			slog.Error("Failed to upload/publish asset from staged bytes", "jobId", job.ID, "err", uploadErr)
			return uploadErr
		}

		// CAS job thành succeeded
		finalized, finErr := w.repo.FinalizeJobSuccess(ctx, job.ID, leaseToken, asset.ID)
		if finErr != nil || !finalized {
			slog.Error("Failed to finalize job status to succeeded in DB", "jobId", job.ID, "err", finErr)
			return finErr
		}

		// Dọn dẹp staging sau khi đã commit thành công vào DB
		_ = w.staging.Delete(ctx, receipt)
	}

	return nil
}

func (w *JobWorker) executeJob(ctx context.Context, job *Job) (ImageResult, error) {
	req, err := prepareImageRequest(ctx, w.service, job)
	if err != nil {
		return ImageResult{}, err
	}
	return w.executePreparedJob(ctx, job, req)
}

func editPrompt(prompt string, region *EditRegion) string {
	prompt += "\n\nBlend changes naturally into the original image. Match scale, perspective, lighting, shadows and texture unless explicitly changed. Preserve unrelated text and layout."
	if region != nil {
		prompt += " Only selected pixels will be kept. Complete transitions inside each selection. Continue contours exactly where they cross the boundary, with no cut lines or halos. For body parts, match the existing pose, joint position and width, continuing skin or fur seamlessly."
	}
	if region != nil && region.Composition != nil {
		prompt += " Preserve each reference subject's distinctive features while adapting its angle and lighting to the base image. Omit reference backgrounds unless requested."
	}
	return prompt
}

func (w *JobWorker) executePreparedJob(ctx context.Context, job *Job, req GenerateRequest) (ImageResult, error) {
	if job.paid != nil && req.OnAccepted == nil {
		return ImageResult{}, safeBYOKFailure("provider_unavailable")
	}
	private := job.isBYOK()
	// A mock job surviving a configuration switch cannot become a real
	// provider call without a new request and explicit approval.
	if !private && job.ProviderMode == "mock" && w.service != nil && w.service.ProviderMode() == "real" && w.service.wallet.Enabled() {
		return ImageResult{}, safeBYOKFailure("provider_unavailable")
	}
	if job.Kind != JobKindEdit {
		if private {
			if w.service == nil {
				return ImageResult{}, safeBYOKFailure("provider_unavailable")
			}
			return w.service.executeBYOK(ctx, job, req, nil, "")
		}
		if w.executor == nil {
			return ImageResult{}, safeBYOKFailure("provider_unavailable")
		}
		return w.executor.Execute(ctx, req, job.ProviderRequestKey)
	}
	editor, ok := w.executor.(EditExecutor)
	if job.ProviderMode == "local" {
		return ImageResult{}, safeBYOKFailure("invalid_request")
	}
	if w.service == nil || (!private && !ok) {
		return ImageResult{}, &ClassifiedError{Code: "provider_unavailable", Message: "Image editing is currently unavailable."}
	}
	asset, data, err := w.loadEditAsset(ctx, job.SourceAssetID)
	if err != nil || asset.ProjectID != job.ProjectID {
		return ImageResult{}, &ClassifiedError{Code: "source_image_unavailable", Message: "The source image could not be loaded."}
	}
	if len(data) > maxEditSourceBytes {
		return ImageResult{}, &ClassifiedError{Code: "invalid_source_image", Message: "The source image exceeds 8 MiB."}
	}
	validated, err := w.validator.ValidateImage(ctx, data)
	if err != nil {
		return ImageResult{}, &ClassifiedError{Code: "invalid_source_image", Message: "The source image is invalid."}
	}
	send := func(request GenerateRequest, data []byte, mime string) (ImageResult, error) {
		if job.paid == nil {
			request.Prompt = editPrompt(request.Prompt, job.Region)
		}
		if private {
			return w.service.executeBYOK(ctx, job, request, data, mime)
		}
		return editor.Edit(ctx, request, job.ProviderRequestKey, data, mime)
	}
	if job.Region == nil {
		return send(req, validated.Bytes, validated.MIME)
	}
	return w.editRegion(ctx, job, req, validated, send)
}

func (w *JobWorker) reconcileJobs(ctx context.Context) {
	reconcileCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	count, err := w.repo.ReconcileJobs(reconcileCtx)
	if err != nil && ctx.Err() == nil {
		slog.WarnContext(ctx, "image job reconciliation failed", "err", err)
	}
	if count > 0 {
		slog.InfoContext(ctx, "image jobs reconciled", "count", count)
	}
}

// Run bắt đầu worker loop với app lifecycle context.
func (w *JobWorker) Run(appCtx context.Context) error {
	w.mu.Lock()
	if w.running {
		w.mu.Unlock()
		return errors.New("worker already running")
	}
	w.running = true
	w.mu.Unlock()

	w.reconcileJobs(appCtx)
	reconcileTicker := time.NewTicker(w.cfg.ReconcileInterval)
	defer reconcileTicker.Stop()

	ticker := time.NewTicker(w.cfg.PollInterval)
	defer ticker.Stop()

	concurrency := w.cfg.Concurrency
	sem := make(chan struct{}, concurrency)

	for {
		select {
		case <-appCtx.Done():
			// Bounded graceful shutdown: đợi các job đang chạy kết thúc
			w.wg.Wait()
			w.mu.Lock()
			w.running = false
			w.mu.Unlock()
			return nil

		case <-w.stopCh:
			w.wg.Wait()
			w.mu.Lock()
			w.running = false
			w.mu.Unlock()
			return nil

		case <-reconcileTicker.C:
			w.reconcileJobs(appCtx)

		case <-w.trigger:
			// Drain any pending trigger signals
			select {
			case sem <- struct{}{}:
				w.wg.Add(1)
				go func() {
					defer func() {
						<-sem
						w.wg.Done()
					}()
					_, _ = w.ProcessOne(appCtx)
				}()
			default:
			}

		case <-ticker.C:
			select {
			case sem <- struct{}{}:
				w.wg.Add(1)
				go func() {
					defer func() {
						<-sem
						w.wg.Done()
					}()
					processed, _ := w.ProcessOne(appCtx)
					if processed {
						w.Notify()
					}
				}()
			default:
			}
		}
	}
}

// Stop dừng worker loop một cách an toàn.
func (w *JobWorker) Stop() {
	w.mu.Lock()
	if !w.running {
		w.mu.Unlock()
		return
	}
	close(w.stopCh)
	w.mu.Unlock()
	w.wg.Wait()
}
