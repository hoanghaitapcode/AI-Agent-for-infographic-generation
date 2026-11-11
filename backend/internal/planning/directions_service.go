package planning

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/platform/dbgen"
)

type directionSetInput struct {
	AnalysisID pgtype.UUID
	BriefID    pgtype.UUID
	Version    int64
}

func (s *Service) createDirectionSet(ctx context.Context, sc scope, key pgtype.UUID, input directionSetInput) (directionSet, error) {
	return mutate(ctx, s, sc, "create_direction_set", key, input, func(q *dbgen.Queries) (directionSet, error) {
		current, err := getWorkspace(ctx, q, sc)
		if err != nil {
			return directionSet{}, err
		}
		if current.Version != input.Version {
			return directionSet{}, versionConflict(current.Version)
		}
		if current.AnalysisID != input.AnalysisID || current.BriefID != input.BriefID {
			return directionSet{}, errInconsistent
		}
		analysisData, err := q.GetPlanningAnalysis(ctx, dbgen.GetPlanningAnalysisParams{
			ProjectID: sc.project, ArtifactID: sc.artifact, ID: input.AnalysisID,
		})
		if err != nil {
			return directionSet{}, referenceError(err)
		}
		var analysis Analysis
		if err := json.Unmarshal(analysisData, &analysis); err != nil {
			return directionSet{}, err
		}
		if analysis.SourceID != current.SourceID.String() || analysis.BriefID != input.BriefID.String() {
			return directionSet{}, errInconsistent
		}
		briefData, err := q.GetPlanningBrief(ctx, dbgen.GetPlanningBriefParams{
			ProjectID: sc.project, ArtifactID: sc.artifact, ID: input.BriefID,
		})
		if err != nil {
			return directionSet{}, referenceError(err)
		}
		var savedBrief brief
		if err := json.Unmarshal(briefData, &savedBrief); err != nil {
			return directionSet{}, err
		}
		id := newID()
		set := directionSet{
			snapshotIdentity: identityFor(sc, id), AnalysisID: analysis.ID, BriefID: savedBrief.ID,
			DirectionSuggestions: SuggestDirections(analysis, savedBrief.Goal),
		}
		if len(set.Options) == 0 {
			return directionSet{}, errReferences
		}
		data, err := json.Marshal(set)
		if err != nil {
			return directionSet{}, err
		}
		return set, q.InsertPlanningDirectionSet(ctx, dbgen.InsertPlanningDirectionSetParams{
			ID: id, ProjectID: sc.project, ArtifactID: sc.artifact,
			AnalysisID: input.AnalysisID, BriefID: input.BriefID, Snapshot: data,
		})
	})
}

func (s *Service) createDirectionSetHandler(w http.ResponseWriter, r *http.Request, sc scope) {
	f := readFields(w, r, "analysisId", "briefId", "baseWorkspaceVersion", "idempotencyKey")
	input := directionSetInput{AnalysisID: f.uuid("analysisId", false), BriefID: f.uuid("briefId", false), Version: f.version()}
	key := f.uuid("idempotencyKey", false)
	if f.err != nil {
		respondProblem(w, r, f.err)
		return
	}
	value, err := s.createDirectionSet(r.Context(), sc, key, input)
	respondValue(w, r, http.StatusCreated, "directionSet", value, err)
}

func validateDirectionRefs(ctx context.Context, q *dbgen.Queries, sc scope, input *workspaceInput) error {
	if input.DirectionSetID.Valid != input.DirectionID.Valid {
		return errReferences
	}
	if !input.DirectionSetID.Valid {
		return nil
	}
	data, err := q.GetPlanningDirectionSet(ctx, dbgen.GetPlanningDirectionSetParams{
		ProjectID: sc.project, ArtifactID: sc.artifact, ID: input.DirectionSetID,
	})
	if err != nil {
		return referenceError(err)
	}
	var set directionSet
	if err := json.Unmarshal(data, &set); err != nil {
		return err
	}
	if set.AnalysisID != input.AnalysisID.String() || set.BriefID != input.BriefID.String() {
		return errInconsistent
	}
	for _, direction := range set.Options {
		if direction.ID == input.DirectionID.String {
			return nil
		}
	}
	return errReferences
}
