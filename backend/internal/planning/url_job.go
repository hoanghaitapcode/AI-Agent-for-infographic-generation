package planning

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/platform/dbgen"
)

// urlHost reduces a submitted address to its host for logs. S4-01b forbids
// logging full URLs: query strings may carry secrets.
func urlHost(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return parsed.Host
}

type urlImportInput struct {
	URL     string
	Version int64
}

// normalizeImportURL applies the syntactic policy through the configured
// fetcher. Production constructs the fetcher with the strict port rule; only
// same-package tests substitute a permissive predicate for loopback fixtures.
// The scheme, credential and control-character rules are identical in both.
func (s *Service) normalizeImportURL(raw string) (string, error) {
	if fetcher, ok := s.urlFetch.(*publicHTTPFetcher); ok {
		return parseImportURL(raw, fetcher.allowPort)
	}
	return validateImportURL(raw)
}

// enqueueUrlImport reserves a durable url_import job for one address. It
// validates the URL syntactically, records the idempotent payload, and never
// binds a Source — binding is a separate, user-confirmed workspace update.
func (s *Service) enqueueUrlImport(ctx context.Context, sc scope, key pgtype.UUID, input urlImportInput) (job, error) {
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
		OwnerID: sc.owner, ProjectID: sc.project, ArtifactID: sc.artifact, Kind: "url_import", IdempotencyKey: key,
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
	row, err := q.InsertPlanningUrlImportJob(ctx, dbgen.InsertPlanningUrlImportJobParams{
		ID: newID(), OwnerID: sc.owner, ProjectID: sc.project, ArtifactID: sc.artifact,
		IdempotencyKey: key, RequestHash: hash, BaseWorkspaceVersion: input.Version,
		SubmittedUrl: pgtype.Text{String: input.URL, Valid: true},
	})
	if err != nil {
		return job{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return job{}, err
	}
	slog.InfoContext(ctx, "url import job enqueued", "jobId", row.ID.String(), "host", urlHost(input.URL))
	return jobFromRow(row)
}

// processUrlImport fetches, extracts and checkpoints the article as an
// immutable Source. The job row is the replay record: a retry after a lost
// response or lease resumes from the checkpoint instead of fetching again.
func (s *Service) processUrlImport(ctx context.Context, row dbgen.PlanningJob) error {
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
		return s.finalizeUrlImport(leaseCtx, row)
	}
	if s.urlFetch == nil {
		return s.failJob(leaseCtx, row, "upstream_unavailable", true)
	}
	page, err := s.urlFetch.Fetch(leaseCtx, row.SubmittedUrl.String)
	if err != nil {
		return s.failFetchedURL(leaseCtx, row, err)
	}
	article, err := extractArticle(page.HTML)
	if err != nil {
		return s.failFetchedURL(leaseCtx, row, err)
	}
	sum := sha256.Sum256([]byte(article.Text))
	snapshot := source{
		snapshotIdentity: identityFor(scope{row.OwnerID, row.ProjectID, row.ArtifactID}, newID()),
		Kind:             "url",
		Title:            article.Title,
		Text:             article.Text,
		ContentHash:      hex.EncodeToString(sum[:]),
		Provenance: &sourceProvenance{
			SubmittedURL:         row.SubmittedUrl.String,
			FinalURL:             page.FinalURL,
			FetchedAt:            page.FetchedAt,
			ExtractorVersion:     extractorVersion,
			ExtractedContentHash: hex.EncodeToString(sum[:]),
			EditedByUser:         false,
			TitleTruncated:       article.TitleTruncated,
		},
	}
	checkpoint, err := json.Marshal(snapshot)
	if err != nil {
		return err
	}
	rows, err := s.queries.CheckpointPlanningAnalysis(ctx, dbgen.CheckpointPlanningAnalysisParams{
		ID: row.ID, LeaseToken: row.LeaseToken, Checkpoint: checkpoint,
	})
	if err := leaseWrite(rows, err); err != nil {
		// A lost lease leaves the source in the checkpoint; the next claim
		// finalizes it without fetching the page again.
		return err
	}
	row.Checkpoint = checkpoint
	return s.finalizeUrlImport(leaseCtx, row)
}

// failFetchedURL maps pipeline errors onto the job error envelope. Messages
// are fixed strings: no URL, no response body, no internal headers.
func (s *Service) failFetchedURL(ctx context.Context, row dbgen.PlanningJob, err error) error {
	code, retryable, message := "upstream_unavailable", true, ""
	var problem *urlProblem
	if errors.As(err, &problem) {
		code, retryable, message = problem.Code, problem.Retryable, problem.Message
	}
	// Host only — never the full URL (query strings may carry secrets).
	slog.WarnContext(ctx, "url import job failed",
		"jobId", row.ID.String(), "code", code, "retryable", retryable, "host", urlHost(row.SubmittedUrl.String))
	return s.failJobMessage(ctx, row, code, retryable, message)
}

// finalizeUrlImport stores the checkpointed source and marks the job done in
// one transaction, so the snapshot and the result id can never disagree.
func (s *Service) finalizeUrlImport(ctx context.Context, row dbgen.PlanningJob) error {
	var snapshot source
	if err := json.Unmarshal(row.Checkpoint, &snapshot); err != nil {
		return err
	}
	id, valid := parseID(snapshot.ID)
	if !valid {
		return errors.New("url import checkpoint has an invalid source ID")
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
	if err := q.InsertPlanningSource(ctx, dbgen.InsertPlanningSourceParams{
		ID: id, ProjectID: row.ProjectID, ArtifactID: row.ArtifactID, Snapshot: row.Checkpoint,
	}); err != nil {
		return err
	}
	rows, err := q.SucceedPlanningUrlImportJob(ctx, dbgen.SucceedPlanningUrlImportJobParams{
		ID: row.ID, LeaseToken: row.LeaseToken, ResultID: id,
	})
	if err := leaseWrite(rows, err); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	slog.InfoContext(ctx, "url import job succeeded", "jobId", row.ID.String(), "host", urlHost(row.SubmittedUrl.String))
	return nil
}
