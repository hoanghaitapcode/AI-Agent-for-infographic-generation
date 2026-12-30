package images

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/billing"
	"infocraft.local/api/internal/images/imagebilling"
	"infocraft.local/api/internal/platform/dbgen"
	"infocraft.local/api/internal/platform/identity"
	"infocraft.local/api/internal/promptpipeline"
)

// SetBilling is called at startup before the worker is allowed to claim jobs.
func (s *Service) SetBilling(wallet *billing.Service) {
	s.wallet = wallet
	if repo, ok := s.repo.(*DBRepository); ok {
		repo.wallet = wallet
	}
}

// Only web handlers and the web batch coordinator opt in. A request field
// cannot enable or disable credit billing.
func (s *Service) metered(web bool, selection imagebilling.Selection) bool {
	return web && selection.Source == imagebilling.Platform && s.ProviderMode() == "real" && s.wallet.Enabled()
}

// A paid job is dispatched from its immutable prompt. No provider credential,
// approval token or new analysis is needed to restore it after a restart.
type paidExecution struct {
	Owner    string `json:"owner"`
	Prompt   string `json:"prompt"`
	Compiled bool   `json:"compiled"`
}

func generationInput(params GenerateImageParams, resolvedDocID string, billing imagebilling.Selection) NormalizedGenerationInput {
	input := NormalizedGenerationInput{
		ArtifactID:        resolvedDocID,
		TargetID:          params.TargetID,
		BaseRevision:      params.BaseRevision,
		Selection:         params.Selection,
		Prompt:            params.Prompt,
		Size:              params.Size,
		Quality:           params.Quality,
		IllustrationOnly:  params.IllustrationOnly,
		billing:           billing,
		legacyFingerprint: computeRequestFingerprint(params.ProjectID, resolvedDocID, params.TargetID, params.BaseRevision, params.Prompt),
	}
	if billing.Source == imagebilling.User {
		input.billingOwnerID = params.OwnerID
	}
	if params.DesignLocale != "" || params.OutputLanguage != "" || params.ApprovedDesign != nil {
		normalized := promptpipeline.NormalizeInput(promptpipeline.Input{Locale: params.DesignLocale, OutputLanguage: params.OutputLanguage})
		input.design = &generationDesign{Version: promptpipeline.CompilerVersion, OwnerID: params.OwnerID, Locale: normalized.Locale, Language: normalized.OutputLanguage, Approved: params.ApprovedDesign, AnalysisID: params.AnalysisID}
	}
	input.Fingerprint = computeGenerationFingerprint(params.ProjectID, input)
	return input
}

func (s *Service) resolveEditSource(ctx context.Context, params EditImageParams, input *NormalizedGenerationInput) error {
	owner, project := params.OwnerID.String(), params.ProjectID.String()
	input.SourceAssetID = params.SourceAssetID.String()
	if params.SourceVersionID.Valid {
		version, err := s.ResolveSourceVersion(ctx, params.OwnerID, params.ProjectID, params.ArtifactID, params.SourceVersionID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrAssetNotFound
		}
		if err != nil {
			return err
		}
		input.SourceAssetID, input.SourceVersionID = version.AssetID, version.VersionID
	}
	ids := []string{input.SourceAssetID}
	if input.Region != nil && input.Region.Composition != nil {
		ids = append(ids, input.Region.Composition.AssetIDs...)
	}
	for _, id := range ids {
		asset, err := s.repo.GetAssetByIDAndOwner(ctx, id, owner)
		if err != nil {
			return err
		}
		if asset.ProjectID != project {
			return ErrAssetNotFound
		}
		if !isSupportedImageMIME(asset.MIMEType) {
			return ErrInvalidMediaType
		}
		if asset.SizeBytes > maxEditSourceBytes {
			return ErrFileTooLarge
		}
		if id == input.SourceAssetID && input.Region != nil && s.metered(params.web, input.billing) {
			data, err := s.store.Load(ctx, asset.StoragePath)
			if err != nil {
				return err
			}
			cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
			if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
				return ErrInvalidMediaType
			}
			input.editBounds = image.Rect(0, 0, cfg.Width, cfg.Height)
		}
	}
	return nil
}

func prepareBillingItem(ctx context.Context, s *Service, scope GenerationScope, input NormalizedGenerationInput, batch bool) (billing.Item, error) {
	j := &Job{ProjectID: scope.ProjectID, Kind: input.Kind, Selection: input.Selection, Prompt: input.Prompt, Size: input.Size, Quality: input.Quality, IllustrationOnly: input.IllustrationOnly, design: input.design}
	req, err := prepareProviderInput(ctx, s, j, false)
	if err != nil {
		var e *ClassifiedError
		if errors.As(err, &e) && e.Code == "design_content_invalid" {
			return billing.Item{}, billing.NewError(400, e.Code)
		}
		return billing.Item{}, billing.NewError(503, "content_unavailable")
	}
	binding := input.Fingerprint
	var references int
	if input.Kind == JobKindEdit {
		raw, _ := json.Marshal([]any{scope.ProjectID, input.ArtifactID, input.SourceAssetID, input.SourceVersionID, input.Prompt, input.Selection, input.Region})
		if input.Region != nil {
			plan := input.Region.plan(input.editBounds)
			req.Size, req.Prompt = plan.size, plan.prompt(input.editBounds, req.Prompt)
			if input.Region.Composition != nil {
				references = len(input.Region.Composition.AssetIDs)
			}
		}
		req.Prompt = editPrompt(req.Prompt, input.Region)
		binding = string(raw)
	}
	if batch {
		// The output document does not yet exist when quoting an outline.
		// Planning separately binds the approved revision, page identities and order.
		raw, _ := json.Marshal([]any{input.Prompt, input.Selection, input.design})
		binding = string(raw)
	}
	return billing.Item{Binding: binding, AdditionalReferences: references, Prompt: req.Prompt, Size: req.Size, Quality: req.Quality, Edit: input.Kind == JobKindEdit, Styled: req.Styled, Compiled: req.Compiled, IllustrationOnly: req.IllustrationOnly}, nil
}

func PrepareBatchItem(ctx context.Context, p GenerateImageParams) (billing.Item, error) {
	in := generationInput(p, p.ArtifactID, imagebilling.Selection{Source: imagebilling.Platform})
	return prepareBillingItem(ctx, nil, GenerationScope{OwnerID: p.OwnerID, ProjectID: p.ProjectID}, in, true)
}

func (s *Service) approve(ctx context.Context, scope GenerationScope, input *NormalizedGenerationInput, key, token string, page *billing.Page) error {
	if page == nil && token == "" {
		return billing.QuoteRequired
	}
	if strings.TrimSpace(key) == "" || scope.OwnerID == "" {
		return billing.InvalidRequest
	}
	if _, ok := s.repo.(*DBRepository); !ok || s.Worker() == nil {
		return billing.Unavailable
	}
	item, err := prepareBillingItem(ctx, s, scope, *input, page != nil)
	if err != nil {
		return err
	}
	if page != nil {
		if token != "" || page.Key != input.IdempotencyKey {
			return billing.InvalidRequest
		}
		cp := *page
		cp.Item = item
		input.page = &cp
	} else {
		op := "generate"
		if item.Edit {
			op = "edit"
		}
		approval, err := s.wallet.Authorize(ctx, scope.OwnerID, op, token, []billing.Item{item})
		if err != nil {
			return err
		}
		if approval.ProjectID != scope.ProjectID {
			return billing.QuoteMismatch
		}
		approval.Key = input.IdempotencyKey
		input.approval = approval
	}
	input.paid = &paidExecution{Owner: scope.OwnerID, Prompt: item.Prompt, Compiled: item.Compiled}
	return nil
}

// PrepareQuote checks the same resource scope, source and final prompt as job
// creation. It neither starts an image job nor performs model inference.
func (h *Handler) PrepareQuote(ctx context.Context, q billing.Request) ([]billing.Item, error) {
	owner, ok := identity.UserID(ctx)
	if !ok {
		return nil, billing.NewError(401, "unauthenticated")
	}
	var project, artifact pgtype.UUID
	if !validQuoteUUID(q.ProjectID, &project) || (q.ArtifactID != "" && !validQuoteUUID(q.ArtifactID, &artifact)) {
		return nil, billing.InvalidRequest
	}
	if h.service.ProviderMode() != "real" {
		return nil, billing.Unavailable
	}
	scope := GenerationScope{OwnerID: owner.String(), ProjectID: project.String()}
	if q.Operation != "generate" && q.Operation != "edit" {
		return nil, billing.InvalidRequest
	}
	if q.Operation == "edit" && !artifact.Valid {
		return nil, billing.InvalidRequest
	}
	doc, spec, err := h.service.repo.ResolveProjectDocument(ctx, scope.ProjectID, scope.OwnerID, uuidToString(artifact))
	if err != nil {
		return nil, quoteResourceError(err)
	}
	var input NormalizedGenerationInput
	switch q.Operation {
	case "edit":
		var req editImageRequest
		if !decodeImageQuote(q.Input, &req, "sourceAssetId sourceVersionId prompt layoutId variantId region") || !req.Region.valid() || !req.Accepts(req.Prompt) || strings.TrimSpace(req.Prompt) == "" || (req.SourceAssetID == "") == (req.SourceVersionID == "") {
			return nil, billing.InvalidRequest
		}
		p := EditImageParams{web: true, OwnerID: owner, ProjectID: project, ArtifactID: artifact}
		if req.SourceAssetID != "" {
			if !validQuoteUUID(req.SourceAssetID, &p.SourceAssetID) {
				return nil, billing.InvalidRequest
			}
		} else if !validQuoteUUID(req.SourceVersionID, &p.SourceVersionID) {
			return nil, billing.InvalidRequest
		}
		input = NormalizedGenerationInput{Kind: JobKindEdit, editPayload: editPayload{Region: req.Region}, billing: imagebilling.Selection{Source: imagebilling.Platform}, Prompt: req.Prompt, ArtifactID: doc, Selection: req.Selection}
		if err := h.service.resolveEditSource(ctx, p, &input); err != nil {
			return nil, quoteResourceError(err)
		}
	case "generate":
		var req GenerateImageReq
		if !decodeImageQuote(q.Input, &req, "targetId baseRevision prompt size quality styleId layoutId variantId locale outputLanguage analysisId contentMode contentVersion") || !req.Accepts(req.Prompt) || strings.TrimSpace(req.Prompt) == "" || strings.TrimSpace(req.TargetID) == "" || req.BaseRevision < 1 || req.StyleID != "" && h.DisableStyles {
			return nil, billing.InvalidRequest
		}
		if req.AnalysisID != "" {
			var id pgtype.UUID
			if !validQuoteUUID(req.AnalysisID, &id) {
				return nil, billing.InvalidRequest
			}
			if req.Locale == "" {
				req.Locale = "en"
			}
		}
		if len(spec) > 0 && validateTargetElementInSpec(spec, req.TargetID, req.BaseRevision) != nil {
			return nil, billing.NewError(409, "revision_conflict")
		}
		p := GenerateImageParams{OwnerID: scope.OwnerID, ProjectID: scope.ProjectID, ArtifactID: doc, TargetID: req.TargetID, BaseRevision: req.BaseRevision, Prompt: req.Prompt, Selection: req.Selection, Size: req.Size, Quality: req.Quality, DesignLocale: req.Locale, OutputLanguage: req.OutputLanguage, AnalysisID: req.AnalysisID}
		if req.ContentMode != "" || req.ContentVersion != 0 {
			p.ApprovedDesign, err = h.studio.prepare(ctx, contentScope{scope.OwnerID, scope.ProjectID, uuidToString(artifact)}, req)
			if err != nil {
				return nil, err
			}
		}
		input = generationInput(p, doc, imagebilling.Selection{Source: imagebilling.Platform})
	}
	item, err := prepareBillingItem(ctx, h.service, scope, input, false)
	if err != nil {
		return nil, err
	}
	return []billing.Item{item}, nil
}

func decodeImageQuote(data json.RawMessage, dst any, allowed string) bool {
	var fields map[string]json.RawMessage
	if json.Unmarshal(data, &fields) != nil || fields == nil {
		return false
	}
	known := strings.Fields(allowed)
	for name, value := range fields {
		if !slices.Contains(known, name) || bytes.Equal(value, []byte("null")) {
			return false
		}
	}
	return json.Unmarshal(data, dst) == nil
}

func validQuoteUUID(raw string, id *pgtype.UUID) bool {
	return len(raw) == 36 && id.Scan(raw) == nil && id.Bytes != [16]byte{}
}

func quoteResourceError(err error) error {
	switch {
	case errors.Is(err, ErrProjectNotFound), errors.Is(err, ErrAssetNotFound), errors.Is(err, pgx.ErrNoRows):
		return billing.NewError(404, "not_found")
	case errors.Is(err, ErrFileTooLarge):
		return billing.NewError(413, "file_too_large")
	case errors.Is(err, ErrInvalidMediaType):
		return billing.NewError(415, "unsupported_media_type")
	default:
		return billing.Unavailable
	}
}

func (w *JobWorker) preparePaidDispatch(ctx context.Context, job *Job, req *GenerateRequest) error {
	repo, ok := w.repo.(*DBRepository)
	if !ok || w.service == nil || !repo.wallet.Enabled() || repo.wallet != w.service.wallet {
		return billing.Unavailable
	}
	size, quality, err := repo.wallet.ForDispatch(ctx, job.paid.Owner, job.ID)
	if err != nil && !errors.Is(err, billing.QuoteMismatch) {
		return err
	}
	if err != nil || w.service.ProviderMode() != "real" || job.ProviderMode != "real" || job.isBYOK() || req.Prompt == "" {
		return &ClassifiedError{Code: "quote_mismatch", Message: "The approved image configuration is no longer available."}
	}
	req.Size, req.Quality = size, quality
	req.OnAccepted = func(id string, price *int64) error {
		return repo.wallet.Accepted(ctx, job.ID, id, price)
	}
	return nil
}

// The staging receipt and cost evidence belong to the same lease. A stale
// worker cannot change the amount used when finalization is retried.
func (r *DBRepository) stagePaidJobResult(ctx context.Context, id, lease, receipt string, res ImageResult) (bool, error) {
	var uuid pgtype.UUID
	if err := uuid.Scan(id); err != nil {
		return false, err
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(context.Background())
	_, err = r.queries.WithTx(tx).StageJobResult(ctx, dbgen.StageJobResultParams{
		ID: uuid, LeaseToken: pgtype.Text{String: lease, Valid: true}, StagedResultRef: pgtype.Text{String: receipt, Valid: true},
		ProviderJobID: pgtype.Text{String: res.ActualProviderJobID, Valid: res.ActualProviderJobID != ""},
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err = r.wallet.Stage(ctx, tx, id, res.ActualProviderJobID, res.SubmittedPriceVND, res.FinalPriceVND, res.ProviderModel); err != nil {
		return false, err
	}
	if err = tx.Commit(ctx); err != nil {
		return false, err
	}
	return true, nil
}

func (r *DBRepository) finishPaid(ctx context.Context, tx pgx.Tx, row dbgen.Job, success bool) error {
	if mapDBJobToJob(row).paid == nil {
		return nil
	}
	if !r.wallet.Enabled() {
		return billing.Unavailable
	}
	return r.wallet.Finish(ctx, tx, row.ID.String(), success)
}
