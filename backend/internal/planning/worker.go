package planning

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"infocraft.local/api/internal/platform/dbgen"
)

const (
	analysisBudget = 130 * time.Second
	leaseHeartbeat = 10 * time.Second
	workerPoll     = 500 * time.Millisecond
)

var errLeaseLost = errors.New("planning worker lease lost")

// RunWorkers waits for both workers to stop. They process reserved jobs even
// when admission is disabled, using the provider mode captured at enqueue.
func (s *Service) RunWorkers(ctx context.Context) {
	if s.pool == nil || (!s.enabled && s.provider == nil) {
		return
	}
	var workers sync.WaitGroup
	for range 2 {
		workers.Go(func() { s.runWorker(ctx) })
	}
	workers.Wait()
}

func (s *Service) runWorker(ctx context.Context) {
	ticker := time.NewTicker(workerPoll)
	defer ticker.Stop()
	for ctx.Err() == nil {
		row, err := s.queries.ClaimPlanningJob(ctx, newID())
		if err == nil {
			switch row.Kind {
			case "analysis":
				err = s.processAnalysis(ctx, row)
			case "outline":
				err = s.processOutline(ctx, row)
			}
			if err == nil {
				continue
			}
		}
		if ctx.Err() == nil && !errors.Is(err, pgx.ErrNoRows) && !errors.Is(err, errLeaseLost) {
			slog.WarnContext(ctx, "planning worker operation failed", "jobId", row.ID.String(), "kind", row.Kind)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Service) keepLease(ctx context.Context, cancel context.CancelFunc, row dbgen.PlanningJob) {
	ticker := time.NewTicker(leaseHeartbeat)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			beatCtx, stop := context.WithTimeout(ctx, leaseHeartbeat)
			rows, err := s.queries.HeartbeatPlanningJob(beatCtx, dbgen.HeartbeatPlanningJobParams{ID: row.ID, LeaseToken: row.LeaseToken})
			stop()
			if leaseWrite(rows, err) != nil {
				cancel()
				return
			}
		}
	}
}

func (s *Service) processAnalysis(ctx context.Context, row dbgen.PlanningJob) error {
	leaseCtx, cancel := context.WithCancel(ctx)
	heartbeatDone := make(chan struct{})
	go func() {
		defer close(heartbeatDone)
		s.keepLease(leaseCtx, cancel, row)
	}()
	defer func() {
		cancel()
		<-heartbeatDone
	}()
	if len(row.Checkpoint) > 0 {
		return s.finalizeAnalysis(leaseCtx, row)
	}
	if row.CallsStarted != 0 {
		return s.failJob(leaseCtx, row, "provider_outcome_unknown", false)
	}
	if s.provider == nil || s.provider.Mode() != row.ProviderMode {
		return s.failJob(leaseCtx, row, "provider_unavailable", true)
	}
	analysisCtx, stop := context.WithDeadline(leaseCtx, row.RunStartedAt.Time.Add(analysisBudget))
	defer stop()
	if analysisCtx.Err() != nil {
		return s.failJob(leaseCtx, row, "provider_unavailable", true)
	}
	input, err := s.analysisInput(analysisCtx, row)
	if err != nil {
		return err
	}
	calls := 0
	content, metadata, err := Analyze(analysisCtx, s.provider, input, func(ctx context.Context, attempt int) error {
		rows, err := s.queries.MarkPlanningProviderCall(ctx, dbgen.MarkPlanningProviderCallParams{
			ID: row.ID, LeaseToken: row.LeaseToken, Attempt: int32(attempt),
		})
		if err := leaseWrite(rows, err); err != nil {
			return err
		}
		calls = attempt
		return nil
	})
	if err != nil {
		var analysisErr *AnalysisError
		if errors.As(err, &analysisErr) {
			return s.failJob(leaseCtx, row, analysisErr.Code, analysisErr.Retryable)
		}
		if leaseCtx.Err() == nil && errors.Is(analysisCtx.Err(), context.DeadlineExceeded) && calls > 0 {
			return s.failJob(leaseCtx, row, "provider_outcome_unknown", false)
		}
		// A lost lease or interrupted intent write leaves recovery to the next worker.
		return err
	}
	analysis := Analysis{
		ID: newID().String(), ProjectID: row.ProjectID.String(), ArtifactID: row.ArtifactID.String(),
		SourceID: row.SourceID.String(), BriefID: row.BriefID.String(), CreatedAt: time.Now().UTC(),
		AnalysisContent: content, Provider: metadata,
	}
	if input.Content != nil {
		analysis.BriefID = newID().String()
		analysis.ContentInput = input.Content
	}
	checkpoint, err := json.Marshal(analysis)
	if err != nil {
		return err
	}
	rows, err := s.queries.CheckpointPlanningAnalysis(leaseCtx, dbgen.CheckpointPlanningAnalysisParams{
		ID: row.ID, LeaseToken: row.LeaseToken, Checkpoint: checkpoint,
	})
	if err := leaseWrite(rows, err); err != nil {
		return err
	}
	row.Checkpoint = checkpoint
	return s.finalizeAnalysis(leaseCtx, row)
}

func (s *Service) analysisInput(ctx context.Context, row dbgen.PlanningJob) (AnalysisInput, error) {
	var snapshot source
	sourceData, err := s.queries.GetPlanningSource(ctx, dbgen.GetPlanningSourceParams{
		ProjectID: row.ProjectID, ArtifactID: row.ArtifactID, ID: row.SourceID,
	})
	if err != nil {
		return AnalysisInput{}, err
	}
	if err := json.Unmarshal(sourceData, &snapshot); err != nil {
		return AnalysisInput{}, err
	}
	if len(row.ContentInput) > 0 {
		var opts ContentOptions
		if err := json.Unmarshal(row.ContentInput, &opts); err != nil {
			return AnalysisInput{}, err
		}
		return AnalysisInput{SourceID: snapshot.ID, SourceText: snapshot.Text, SourceHash: snapshot.ContentHash, SourceTitle: snapshot.Title, Content: &opts}, nil
	}
	briefData, err := s.queries.GetPlanningBrief(ctx, dbgen.GetPlanningBriefParams{
		ProjectID: row.ProjectID, ArtifactID: row.ArtifactID, ID: row.BriefID,
	})
	if err != nil {
		return AnalysisInput{}, err
	}
	var savedBrief brief
	if err := json.Unmarshal(briefData, &savedBrief); err != nil {
		return AnalysisInput{}, err
	}
	return AnalysisInput{
		SourceID: snapshot.ID, SourceText: snapshot.Text, SourceHash: snapshot.ContentHash,
		SourceTitle: snapshot.Title, Brief: briefData, MustKeepNotes: savedBrief.MustKeepNotes,
	}, nil
}

func (s *Service) finalizeAnalysis(ctx context.Context, row dbgen.PlanningJob) error {
	var snapshot Analysis
	if err := json.Unmarshal(row.Checkpoint, &snapshot); err != nil {
		return err
	}
	analysisID, valid := parseID(snapshot.ID)
	if !valid {
		return errors.New("planning checkpoint has an invalid analysis ID")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.Background())
	q := s.queries.WithTx(tx)
	if err := lockScope(ctx, q, scope{row.OwnerID, row.ProjectID, row.ArtifactID}); err != nil {
		return err
	}
	if len(row.ContentInput) > 0 {
		id, ok := parseID(snapshot.BriefID)
		if !ok || snapshot.SourceID != row.SourceID.String() || snapshot.ProjectID != row.ProjectID.String() || snapshot.ArtifactID != row.ArtifactID.String() || snapshot.Evaluation == nil || snapshot.ContentInput == nil {
			return errors.New("content analysis checkpoint lineage mismatch")
		}
		row.BriefID = id
		sc := scope{row.OwnerID, row.ProjectID, row.ArtifactID}
		data, err := json.Marshal(brief{snapshotIdentity: identityFor(sc, id), briefContent: snapshot.Evaluation.Brief})
		if err != nil {
			return err
		}
		if err := q.InsertPlanningBrief(ctx, dbgen.InsertPlanningBriefParams{ID: id, ProjectID: sc.project, ArtifactID: sc.artifact, Snapshot: data}); err != nil {
			return err
		}
	}
	rows, err := q.SucceedPlanningAnalysis(ctx, dbgen.SucceedPlanningAnalysisParams{
		ResolvedBriefID: row.BriefID,
		ID:              row.ID, LeaseToken: row.LeaseToken, ResultID: analysisID,
	})
	if err := leaseWrite(rows, err); err != nil {
		return err
	}
	if err := q.InsertPlanningAnalysis(ctx, dbgen.InsertPlanningAnalysisParams{
		ID: analysisID, ProjectID: row.ProjectID, ArtifactID: row.ArtifactID,
		SourceID: row.SourceID, BriefID: row.BriefID, Snapshot: row.Checkpoint,
	}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Service) failJob(ctx context.Context, row dbgen.PlanningJob, code string, retryable bool) error {
	message := "The operation could not be completed."
	switch code {
	case "provider_outcome_unknown":
		message = "The result is unknown. Starting a new request may use additional provider quota."
	case "provider_unavailable":
		message = "The provider is unavailable."
	case "context_limit_exceeded":
		message = "The content does not fit the provider's context limit."
	case "invalid_model_output":
		message = "The model returned invalid content."
	case "constraint_unsatisfied":
		message = "The requested layout constraints could not be satisfied with the provided content."
	}
	data, err := json.Marshal(JobError{Code: code, Message: message, Retryable: retryable})
	if err != nil {
		return err
	}
	rows, err := s.queries.FailPlanningJob(ctx, dbgen.FailPlanningJobParams{ID: row.ID, LeaseToken: row.LeaseToken, Error: data})
	return leaseWrite(rows, err)
}

func (s *Service) processOutline(ctx context.Context, row dbgen.PlanningJob) error {
	leaseCtx, cancel := context.WithCancel(ctx)
	heartbeatDone := make(chan struct{})
	go func() {
		defer close(heartbeatDone)
		s.keepLease(leaseCtx, cancel, row)
	}()
	defer func() {
		cancel()
		<-heartbeatDone
	}()
	if len(row.Checkpoint) > 0 {
		return s.finalizeOutline(leaseCtx, row)
	}
	if row.CallsStarted != 0 {
		return s.failJob(leaseCtx, row, "provider_outcome_unknown", false)
	}
	if s.outlineProvider == nil || s.outlineProvider.Mode() != row.ProviderMode {
		return s.failJob(leaseCtx, row, "provider_unavailable", true)
	}
	outlineCtx, stop := context.WithDeadline(leaseCtx, row.RunStartedAt.Time.Add(analysisBudget))
	defer stop()
	if outlineCtx.Err() != nil {
		return s.failJob(leaseCtx, row, "provider_unavailable", true)
	}
	input, err := s.outlineInput(outlineCtx, row)
	if err != nil {
		return err
	}
	calls := 0
	content, _, issues, err := GenerateOutline(outlineCtx, s.outlineProvider, input, func(ctx context.Context, attempt int) error {
		rows, err := s.queries.MarkPlanningProviderCall(ctx, dbgen.MarkPlanningProviderCallParams{
			ID: row.ID, LeaseToken: row.LeaseToken, Attempt: int32(attempt),
		})
		if err := leaseWrite(rows, err); err != nil {
			return err
		}
		calls = attempt
		return nil
	})
	if err != nil {
		var outlineErr *OutlineError
		if errors.As(err, &outlineErr) {
			return s.failJob(leaseCtx, row, outlineErr.Code, outlineErr.Retryable)
		}
		if leaseCtx.Err() == nil && errors.Is(outlineCtx.Err(), context.DeadlineExceeded) && calls > 0 {
			return s.failJob(leaseCtx, row, "provider_outcome_unknown", false)
		}
		return err
	}
	outlineID := newID()
	outline := Outline{
		StructuredMetadata: content.StructuredMetadata,
		ID:                 outlineID.String(),
		ProjectID:          row.ProjectID.String(),
		ArtifactID:         row.ArtifactID.String(),
		CreatedAt:          time.Now().UTC(),
		Status:             "draft",
		SourceID:           input.SourceID,
		BriefID:            input.BriefID,
		AnalysisID:         input.AnalysisID,
		DirectionSetID:     input.DirectionSetID,
		DirectionID:        input.Direction.ID,
		Style:              input.Direction.Style,
		Palette:            input.Direction.Palette,
		Pages:              content.Pages,
		RequiredUnitIDs:    content.RequiredUnitIDs,
		OmittedUnits:       content.OmittedUnits,
		Repetitions:        content.Repetitions,
		Acknowledgments:    content.Acknowledgments,
	}
	if input.DirectionSetID == "" && outline.Brief == nil {
		outline.Brief = &input.Brief
	}
	outline.setDraftHash(input.DirectionSetID == "")
	stored := struct {
		Outline
		Issues []Issue `json:"issues"`
	}{
		Outline: outline,
		Issues:  issues,
	}
	checkpoint, err := json.Marshal(stored)
	if err != nil {
		return err
	}
	rows, err := s.queries.CheckpointPlanningOutline(leaseCtx, dbgen.CheckpointPlanningOutlineParams{
		ID: row.ID, LeaseToken: row.LeaseToken, Checkpoint: checkpoint,
	})
	if err := leaseWrite(rows, err); err != nil {
		return err
	}
	row.Checkpoint = checkpoint
	return s.finalizeOutline(leaseCtx, row)
}

func (s *Service) outlineInput(ctx context.Context, row dbgen.PlanningJob) (OutlineInput, error) {
	analysisData, err := s.queries.GetPlanningAnalysis(ctx, dbgen.GetPlanningAnalysisParams{
		ProjectID: row.ProjectID, ArtifactID: row.ArtifactID, ID: row.AnalysisID,
	})
	if err != nil {
		return OutlineInput{}, err
	}
	var analysis Analysis
	if err := json.Unmarshal(analysisData, &analysis); err != nil {
		return OutlineInput{}, err
	}

	briefData, err := s.queries.GetPlanningBrief(ctx, dbgen.GetPlanningBriefParams{
		ProjectID: row.ProjectID, ArtifactID: row.ArtifactID, ID: row.BriefID,
	})
	if err != nil {
		return OutlineInput{}, err
	}
	var savedBrief brief
	if err := json.Unmarshal(briefData, &savedBrief); err != nil {
		return OutlineInput{}, err
	}

	sourceID, ok := parseID(analysis.SourceID)
	if !ok {
		return OutlineInput{}, errors.New("analysis has invalid source ID")
	}
	sourceData, err := s.queries.GetPlanningSource(ctx, dbgen.GetPlanningSourceParams{
		ProjectID: row.ProjectID, ArtifactID: row.ArtifactID, ID: sourceID,
	})
	if err != nil {
		return OutlineInput{}, err
	}
	var savedSource source
	if err := json.Unmarshal(sourceData, &savedSource); err != nil {
		return OutlineInput{}, err
	}

	selectedDirection, err := resolveDirection(ctx, s.queries, scope{row.OwnerID, row.ProjectID, row.ArtifactID}, workspaceInput{
		AnalysisID: row.AnalysisID, BriefID: row.BriefID,
		DirectionSetID: row.DirectionSetID, DirectionID: row.DirectionID,
	})
	if err != nil {
		return OutlineInput{}, err
	}

	return OutlineInput{
		SourceID:         savedSource.ID,
		SourceText:       savedSource.Text,
		SourceTitle:      savedSource.Title,
		BriefID:          savedBrief.ID,
		Brief:            savedBrief.briefContent,
		AnalysisID:       analysis.ID,
		Analysis:         analysis,
		DirectionSetID:   row.DirectionSetID.String(),
		Direction:        selectedDirection,
		DesiredPageCount: savedBrief.DesiredPageCount,
	}, nil
}

func (s *Service) finalizeOutline(ctx context.Context, row dbgen.PlanningJob) error {
	var stored struct {
		Outline
		Issues []Issue `json:"issues"`
	}
	if err := json.Unmarshal(row.Checkpoint, &stored); err != nil {
		return err
	}
	outlineID, valid := parseID(stored.Outline.ID)
	if !valid {
		return errors.New("planning checkpoint has an invalid outline ID")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.Background())
	q := s.queries.WithTx(tx)
	if err := lockScope(ctx, q, scope{row.OwnerID, row.ProjectID, row.ArtifactID}); err != nil {
		return err
	}
	rows, err := q.SucceedPlanningOutline(ctx, dbgen.SucceedPlanningOutlineParams{
		ID: row.ID, LeaseToken: row.LeaseToken, ResultID: outlineID,
	})
	if err := leaseWrite(rows, err); err != nil {
		return err
	}
	if err := q.InsertPlanningOutline(ctx, dbgen.InsertPlanningOutlineParams{
		ID: outlineID, ProjectID: row.ProjectID, ArtifactID: row.ArtifactID,
		AnalysisID: row.AnalysisID, BriefID: row.BriefID, DirectionSetID: row.DirectionSetID,
		DirectionID: row.DirectionID, Snapshot: row.Checkpoint,
	}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func leaseWrite(rows int64, err error) error {
	if err != nil {
		return err
	}
	if rows != 1 {
		return errLeaseLost
	}
	return nil
}
