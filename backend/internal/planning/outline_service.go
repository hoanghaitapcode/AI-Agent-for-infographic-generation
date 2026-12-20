package planning

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/platform/dbgen"
	"infocraft.local/api/internal/platform/httpapi"
)

type outlineJobInput struct {
	AnalysisID     pgtype.UUID
	BriefID        pgtype.UUID
	DirectionSetID pgtype.UUID
	DirectionID    pgtype.Text
	Version        int64
}

func (s *Service) enqueueOutline(ctx context.Context, sc scope, key pgtype.UUID, input outlineJobInput) (job, error) {
	if s.pool == nil {
		return job{}, errUnavailable
	}
	hash, err := payloadHash(input)
	if err != nil {
		return job{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return job{}, err
	}
	defer tx.Rollback(context.Background())
	q := s.queries.WithTx(tx)
	if err := lockScope(ctx, q, sc); err != nil {
		return job{}, err
	}

	existing, err := q.GetPlanningJobByKey(ctx, dbgen.GetPlanningJobByKeyParams{
		OwnerID: sc.owner, ProjectID: sc.project, ArtifactID: sc.artifact, Kind: "outline", IdempotencyKey: key,
	})
	if err == nil {
		if !bytes.Equal(existing.RequestHash, hash) {
			return job{}, errKeyConflict
		}
		return jobFromRow(existing)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return job{}, err
	}
	if !s.enabled {
		return job{}, errUnavailable
	}
	if s.outlineProvider == nil {
		return job{}, problem(http.StatusServiceUnavailable, "text_provider_unavailable", "The outline provider is unavailable.", true)
	}

	current, err := getWorkspace(ctx, q, sc)
	if err != nil {
		return job{}, err
	}
	if current.Version != input.Version {
		return job{}, versionConflict(current.Version)
	}

	// Verify analysis existence and lineage
	analysisData, err := q.GetPlanningAnalysis(ctx, dbgen.GetPlanningAnalysisParams{
		ProjectID: sc.project, ArtifactID: sc.artifact, ID: input.AnalysisID,
	})
	if err != nil {
		return job{}, referenceError(err)
	}
	var analysis Analysis
	if err := json.Unmarshal(analysisData, &analysis); err != nil {
		return job{}, err
	}
	if analysis.BriefID != input.BriefID.String() {
		return job{}, errInconsistent
	}
	// A replacement may be prepared before binding, but only for the latest
	// content analysis based on the current workspace, including before first save.
	if current.AnalysisID != input.AnalysisID && current.AnalysisID.Valid && analysis.Evaluation != nil &&
		!input.DirectionSetID.Valid && !input.DirectionID.Valid {
		sourceID, ok := parseID(analysis.SourceID)
		if !ok {
			return job{}, errInconsistent
		}
		refs := workspaceInput{SourceID: sourceID, AnalysisID: input.AnalysisID, BriefID: input.BriefID}
		if err := validateWorkspaceRefs(ctx, q, sc, current, &refs); err != nil {
			return job{}, err
		}
	} else if current.AnalysisID != input.AnalysisID || current.BriefID != input.BriefID ||
		current.DirectionSetID != input.DirectionSetID || current.DirectionID != input.DirectionID ||
		analysis.SourceID != current.SourceID.String() {
		return job{}, errInconsistent
	}

	if analysis.Evaluation != nil && analysis.Evaluation.Decision == "clarify" {
		return job{}, invalidRequest("Clarify before generating an outline.")
	}
	// Verify brief existence
	if _, err := q.GetPlanningBrief(ctx, dbgen.GetPlanningBriefParams{
		ProjectID: sc.project, ArtifactID: sc.artifact, ID: input.BriefID,
	}); err != nil {
		return job{}, referenceError(err)
	}

	if _, err := resolveDirection(ctx, q, sc, workspaceInput{
		AnalysisID: input.AnalysisID, BriefID: input.BriefID,
		DirectionSetID: input.DirectionSetID, DirectionID: input.DirectionID,
	}); err != nil {
		return job{}, err
	}

	if err := q.LockPlanningAdmission(ctx, sc.owner); err != nil {
		return job{}, err
	}
	active, err := q.CountActivePlanningJobs(ctx, sc.owner)
	if err != nil {
		return job{}, err
	}
	if active >= 2 {
		return job{}, problem(http.StatusTooManyRequests, "planning_limit_reached", "Wait for a planning job to finish.", true)
	}

	row, err := q.InsertPlanningOutlineJob(ctx, dbgen.InsertPlanningOutlineJobParams{
		ID: newID(), OwnerID: sc.owner, ProjectID: sc.project, ArtifactID: sc.artifact,
		IdempotencyKey: key, RequestHash: hash, BaseWorkspaceVersion: input.Version,
		AnalysisID: input.AnalysisID, BriefID: input.BriefID, DirectionSetID: input.DirectionSetID,
		DirectionID: input.DirectionID, ProviderMode: s.outlineProvider.Mode(),
	})
	if err != nil {
		return job{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return job{}, err
	}
	return jobFromRow(row)
}

func (s *Service) enqueueOutlineHandler(w http.ResponseWriter, r *http.Request, sc scope) {
	f := readFields(w, r, "analysisId", "briefId", "mode", "directionSetId", "directionId", "baseWorkspaceVersion", "idempotencyKey")
	input := outlineJobInput{
		AnalysisID: f.uuid("analysisId", false),
		BriefID:    f.uuid("briefId", false),
		Version:    f.version(),
	}
	if _, hasMode := f.values["mode"]; hasMode {
		var mode string
		f.read("mode", &mode, false)
		if f.err == nil && (mode != "content-first" || f.values["directionSetId"] != nil || f.values["directionId"] != nil) {
			f.err = invalidRequest("Use content-first mode without direction fields, or omit mode and provide both direction fields.")
		}
	} else {
		input.DirectionSetID = f.uuid("directionSetId", false)
		var directionID string
		f.read("directionId", &directionID, false)
		if f.err == nil && !localDirectionID.MatchString(directionID) {
			f.err = invalidRequest("Invalid direction ID.")
		}
		input.DirectionID = pgtype.Text{String: directionID, Valid: true}
	}
	key := f.uuid("idempotencyKey", false)
	if f.err != nil {
		respondProblem(w, r, f.err)
		return
	}
	job, err := s.enqueueOutline(r.Context(), sc, key, input)
	respondValue(w, r, http.StatusAccepted, "job", job, err)
}

func (s *Service) outlineHandler(w http.ResponseWriter, r *http.Request, sc scope) {
	id, ok := parseID(chi.URLParam(r, "resourceId"))
	if !ok {
		respondProblem(w, r, invalidRequest("Invalid outline ID."))
		return
	}
	if err := s.checkScope(r.Context(), sc); err != nil {
		respondProblem(w, r, err)
		return
	}
	data, err := s.queries.GetPlanningOutline(r.Context(), dbgen.GetPlanningOutlineParams{
		ProjectID: sc.project, ArtifactID: sc.artifact, ID: id,
	})
	if err != nil {
		respondProblem(w, r, err)
		return
	}
	var stored struct {
		Outline
		Issues []Issue `json:"issues"`
	}
	if err := json.Unmarshal(data, &stored); err != nil {
		respondProblem(w, r, err)
		return
	}
	if stored.Issues == nil {
		stored.Issues = []Issue{}
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{
		"outline": stored.Outline,
		"issues":  stored.Issues,
	})
}

// ApprovedOutline satisfies ApprovedOutlineSource for S4-07 batch compiler.
func (s *Service) ApprovedOutline(ctx context.Context, db dbgen.DBTX, projectID, artifactID, outlineID pgtype.UUID) (ApprovedOutline, error) {
	q := s.queries
	if db != nil {
		q = dbgen.New(db)
	}
	data, err := q.GetPlanningOutline(ctx, dbgen.GetPlanningOutlineParams{
		ProjectID: projectID, ArtifactID: artifactID, ID: outlineID,
	})
	if err != nil {
		return ApprovedOutline{}, err
	}
	var stored struct {
		ApprovedOutline
	}
	if err := json.Unmarshal(data, &stored.ApprovedOutline); err != nil {
		return ApprovedOutline{}, err
	}
	if stored.SchemaVersion == structuredVersion {
		var full Outline
		if err := json.Unmarshal(data, &full); err != nil {
			return ApprovedOutline{}, err
		}
		if full.draftHash() != full.ContentHash {
			return ApprovedOutline{}, errApprovalStale
		}
	}
	return stored.ApprovedOutline, nil
}

type saveOutlineDraftInput struct {
	ParentOutlineID pgtype.UUID    `json:"parentOutlineId"`
	Content         OutlineContent `json:"content"`
	Version         int64          `json:"baseWorkspaceVersion"`
}

type outlineMutationResult struct {
	Outline   Outline   `json:"outline"`
	Workspace workspace `json:"workspace"`
	Issues    []Issue   `json:"issues"`
}

func (s *Service) saveOutlineDraft(ctx context.Context, sc scope, key pgtype.UUID, input saveOutlineDraftInput) (outlineMutationResult, error) {
	return mutate(ctx, s, sc, "save_outline_draft", key, input, func(q *dbgen.Queries) (outlineMutationResult, error) {
		current, err := getWorkspace(ctx, q, sc)
		if err != nil {
			return outlineMutationResult{}, err
		}
		if current.Version != input.Version {
			return outlineMutationResult{}, versionConflict(current.Version)
		}
		if !current.SourceID.Valid || !current.AnalysisID.Valid || !current.BriefID.Valid || current.DirectionSetID.Valid != current.DirectionID.Valid {
			return outlineMutationResult{}, errInconsistent
		}

		// Validate parentOutlineId
		var parentSnapshot *Outline
		if input.ParentOutlineID.Valid {
			parentData, err := q.GetPlanningOutline(ctx, dbgen.GetPlanningOutlineParams{
				ProjectID: sc.project, ArtifactID: sc.artifact, ID: input.ParentOutlineID,
			})
			if err != nil {
				return outlineMutationResult{}, referenceError(err)
			}
			var parent Outline
			if err := json.Unmarshal(parentData, &parent); err != nil {
				return outlineMutationResult{}, err
			}
			if parent.SourceID != current.SourceID.String() || parent.AnalysisID != current.AnalysisID.String() ||
				parent.BriefID != current.BriefID.String() ||
				parent.DirectionSetID != current.DirectionSetID.String() ||
				parent.DirectionID != current.DirectionID.String {
				return outlineMutationResult{}, errInconsistent
			}
			isActive := current.OutlineID.Valid && current.OutlineID == input.ParentOutlineID
			isApproved := current.ApprovedOutlineID.Valid && current.ApprovedOutlineID == input.ParentOutlineID
			if !isActive && !isApproved {
				origin, err := q.GetPlanningOutlineOrigin(ctx, dbgen.GetPlanningOutlineOriginParams{
					OwnerID: sc.owner, ProjectID: sc.project, ArtifactID: sc.artifact, ResultID: input.ParentOutlineID,
				})
				if err != nil {
					return outlineMutationResult{}, errInconsistent
				}
				if origin.AnalysisID != current.AnalysisID || origin.BriefID != current.BriefID ||
					origin.DirectionSetID != current.DirectionSetID || origin.DirectionID != current.DirectionID {
					return outlineMutationResult{}, errInconsistent
				}
			}
			if parent.SchemaVersion == structuredVersion && current.OutlineID.Valid && !isActive {
				return outlineMutationResult{}, errInconsistent
			}
			parentSnapshot = &parent
		} else if current.OutlineID.Valid || !current.DirectionSetID.Valid {
			return outlineMutationResult{}, invalidRequest("A candidate or active outline is required as parentOutlineId.")
		}

		// Fetch Analysis
		analysisData, err := q.GetPlanningAnalysis(ctx, dbgen.GetPlanningAnalysisParams{
			ProjectID: sc.project, ArtifactID: sc.artifact, ID: current.AnalysisID,
		})
		if err != nil {
			return outlineMutationResult{}, referenceError(err)
		}
		var analysis Analysis
		if err := json.Unmarshal(analysisData, &analysis); err != nil {
			return outlineMutationResult{}, err
		}

		if analysis.SourceID != current.SourceID.String() || analysis.BriefID != current.BriefID.String() {
			return outlineMutationResult{}, errInconsistent
		}

		direction, err := resolveDirection(ctx, q, sc, workspaceInput{
			AnalysisID: current.AnalysisID, BriefID: current.BriefID,
			DirectionSetID: current.DirectionSetID, DirectionID: current.DirectionID,
		})
		if err != nil {
			return outlineMutationResult{}, err
		}
		if current.DirectionSetID.Valid && parentSnapshot != nil {
			if parentSnapshot.Style != "" {
				direction.Style = parentSnapshot.Style
			}
			if parentSnapshot.Palette != "" {
				direction.Palette = parentSnapshot.Palette
			}
		}

		parentSnapshot.ensureSourceItems(analysis)
		if input.Content.Supplement != nil {
			if parentSnapshot == nil || parentSnapshot.SchemaVersion != structuredVersion {
				return outlineMutationResult{}, errReferences
			}
			if _, _, err := applySupplement(ctx, q, sc, parentSnapshot, *input.Content.Supplement); err != nil {
				return outlineMutationResult{}, err
			}
		}
		issues, err := prepareDraft(analysis, parentSnapshot, &input.Content)
		if err != nil {
			return outlineMutationResult{}, err
		}

		requiredIDs := make([]string, 0)
		for _, u := range analysis.Units {
			if u.Priority == "required" {
				requiredIDs = append(requiredIDs, u.ID)
			}
		}

		newIDVal := newID()

		outline := Outline{
			StructuredMetadata: input.Content.StructuredMetadata,
			ID:                 newIDVal.String(),
			ParentOutlineID:    input.ParentOutlineID.String(),
			ProjectID:          sc.project.String(),
			ArtifactID:         sc.artifact.String(),
			CreatedAt:          time.Now().UTC(),
			Status:             "draft",
			SourceID:           current.SourceID.String(),
			BriefID:            current.BriefID.String(),
			AnalysisID:         current.AnalysisID.String(),
			DirectionSetID:     current.DirectionSetID.String(),
			DirectionID:        current.DirectionID.String,
			Style:              direction.Style,
			Palette:            direction.Palette,
			Pages:              input.Content.Pages,
			RequiredUnitIDs:    requiredIDs,
			OmittedUnits:       input.Content.OmittedUnits,
			Repetitions:        input.Content.Repetitions,
			Acknowledgments:    input.Content.Acknowledgments,
		}
		if !current.DirectionSetID.Valid && outline.Brief == nil {
			b, err := snapshot[brief](q.GetPlanningBrief(ctx, dbgen.GetPlanningBriefParams{ProjectID: sc.project, ArtifactID: sc.artifact, ID: current.BriefID}))
			if err != nil {
				return outlineMutationResult{}, err
			}
			outline.Brief = &b.briefContent
		}
		outline.setDraftHash(!current.DirectionSetID.Valid)
		if outline.OmittedUnits == nil {
			outline.OmittedUnits = []OmittedUnit{}
		}
		if outline.Repetitions == nil {
			outline.Repetitions = []RepetitionUnit{}
		}
		if outline.Acknowledgments == nil {
			outline.Acknowledgments = []string{}
		}

		snapshotData, err := json.Marshal(struct {
			Outline
			Issues []Issue `json:"issues"`
		}{Outline: outline, Issues: issues})
		if err != nil {
			return outlineMutationResult{}, err
		}

		if err := q.InsertPlanningOutline(ctx, dbgen.InsertPlanningOutlineParams{
			ID:             newIDVal,
			ProjectID:      sc.project,
			ArtifactID:     sc.artifact,
			AnalysisID:     current.AnalysisID,
			BriefID:        current.BriefID,
			DirectionSetID: current.DirectionSetID,
			DirectionID:    current.DirectionID,
			Snapshot:       snapshotData,
		}); err != nil {
			return outlineMutationResult{}, err
		}

		wsRow, err := q.SavePlanningWorkspace(ctx, dbgen.SavePlanningWorkspaceParams{
			ProjectID:         sc.project,
			ArtifactID:        sc.artifact,
			Version:           current.Version + 1,
			SourceID:          current.SourceID,
			BriefID:           current.BriefID,
			AnalysisID:        current.AnalysisID,
			DirectionSetID:    current.DirectionSetID,
			DirectionID:       current.DirectionID,
			OutlineID:         newIDVal,
			ApprovedOutlineID: pgtype.UUID{}, // clear active approval!
		})
		if err != nil {
			return outlineMutationResult{}, err
		}

		return outlineMutationResult{
			Outline:   outline,
			Workspace: workspaceFromRow(wsRow),
			Issues:    issues,
		}, nil
	})
}

func validateOutlineDraftStructure(analysis Analysis, content OutlineContent) error {
	numPages := len(content.Pages)
	if numPages < 1 || numPages > 5 {
		return invalidRequest(fmt.Sprintf("Page count must be 1 to 5, got %d.", numPages))
	}
	pageIDs := make(map[string]bool)
	sectionIDs := make(map[string]bool)
	totalSections := 0

	analysisUnits := make(map[string]Unit)
	analysisFacts := make(map[string]Fact)
	for _, u := range analysis.Units {
		analysisUnits[u.ID] = u
		for _, f := range u.Facts {
			analysisFacts[f.ID] = f
		}
	}

	for pIdx, page := range content.Pages {
		pID := strings.TrimSpace(page.ID)
		if pID == "" || !localIDPattern.MatchString(pID) {
			return invalidRequest(fmt.Sprintf("Page %d has invalid ID %q.", pIdx+1, page.ID))
		}
		if pageIDs[pID] {
			return invalidRequest(fmt.Sprintf("Duplicate page ID %q.", pID))
		}
		pageIDs[pID] = true

		title := strings.TrimSpace(page.Title)
		if title == "" {
			return invalidRequest(fmt.Sprintf("Page %s has an empty title.", pID))
		}
		if utf8.RuneCountInString(title) > 300 {
			return invalidRequest(fmt.Sprintf("Page %s title exceeds 300 code points.", pID))
		}
		if len(page.Sections) == 0 {
			return invalidRequest(fmt.Sprintf("Page %s has no sections.", pID))
		}

		pageCopy := utf8.RuneCountInString(title)
		for sIdx, sec := range page.Sections {
			totalSections++
			sID := strings.TrimSpace(sec.ID)
			if sID == "" || !localIDPattern.MatchString(sID) {
				return invalidRequest(fmt.Sprintf("Section %d on page %s has invalid ID %q.", sIdx+1, pID, sec.ID))
			}
			if sectionIDs[sID] {
				return invalidRequest(fmt.Sprintf("Duplicate section ID %q.", sID))
			}
			sectionIDs[sID] = true

			heading := strings.TrimSpace(sec.Heading)
			text := strings.TrimSpace(sec.Text)
			if heading == "" && text == "" {
				return invalidRequest(fmt.Sprintf("Section %s has neither heading nor text.", sID))
			}
			if utf8.RuneCountInString(heading) > 300 {
				return invalidRequest(fmt.Sprintf("Section %s heading exceeds 300 code points.", sID))
			}
			if utf8.RuneCountInString(text) > 1000 {
				return invalidRequest(fmt.Sprintf("Section %s text exceeds 1000 code points.", sID))
			}
			pageCopy += utf8.RuneCountInString(heading) + utf8.RuneCountInString(text)

			// Validate references
			for _, uID := range sec.UnitIDs {
				if _, ok := analysisUnits[uID]; !ok {
					return errReferences
				}
			}
			for _, fID := range sec.PreservedFactIDs {
				fact, ok := analysisFacts[fID]
				if !ok {
					return errReferences
				}
				combined := heading + " " + text
				if !strings.Contains(combined, fact.Literal) {
					return problem(http.StatusUnprocessableEntity, "fake_evidence",
						fmt.Sprintf("Section %s references fact %q but does not contain literal %q.", sID, fID, fact.Literal), false)
				}
			}
		}

		if pageCopy > MaxCopyPerPage {
			return problem(http.StatusBadRequest, "copy_limit_exceeded",
				fmt.Sprintf("Page %s copy (%d code points) exceeds maximum of %d.", pID, pageCopy, MaxCopyPerPage), false)
		}
	}

	if totalSections > MaxSectionsTotal {
		return invalidRequest(fmt.Sprintf("Total sections (%d) exceeds limit of %d.", totalSections, MaxSectionsTotal))
	}

	return nil
}

func deriveDraftIssues(analysis Analysis, content OutlineContent) []Issue {
	issues := []Issue{}
	coveredUnits := make(map[string]int)
	for _, p := range content.Pages {
		for _, s := range p.Sections {
			for _, uID := range s.UnitIDs {
				coveredUnits[uID]++
			}
		}
	}

	for _, u := range analysis.Units {
		if u.Priority == "required" && coveredUnits[u.ID] == 0 {
			issues = append(issues, Issue{
				Code:     "required_unit_missing",
				Message:  fmt.Sprintf("Ý bắt buộc '%s' chưa được đưa vào ảnh nào.", u.ID),
				Severity: "warning",
				UnitID:   u.ID,
			})
		}
	}

	omittedMap := make(map[string]string)
	for _, o := range content.OmittedUnits {
		omittedMap[o.UnitID] = o.Reason
	}
	for _, u := range analysis.Units {
		if u.Priority == "optional" && coveredUnits[u.ID] == 0 {
			reason := omittedMap[u.ID]
			if reason == "" {
				reason = "Chưa ghi lý do bỏ qua"
			}
			issues = append(issues, Issue{
				Code:     "optional_unit_omitted",
				Message:  fmt.Sprintf("Ý '%s' được bỏ qua: %s", u.ID, reason),
				Severity: "warning",
				UnitID:   u.ID,
			})
		}
	}

	for _, p := range content.Pages {
		for _, s := range p.Sections {
			if s.Origin == "user" {
				issues = append(issues, Issue{
					Code:      "user_origin_review",
					Message:   fmt.Sprintf("Mục '%s' chứa nội dung tùy chỉnh hoặc do người dùng sửa (origin=user)", s.ID),
					Severity:  "warning",
					PageID:    p.ID,
					SectionID: s.ID,
				})
			}
		}
	}

	repMap := make(map[string]string)
	for _, r := range content.Repetitions {
		repMap[r.UnitID] = r.Reason
	}
	for uID, count := range coveredUnits {
		if count > 1 {
			if _, hasReason := repMap[uID]; !hasReason {
				issues = append(issues, Issue{
					Code:     "repetition_undeclared",
					Message:  fmt.Sprintf("Ý '%s' xuất hiện %d lần nhưng chưa ghi rõ lý do lặp.", uID, count),
					Severity: "warning",
					UnitID:   uID,
				})
			}
		}
	}

	for _, amb := range analysis.Ambiguities {
		issues = append(issues, Issue{
			Code:     "ambiguity_present",
			Message:  amb.Message,
			Severity: "warning",
			UnitID:   strings.Join(amb.UnitIDs, ","),
		})
	}

	for _, noteIdx := range analysis.UnmetMustKeepNotes {
		issues = append(issues, Issue{
			Code:     "unmet_note",
			Message:  fmt.Sprintf("Yêu cầu cần giữ thứ %d không tìm thấy trong bài viết gốc", noteIdx+1),
			Severity: "warning",
		})
	}

	return issues
}

func (s *Service) saveOutlineDraftHandler(w http.ResponseWriter, r *http.Request, sc scope) {
	f := readFields(w, r, "parentOutlineId", "content", "baseWorkspaceVersion", "idempotencyKey")
	var content OutlineContent
	f.read("content", &content, false)
	parentID := f.uuid("parentOutlineId", true)
	version := f.version()
	key := f.uuid("idempotencyKey", false)
	if f.err != nil {
		respondProblem(w, r, f.err)
		return
	}
	input := saveOutlineDraftInput{
		ParentOutlineID: parentID,
		Content:         content,
		Version:         version,
	}
	res, err := s.saveOutlineDraft(r.Context(), sc, key, input)
	if err != nil {
		respondProblem(w, r, err)
		return
	}
	// Older idempotency records may have encoded a clean draft's issues as null.
	if res.Issues == nil {
		res.Issues = []Issue{}
	}
	httpapi.JSON(w, http.StatusCreated, res)
}

type approveOutlineInput struct {
	OutlineID       string   `json:"outlineId"`
	ContentHash     string   `json:"contentHash"`
	Version         int64    `json:"baseWorkspaceVersion"`
	Acknowledgments []string `json:"acknowledgments"`
}

func (s *Service) approveOutline(ctx context.Context, sc scope, outlineID pgtype.UUID, key pgtype.UUID, input approveOutlineInput) (outlineMutationResult, error) {
	input.OutlineID = outlineID.String()
	return mutate(ctx, s, sc, "approve_outline", key, input, func(q *dbgen.Queries) (outlineMutationResult, error) {
		current, err := getWorkspace(ctx, q, sc)
		if err != nil {
			return outlineMutationResult{}, err
		}
		if current.Version != input.Version {
			return outlineMutationResult{}, versionConflict(current.Version)
		}
		if !current.OutlineID.Valid || current.OutlineID != outlineID {
			return outlineMutationResult{}, problem(http.StatusConflict, "outline_conflict", "The outline is not the active draft.", false)
		}
		if current.ApprovedOutlineID.Valid && current.ApprovedOutlineID == outlineID {
			return outlineMutationResult{}, problem(http.StatusConflict, "approval_stale", "This outline has already been approved.", false)
		}

		outlineData, err := q.GetPlanningOutline(ctx, dbgen.GetPlanningOutlineParams{
			ProjectID: sc.project, ArtifactID: sc.artifact, ID: outlineID,
		})
		if err != nil {
			return outlineMutationResult{}, referenceError(err)
		}
		var stored struct {
			Outline
			Issues []Issue `json:"issues"`
		}
		if err := json.Unmarshal(outlineData, &stored); err != nil {
			return outlineMutationResult{}, err
		}

		if stored.Status != "draft" || stored.ID != outlineID.String() || stored.ProjectID != sc.project.String() || stored.ArtifactID != sc.artifact.String() ||
			stored.SourceID != current.SourceID.String() || stored.BriefID != current.BriefID.String() || stored.AnalysisID != current.AnalysisID.String() {
			return outlineMutationResult{}, errInconsistent
		}
		if stored.Outline.ContentHash != input.ContentHash || stored.draftHash() != input.ContentHash {
			return outlineMutationResult{}, problem(http.StatusConflict, "content_hash_mismatch", "The outline content has changed since you reviewed it.", false)
		}
		structured := stored.SchemaVersion == structuredVersion
		if current.DirectionSetID.Valid != current.DirectionID.Valid || stored.DirectionSetID != current.DirectionSetID.String() || stored.DirectionID != current.DirectionID.String ||
			!current.DirectionSetID.Valid && (!structured && stored.ContentHashVersion != contentHashV2 || stored.Brief == nil || stored.ParentOutlineID == "") {
			return outlineMutationResult{}, errInconsistent
		}
		if stored.ParentOutlineID != "" {
			parentID, ok := parseID(stored.ParentOutlineID)
			if !ok || parentID == outlineID {
				return outlineMutationResult{}, errInconsistent
			}
			parent, err := snapshot[Outline](q.GetPlanningOutline(ctx, dbgen.GetPlanningOutlineParams{
				ProjectID: sc.project, ArtifactID: sc.artifact, ID: parentID,
			}))
			if err != nil {
				return outlineMutationResult{}, err
			}
			if parent.ID != stored.ParentOutlineID || parent.SourceID != stored.SourceID || parent.BriefID != stored.BriefID || parent.AnalysisID != stored.AnalysisID ||
				parent.SchemaVersion != stored.SchemaVersion || parent.DirectionSetID != stored.DirectionSetID || parent.DirectionID != stored.DirectionID {
				return outlineMutationResult{}, errInconsistent
			}
		}

		analysisData, err := q.GetPlanningAnalysis(ctx, dbgen.GetPlanningAnalysisParams{
			ProjectID: sc.project, ArtifactID: sc.artifact, ID: current.AnalysisID,
		})
		if err != nil {
			return outlineMutationResult{}, referenceError(err)
		}
		var analysis Analysis
		if err := json.Unmarshal(analysisData, &analysis); err != nil {
			return outlineMutationResult{}, err
		}

		if analysis.SourceID != stored.SourceID || analysis.BriefID != stored.BriefID || analysis.ID != stored.AnalysisID {
			return outlineMutationResult{}, errInconsistent
		}
		content := OutlineContent{StructuredMetadata: stored.StructuredMetadata, Pages: stored.Pages, Acknowledgments: input.Acknowledgments}
		if structured {
			if content.PagePlan == nil || content.Brief == nil || content.PagePlan.Count != len(content.Pages) || content.PagePlan.Budget > MaxCopyPerPage {
				return outlineMutationResult{}, errInconsistent
			}
			stored.Issues = structuredIssues(analysis, content)
			for _, issue := range stored.Issues {
				if issue.Severity == "error" {
					return outlineMutationResult{}, problem(http.StatusUnprocessableEntity, "approval_blocked", issue.Message, false)
				}
			}
		} else if err := validateOutlineDraftStructure(analysis, content); err != nil {
			return outlineMutationResult{}, problem(http.StatusUnprocessableEntity, "approval_blocked", "Check the outline structure, references and copy limits.", false)
		}

		// Check required acknowledgments
		ackSet := make(map[string]bool)
		for _, a := range input.Acknowledgments {
			ackSet[a] = true
		}
		isUser := func(origin string) bool { return origin == "user" || origin == "user_edited" }
		hasUserOrigin := false
		for _, p := range stored.Pages {
			hasUserOrigin = hasUserOrigin || isUser(p.TitleOrigin)
			for _, s := range p.Sections {
				hasUserOrigin = hasUserOrigin || isUser(s.Origin)
				for _, item := range sectionItems(s) {
					hasUserOrigin = hasUserOrigin || isUser(item.Origin)
				}
			}
		}
		if hasUserOrigin && !ackSet["custom_content"] && !ackSet["user_origin"] {
			return outlineMutationResult{}, problem(http.StatusUnprocessableEntity, "acknowledgment_required",
				"Vui lòng xác nhận các nội dung do người dùng tự thêm hoặc chỉnh sửa.", false)
		}
		if !structured {
			if err := validateLegacyCoverage(analysis, content); err != nil {
				return outlineMutationResult{}, err
			}
		}
		if len(analysis.Ambiguities) > 0 && !ackSet["ambiguities"] {
			return outlineMutationResult{}, problem(http.StatusUnprocessableEntity, "acknowledgment_required",
				"Vui lòng xác nhận các điểm mơ hồ trong bài viết gốc.", false)
		}
		if len(analysis.UnmetMustKeepNotes) > 0 && !ackSet["unmet_notes"] {
			return outlineMutationResult{}, problem(http.StatusUnprocessableEntity, "acknowledgment_required",
				"Vui lòng xác nhận các yêu cầu cần giữ không tìm thấy trong bài viết gốc.", false)
		}

		// Update outline snapshot to approved
		stored.Outline.Status = "approved"
		stored.Outline.Acknowledgments = input.Acknowledgments

		updatedSnapshot, err := json.Marshal(stored)
		if err != nil {
			return outlineMutationResult{}, err
		}

		if err := q.UpdatePlanningOutlineSnapshot(ctx, dbgen.UpdatePlanningOutlineSnapshotParams{
			ProjectID: sc.project, ArtifactID: sc.artifact, ID: outlineID, Snapshot: updatedSnapshot,
		}); err != nil {
			return outlineMutationResult{}, err
		}

		wsRow, err := q.SavePlanningWorkspace(ctx, dbgen.SavePlanningWorkspaceParams{
			ProjectID:         sc.project,
			ArtifactID:        sc.artifact,
			Version:           current.Version + 1,
			SourceID:          current.SourceID,
			BriefID:           current.BriefID,
			AnalysisID:        current.AnalysisID,
			DirectionSetID:    current.DirectionSetID,
			DirectionID:       current.DirectionID,
			OutlineID:         outlineID,
			ApprovedOutlineID: outlineID,
		})
		if err != nil {
			return outlineMutationResult{}, err
		}

		return outlineMutationResult{
			Outline:   stored.Outline,
			Workspace: workspaceFromRow(wsRow),
			Issues:    stored.Issues,
		}, nil
	})
}

func validateLegacyCoverage(analysis Analysis, content OutlineContent) error {
	copyByUnit := map[string][]string{}
	for _, p := range content.Pages {
		for _, s := range p.Sections {
			for _, id := range s.UnitIDs {
				copyByUnit[id] = append(copyByUnit[id], s.Heading, s.Text)
			}
		}
	}
	for _, u := range analysis.Units {
		if u.Priority != "required" {
			continue
		}
		if len(copyByUnit[u.ID]) == 0 {
			return problem(http.StatusUnprocessableEntity, "approval_blocked", fmt.Sprintf("Ý bắt buộc '%s' chưa được đưa vào dàn ý.", u.ID), false)
		}
		for _, fact := range u.Facts {
			found := false
			for _, line := range copyByUnit[u.ID] {
				if strings.Contains(line, fact.Literal) {
					found = true
					break
				}
			}
			if !found {
				return problem(http.StatusUnprocessableEntity, "approval_blocked", fmt.Sprintf("Khôi phục dữ kiện bắt buộc: %s", fact.Literal), false)
			}
		}
	}
	return nil
}

func (s *Service) approveOutlineHandler(w http.ResponseWriter, r *http.Request, sc scope) {
	outlineID, ok := parseID(chi.URLParam(r, "resourceId"))
	if !ok {
		respondProblem(w, r, invalidRequest("Invalid outline ID."))
		return
	}
	f := readFields(w, r, "contentHash", "baseWorkspaceVersion", "acknowledgments", "idempotencyKey")
	var contentHash string
	f.read("contentHash", &contentHash, false)
	var acks []string
	f.read("acknowledgments", &acks, true)
	version := f.version()
	key := f.uuid("idempotencyKey", false)
	if f.err != nil {
		respondProblem(w, r, f.err)
		return
	}
	input := approveOutlineInput{
		ContentHash:     contentHash,
		Version:         version,
		Acknowledgments: acks,
	}
	res, err := s.approveOutline(r.Context(), sc, outlineID, key, input)
	if err != nil {
		respondProblem(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, res)
}

func prepareDraft(analysis Analysis, parentSnapshot *Outline, content *OutlineContent) ([]Issue, error) {
	if parentSnapshot != nil && parentSnapshot.SchemaVersion == structuredVersion {
		if err := validateStructured(parentSnapshot, content); err != nil {
			return nil, err
		}
		return structuredIssues(analysis, *content), nil
	}
	if len(content.SourceItems) != 0 || content.SchemaVersion != "" || content.PagePlan != nil || content.Brief != nil {
		return nil, errReferences
	}
	for _, p := range content.Pages {
		for _, s := range p.Sections {
			if len(s.TextLabels)+len(s.Dialogues) > 0 || s.VisualDescription != "" {
				return nil, errReferences
			}
		}
	}
	// Structural validation for draft
	if err := validateOutlineDraftStructure(analysis, *content); err != nil {
		return nil, err
	}

	// Server enforces origin based on parent comparison
	parentSections := make(map[string]OutlineSection)
	if parentSnapshot != nil {
		for _, p := range parentSnapshot.Pages {
			for _, s := range p.Sections {
				parentSections[s.ID] = s
			}
		}
	}

	for pIdx := range content.Pages {
		page := &content.Pages[pIdx]
		for sIdx := range page.Sections {
			sec := &page.Sections[sIdx]
			parentSec, exists := parentSections[sec.ID]
			if !exists {
				sec.Origin = "user"
			} else {
				if sec.Heading != parentSec.Heading || sec.Text != parentSec.Text {
					sec.Origin = "user"
				} else {
					sec.Origin = parentSec.Origin
				}
			}
			if len(sec.UnitIDs) == 0 && len(sec.PreservedFactIDs) == 0 {
				sec.Origin = "user"
			}
		}
	}

	return deriveDraftIssues(analysis, *content), nil

}
