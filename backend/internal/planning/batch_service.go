package planning

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/artifacts"
	"infocraft.local/api/internal/editing"
	"infocraft.local/api/internal/images"
	"infocraft.local/api/internal/images/imagebilling"
	"infocraft.local/api/internal/layouts"
	"infocraft.local/api/internal/platform/dbgen"
)

// ImageJobs is the existing image workflow as a batch uses it. A batch never
// calls a provider itself: it reserves image jobs and reads their committed state.
type ImageJobs interface {
	ProviderMode() string
	ImageBillingProviders() []imagebilling.Provider
	GenerateImageAdvanced(ctx context.Context, params images.GenerateImageParams) (*images.Job, error)
	GetJobStatus(ctx context.Context, ownerID, jobID string) (*images.Job, string, error)
}

// ApprovedOutlineSource is the handoff from outline approval (S4-06). It reads
// an outline snapshot of the given artifact through db, which is the caller's
// transaction, and returns pgx.ErrNoRows when the snapshot does not exist.
type ApprovedOutlineSource interface {
	ApprovedOutline(ctx context.Context, db dbgen.DBTX, projectID, artifactID, outlineID pgtype.UUID) (ApprovedOutline, error)
}

// EnableGenerationBatches connects batches to the image workflow and to the
// approved outlines. Without both, batch routes stay closed.
func (s *Service) EnableGenerationBatches(imageJobs ImageJobs, outlines ApprovedOutlineSource) {
	s.imageJobs, s.outlines = imageJobs, outlines
	if s.pool != nil {
		s.documents = editing.NewService(s.pool)
	}
}

// SetBatchBYOKEnabled controls admission, never how persisted batches are billed.
// Configure before starting the coordinator or accepting requests.
func (s *Service) SetBatchBYOKEnabled(enabled bool) { s.batchBYOKEnabled = enabled }

func (s *Service) SetBatchStylesEnabled(enabled bool) { s.batchStylesDisabled = !enabled }

type batchCapability struct {
	GuidedEnabled   bool                    `json:"guidedEnabled"`
	Styles          []layouts.Style         `json:"styles,omitempty"`
	BYOKProviders   []imagebilling.Provider `json:"byokProviders,omitempty"`
	Enabled         bool                    `json:"enabled"`
	ProviderMode    string                  `json:"providerMode"`
	MaxPages        int                     `json:"maxPages"`
	CompilerVersion string                  `json:"compilerVersion"`
}

func (s *Service) batchCapability() batchCapability {
	mode := "unavailable"
	if s.imageJobs != nil && (s.imageJobs.ProviderMode() == "mock" || s.imageJobs.ProviderMode() == "real") {
		mode = s.imageJobs.ProviderMode()
	}
	var providers []imagebilling.Provider
	if s.batchBYOKEnabled && s.imageJobs != nil {
		providers = s.imageJobs.ImageBillingProviders()
	}
	var styles []layouts.Style
	if !s.batchStylesDisabled {
		styles = layouts.Styles()
	}
	enabled := s.enabled && s.pool != nil && s.documents != nil && s.outlines != nil && (mode != "unavailable" || len(providers) > 0)
	return batchCapability{
		GuidedEnabled: enabled,
		BYOKProviders: providers,
		Styles:        styles,
		Enabled:       enabled,
		ProviderMode:  mode, MaxPages: batchMaxPages, CompilerVersion: BatchCompilerVersion,
	}
}

var (
	errBatchCredential  = problem(http.StatusNotFound, "image_credential_not_found", "The selected image credential is unavailable.", false)
	errBatchUnavailable = problem(http.StatusServiceUnavailable, "generation_unavailable", "Image generation from an approved outline is unavailable.", true)
	errNotApproved      = problem(http.StatusUnprocessableEntity, "outline_not_approved", "Approve the outline before generating images.", false)
	errApprovalStale    = batchConflict("approval_stale", "The approved outline changed. Reload to see the current version.")
	errTargetGone       = batchConflict("target_unavailable", "The output artifact or its image frame is no longer available.")
	errTargetLocked     = batchConflict("target_locked", "The image frame is locked. Unlock it before saving the image.")
)

type batchInput struct {
	guidedChoices
	ProviderMode string `json:"providerMode,omitempty"`
	StyleID      string `json:"styleId,omitempty"`
	OutlineID    pgtype.UUID
	ContentHash  string
	Version      int64
	ImageBilling *imagebilling.Selection `json:"imageBilling,omitempty"`
}

// Empty style and implicit platform billing preserve legacy hashes.

func (input batchInput) fingerprint() ([]byte, error) {
	selection, err := imagebilling.Normalize(input.ImageBilling)
	if err != nil {
		return nil, invalidRequest("Invalid imageBilling selection.")
	}
	if selection.Source == imagebilling.Platform {
		input.ImageBilling = nil
	}
	return payloadHash(input)
}

// Check the selected source, not merely whether any provider is enabled.
// Only read the credential ID here. The image service validates the vault on
// each new page reservation, then resolves the secret just before dispatch.
func (c batchCapability) admit(ctx context.Context, q *dbgen.Queries, owner pgtype.UUID, billing *imagebilling.Selection) (dbgen.InsertGenerationBatchParams, error) {
	var params dbgen.InsertGenerationBatchParams
	if !c.Enabled {
		return params, errBatchUnavailable
	}
	if billing == nil || billing.Source == imagebilling.Platform {
		if c.ProviderMode == "unavailable" {
			return params, errBatchUnavailable
		}
		params.BillingSource, params.ProviderMode = string(imagebilling.Platform), c.ProviderMode
		return params, nil
	}
	if !slices.Contains(c.BYOKProviders, billing.Provider) {
		return params, errBatchUnavailable
	}
	id, ok := parseID(billing.CredentialID)
	if !ok || id.String() != billing.CredentialID {
		return params, errBatchCredential
	}
	_, err := q.LockActiveBatchCredential(ctx, dbgen.LockActiveBatchCredentialParams{
		ID: id, OwnerID: owner, Provider: string(billing.Provider),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return params, errBatchCredential
	}
	if err != nil {
		return params, err
	}
	params.BillingSource, params.ProviderMode = string(imagebilling.User), "real"
	params.BillingProvider, params.BillingCredentialID = string(billing.Provider), id
	return params, nil
}

func loadBatch(ctx context.Context, q *dbgen.Queries, row dbgen.GenerationBatch) (GenerationBatch, error) {
	pages, err := q.ListGenerationBatchPages(ctx, row.ID)
	if err != nil {
		return GenerationBatch{}, err
	}
	return batchFromRows(row, pages)
}

func snapshot[T any](data []byte, err error) (T, error) {
	var value T
	if err != nil {
		return value, referenceError(err)
	}
	return value, json.Unmarshal(data, &value)
}

// compileApproved checks that the outline is the approved one of the current
// workspace, loads the snapshots of its lineage and compiles the page prompts.
func (s *Service) compileApproved(ctx context.Context, tx pgx.Tx, q *dbgen.Queries, sc scope, input batchInput) ([]CompiledPage, error) {
	current, err := getWorkspace(ctx, q, sc)
	if err != nil {
		return nil, err
	}
	if current.Version != input.Version {
		return nil, versionConflict(current.Version)
	}
	if !current.ApprovedOutlineID.Valid {
		return nil, errNotApproved
	}
	if current.ApprovedOutlineID != input.OutlineID {
		return nil, errApprovalStale
	}
	outline, err := s.outlines.ApprovedOutline(ctx, tx, sc.project, sc.artifact, input.OutlineID)
	if err != nil {
		return nil, referenceError(err)
	}
	if outline.ID != input.OutlineID.String() || outline.Status != "approved" {
		return nil, errNotApproved
	}
	if outline.ContentHash != input.ContentHash {
		return nil, errApprovalStale
	}
	if input.Design != nil {
		if current.OutlineID != input.OutlineID || outline.SourceID != current.SourceID.String() ||
			outline.BriefID != current.BriefID.String() || outline.AnalysisID != current.AnalysisID.String() ||
			current.DirectionID.Valid || current.DirectionSetID.Valid || outline.DirectionID != "" || outline.DirectionSetID != "" {
			return nil, errApprovalStale
		}
		if input.Settings == nil || !describeGuidedContent(outline.Pages).validGenerationDesign(*input.Design) {
			return nil, invalidRequest("Invalid Guided design.")
		}
		if _, _, err := input.Settings.options(input.ImageBilling, len(outline.Pages) > 1); err != nil {
			return nil, err
		}
		return CompileGuidedPrompts(outline, *input.Design, input.Settings.AspectRatio)
	}
	if !current.DirectionID.Valid || outline.SourceID != current.SourceID.String() || outline.BriefID != current.BriefID.String() ||
		outline.AnalysisID != current.AnalysisID.String() || outline.DirectionSetID != current.DirectionSetID.String() ||
		outline.DirectionID != current.DirectionID.String {
		return nil, errInconsistent
	}
	savedBrief, err := snapshot[brief](q.GetPlanningBrief(ctx, dbgen.GetPlanningBriefParams{ProjectID: sc.project, ArtifactID: sc.artifact, ID: current.BriefID}))
	if err != nil {
		return nil, err
	}
	analysis, err := snapshot[Analysis](q.GetPlanningAnalysis(ctx, dbgen.GetPlanningAnalysisParams{ProjectID: sc.project, ArtifactID: sc.artifact, ID: current.AnalysisID}))
	if err != nil {
		return nil, err
	}
	set, err := snapshot[directionSet](q.GetPlanningDirectionSet(ctx, dbgen.GetPlanningDirectionSetParams{ProjectID: sc.project, ArtifactID: sc.artifact, ID: current.DirectionSetID}))
	if err != nil {
		return nil, err
	}
	if analysis.SourceID != outline.SourceID || analysis.BriefID != outline.BriefID || set.AnalysisID != outline.AnalysisID {
		return nil, errInconsistent
	}
	compile := BatchCompileInput{
		Outline: outline, MainMessage: analysis.MainMessage, Goal: savedBrief.Goal, Audience: savedBrief.Audience,
		Facts: make(map[string]string),
	}
	for _, direction := range set.Options {
		if direction.ID == outline.DirectionID {
			compile.Format = direction.Format
			compile.LayoutID = direction.LayoutID
		}
	}
	for _, unit := range analysis.Units {
		for _, fact := range unit.Facts {
			compile.Facts[fact.ID] = fact.Literal
		}
	}
	return CompileBatchPrompts(compile)
}

// prepareFrame adds the image frame that a generated page is later saved into.
// It is an ordinary document commit in the new artifact and applies no image.
func prepareFrame(title string) func(editing.Spec) (editing.Spec, error) {
	return func(spec editing.Spec) (editing.Spec, error) {
		altText := title
		if utf8.RuneCountInString(altText) > 200 {
			altText = string([]rune(altText)[:200])
		}
		spec.Elements = append(spec.Elements, map[string]any{
			"id": batchFrameID, "kind": "image", "assetId": nil, "fit": "contain", "altText": altText,
			"frame": map[string]any{"x": 0, "y": 0, "width": spec.Canvas["width"], "height": spec.Canvas["height"]},
			"locks": map[string]any{"position": false, "size": false, "content": false},
		})
		return spec, nil
	}
}

func (s *Service) fault(stage string) error {
	if s.batchFault == nil {
		return nil
	}
	return s.batchFault(stage)
}

// startBatch reserves a batch for an approved outline. The batch, its output
// artifacts with their image frames and the page mapping commit together or
// not at all; no image job exists before that commit.
func (s *Service) startBatch(ctx context.Context, sc scope, key pgtype.UUID, input batchInput) (GenerationBatch, error) {
	if s.pool == nil {
		return GenerationBatch{}, errUnavailable
	}
	hash, err := input.fingerprint()
	if err != nil {
		return GenerationBatch{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return GenerationBatch{}, err
	}
	defer tx.Rollback(context.Background())
	q := s.queries.WithTx(tx)
	if err := lockScope(ctx, q, sc); err != nil {
		return GenerationBatch{}, err
	}
	// A replay is answered before any freshness check, so a lost response
	// never turns into a conflict or a second allocation.
	existing, err := q.GetGenerationBatchByKey(ctx, dbgen.GetGenerationBatchByKeyParams{
		OwnerID: sc.owner, ProjectID: sc.project, ArtifactID: sc.artifact, IdempotencyKey: key,
	})
	if err == nil {
		if !bytes.Equal(existing.RequestHash, hash) {
			return GenerationBatch{}, errKeyConflict
		}
		return loadBatch(ctx, q, existing)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return GenerationBatch{}, err
	}
	if (s.batchStylesDisabled && input.StyleID != "") || !layouts.ValidStyle(input.StyleID) {
		return GenerationBatch{}, invalidRequest("Invalid styleId.")
	}
	capability := s.batchCapability()
	if input.Design != nil {
		if input.ImageBilling == nil || (input.ImageBilling.Source == imagebilling.User && input.ProviderMode != "") {
			return GenerationBatch{}, invalidRequest("Invalid Guided billing selection.")
		}
		if input.ImageBilling.Source != imagebilling.User && (input.ProviderMode == "" || input.ProviderMode != capability.ProviderMode || capability.ProviderMode == "unavailable") {
			return GenerationBatch{}, batchConflict("generation_unavailable", "Platform provider changed. Reload and confirm generation again.")
		}
	}
	params, err := capability.admit(ctx, q, sc.owner, input.ImageBilling)
	if err != nil {
		return GenerationBatch{}, err
	}
	compiled, err := s.compileApproved(ctx, tx, q, sc, input)
	if err != nil {
		return GenerationBatch{}, err
	}
	active, err := q.GetActiveGenerationBatch(ctx, sc.project)
	if err == nil {
		conflict := batchConflict("batch_active", "This project already has a generation run in progress.")
		conflict.details = map[string]any{"batchId": active.ID.String(), "artifactId": active.ArtifactID.String()}
		return GenerationBatch{}, conflict
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return GenerationBatch{}, err
	}
	params.ID, params.OwnerID, params.ProjectID, params.ArtifactID = newID(), sc.owner, sc.project, sc.artifact
	params.ApprovedOutlineID, params.ContentHash, params.BaseWorkspaceVersion = input.OutlineID, input.ContentHash, input.Version
	params.StyleID = input.StyleID
	params.CompilerVersion, params.IdempotencyKey, params.RequestHash = BatchCompilerVersion, key, hash
	row, err := q.InsertGenerationBatch(ctx, params)
	if err != nil {
		return GenerationBatch{}, err
	}
	for index, page := range compiled {
		name := page.Title
		if utf8.RuneCountInString(name) > 120 {
			name = string([]rune(name)[:120])
		}
		if err := s.fault("artifact"); err != nil {
			return GenerationBatch{}, err
		}
		output, err := artifacts.CreateTx(ctx, tx, sc.project, artifacts.Input{Name: &name, Prompt: &page.Prompt})
		if err != nil {
			return GenerationBatch{}, err
		}
		if err := s.fault("frame"); err != nil {
			return GenerationBatch{}, err
		}
		saved, err := s.documents.ForDocument(output.Artifact.ID).CommitTx(ctx, tx, sc.owner, sc.project, output.Artifact.Revision, prepareFrame(page.Title))
		if err != nil {
			return GenerationBatch{}, err
		}
		var prepared struct{ Revision int32 }
		if err := json.Unmarshal(saved, &prepared); err != nil {
			return GenerationBatch{}, err
		}
		snapshot, err := json.Marshal(pageSnapshot{page.DesignSnapshot, input.guidedChoices})
		if err != nil {
			return GenerationBatch{}, err
		}
		if err := q.InsertGenerationBatchPage(ctx, dbgen.InsertGenerationBatchPageParams{
			BatchID: row.ID, PageIndex: int32(index), PageID: page.PageID, Title: page.Title,
			OutputArtifactID: output.Artifact.ID, TargetID: batchFrameID, BaseRevision: prepared.Revision,
			Prompt: page.Prompt, PromptHash: page.PromptHash, LayoutID: page.LayoutID, DesignSnapshot: snapshot,
		}); err != nil {
			return GenerationBatch{}, err
		}
	}
	if err := s.fault("commit"); err != nil {
		return GenerationBatch{}, err
	}
	batch, err := loadBatch(ctx, q, row)
	if err != nil {
		return GenerationBatch{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return GenerationBatch{}, err
	}
	s.wakeBatches()
	return batch, nil
}

func (s *Service) getBatch(ctx context.Context, sc scope, id pgtype.UUID) (GenerationBatch, error) {
	if err := s.checkScope(ctx, sc); err != nil {
		return GenerationBatch{}, err
	}
	row, err := s.queries.GetGenerationBatch(ctx, dbgen.GetGenerationBatchParams{OwnerID: sc.owner, ProjectID: sc.project, ArtifactID: sc.artifact, ID: id})
	if err != nil {
		return GenerationBatch{}, err
	}
	return loadBatch(ctx, s.queries, row)
}

func (s *Service) listBatches(ctx context.Context, sc scope, limit int32) ([]GenerationBatch, error) {
	if err := s.checkScope(ctx, sc); err != nil {
		return nil, err
	}
	rows, err := s.queries.ListGenerationBatches(ctx, dbgen.ListGenerationBatchesParams{OwnerID: sc.owner, ProjectID: sc.project, ArtifactID: sc.artifact, PageSize: limit})
	if err != nil {
		return nil, err
	}
	items := make([]GenerationBatch, 0, len(rows))
	for _, row := range rows {
		item, err := loadBatch(ctx, s.queries, row)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

func lockBatch(ctx context.Context, q *dbgen.Queries, sc scope, id pgtype.UUID) (dbgen.GenerationBatch, []dbgen.GenerationBatchPage, error) {
	row, err := q.LockGenerationBatch(ctx, dbgen.LockGenerationBatchParams{OwnerID: sc.owner, ProjectID: sc.project, ArtifactID: sc.artifact, ID: id})
	if err != nil {
		return row, nil, err
	}
	pages, err := q.ListGenerationBatchPages(ctx, id)
	return row, pages, err
}

func savePage(ctx context.Context, q *dbgen.Queries, p dbgen.GenerationBatchPage) error {
	return q.SaveGenerationBatchPage(ctx, dbgen.SaveGenerationBatchPageParams{
		BatchID: p.BatchID, PageID: p.PageID, BaseRevision: p.BaseRevision, Attempt: p.Attempt,
		ImageIdempotencyKey: p.ImageIdempotencyKey, ImageJobID: p.ImageJobID, AssetID: p.AssetID, State: p.State,
		Error: p.Error, Application: p.Application, AppliedRevision: p.AppliedRevision, ApplyIdempotencyKey: p.ApplyIdempotencyKey,
	})
}

// saveBatch writes the page rows and the status decided under the batch lock.
func saveBatch(ctx context.Context, q *dbgen.Queries, row dbgen.GenerationBatch, pages []dbgen.GenerationBatchPage, status string) (GenerationBatch, error) {
	for _, page := range pages {
		if err := savePage(ctx, q, page); err != nil {
			return GenerationBatch{}, err
		}
	}
	if status != row.Status {
		var err error
		if row, err = q.SetGenerationBatchStatus(ctx, dbgen.SetGenerationBatchStatusParams{ID: row.ID, Status: status}); err != nil {
			return GenerationBatch{}, err
		}
	}
	return loadBatch(ctx, q, row)
}

type batchControl struct {
	BatchID pgtype.UUID
	Action  string
	PageID  string
}

func (s *Service) controlBatch(ctx context.Context, sc scope, key pgtype.UUID, input batchControl) (GenerationBatch, error) {
	batch, err := mutate(ctx, s, sc, "batch_control", key, input, func(q *dbgen.Queries) (GenerationBatch, error) {
		row, pages, err := lockBatch(ctx, q, sc, input.BatchID)
		if err != nil {
			return GenerationBatch{}, err
		}
		status, err := controlBatch(row.Status, pages, input.Action, input.PageID)
		if err != nil {
			return GenerationBatch{}, err
		}
		return saveBatch(ctx, q, row, pages, status)
	})
	if err == nil {
		s.wakeBatches()
	}
	return batch, err
}

type frameState struct {
	revision int32
	asset    string
	locked   bool
}

// readFrame reads the image frame of an output artifact inside tx. With lock
// set the document row stays locked until the transaction ends.
func readFrame(ctx context.Context, tx pgx.Tx, project, artifact pgtype.UUID, target string, lock bool) (frameState, json.RawMessage, error) {
	query := `SELECT revision, spec FROM public.documents WHERE id=$1 AND project_id=$2`
	if lock {
		query += ` FOR UPDATE`
	}
	var state frameState
	var raw json.RawMessage
	if err := tx.QueryRow(ctx, query, artifact, project).Scan(&state.revision, &raw); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return state, nil, errTargetGone
		}
		return state, nil, err
	}
	var spec struct {
		Elements []struct {
			ID      string  `json:"id"`
			Kind    string  `json:"kind"`
			AssetID *string `json:"assetId"`
			Locks   struct {
				Content bool `json:"content"`
			} `json:"locks"`
		} `json:"elements"`
	}
	if err := json.Unmarshal(raw, &spec); err != nil {
		return state, nil, err
	}
	for _, element := range spec.Elements {
		if element.ID == target && element.Kind == "image" {
			if element.AssetID != nil {
				state.asset = *element.AssetID
			}
			state.locked = element.Locks.Content
			return state, raw, nil
		}
	}
	return state, nil, errTargetGone
}

// applyPage saves the generated image of one page into its output artifact.
// The asset and the target come from the batch mapping, never from the client.
func (s *Service) applyPage(ctx context.Context, sc scope, batchID pgtype.UUID, pageID string, key pgtype.UUID, baseRevision int32) (GenerationBatch, json.RawMessage, error) {
	if s.pool == nil || s.documents == nil {
		return GenerationBatch{}, nil, errUnavailable
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return GenerationBatch{}, nil, err
	}
	defer tx.Rollback(context.Background())
	q := s.queries.WithTx(tx)
	if err := lockScope(ctx, q, sc); err != nil {
		return GenerationBatch{}, nil, err
	}
	row, pages, err := lockBatch(ctx, q, sc, batchID)
	if err != nil {
		return GenerationBatch{}, nil, err
	}
	var page *dbgen.GenerationBatchPage
	for i := range pages {
		if pages[i].PageID == pageID {
			page = &pages[i]
		}
	}
	if page == nil {
		return GenerationBatch{}, nil, pgx.ErrNoRows
	}
	if page.State != pageSucceeded {
		return GenerationBatch{}, nil, batchConflict("page_not_ready", "This page has no generated image to save yet.")
	}
	frame, document, err := readFrame(ctx, tx, sc.project, page.OutputArtifactID, page.TargetID, true)
	if err != nil {
		return GenerationBatch{}, nil, err
	}
	replay := page.Application == "applied" && page.ApplyIdempotencyKey == key
	if !replay && frame.asset != page.AssetID.String() {
		if frame.revision != baseRevision {
			conflict := batchConflict("revision_conflict", "The output artifact changed in another session.")
			conflict.details = map[string]any{"currentRevision": frame.revision}
			return GenerationBatch{}, nil, conflict
		}
		if frame.locked {
			return GenerationBatch{}, nil, errTargetLocked
		}
		document, err = s.documents.ForDocument(page.OutputArtifactID).CommitTx(ctx, tx, sc.owner, sc.project, baseRevision, func(spec editing.Spec) (editing.Spec, error) {
			for _, element := range spec.Elements {
				if element["id"] == page.TargetID {
					element["assetId"] = page.AssetID.String()
					delete(element, "imageVersionId")
				}
			}
			return spec, nil
		})
		var invalid *editing.InvalidDocument
		if errors.As(err, &invalid) {
			return GenerationBatch{}, nil, errTargetGone
		}
		if err != nil {
			return GenerationBatch{}, nil, err
		}
		frame.revision++
	}
	// An image that is already in the frame is recorded without a new revision.
	if page.Application != "applied" {
		page.Application, page.ApplyIdempotencyKey = "applied", key
		page.AppliedRevision = pgtype.Int4{Int32: frame.revision, Valid: true}
		if err := savePage(ctx, q, *page); err != nil {
			return GenerationBatch{}, nil, err
		}
	}
	batch, err := loadBatch(ctx, q, row)
	if err != nil {
		return GenerationBatch{}, nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return GenerationBatch{}, nil, err
	}
	return batch, document, nil
}
