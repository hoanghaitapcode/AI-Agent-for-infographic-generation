package planning

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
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
		var err error
		var jobID pgtype.UUID
		kind := "analysis"
		claimed := false
		if row, claimErr := s.queries.ClaimPlanningAnalysisJob(ctx, newID()); claimErr == nil {
			jobID, claimed, err = row.ID, true, s.processAnalysis(ctx, row)
		} else {
			if claimErr != nil && !errors.Is(claimErr, pgx.ErrNoRows) && !errors.Is(claimErr, errLeaseLost) && ctx.Err() == nil {
				slog.WarnContext(ctx, "planning worker operation failed", "kind", "analysis")
			}
			if row, claimErr := s.queries.ClaimPlanningUrlImportJob(ctx, newID()); claimErr == nil {
				kind, jobID, claimed, err = "url_import", row.ID, true, s.processUrlImport(ctx, row)
			} else if claimErr != nil && !errors.Is(claimErr, pgx.ErrNoRows) && !errors.Is(claimErr, errLeaseLost) && ctx.Err() == nil {
				slog.WarnContext(ctx, "planning worker operation failed", "kind", "url_import")
			}
		}
		if claimed {
			if err == nil {
				continue
			}
			if ctx.Err() == nil && !errors.Is(err, errLeaseLost) {
				slog.WarnContext(ctx, "planning worker operation failed", "jobId", jobID.String(), "kind", kind)
			}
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
			return s.failJobIssues(leaseCtx, row, analysisErr.Code, analysisErr.Retryable, analysisErr.Issues)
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
	rows, err := q.SucceedPlanningAnalysis(ctx, dbgen.SucceedPlanningAnalysisParams{
		ID: row.ID, LeaseToken: row.LeaseToken, ResultID: analysisID,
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
	return s.failJobMessage(ctx, row, code, retryable, "")
}

// failJobMessage stores the job failure. An empty message keeps the default
// per-code text; a non-empty message comes from a urlProblem, whose messages
// are fixed literals (never URLs, response bodies or headers).
func (s *Service) failJobMessage(ctx context.Context, row dbgen.PlanningJob, code string, retryable bool, message string) error {
	return s.failJobError(ctx, row, code, retryable, message, nil)
}

// failJobIssues stores an analysis validation failure together with the
// concrete issues in error.details.issues. Issue strings are server-generated
// fixed literals (field paths, indexes and positions — never URLs or
// user-supplied text).
func (s *Service) failJobIssues(ctx context.Context, row dbgen.PlanningJob, code string, retryable bool, issues []string) error {
	if len(issues) == 0 {
		return s.failJobMessage(ctx, row, code, retryable, "")
	}
	return s.failJobError(ctx, row, code, retryable, "", map[string]any{"issues": issues})
}

func (s *Service) failJobError(ctx context.Context, row dbgen.PlanningJob, code string, retryable bool, message string, details map[string]any) error {
	slog.WarnContext(ctx, "planning job failed",
		"jobId", row.ID.String(), "kind", row.Kind, "code", code, "retryable", retryable)
	data, err := json.Marshal(buildJobError(code, retryable, message, details))
	if err != nil {
		return err
	}
	rows, err := s.queries.FailPlanningJob(ctx, dbgen.FailPlanningJobParams{ID: row.ID, LeaseToken: row.LeaseToken, Error: data})
	return leaseWrite(rows, err)
}

// buildJobError assembles the stored failure envelope. An empty message keeps
// the default per-code text; details only ever carry server-generated fixed
// literals.
func buildJobError(code string, retryable bool, message string, details map[string]any) JobError {
	if message == "" {
		message = defaultJobMessage(code)
	}
	return JobError{Code: code, Message: message, Retryable: retryable, Details: details}
}

func defaultJobMessage(code string) string {
	switch code {
	case "provider_outcome_unknown":
		return "The result is unknown. Starting a new analysis may use additional provider quota."
	case "provider_unavailable":
		return "The analysis provider is unavailable."
	case "context_limit_exceeded":
		return "The full article does not fit the analysis provider's context."
	case "invalid_model_output":
		return "The analysis returned invalid content or source evidence."
	case "url_blocked":
		return "The address does not point to a publicly readable page."
	case "unsupported_content":
		return "The address does not return a readable HTML article."
	case "article_not_extractable":
		return "No article content could be extracted from the page."
	case "source_too_large":
		return "The page is larger than the source limit."
	case "upstream_timeout":
		return "The site did not respond in time."
	case "upstream_unavailable":
		return "The site could not be reached."
	}
	return "The analysis could not be completed."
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
