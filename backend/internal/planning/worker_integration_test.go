package planning

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/platform/identity"
	"infocraft.local/api/internal/projects"
	"infocraft.local/api/internal/testutil"
)

type countedMock struct {
	MockAnalysisProvider
	calls atomic.Int32
}

func (p *countedMock) Complete(ctx context.Context, request AnalysisRequest) (AnalysisResponse, error) {
	p.calls.Add(1)
	return p.MockAnalysisProvider.Complete(ctx, request)
}

func TestIntegrationPlanningRecoversExpiredLeases(t *testing.T) {
	pool := testutil.Database(t)
	owner := testutil.Owner(t, pool)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	created, err := projects.NewService(pool).Create(ctx, owner, "Planning recovery")
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		ID pgtype.UUID `json:"documentId"`
	}
	if err := json.Unmarshal(created.Document, &document); err != nil || !document.ID.Valid {
		t.Fatalf("read fixture artifact: %v", err)
	}
	sc := scope{owner, created.Project.ID, document.ID}
	provider := &countedMock{}
	service := NewService(pool, true, provider)
	source, err := service.createSource(ctx, sc, newID(), sourceInput{Text: "Năm 2025 có 120 hộ tham gia."})
	if err != nil {
		t.Fatal(err)
	}
	brief, err := service.createBrief(ctx, sc, newID(), briefContent{
		Goal: "summarize", Audience: "Residents", Detail: "standard", ContentLanguage: "vi",
		DesiredPageCount: json.RawMessage(`"auto"`), MustKeepNotes: []string{},
	})
	if err != nil {
		t.Fatal(err)
	}
	sourceID, _ := parseID(source.ID)
	briefID, _ := parseID(brief.ID)
	workspace, err := service.saveWorkspace(ctx, sc, newID(), workspaceInput{SourceID: sourceID, BriefID: briefID})
	if err != nil {
		t.Fatal(err)
	}
	input := analysisJobInput{SourceID: sourceID, BriefID: briefID, Version: workspace.Version}
	unknown, err := service.enqueueAnalysis(ctx, sc, newID(), input)
	if err != nil {
		t.Fatal(err)
	}
	staged, err := service.enqueueAnalysis(ctx, sc, newID(), input)
	if err != nil {
		t.Fatal(err)
	}
	snapshotID := newID().String()
	content, metadata, err := Analyze(ctx, MockAnalysisProvider{}, AnalysisInput{
		SourceID: source.ID, SourceText: source.Text, Brief: json.RawMessage(`{}`),
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	checkpoint, err := json.Marshal(Analysis{
		ID: snapshotID, ProjectID: sc.project.String(), ArtifactID: sc.artifact.String(),
		SourceID: source.ID, BriefID: brief.ID, CreatedAt: time.Now().UTC(),
		AnalysisContent: content, Provider: metadata,
	})
	if err != nil {
		t.Fatal(err)
	}
	// Recreate the durable state left by processes that stopped after dispatch
	// and after the validated checkpoint, without waiting for real lease expiry.
	for _, fixture := range []struct {
		id         string
		checkpoint []byte
	}{{unknown.ID, nil}, {staged.ID, checkpoint}} {
		if _, err := pool.Exec(ctx, `UPDATE planning_jobs SET status='running', calls_started=1,
			lease_token=$2, lease_expires_at=clock_timestamp()-interval '1 second',
			run_started_at=clock_timestamp()-interval '30 seconds', checkpoint=$3
			WHERE id=$1`, fixture.id, newID(), fixture.checkpoint); err != nil {
			t.Fatal(err)
		}
	}

	router := chi.NewRouter()
	service.Routes(router)
	get := func(path string, result any) {
		t.Helper()
		request := httptest.NewRequestWithContext(identity.WithUserID(ctx, owner), http.MethodGet,
			"/projects/"+sc.project.String()+"/artifacts/"+sc.artifact.String()+"/planning"+path, nil)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != http.StatusOK {
			t.Fatalf("GET %s: HTTP %d", path, response.Code)
		}
		if err := json.Unmarshal(response.Body.Bytes(), result); err != nil {
			t.Fatal(err)
		}
	}
	terminal := func(id string) job {
		t.Helper()
		for ctx.Err() == nil {
			var value struct{ Job job }
			get("/jobs/"+id, &value)
			if value.Job.Status == "failed" || value.Job.Status == "succeeded" {
				return value.Job
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("job %s did not finish", id)
		return job{}
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		service.RunWorkers(ctx)
	}()
	defer func() {
		cancel()
		<-done
	}()
	failed := terminal(unknown.ID)
	if failed.Error == nil || failed.Error.Code != "provider_outcome_unknown" || failed.Error.Retryable {
		t.Fatalf("unexpected recovered failure: %+v", failed)
	}
	succeeded := terminal(staged.ID)
	if succeeded.Result == nil || succeeded.Result.ID != snapshotID {
		t.Fatalf("checkpoint was not finalized: %+v", succeeded)
	}
	var result struct{ Analysis Analysis }
	get("/analyses/"+snapshotID, &result)
	if result.Analysis.SourceID != source.ID || result.Analysis.BriefID != brief.ID || provider.calls.Load() != 0 {
		t.Fatal("recovery changed snapshot lineage or repeated a provider call")
	}
}
