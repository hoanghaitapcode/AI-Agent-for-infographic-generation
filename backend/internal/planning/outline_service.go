package planning

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"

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
	DirectionID    string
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

	// Verify all refs match the active workspace
	if current.AnalysisID != input.AnalysisID || current.BriefID != input.BriefID ||
		current.DirectionSetID != input.DirectionSetID || !current.DirectionID.Valid || current.DirectionID.String != input.DirectionID {
		return job{}, errInconsistent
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
	if analysis.SourceID != current.SourceID.String() || analysis.BriefID != input.BriefID.String() {
		return job{}, errInconsistent
	}

	// Verify brief existence
	if _, err := q.GetPlanningBrief(ctx, dbgen.GetPlanningBriefParams{
		ProjectID: sc.project, ArtifactID: sc.artifact, ID: input.BriefID,
	}); err != nil {
		return job{}, referenceError(err)
	}

	// Verify direction set existence and selected direction option
	directionSetData, err := q.GetPlanningDirectionSet(ctx, dbgen.GetPlanningDirectionSetParams{
		ProjectID: sc.project, ArtifactID: sc.artifact, ID: input.DirectionSetID,
	})
	if err != nil {
		return job{}, referenceError(err)
	}
	var set directionSet
	if err := json.Unmarshal(directionSetData, &set); err != nil {
		return job{}, err
	}
	if set.AnalysisID != input.AnalysisID.String() || set.BriefID != input.BriefID.String() {
		return job{}, errInconsistent
	}
	foundOption := false
	for _, opt := range set.Options {
		if opt.ID == input.DirectionID {
			foundOption = true
			break
		}
	}
	if !foundOption {
		return job{}, errInconsistent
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
		DirectionID: pgtype.Text{String: input.DirectionID, Valid: true}, ProviderMode: s.outlineProvider.Mode(),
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
	f := readFields(w, r, "analysisId", "briefId", "directionSetId", "directionId", "baseWorkspaceVersion", "idempotencyKey")
	var directionID string
	f.read("directionId", &directionID, false)
	input := outlineJobInput{
		AnalysisID:     f.uuid("analysisId", false),
		BriefID:        f.uuid("briefId", false),
		DirectionSetID: f.uuid("directionSetId", false),
		DirectionID:    directionID,
		Version:        f.version(),
	}
	key := f.uuid("idempotencyKey", false)
	if f.err != nil {
		respondProblem(w, r, f.err)
		return
	}
	if directionID == "" || len(directionID) > 64 {
		respondProblem(w, r, invalidRequest("Invalid direction ID."))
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
	return stored.ApprovedOutline, nil
}
