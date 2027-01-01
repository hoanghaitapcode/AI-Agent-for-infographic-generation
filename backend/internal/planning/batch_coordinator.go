package planning

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/billing"
	"infocraft.local/api/internal/images"
	"infocraft.local/api/internal/images/imagebilling"
	"infocraft.local/api/internal/layouts"
	"infocraft.local/api/internal/platform/dbgen"
	"infocraft.local/api/internal/promptpipeline"
)

const batchPoll = time.Second

func (s *Service) wakeBatches() {
	select {
	case s.batchWake <- struct{}{}:
	default:
	}
}

// RunBatchCoordinator advances batches until ctx ends. All progress is derived
// from committed rows, so a restarted process continues where the last one
// stopped. Batches keep being tracked while new admissions are disabled.
func (s *Service) RunBatchCoordinator(ctx context.Context) {
	if s.pool == nil || s.imageJobs == nil {
		return
	}
	ticker := time.NewTicker(batchPoll)
	defer ticker.Stop()
	for ctx.Err() == nil {
		s.advanceBatches(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-s.batchWake:
		}
	}
}

func (s *Service) advanceBatches(ctx context.Context) {
	const pageSize = 50
	cutoff, err := s.queries.GetGenerationBatchSweepCutoff(ctx)
	if err != nil {
		if ctx.Err() == nil {
			slog.WarnContext(ctx, "generation batch scan setup failed")
		}
		return
	}

	// Keep the sweep finite even while new batches are created. A batch that
	// cannot advance still counts toward the cursor, so it cannot block later work.
	scan := dbgen.ListGenerationBatchWorkParams{ScanThrough: cutoff, PageSize: pageSize}
	for ctx.Err() == nil {
		rows, err := s.queries.ListGenerationBatchWork(ctx, scan)
		if err != nil {
			if ctx.Err() == nil {
				slog.WarnContext(ctx, "generation batch scan failed")
			}
			return
		}
		for _, row := range rows {
			if ctx.Err() != nil {
				return
			}
			sc := scope{owner: row.OwnerID, project: row.ProjectID, artifact: row.ArtifactID}
			if err := s.advanceBatch(ctx, sc, row.ID); err != nil && ctx.Err() == nil && !errors.Is(err, pgx.ErrNoRows) {
				// Errors can quote user copy, so only the batch is identified.
				slog.WarnContext(ctx, "generation batch step failed", "batchId", row.ID.String())
			}
		}
		if len(rows) < pageSize {
			return
		}
		last := rows[len(rows)-1]
		scan.AfterCreatedAt, scan.AfterID = last.CreatedAt, last.ID
	}
}

// advanceBatch performs steps until the batch has to wait for an image job or
// for the user. Steps are compare-and-set on committed state, so concurrent
// coordinators cannot dispatch a page twice.
func (s *Service) advanceBatch(ctx context.Context, sc scope, id pgtype.UUID) error {
	s.batchMu.Lock()
	defer s.batchMu.Unlock()
	// Five pages need at most a reserve, a submit and a result step each.
	for range 4 * batchMaxPages {
		again, err := s.stepBatch(ctx, sc, id)
		if err != nil || !again {
			return err
		}
	}
	return nil
}

// batchStep runs one short transaction on the locked batch. change returns the
// new status; the transaction is rolled back when it reports no change.
func (s *Service) batchStep(ctx context.Context, sc scope, id pgtype.UUID, change func(pgx.Tx, dbgen.GenerationBatch, []dbgen.GenerationBatchPage) (string, bool, error)) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.Background())
	q := s.queries.WithTx(tx)
	// A deleted project or source artifact also removes its batches.
	if err := lockScope(ctx, q, sc); err != nil {
		return err
	}
	row, pages, err := lockBatch(ctx, q, sc, id)
	if err != nil {
		return err
	}
	status, changed, err := change(tx, row, pages)
	if err != nil || !changed {
		return err
	}
	if _, err := saveBatch(ctx, q, row, pages, settleBatch(status, pages)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

type batchAction struct {
	styleID string
	billing *imagebilling.Selection
	mode    string
	page    dbgen.GenerationBatchPage
	submit  bool
}

func (s *Service) stepBatch(ctx context.Context, sc scope, id pgtype.UUID) (bool, error) {
	var action *batchAction
	progressed := false
	err := s.batchStep(ctx, sc, id, func(tx pgx.Tx, row dbgen.GenerationBatch, pages []dbgen.GenerationBatchPage) (string, bool, error) {
		var err error
		action, err = resumeBatchAction(row, pages)
		if err != nil || action != nil {
			return row.Status, false, err
		}
		if row.Status != batchRunning {
			return row.Status, false, nil
		}
		for i := range pages {
			page := &pages[i]
			if page.State != pagePending {
				continue
			}
			progressed = true
			return s.dispatchPendingPage(ctx, tx, sc, row, page)
		}
		// Nothing left to dispatch: settle a running batch.
		progressed = settleBatch(row.Status, pages) != row.Status
		return row.Status, progressed, nil
	})
	if err != nil || action == nil {
		return progressed, err
	}
	if action.submit {
		return true, s.submitPage(ctx, sc, id, action)
	}
	return s.followPage(ctx, sc, id, action.page)
}

func resumeBatchAction(row dbgen.GenerationBatch, pages []dbgen.GenerationBatchPage) (*batchAction, error) {
	// An image request in flight is always followed to its result, whatever
	// the batch status, so pausing or ending a run never loses a result.
	for _, page := range pages {
		if pageInFlight(page.State) {
			billing, err := batchBilling(row)
			if err != nil {
				return nil, err
			}
			return &batchAction{page: page, submit: page.State == pageDispatching, billing: billing, styleID: row.StyleID, mode: row.ProviderMode}, nil
		}
	}
	if batchActive(row.Status) {
		for _, page := range pages {
			if page.State == pageUnknown && page.ImageJobID.Valid {
				return &batchAction{page: page}, nil
			}
		}
	}
	return nil, nil
}

func (s *Service) dispatchPendingPage(ctx context.Context, tx pgx.Tx, sc scope, row dbgen.GenerationBatch, page *dbgen.GenerationBatchPage) (string, bool, error) {
	if page.Attempt >= batchMaxAttempts {
		return failPage(row.Status, page, pageFailed, pageError("attempt_limit_reached", "This page has used all of its attempts.", false)), true, nil
	}
	frame, _, err := readFrame(ctx, tx, sc.project, page.OutputArtifactID, page.TargetID, false)
	if errors.Is(err, errTargetGone) || (err == nil && frame.locked) {
		return failPage(row.Status, page, pageFailed, pageError("target_unavailable", "The output artifact or its image frame is no longer available.", false)), true, nil
	}
	if err != nil {
		return row.Status, false, err
	}
	// The request key is committed before the image module is called.
	// A crash after this point repeats the call with the same key.
	page.Attempt++
	page.State, page.Error, page.ImageJobID, page.BaseRevision = pageDispatching, nil, pgtype.UUID{}, frame.revision
	key := fmt.Sprintf("batch:%s:%s:%d", row.ID.String(), page.PageID, page.Attempt)
	if row.BillingSource == string(imagebilling.Platform) && row.ProviderMode == modeReal && s.billing.Enabled() {
		// A wallet rejection returns the attempt. Use a distinct dispatch key
		// so a delayed result cannot match a later manual retry.
		key = fmt.Sprintf("batch:%s:%s:%s", row.ID.String(), page.PageID, newID().String())
	}
	page.ImageIdempotencyKey = pgtype.Text{String: key, Valid: true}
	return row.Status, true, nil
}

// submitPage reserves the image job outside any transaction. The image module
// replays the stored job for a repeated key, so a lost response is harmless.
func (s *Service) submitPage(ctx context.Context, sc scope, id pgtype.UUID, action *batchAction) error {
	page := action.page
	job, submitErr := s.generateBatchImage(ctx, sc, id, action)
	failure, denied, err := pageSubmissionFailure(submitErr)
	if err != nil {
		return err
	}
	return s.batchStep(ctx, sc, id, func(tx pgx.Tx, row dbgen.GenerationBatch, pages []dbgen.GenerationBatchPage) (string, bool, error) {
		for i := range pages {
			current := &pages[i]
			if current.PageID != page.PageID || current.State != pageDispatching || current.ImageIdempotencyKey != page.ImageIdempotencyKey {
				continue
			}
			if failure != nil {
				if denied != nil {
					// Between the rollback and this lock a concurrent coordinator
					// might have admitted this very key. Replay it on the next step.
					_, err := s.queries.WithTx(tx).GetJobByIdempotencyKey(ctx, dbgen.GetJobByIdempotencyKeyParams{
						ProjectID: sc.project, IdempotencyKey: current.ImageIdempotencyKey.String,
					})
					if !errors.Is(err, pgx.ErrNoRows) {
						return row.Status, false, err
					}
					if current.Attempt > 0 {
						current.Attempt--
					}
				}
				return failPage(row.Status, current, pageFailed, failure), true, nil
			}
			if err := current.ImageJobID.Scan(job.ID); err != nil {
				return row.Status, false, err
			}
			current.State = pageGenerating
			return row.Status, true, nil
		}
		return row.Status, false, nil
	})
}

func (s *Service) generateBatchImage(ctx context.Context, sc scope, id pgtype.UUID, action *batchAction) (*images.Job, error) {
	page := action.page
	var snapshot *promptpipeline.PromptDesign
	var submitErr error
	if len(page.DesignSnapshot) > 0 {
		snapshot = &promptpipeline.PromptDesign{}
		if err := json.Unmarshal(page.DesignSnapshot, snapshot); err != nil {
			submitErr = promptpipeline.ErrInvalidPromptDesign
		}
	}
	var batchPage *billing.Page
	if action.billing == nil && s.billing.Enabled() {
		if action.mode != s.imageJobs.ProviderMode() {
			// Never run a paid page through a mock adapter or vice versa.
			submitErr = billing.Unavailable
		} else if action.mode == modeReal {
			batchPage = &billing.Page{
				BatchID: id.String(), PageID: page.PageID, Index: int(page.PageIndex) + 1,
				Key: page.ImageIdempotencyKey.String,
			}
		}
	}
	if submitErr != nil {
		return nil, submitErr
	}
	return s.imageJobs.GenerateImageAdvanced(ctx, images.GenerateImageParams{
		OwnerID: sc.owner.String(), ProjectID: sc.project.String(), TargetID: page.TargetID,
		BaseRevision: int64(page.BaseRevision), Prompt: page.Prompt, IdempotencyKey: page.ImageIdempotencyKey.String,
		ImageBilling: action.billing, ArtifactID: page.OutputArtifactID.String(), Selection: layouts.Selection{StyleID: action.styleID, LayoutID: page.LayoutID},
		ApprovedDesign: snapshot, BatchPage: batchPage,
	})
}

func pageSubmissionFailure(submitErr error) ([]byte, *billing.Error, error) {
	var failure []byte
	var denied *billing.Error
	switch {
	case submitErr == nil:
	case errors.As(submitErr, &denied):
		failure = pageError(denied.Code, denied.Message, denied.Code == billing.InsufficientCredits.Code || denied.Status >= 500)
	case errors.Is(submitErr, promptpipeline.ErrInvalidPromptDesign):
		failure = pageError("design_content_invalid", "The approved page snapshot could not be loaded.", false)
	case errors.Is(submitErr, images.ErrImageCredentialNotFound):
		failure = pageError("image_credential_not_found", "The selected image credential is unavailable.", false)
	case errors.Is(submitErr, images.ErrProviderUnavailable):
		failure = pageError(codeProviderUnavailable, "Image generation is temporarily unavailable.", true)
	case errors.Is(submitErr, images.ErrProjectNotFound):
		failure = pageError("target_unavailable", "The output artifact or its image frame is no longer available.", false)
	case errors.Is(submitErr, images.ErrDocumentChanged):
		failure = pageError("target_changed", "The output artifact changed before generation started.", true)
	case errors.Is(submitErr, images.ErrIdempotencyConflict):
		failure = pageError("idempotency_conflict", "The image request key was already used for another request.", false)
	default:
		// Transient: the page stays in dispatching and the same key is used again.
		return nil, nil, submitErr
	}
	return failure, denied, nil
}

// followPage copies a finished image job into the page. It reports whether the
// batch can take another step.
func (s *Service) followPage(ctx context.Context, sc scope, id pgtype.UUID, page dbgen.GenerationBatchPage) (bool, error) {
	job, _, err := s.imageJobs.GetJobStatus(ctx, sc.owner.String(), page.ImageJobID.String())
	var state string
	var asset pgtype.UUID
	var failure []byte
	switch {
	case errors.Is(err, images.ErrJobNotFound):
		// Image jobs are deleted with their artifact.
		state, failure = pageFailed, pageError("target_unavailable", "The output artifact or its image frame is no longer available.", false)
	case err != nil:
		return false, err
	default:
		state, asset, failure = imageOutcome(job)
	}
	// Still running, or an unknown outcome that has not become definite.
	if state == "" || state == page.State {
		return false, nil
	}
	return true, s.batchStep(ctx, sc, id, func(_ pgx.Tx, row dbgen.GenerationBatch, pages []dbgen.GenerationBatchPage) (string, bool, error) {
		for i := range pages {
			current := &pages[i]
			if current.PageID != page.PageID || current.State != page.State || current.ImageJobID != page.ImageJobID {
				continue
			}
			if state == pageSucceeded {
				current.State, current.AssetID, current.Error = pageSucceeded, asset, nil
				return row.Status, true, nil
			}
			return failPage(row.Status, current, state, failure), true, nil
		}
		return row.Status, false, nil
	})
}
