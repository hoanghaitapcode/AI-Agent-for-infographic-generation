package planning

import (
	"context"
	"encoding/hex"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
	"infocraft.local/api/internal/billing"
	"infocraft.local/api/internal/images"
	"infocraft.local/api/internal/images/imagebilling"
	"infocraft.local/api/internal/layouts"
	"infocraft.local/api/internal/platform/dbgen"
	"infocraft.local/api/internal/platform/identity"
)

// SetBilling configures the wallet before any HTTP or coordinator work starts.
func (s *Service) SetBilling(wallet *billing.Service) { s.billing = wallet }

// PrepareBatchQuote reads the approved workspace under the same project lock
// used on admission. The lock is released before the caller fetches prices.
func (s *Service) PrepareBatchQuote(ctx context.Context, req billing.Request) ([]billing.Item, error) {
	owner, authenticated := identity.UserID(ctx)
	if !authenticated {
		return nil, billing.NewError(http.StatusUnauthorized, "unauthenticated")
	}
	project, validProject := parseID(req.ProjectID)
	artifact, validArtifact := parseID(req.ArtifactID)
	if !validProject || !validArtifact || req.Operation != "batch" {
		return nil, billing.InvalidRequest
	}
	fields := parseFields(req.Input, "approvedOutlineId", "contentHash", "baseWorkspaceVersion", "styleId")
	input := readBatchInput(&fields)
	if fields.err != nil || (s.batchStylesDisabled && input.StyleID != "") || !layouts.ValidStyle(input.StyleID) {
		return nil, billing.InvalidRequest
	}
	if cap := s.batchCapability(); !cap.Enabled || cap.ProviderMode != "real" {
		return nil, batchQuoteError(errBatchUnavailable)
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, billing.Unavailable
	}
	defer tx.Rollback(context.Background())
	sc := scope{owner: owner, project: project, artifact: artifact}
	q := s.queries.WithTx(tx)
	if err := lockScope(ctx, q, sc); err != nil {
		return nil, batchQuoteError(err)
	}
	pages, err := s.compileApproved(ctx, tx, q, sc, input)
	if err != nil {
		return nil, batchQuoteError(err)
	}
	items, err := batchQuoteItems(ctx, sc, input, pages)
	if err != nil {
		return nil, batchQuoteError(err)
	}
	return items, nil
}

// A batch quote signs the approved outline and page order, not output IDs.
// Those IDs are allocated only after the user accepts the quote.
func batchQuoteItems(ctx context.Context, sc scope, input batchInput, pages []CompiledPage) ([]billing.Item, error) {
	items := make([]billing.Item, len(pages))
	for index, page := range pages {
		item, err := images.PrepareBatchItem(ctx, images.GenerateImageParams{
			OwnerID: sc.owner.String(), ProjectID: sc.project.String(), TargetID: batchFrameID,
			Prompt: page.Prompt, Selection: layouts.Selection{StyleID: input.StyleID, LayoutID: page.LayoutID},
			ApprovedDesign: &page.DesignSnapshot,
		})
		if err != nil {
			return nil, batchPaymentError(err)
		}
		digest, err := payloadHash([]any{
			sc.project.String(), sc.artifact.String(), input.OutlineID.String(), input.ContentHash,
			input.Version, input.StyleID, BatchCompilerVersion, index + 1, page.PageID, page.PromptHash, item.Binding,
		})
		if err != nil {
			return nil, err
		}
		item.Binding = hex.EncodeToString(digest)
		items[index] = item
	}
	return items, nil
}

func (s *Service) authorizeBatch(ctx context.Context, sc scope, input batchInput, params dbgen.InsertGenerationBatchParams, pages []CompiledPage) (*billing.Approval, error) {
	if params.BillingSource != string(imagebilling.Platform) || params.ProviderMode != "real" || !s.billing.Enabled() {
		if input.QuoteToken != "" {
			return nil, invalidRequest("This batch does not use a quote token.")
		}
		return nil, nil
	}
	items, err := batchQuoteItems(ctx, sc, input, pages)
	if err != nil {
		return nil, err
	}
	approval, err := s.billing.Authorize(ctx, sc.owner.String(), "batch", input.QuoteToken, items)
	if err != nil {
		return nil, batchPaymentError(err)
	}
	if approval.ProjectID != sc.project.String() {
		return nil, batchPaymentError(billing.QuoteMismatch)
	}
	return approval, nil
}

func batchPaymentError(err error) error {
	var issue *billing.Error
	if errors.As(err, &issue) {
		return problem(issue.Status, issue.Code, issue.Message, issue.Status >= 500)
	}
	return err
}

func batchQuoteError(err error) error {
	var issue *requestError
	if errors.As(err, &issue) {
		return &billing.Error{Status: issue.status, Code: issue.Code, Message: issue.Message}
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return &billing.Error{Status: http.StatusNotFound, Code: "not_found", Message: "Resource not found."}
	}
	return billing.Unavailable
}
