package planning

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"sync"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"infocraft.local/api/internal/editing"
	"infocraft.local/api/internal/platform/dbgen"
)

type Service struct {
	pool            *pgxpool.Pool
	queries         *dbgen.Queries
	enabled         bool
	provider        AnalysisProvider
	outlineProvider OutlineProvider

	// Generation batches (S4-07); see EnableGenerationBatches.
	imageJobs           ImageJobs
	outlines            ApprovedOutlineSource
	documents           *editing.Service
	batchWake           chan struct{}
	batchBYOKEnabled    bool
	batchStylesDisabled bool
	batchMu             sync.Mutex
	batchFault          func(stage string) error // test seam for allocation faults
}

func NewService(pool *pgxpool.Pool, enabled bool, provider AnalysisProvider) *Service {
	var outlineProvider OutlineProvider
	if provider != nil && provider.Mode() == "mock" {
		outlineProvider = MockOutlineProvider{}
	}
	return &Service{
		pool: pool, queries: dbgen.New(pool), enabled: enabled,
		provider: provider, outlineProvider: outlineProvider,
		batchWake: make(chan struct{}, 1),
	}
}

func (s *Service) SetOutlineProvider(p OutlineProvider) {
	s.outlineProvider = p
}

func (s *Service) capability() capability {
	mode := "none"
	if s.provider != nil {
		mode = s.provider.Mode()
	}
	return capability{Enabled: s.enabled && s.pool != nil, SchemaVersion: 1, SourceKinds: []string{"text"}, MaxPages: 5, TextProviderMode: mode}
}

type requestError struct {
	status int
	JobError
	details map[string]any
}

func (e *requestError) Error() string { return e.Code }

func problem(status int, code, message string, retryable bool) *requestError {
	return &requestError{status: status, JobError: JobError{Code: code, Message: message, Retryable: retryable}}
}

var (
	errUnavailable  = problem(http.StatusServiceUnavailable, "planning_unavailable", "Article planning is unavailable.", true)
	errKeyConflict  = problem(http.StatusConflict, "idempotency_conflict", "This request key belongs to a different payload.", false)
	errReferences   = problem(http.StatusUnprocessableEntity, "invalid_references", "Planning references must belong to this artifact.", false)
	errInconsistent = problem(http.StatusUnprocessableEntity, "inconsistent_references", "Planning references do not match the current inputs.", false)
)

func versionConflict(version int64) *requestError {
	err := problem(http.StatusConflict, "workspace_conflict", "The workspace changed. Reload to see the current inputs.", false)
	err.details = map[string]any{"currentWorkspaceVersion": version}
	return err
}

func (s *Service) checkScope(ctx context.Context, sc scope) error {
	if s.pool == nil {
		return errUnavailable
	}
	_, err := s.queries.CheckPlanningArtifact(ctx, dbgen.CheckPlanningArtifactParams{OwnerID: sc.owner, ID: sc.project, ID_2: sc.artifact})
	return err
}

func lockScope(ctx context.Context, q *dbgen.Queries, sc scope) error {
	_, err := q.LockPlanningArtifact(ctx, dbgen.LockPlanningArtifactParams{OwnerID: sc.owner, ID: sc.project, ID_2: sc.artifact})
	return err
}

func getWorkspace(ctx context.Context, q *dbgen.Queries, sc scope) (dbgen.PlanningWorkspace, error) {
	row, err := q.GetPlanningWorkspace(ctx, dbgen.GetPlanningWorkspaceParams{ProjectID: sc.project, ArtifactID: sc.artifact})
	if errors.Is(err, pgx.ErrNoRows) {
		return dbgen.PlanningWorkspace{ProjectID: sc.project, ArtifactID: sc.artifact}, nil
	}
	return row, err
}

func (s *Service) getWorkspace(ctx context.Context, sc scope) (workspace, error) {
	if err := s.checkScope(ctx, sc); err != nil {
		return workspace{}, err
	}
	row, err := getWorkspace(ctx, s.queries, sc)
	return workspaceFromRow(row), err
}

func payloadHash(payload any) ([]byte, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(data)
	return sum[:], nil
}

// mutate commits a snapshot or workspace update together with its replay record.
func mutate[T any](ctx context.Context, s *Service, sc scope, operation string, key pgtype.UUID, payload any, apply func(*dbgen.Queries) (T, error)) (T, error) {
	var output T
	if s.pool == nil {
		return output, errUnavailable
	}
	hash, err := payloadHash(payload)
	if err != nil {
		return output, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return output, err
	}
	defer tx.Rollback(context.Background())
	q := s.queries.WithTx(tx)
	if err := lockScope(ctx, q, sc); err != nil {
		return output, err
	}
	existing, err := q.GetPlanningMutation(ctx, dbgen.GetPlanningMutationParams{
		OwnerID: sc.owner, ProjectID: sc.project, ArtifactID: sc.artifact, Operation: operation, IdempotencyKey: key,
	})
	if err == nil {
		if !bytes.Equal(existing.RequestHash, hash) {
			return output, errKeyConflict
		}
		err := json.Unmarshal(existing.Response, &output)
		return output, err
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return output, err
	}
	output, err = apply(q)
	if err != nil {
		return output, err
	}
	data, err := json.Marshal(output)
	if err != nil {
		return output, err
	}
	if err := q.InsertPlanningMutation(ctx, dbgen.InsertPlanningMutationParams{
		OwnerID: sc.owner, ProjectID: sc.project, ArtifactID: sc.artifact, Operation: operation,
		IdempotencyKey: key, RequestHash: hash, Response: data,
	}); err != nil {
		return output, err
	}
	return output, tx.Commit(ctx)
}

type sourceInput struct {
	Title, Text    string
	ParentSourceID pgtype.UUID
}

func (s *Service) createSource(ctx context.Context, sc scope, key pgtype.UUID, input sourceInput) (source, error) {
	return mutate(ctx, s, sc, "create_source", key, input, func(q *dbgen.Queries) (source, error) {
		id := newID()
		hash := sha256.Sum256([]byte(input.Text))
		snapshot := source{
			snapshotIdentity: identityFor(sc, id), Kind: "text", Title: input.Title, Text: input.Text,
			ContentHash: hex.EncodeToString(hash[:]), ParentSourceID: input.ParentSourceID,
		}
		if input.ParentSourceID.Valid {
			data, err := q.GetPlanningSource(ctx, dbgen.GetPlanningSourceParams{ProjectID: sc.project, ArtifactID: sc.artifact, ID: input.ParentSourceID})
			if err != nil {
				return source{}, referenceError(err)
			}
			var parent source
			if err := json.Unmarshal(data, &parent); err != nil {
				return source{}, err
			}
			if parent.Kind == "url" && parent.Provenance != nil {
				snapshot.Kind, snapshot.Provenance = "url", parent.Provenance
				snapshot.Provenance.EditedByUser = true
			}
		}
		data, err := json.Marshal(snapshot)
		if err != nil {
			return source{}, err
		}
		return snapshot, q.InsertPlanningSource(ctx, dbgen.InsertPlanningSourceParams{
			ID: id, ProjectID: sc.project, ArtifactID: sc.artifact, ParentSourceID: input.ParentSourceID, Snapshot: data,
		})
	})
}

func (s *Service) createBrief(ctx context.Context, sc scope, key pgtype.UUID, content briefContent) (brief, error) {
	return mutate(ctx, s, sc, "create_brief", key, content, func(q *dbgen.Queries) (brief, error) {
		id := newID()
		snapshot := brief{snapshotIdentity: identityFor(sc, id), briefContent: content}
		data, err := json.Marshal(snapshot)
		if err != nil {
			return brief{}, err
		}
		return snapshot, q.InsertPlanningBrief(ctx, dbgen.InsertPlanningBriefParams{ID: id, ProjectID: sc.project, ArtifactID: sc.artifact, Snapshot: data})
	})
}

func referenceError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return errReferences
	}
	return err
}

type workspaceInput struct {
	Version        int64
	SourceID       pgtype.UUID
	BriefID        pgtype.UUID
	AnalysisID     pgtype.UUID
	DirectionSetID pgtype.UUID
	DirectionID    pgtype.Text
}

func (s *Service) saveWorkspace(ctx context.Context, sc scope, key pgtype.UUID, input workspaceInput) (workspace, error) {
	return mutate(ctx, s, sc, "save_workspace", key, input, func(q *dbgen.Queries) (workspace, error) {
		current, err := getWorkspace(ctx, q, sc)
		if err != nil {
			return workspace{}, err
		}
		if current.Version != input.Version {
			return workspace{}, versionConflict(current.Version)
		}
		if err := validateWorkspaceRefs(ctx, q, sc, current, &input); err != nil {
			return workspace{}, err
		}
		if current.AnalysisID != input.AnalysisID || current.SourceID != input.SourceID || current.BriefID != input.BriefID ||
			current.DirectionSetID != input.DirectionSetID || current.DirectionID != input.DirectionID {
			current.OutlineID, current.ApprovedOutlineID = pgtype.UUID{}, pgtype.UUID{}
		}
		row, err := q.SavePlanningWorkspace(ctx, dbgen.SavePlanningWorkspaceParams{
			ProjectID: sc.project, ArtifactID: sc.artifact, Version: current.Version + 1,
			SourceID: input.SourceID, BriefID: input.BriefID, AnalysisID: input.AnalysisID,
			DirectionSetID: input.DirectionSetID, DirectionID: input.DirectionID,
			OutlineID: current.OutlineID, ApprovedOutlineID: current.ApprovedOutlineID,
		})
		return workspaceFromRow(row), err
	})
}

func validateWorkspaceRefs(ctx context.Context, q *dbgen.Queries, sc scope, current dbgen.PlanningWorkspace, input *workspaceInput) error {
	if input.DirectionSetID.Valid != input.DirectionID.Valid {
		return errReferences
	}
	if input.SourceID.Valid {
		if _, err := q.GetPlanningSource(ctx, dbgen.GetPlanningSourceParams{ProjectID: sc.project, ArtifactID: sc.artifact, ID: input.SourceID}); err != nil {
			return referenceError(err)
		}
	}
	if input.BriefID.Valid {
		if _, err := q.GetPlanningBrief(ctx, dbgen.GetPlanningBriefParams{ProjectID: sc.project, ArtifactID: sc.artifact, ID: input.BriefID}); err != nil {
			return referenceError(err)
		}
	}
	inputChanged := current.SourceID != input.SourceID || current.BriefID != input.BriefID
	if inputChanged && input.AnalysisID == current.AnalysisID {
		input.AnalysisID = pgtype.UUID{}
	}
	if input.AnalysisID.Valid && input.AnalysisID != current.AnalysisID {
		origin, err := q.GetPlanningAnalysisOrigin(ctx, dbgen.GetPlanningAnalysisOriginParams{
			OwnerID: sc.owner, ProjectID: sc.project, ArtifactID: sc.artifact, ResultID: input.AnalysisID,
		})
		if err != nil {
			return referenceError(err)
		}
		if len(origin.ContentInput) > 0 {
			if !origin.LatestContent {
				return errInconsistent
			}
			data, err := q.GetPlanningAnalysis(ctx, dbgen.GetPlanningAnalysisParams{ProjectID: sc.project, ArtifactID: sc.artifact, ID: input.AnalysisID})
			if err != nil {
				return referenceError(err)
			}
			var snapshot Analysis
			if json.Unmarshal(data, &snapshot) != nil || snapshot.Evaluation == nil || snapshot.Evaluation.Decision == "clarify" {
				return errInconsistent
			}
		} else if inputChanged {
			return errInconsistent
		}
		if origin.SourceID != input.SourceID || origin.BriefID != input.BriefID || origin.BaseWorkspaceVersion != current.Version {
			return errInconsistent
		}
	}
	if inputChanged || input.AnalysisID != current.AnalysisID {
		if (input.DirectionSetID.Valid && input.DirectionSetID != current.DirectionSetID) ||
			(input.DirectionID.Valid && input.DirectionID != current.DirectionID) {
			return errInconsistent
		}
		input.DirectionSetID, input.DirectionID = pgtype.UUID{}, pgtype.Text{}
	}
	_, err := resolveDirection(ctx, q, sc, *input)
	return err
}

type analysisJobInput struct {
	Content           *ContentOptions `json:",omitempty"`
	SourceID, BriefID pgtype.UUID
	Version           int64
}

func (s *Service) enqueueAnalysis(ctx context.Context, sc scope, key pgtype.UUID, input analysisJobInput) (job, error) {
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
		OwnerID: sc.owner, ProjectID: sc.project, ArtifactID: sc.artifact, Kind: "analysis", IdempotencyKey: key,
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
	if s.provider == nil {
		return job{}, problem(http.StatusServiceUnavailable, "text_provider_unavailable", "The analysis provider is unavailable.", true)
	}
	current, err := getWorkspace(ctx, q, sc)
	if err != nil {
		return job{}, err
	}
	if current.Version != input.Version {
		return job{}, versionConflict(current.Version)
	}
	var contentInput []byte
	if input.Content != nil {
		// The request hash covers the immutable source ID (or prompt), base
		// workspace version, content logic version and all user options.
		if model := analysisCacheModel(s.provider); model != "" {
			cached, err := q.ReuseContentAnalysis(ctx, dbgen.ReuseContentAnalysisParams{
				JobID: newID(), NewKey: key, OwnerID: sc.owner, ProjectID: sc.project, ArtifactID: sc.artifact,
				RequestHash: hash, ProviderMode: s.provider.Mode(), Model: model,
			})
			if err == nil {
				if err := tx.Commit(ctx); err != nil {
					return job{}, err
				}
				return jobFromRow(cached)
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				return job{}, err
			}
		}
		contentInput, err = json.Marshal(input.Content)
		if err != nil {
			return job{}, err
		}
		if input.SourceID.Valid {
			if _, err := q.GetPlanningSource(ctx, dbgen.GetPlanningSourceParams{ProjectID: sc.project, ArtifactID: sc.artifact, ID: input.SourceID}); err != nil {
				return job{}, referenceError(err)
			}
		} else {
			input.SourceID = newID()
			text := input.Content.Prompt
			digest := sha256.Sum256([]byte(text))
			snapshot, err := json.Marshal(source{snapshotIdentity: identityFor(sc, input.SourceID), Kind: "text", Text: text, ContentHash: hex.EncodeToString(digest[:])})
			if err != nil {
				return job{}, err
			}
			if err := q.InsertPlanningSource(ctx, dbgen.InsertPlanningSourceParams{ID: input.SourceID, ProjectID: sc.project, ArtifactID: sc.artifact, Snapshot: snapshot}); err != nil {
				return job{}, err
			}
		}
	} else if current.SourceID != input.SourceID || current.BriefID != input.BriefID {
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
	row, err := q.InsertPlanningJob(ctx, dbgen.InsertPlanningJobParams{
		ID: newID(), OwnerID: sc.owner, ProjectID: sc.project, ArtifactID: sc.artifact,
		IdempotencyKey: key, RequestHash: hash, BaseWorkspaceVersion: input.Version,
		SourceID: input.SourceID, BriefID: input.BriefID, ProviderMode: s.provider.Mode(), ContentInput: contentInput,
	})
	if err != nil {
		return job{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return job{}, err
	}
	return jobFromRow(row)
}
