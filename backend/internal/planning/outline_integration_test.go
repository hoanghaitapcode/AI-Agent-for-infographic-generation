package planning

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/platform/dbgen"
	"infocraft.local/api/internal/testutil"
)

func decodeOutlineJobResponse(t *testing.T, response *httptest.ResponseRecorder) job {
	t.Helper()
	if response.Code != http.StatusAccepted && response.Code != http.StatusOK {
		t.Fatalf("expected HTTP 200/202, got HTTP %d: %s", response.Code, response.Body.String())
	}
	var payload struct {
		Job job `json:"job"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("read job response: %v\n%s", err, response.Body.String())
	}
	return payload.Job
}

func decodeOutlineGetResponse(t *testing.T, response *httptest.ResponseRecorder) (Outline, []Issue) {
	t.Helper()
	if response.Code != http.StatusOK {
		t.Fatalf("expected HTTP 200, got HTTP %d: %s", response.Code, response.Body.String())
	}
	var payload struct {
		Outline Outline `json:"outline"`
		Issues  []Issue `json:"issues"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("read outline response: %v\n%s", err, response.Body.String())
	}
	return payload.Outline, payload.Issues
}

func seedWorkspaceForOutline(t *testing.T, ctx context.Context, service *Service, sc scope) (dbgen.PlanningWorkspace, directionSet) {
	t.Helper()
	source, err := service.createSource(ctx, sc, newID(), sourceInput{
		Title: "Phân loại rác",
		Text:  "Năm 2025, có 120 hộ tham gia. Phường mở 3 điểm thu gom rác tái chế.",
	})
	if err != nil {
		t.Fatal(err)
	}
	brief, err := service.createBrief(ctx, sc, newID(), briefContent{
		Goal: "guide", Audience: "Cư dân", Detail: "standard", ContentLanguage: "vi",
		DesiredPageCount: json.RawMessage(`"auto"`), MustKeepNotes: []string{"120"},
	})
	if err != nil {
		t.Fatal(err)
	}
	sourceID, _ := parseID(source.ID)
	briefID, _ := parseID(brief.ID)
	ws, err := service.saveWorkspace(ctx, sc, newID(), workspaceInput{SourceID: sourceID, BriefID: briefID})
	if err != nil {
		t.Fatal(err)
	}
	// Seed Analysis
	content, meta, err := Analyze(ctx, MockAnalysisProvider{}, AnalysisInput{
		SourceID: source.ID, SourceText: source.Text, SourceTitle: source.Title,
		Brief: json.RawMessage(`{}`), MustKeepNotes: []string{"120"},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	analysisID := newID()
	analysis := Analysis{
		ID: analysisID.String(), ProjectID: sc.project.String(), ArtifactID: sc.artifact.String(),
		SourceID: source.ID, BriefID: brief.ID, CreatedAt: time.Now().UTC(),
		AnalysisContent: content, Provider: meta,
	}
	analysisData, _ := json.Marshal(analysis)
	if err := service.queries.InsertPlanningAnalysis(ctx, dbgen.InsertPlanningAnalysisParams{
		ID: analysisID, ProjectID: sc.project, ArtifactID: sc.artifact,
		SourceID: sourceID, BriefID: briefID, Snapshot: analysisData,
	}); err != nil {
		t.Fatal(err)
	}
	// Represent the already accepted S4-03 result without calling any provider.
	job, err := service.enqueueAnalysis(ctx, sc, newID(), analysisJobInput{SourceID: sourceID, BriefID: briefID, Version: ws.Version})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.pool.Exec(ctx, `UPDATE planning_jobs SET status='succeeded', result_type='analysis', result_id=$2 WHERE id=$1`, job.ID, analysisID); err != nil {
		t.Fatal(err)
	}
	ws, err = service.saveWorkspace(ctx, sc, newID(), workspaceInput{
		SourceID: sourceID, BriefID: briefID, AnalysisID: analysisID, Version: ws.Version,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Seed DirectionSet
	set, err := service.createDirectionSet(ctx, sc, newID(), directionSetInput{
		AnalysisID: analysisID, BriefID: briefID, Version: ws.Version,
	})
	if err != nil {
		t.Fatal(err)
	}
	setID, _ := parseID(set.ID)
	selectedDir := set.Options[0].ID
	ws, err = service.saveWorkspace(ctx, sc, newID(), workspaceInput{
		SourceID: sourceID, BriefID: briefID, AnalysisID: analysisID,
		DirectionSetID: setID, DirectionID: pgtype.Text{String: selectedDir, Valid: true},
		Version: ws.Version,
	})
	if err != nil {
		t.Fatal(err)
	}
	row, err := getWorkspace(ctx, service.queries, sc)
	if err != nil {
		t.Fatal(err)
	}
	return row, set
}

func TestIntegrationOutlineLifecycleAndWorker(t *testing.T) {
	if os.Getenv("TEST_DATABASE_URL") == "" {
		return
	}
	pool := testutil.Database(t)
	owner := testutil.Owner(t, pool)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	sc := newDirectionScope(t, ctx, pool, owner)
	provider := &countedMock{}
	service := NewService(pool, true, provider)
	service.SetOutlineProvider(MockOutlineProvider{})

	current, dirSet := seedWorkspaceForOutline(t, ctx, service, sc)
	router := chi.NewRouter()
	service.Routes(router)

	key := newID()
	enqueuePayload := map[string]any{
		"analysisId":           current.AnalysisID.String(),
		"briefId":              current.BriefID.String(),
		"directionSetId":       current.DirectionSetID.String(),
		"directionId":          current.DirectionID.String,
		"baseWorkspaceVersion": current.Version,
		"idempotencyKey":       key.String(),
	}

	// 1. POST /outline-jobs returns 202 Accepted with kind=outline
	resp := planningTestRequest(t, ctx, router, sc, http.MethodPost, "/outline-jobs", enqueuePayload)
	job := decodeOutlineJobResponse(t, resp)
	if job.Kind != "outline" || job.Status != "queued" {
		t.Fatalf("expected queued outline job, got kind=%s status=%s", job.Kind, job.Status)
	}

	// Idempotency replay with same key returns same job
	replayResp := planningTestRequest(t, ctx, router, sc, http.MethodPost, "/outline-jobs", enqueuePayload)
	replayed := decodeOutlineJobResponse(t, replayResp)
	if replayed.ID != job.ID {
		t.Fatalf("expected replayed job to have ID %s, got %s", job.ID, replayed.ID)
	}

	// Idempotency conflict with different payload
	conflictingPayload := map[string]any{
		"analysisId":           current.AnalysisID.String(),
		"briefId":              current.BriefID.String(),
		"directionSetId":       current.DirectionSetID.String(),
		"directionId":          current.DirectionID.String,
		"baseWorkspaceVersion": current.Version + 1,
		"idempotencyKey":       key.String(),
	}
	assertPlanningError(t, planningTestRequest(t, ctx, router, sc, http.MethodPost, "/outline-jobs", conflictingPayload), http.StatusConflict, "idempotency_conflict")

	// 2. Run worker to claim and process the outline job
	workerClaimed, err := service.queries.ClaimPlanningJob(ctx, newID())
	if err != nil {
		t.Fatalf("worker failed to claim job: %v", err)
	}
	if workerClaimed.ID.String() != job.ID || workerClaimed.Kind != "outline" {
		t.Fatalf("claimed unexpected job: id=%s kind=%s", workerClaimed.ID.String(), workerClaimed.Kind)
	}

	if err := service.processOutline(ctx, workerClaimed); err != nil {
		t.Fatalf("processOutline failed: %v", err)
	}

	// 3. GET /jobs/{jobId} returns succeeded status and result
	jobResp := planningTestRequest(t, ctx, router, sc, http.MethodGet, "/jobs/"+job.ID, nil)
	succeededJob := decodeOutlineJobResponse(t, jobResp)
	if succeededJob.Status != "succeeded" {
		t.Fatalf("expected job status succeeded, got %s", succeededJob.Status)
	}
	if succeededJob.Result == nil || succeededJob.Result.ResourceType != "outline" || succeededJob.Result.ID == "" {
		t.Fatalf("expected outline result, got %+v", succeededJob.Result)
	}

	outlineID := succeededJob.Result.ID

	// 4. Verify workspace has NOT been auto-bound/approved
	wsAfter := decodeWorkspaceResponse(t, planningTestRequest(t, ctx, router, sc, http.MethodGet, "/workspace", nil))
	if wsAfter.OutlineID.Valid || wsAfter.ApprovedOutlineID.Valid {
		t.Fatal("worker must not auto-bind or approve the candidate outline in the workspace")
	}

	// 5. GET /outlines/{outlineId} returns snapshot + issues
	outlineResp := planningTestRequest(t, ctx, router, sc, http.MethodGet, "/outlines/"+outlineID, nil)
	outline, issues := decodeOutlineGetResponse(t, outlineResp)
	if outline.Status != "draft" {
		t.Fatalf("expected outline status draft, got %s", outline.Status)
	}
	if len(outline.Pages) < 1 || len(outline.Pages) > 5 {
		t.Fatalf("expected 1-5 pages, got %d", len(outline.Pages))
	}
	if outline.AnalysisID != current.AnalysisID.String() || outline.DirectionSetID != current.DirectionSetID.String() {
		t.Fatalf("lineage mismatch in stored outline: %+v", outline)
	}
	_ = issues

	// 6. GET /jobs?kind=outline lists the outline job
	listResp := planningTestRequest(t, ctx, router, sc, http.MethodGet, "/jobs?kind=outline", nil)
	var listPayload struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	if err := json.Unmarshal(listResp.Body.Bytes(), &listPayload); err != nil {
		t.Fatal(err)
	}
	foundInList := false
	for _, it := range listPayload.Items {
		if it.ID == job.ID {
			foundInList = true
			break
		}
	}
	if !foundInList {
		t.Fatalf("expected job %s in outline jobs list", job.ID)
	}

	// 7. Isolation: other user receives 404
	otherOwner := testutil.Owner(t, pool)
	otherSc := scope{otherOwner, sc.project, sc.artifact}
	assertPlanningError(t, planningTestRequest(t, ctx, router, otherSc, http.MethodGet, "/outlines/"+outlineID, nil), http.StatusNotFound, "not_found")
	assertPlanningError(t, planningTestRequest(t, ctx, router, otherSc, http.MethodGet, "/jobs/"+job.ID, nil), http.StatusNotFound, "not_found")
	// Clearing a direction must not turn its old candidate into a content-first draft.
	first := dirSet.Options[0]
	cleared := decodeWorkspaceResponse(t, planningTestRequest(t, ctx, router, sc, http.MethodPut, "/workspace", workspacePayload(wsAfter, newID(), nil, nil)))
	save := map[string]any{
		"parentOutlineId": outline.ID, "content": OutlineContent{Pages: outline.Pages},
		"baseWorkspaceVersion": cleared.Version, "idempotencyKey": newID(),
	}
	assertPlanningError(t, planningTestRequest(t, ctx, router, sc, http.MethodPost, "/outline-drafts", save), http.StatusUnprocessableEntity, "inconsistent_references")
	save["parentOutlineId"] = nil
	assertPlanningError(t, planningTestRequest(t, ctx, router, sc, http.MethodPost, "/outline-drafts", save), http.StatusBadRequest, "invalid_request")

	next := decodeOutlineJobResponse(t, planningTestRequest(t, ctx, router, sc, http.MethodPost, "/outline-jobs", map[string]any{
		"mode": "content-first", "analysisId": cleared.AnalysisID, "briefId": cleared.BriefID,
		"baseWorkspaceVersion": cleared.Version, "idempotencyKey": newID(),
	}))
	claimed, err := service.queries.ClaimPlanningJob(ctx, newID())
	if err != nil || claimed.ID.String() != next.ID {
		t.Fatalf("claim content-first job: %v", err)
	}
	if err := service.processOutline(ctx, claimed); err != nil {
		t.Fatal(err)
	}
	completed := decodeOutlineJobResponse(t, planningTestRequest(t, ctx, router, sc, http.MethodGet, "/jobs/"+next.ID, nil))
	if completed.Result == nil {
		t.Fatalf("missing content-first candidate: %+v", completed)
	}
	saveUnedited := func(candidate Outline, current workspace) (Outline, workspace) {
		t.Helper()
		payload := map[string]any{
			"parentOutlineId": candidate.ID, "content": OutlineContent{Pages: candidate.Pages},
			"baseWorkspaceVersion": current.Version, "idempotencyKey": newID(),
		}
		draft, active, savedIssues := decodeOutlineMutationResponse(t, planningTestRequest(t, ctx, router, sc, http.MethodPost, "/outline-drafts", payload), http.StatusCreated)
		_, _, replayIssues := decodeOutlineMutationResponse(t, planningTestRequest(t, ctx, router, sc, http.MethodPost, "/outline-drafts", payload), http.StatusCreated)
		reloaded, reloadIssues := decodeOutlineGetResponse(t, planningTestRequest(t, ctx, router, sc, http.MethodGet, "/outlines/"+draft.ID, nil))
		for operation, issues := range map[string][]Issue{"save": savedIssues, "replay": replayIssues, "reload": reloadIssues} {
			if issues == nil || len(issues) != 0 {
				t.Errorf("%s clean draft (direction %q): expected empty issues array, got %#v", operation, candidate.DirectionID, issues)
			}
		}
		return reloaded, active
	}
	candidate, _ := decodeOutlineGetResponse(t, planningTestRequest(t, ctx, router, sc, http.MethodGet, "/outlines/"+completed.Result.ID, nil))
	_, active := saveUnedited(candidate, cleared)
	reselected := decodeWorkspaceResponse(t, planningTestRequest(t, ctx, router, sc, http.MethodPut, "/workspace", workspacePayload(active, newID(), dirSet.ID, first.ID)))
	save["parentOutlineId"], save["baseWorkspaceVersion"] = completed.Result.ID, reselected.Version
	assertPlanningError(t, planningTestRequest(t, ctx, router, sc, http.MethodPost, "/outline-drafts", save), http.StatusUnprocessableEntity, "inconsistent_references")
	reopened, _ := decodeOutlineGetResponse(t, planningTestRequest(t, ctx, router, sc, http.MethodGet, "/outlines/"+outlineID, nil))
	if reopened.ContentHash != outline.ContentHash || reopened.DirectionID != first.ID || reopened.DirectionSetID != dirSet.ID || reopened.Style != first.Style || reopened.Palette != first.Palette {
		t.Fatal("legacy candidate changed after switching modes")
	}
	legacy, _ := saveUnedited(reopened, reselected)
	if legacy.ParentOutlineID != outlineID || legacy.ContentHash != outline.ContentHash || legacy.DirectionSetID != dirSet.ID ||
		legacy.DirectionID != first.ID || legacy.Style != first.Style || legacy.Palette != first.Palette {
		t.Fatal("legacy draft lost its parent, content, or design")
	}
}
