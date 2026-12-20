package planning

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/images"
	"infocraft.local/api/internal/images/imagebilling"
	"infocraft.local/api/internal/platform/dbgen"
)

const (
	batchRunning        = "running"
	batchPaused         = "paused"
	batchNeedsAttention = "needs_attention"
	batchCompleted      = "completed"
	batchAbandoned      = "abandoned"

	pagePending     = "pending"
	pageDispatching = "dispatching"
	pageGenerating  = "generating"
	pageSucceeded   = "succeeded"
	pageFailed      = "failed"
	pageUnknown     = "unknown"
	pageCancelled   = "cancelled"

	batchMaxAttempts = 3
	// batchFrameID is the image frame prepared in every output artifact.
	batchFrameID = "page-image"
)

// GenerationBatch is the public view of a batch and its page mapping.
type GenerationBatch struct {
	guidedChoices
	StyleID              string                  `json:"styleId,omitempty"`
	ImageBilling         *imagebilling.Selection `json:"imageBilling,omitempty"`
	ID                   string                  `json:"id"`
	ProjectID            string                  `json:"projectId"`
	ArtifactID           string                  `json:"artifactId"`
	ApprovedOutlineID    string                  `json:"approvedOutlineId"`
	ContentHash          string                  `json:"contentHash"`
	BaseWorkspaceVersion int64                   `json:"baseWorkspaceVersion"`
	CompilerVersion      string                  `json:"compilerVersion"`
	ProviderMode         string                  `json:"providerMode"`
	Status               string                  `json:"status"`
	IdempotencyKey       string                  `json:"idempotencyKey"`
	CreatedAt            time.Time               `json:"createdAt"`
	UpdatedAt            time.Time               `json:"updatedAt"`
	Pages                []BatchPage             `json:"pages"`
}

type BatchPage struct {
	PageID           string    `json:"pageId"`
	Index            int32     `json:"index"`
	Title            string    `json:"title"`
	OutputArtifactID string    `json:"outputArtifactId"`
	TargetID         string    `json:"targetId"`
	BaseRevision     int32     `json:"baseRevision"`
	Prompt           string    `json:"prompt"`
	PromptHash       string    `json:"promptHash"`
	Attempt          int32     `json:"attempt"`
	MaxAttempts      int32     `json:"maxAttempts"`
	IdempotencyKey   *string   `json:"idempotencyKey"`
	ImageJobID       *string   `json:"imageJobId"`
	AssetID          *string   `json:"assetId"`
	State            string    `json:"state"`
	Error            *JobError `json:"error"`
	Application      string    `json:"application"`
	AppliedRevision  *int32    `json:"appliedRevision"`
}

func optionalID(id pgtype.UUID) *string {
	if !id.Valid {
		return nil
	}
	value := id.String()
	return &value
}

// Only a validated personal binding may become a paid personal job. A damaged
// binding must never be interpreted as an omitted (platform) selection.
func batchBilling(row dbgen.GenerationBatch) (*imagebilling.Selection, error) {
	stored := imagebilling.Selection{
		Source: imagebilling.Source(row.BillingSource), Provider: imagebilling.Provider(row.BillingProvider),
	}
	if row.BillingCredentialID.Valid {
		stored.CredentialID = row.BillingCredentialID.String()
	}
	if _, err := imagebilling.Normalize(&stored); err != nil {
		return nil, err
	}
	if stored.Source == imagebilling.Platform {
		return nil, nil // preserve the legacy platform response
	}
	return &stored, nil
}

func batchFromRows(row dbgen.GenerationBatch, pages []dbgen.GenerationBatchPage) (GenerationBatch, error) {
	billing, err := batchBilling(row)
	if err != nil {
		return GenerationBatch{}, err
	}
	batch := GenerationBatch{
		StyleID: row.StyleID, ImageBilling: billing,
		ID: row.ID.String(), ProjectID: row.ProjectID.String(), ArtifactID: row.ArtifactID.String(),
		ApprovedOutlineID: row.ApprovedOutlineID.String(), ContentHash: row.ContentHash,
		BaseWorkspaceVersion: row.BaseWorkspaceVersion, CompilerVersion: row.CompilerVersion,
		ProviderMode: row.ProviderMode, Status: row.Status, IdempotencyKey: row.IdempotencyKey.String(),
		CreatedAt: row.CreatedAt.Time.UTC(), UpdatedAt: row.UpdatedAt.Time.UTC(),
		Pages: make([]BatchPage, 0, len(pages)),
	}
	if len(pages) > 0 && len(pages[0].DesignSnapshot) > 0 {
		if err := json.Unmarshal(pages[0].DesignSnapshot, &batch.guidedChoices); err != nil {
			return GenerationBatch{}, err
		}
	}
	if batch.Design != nil && batch.ImageBilling == nil {
		batch.ImageBilling = &imagebilling.Selection{Source: imagebilling.Platform}
	}
	for _, p := range pages {
		page := BatchPage{
			PageID: p.PageID, Index: p.PageIndex, Title: p.Title, OutputArtifactID: p.OutputArtifactID.String(),
			TargetID: p.TargetID, BaseRevision: p.BaseRevision, Prompt: p.Prompt, PromptHash: p.PromptHash,
			Attempt: p.Attempt, MaxAttempts: batchMaxAttempts, ImageJobID: optionalID(p.ImageJobID),
			AssetID: optionalID(p.AssetID), State: p.State, Application: p.Application,
		}
		if p.ImageIdempotencyKey.Valid {
			page.IdempotencyKey = &p.ImageIdempotencyKey.String
		}
		if p.AppliedRevision.Valid {
			page.AppliedRevision = &p.AppliedRevision.Int32
		}
		if len(p.Error) > 0 {
			if err := json.Unmarshal(p.Error, &page.Error); err != nil {
				return GenerationBatch{}, fmt.Errorf("read batch page error: %w", err)
			}
		}
		batch.Pages = append(batch.Pages, page)
	}
	return batch, nil
}

func batchActive(status string) bool {
	return status == batchRunning || status == batchPaused || status == batchNeedsAttention
}

func pageInFlight(state string) bool { return state == pageDispatching || state == pageGenerating }

func hasPage(pages []dbgen.GenerationBatchPage, match func(string) bool) bool {
	return slices.ContainsFunc(pages, func(p dbgen.GenerationBatchPage) bool { return match(p.State) })
}

// settleBatch returns the status of an active batch once no page is pending or
// in flight: completed when every page has an image, otherwise it needs the
// user. A batch that still has work keeps its status.
func settleBatch(status string, pages []dbgen.GenerationBatchPage) string {
	if !batchActive(status) || hasPage(pages, func(state string) bool { return state == pagePending || pageInFlight(state) }) {
		return status
	}
	if hasPage(pages, func(state string) bool { return state != pageSucceeded }) {
		return batchNeedsAttention
	}
	return batchCompleted
}

func pageError(code, message string, retryable bool) []byte {
	data, _ := json.Marshal(JobError{Code: code, Message: message, Retryable: retryable})
	return data
}

// failPage records a terminal page failure. A running batch stops dispatching
// its pending pages until the user decides what to do.
func failPage(status string, page *dbgen.GenerationBatchPage, state string, failure []byte) string {
	page.State, page.Error, page.AssetID = state, failure, pgtype.UUID{}
	if status == batchRunning {
		return batchNeedsAttention
	}
	return status
}

// imageOutcome maps a committed image job to a page state. An empty state
// means the job is still running. An unknown provider outcome is never turned
// into a failure, because a failure would permit a second, possibly paid, call.
func imageOutcome(job *images.Job) (state string, asset pgtype.UUID, failure []byte) {
	switch job.Status {
	case "succeeded":
		if job.ResultAssetID != nil && asset.Scan(*job.ResultAssetID) == nil && asset.Valid {
			return pageSucceeded, asset, nil
		}
		return pageFailed, pgtype.UUID{}, pageError("result_unavailable", "The generated image could not be read.", true)
	case "failed", "cancelled":
		code := "provider_error"
		if job.ErrorCode != nil && *job.ErrorCode != "" {
			code = *job.ErrorCode
		}
		if code == "provider_outcome_unknown" || job.ExecutionPhase == "unknown" {
			return pageUnknown, pgtype.UUID{}, pageError("provider_outcome_unknown",
				"The provider may still have produced an image, so this page is not retried automatically.", false)
		}
		msg := "Image generation failed for this page."
		if job.ErrorMessage != "" {
			msg = job.ErrorMessage
		}
		retryable := isRetryablePageErrorCode(code)
		return pageFailed, pgtype.UUID{}, pageError(code, msg, retryable)
	}
	return "", pgtype.UUID{}, nil
}

func isRetryablePageErrorCode(code string) bool {
	switch code {
	case "provider_error", "provider_unavailable", "rate_limit_exceeded", "server_draining", "provider_timeout", "too_many_jobs":
		return true
	default:
		return false
	}
}

func batchConflict(code, message string) *requestError {
	return problem(http.StatusConflict, code, message, false)
}

var (
	errBatchClosed   = batchConflict("batch_closed", "This generation run has ended and cannot be changed.")
	errBatchUnknown  = batchConflict("unknown_outcome_pending", "A page has an unknown provider outcome. Nothing new is dispatched until it is resolved or the run is ended.")
	errBatchState    = batchConflict("invalid_batch_state", "This action is not available in the current state.")
	errAttemptsSpent = batchConflict("attempt_limit_reached", "This page has used all of its attempts.")
)

// controlBatch applies a user control to the locked batch state. It only
// changes committed state; the coordinator performs any resulting dispatch.
func controlBatch(status string, pages []dbgen.GenerationBatchPage, action, pageID string) (string, error) {
	if !batchActive(status) {
		return status, errBatchClosed
	}
	unknown := hasPage(pages, func(state string) bool { return state == pageUnknown })
	switch action {
	case "pause":
		if status != batchRunning {
			return status, errBatchState
		}
		return batchPaused, nil
	case "resume":
		if status == batchRunning {
			return status, errBatchState
		}
		if unknown {
			return status, errBatchUnknown
		}
		return settleBatch(batchRunning, pages), nil
	case "retry_page":
		if status == batchRunning {
			return status, errBatchState
		}
		if unknown {
			return status, errBatchUnknown
		}
		for i := range pages {
			if pages[i].PageID != pageID {
				continue
			}
			if pages[i].State != pageFailed {
				return status, errBatchState
			}
			if pages[i].Attempt >= batchMaxAttempts {
				return status, errAttemptsSpent
			}
			// The failed job stays recorded on the row until the next dispatch replaces it.
			pages[i].State, pages[i].Error = pagePending, nil
			return batchRunning, nil
		}
		return status, pgx.ErrNoRows
	case "abandon":
		for i := range pages {
			if pages[i].State == pagePending {
				pages[i].State = pageCancelled
			}
		}
		return batchAbandoned, nil
	}
	return status, invalidRequest("Unknown batch action.")
}
