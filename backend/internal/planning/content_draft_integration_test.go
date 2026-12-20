package planning

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"infocraft.local/api/internal/images"
	"infocraft.local/api/internal/layouts"
	"infocraft.local/api/internal/testutil"
)

func TestIntegrationContentDraftMigration(t *testing.T) {
	ctx := t.Context()
	tx, err := testutil.Database(t).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	run := func(sql string) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	// Mirror the affected columns from 00009 in session-local tables.
	run(`CREATE TEMP TABLE planning_jobs (
		kind text NOT NULL DEFAULT 'outline', provider_mode text NOT NULL DEFAULT 'mock',
		analysis_id uuid DEFAULT gen_random_uuid(), brief_id uuid DEFAULT gen_random_uuid(),
		direction_set_id uuid, direction_id text,
		CONSTRAINT planning_jobs_outline_refs_check CHECK (kind <> 'outline' OR
			(analysis_id IS NOT NULL AND brief_id IS NOT NULL AND direction_set_id IS NOT NULL
			AND direction_id IS NOT NULL AND provider_mode <> 'none')));
	CREATE TEMP TABLE planning_outlines (
		direction_set_id uuid NOT NULL, direction_id text NOT NULL, snapshot jsonb NOT NULL);
	INSERT INTO pg_temp.planning_outlines VALUES (
		gen_random_uuid(), 'legacy', '{"style":"paper-cut","palette":"warm","title":"Original"}');
	INSERT INTO pg_temp.planning_jobs (direction_set_id, direction_id)
		SELECT direction_set_id, direction_id FROM pg_temp.planning_outlines;`)
	raw, err := os.ReadFile("../../db/migrations/00027_content_draft.sql")
	if err != nil {
		t.Fatal(err)
	}
	up, down, ok := strings.Cut(strings.ReplaceAll(string(raw), "public.", "pg_temp."), "-- +goose Down")
	if !ok {
		t.Fatal("missing down migration")
	}
	run(up)
	run(down)
	run(up)
	var intact bool
	err = tx.QueryRow(ctx, `SELECT direction_id = 'legacy' AND
		snapshot = '{"style":"paper-cut","palette":"warm","title":"Original"}'::jsonb
		FROM pg_temp.planning_jobs JOIN pg_temp.planning_outlines USING (direction_set_id, direction_id)`).Scan(&intact)
	if err != nil || !intact {
		t.Fatalf("legacy outline lost its job or design: %v", err)
	}
	run(`INSERT INTO pg_temp.planning_jobs DEFAULT VALUES;
		INSERT INTO pg_temp.planning_outlines VALUES (NULL, NULL, '{}');`)
	for _, sql := range []string{
		"UPDATE pg_temp.planning_jobs SET direction_set_id = NULL WHERE direction_id IS NOT NULL",
		"UPDATE pg_temp.planning_jobs SET direction_id = NULL WHERE direction_set_id IS NOT NULL",
		"UPDATE pg_temp.planning_outlines SET direction_set_id = NULL WHERE direction_id IS NOT NULL",
		"UPDATE pg_temp.planning_outlines SET direction_id = NULL WHERE direction_set_id IS NOT NULL",
		"UPDATE pg_temp.planning_jobs SET analysis_id = NULL",
		"UPDATE pg_temp.planning_jobs SET brief_id = NULL",
		"UPDATE pg_temp.planning_jobs SET provider_mode = 'none'",
	} {
		run("SAVEPOINT invalid_write")
		var pgErr *pgconn.PgError
		if _, err := tx.Exec(ctx, sql); !errors.As(err, &pgErr) || pgErr.Code != "23514" {
			t.Fatalf("expected check violation for %s, got %v", sql, err)
		}
		run("ROLLBACK TO SAVEPOINT invalid_write")
	}
	if _, err := tx.Exec(ctx, down); err == nil {
		t.Fatal("unsafe rollback with directionless records succeeded")
	}
}

// Four source excerpts, including two must-keep facts. The built-in mock
// analysis returns at most three sentences.
type draftAnalysisFixture struct{ MockAnalysisProvider }

func (draftAnalysisFixture) Complete(_ context.Context, req AnalysisRequest) (AnalysisResponse, error) {
	content := AnalysisContent{
		Topic: "Thu gom rác", MainMessage: "Phân loại rác tại nguồn.",
		Ambiguities: []Ambiguity{}, UnmetMustKeepNotes: []int{},
	}
	start := 0
	for i, line := range strings.Split(req.Input.SourceText, "\n") {
		id := []string{"households", "sites", "sorting", "pickup"}[i]
		e := Evidence{SourceID: req.Input.SourceID, Quote: line, Start: start, End: start + utf8.RuneCountInString(line)}
		unit := Unit{ID: id, Text: line, Kind: "fact", Priority: "optional", Evidence: []Evidence{e}, Facts: []Fact{}}
		if i < 2 {
			unit.Priority = "required"
			unit.Facts = []Fact{{ID: id + "-count", Literal: req.Input.MustKeepNotes[i], Evidence: e}}
		}
		content.Units = append(content.Units, unit)
		start = e.End + 1
	}
	raw, err := json.Marshal(content)
	return AnalysisResponse{Raw: raw, Model: "fixture"}, err
}

// Run the actual worker loop and observe its result through the job API.
func runDraftJob(t *testing.T, service *Service, router http.Handler, sc scope, id string) job {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	done := make(chan struct{})
	go func() {
		defer close(done)
		service.RunWorkers(ctx)
	}()
	defer func() {
		cancel()
		<-done
	}()
	for ctx.Err() == nil {
		current := decodeOutlineJobResponse(t, planningTestRequest(t, ctx, router, sc, http.MethodGet, "/jobs/"+id, nil))
		if current.Status == "succeeded" || current.Status == "failed" {
			return current
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("job %s did not finish", id)
	return job{}
}

func TestIntegrationContentDraftLifecycle(t *testing.T) {
	ctx := t.Context()
	pool := testutil.Database(t)
	sc := newDirectionScope(t, ctx, pool, testutil.Owner(t, pool))
	document := func() string {
		t.Helper()
		var data string
		if err := pool.QueryRow(ctx, "SELECT to_jsonb(d)::text FROM documents d WHERE id=$1", sc.artifact).Scan(&data); err != nil {
			t.Fatal(err)
		}
		return data
	}
	before := document()
	service := NewService(pool, true, draftAnalysisFixture{})
	adapter := &scriptedImages{}
	service.EnableGenerationBatches(images.NewService(images.NewFileStore(t.TempDir(), "/api/v1/assets/"), adapter, images.NewDBRepository(pool)), service)
	router := chi.NewRouter()
	service.Routes(router)
	post := func(path string, body any) *httptest.ResponseRecorder {
		t.Helper()
		return planningTestRequest(t, ctx, router, sc, http.MethodPost, path, body)
	}
	get := func(path string) *httptest.ResponseRecorder {
		t.Helper()
		return planningTestRequest(t, ctx, router, sc, http.MethodGet, path, nil)
	}
	source, err := service.createSource(ctx, sc, newID(), sourceInput{
		Title: "Thu gom rác", Text: "Có 120 hộ tham gia.\nCó 3 điểm thu gom.\nPhân loại tại nhà.\nThu gom vào cuối tuần.",
	})
	if err != nil {
		t.Fatal(err)
	}
	brief, err := service.createBrief(ctx, sc, newID(), briefContent{
		Goal: "guide", Audience: "Cư dân", Detail: "standard", ContentLanguage: "vi",
		DesiredPageCount: json.RawMessage("2"), MustKeepNotes: []string{"120 hộ", "3 điểm"},
	})
	if err != nil {
		t.Fatal(err)
	}
	sourceID, _ := parseID(source.ID)
	briefID, _ := parseID(brief.ID)
	input := workspacePayload(workspace{SourceID: sourceID, BriefID: briefID}, newID(), nil, nil)
	initial := decodeWorkspaceResponse(t, planningTestRequest(t, ctx, router, sc, http.MethodPut, "/workspace", input))
	analysisJob := decodeOutlineJobResponse(t, post("/analysis-jobs", map[string]any{
		"sourceId": source.ID, "briefId": brief.ID, "baseWorkspaceVersion": initial.Version, "idempotencyKey": newID(),
	}))
	analysis := runDraftJob(t, service, router, sc, analysisJob.ID)
	if analysis.Result == nil {
		t.Fatalf("analysis failed: %+v", analysis.Error)
	}
	input["analysisId"], input["idempotencyKey"], input["baseWorkspaceVersion"] = analysis.Result.ID, newID(), initial.Version
	active := decodeWorkspaceResponse(t, planningTestRequest(t, ctx, router, sc, http.MethodPut, "/workspace", input))
	payload := map[string]any{
		"mode": "content-first", "analysisId": active.AnalysisID, "briefId": active.BriefID,
		"baseWorkspaceVersion": active.Version, "idempotencyKey": newID(),
	}
	for _, fields := range []map[string]any{
		{}, {"directionSetId": newID()}, {"directionId": "process"},
		{"mode": "content-first", "directionSetId": newID(), "directionId": "process"},
		{"mode": "content-first", "analysisId": "invalid"},
	} {
		bad := maps.Clone(payload)
		delete(bad, "mode")
		maps.Copy(bad, fields)
		assertPlanningError(t, post("/outline-jobs", bad), http.StatusBadRequest, "invalid_request")
	}
	wrongBrief := maps.Clone(payload)
	wrongBrief["briefId"] = newID()
	assertPlanningError(t, post("/outline-jobs", wrongBrief), http.StatusUnprocessableEntity, "inconsistent_references")
	queued := decodeOutlineJobResponse(t, post("/outline-jobs", payload))
	if replay := decodeOutlineJobResponse(t, post("/outline-jobs", payload)); replay.ID != queued.ID {
		t.Fatal("enqueue replay created a different job")
	}
	completed := runDraftJob(t, service, router, sc, queued.ID)
	if completed.Result == nil || completed.Result.ResourceType != "outline" ||
		completed.InputRefs.DirectionID != "" || completed.InputRefs.DirectionSetID != "" {
		t.Fatalf("unexpected outline result: %+v, error: %+v", completed, completed.Error)
	}
	if current := decodeWorkspaceResponse(t, get("/workspace")); !reflect.DeepEqual(current, active) {
		t.Fatalf("candidate changed the workspace: %+v", current)
	}
	candidate, _ := decodeOutlineGetResponse(t, get("/outlines/"+completed.Result.ID))
	if candidate.Style != "" || candidate.Palette != "" || candidate.DirectionID != "" || candidate.DirectionSetID != "" ||
		len(candidate.Pages) != 2 || len(candidate.Pages[0].Sections) != 2 || len(candidate.Pages[1].Sections) != 2 {
		t.Fatalf("expected a two-page candidate without design: %+v", candidate)
	}
	pages := candidate.Pages
	moved := pages[0].Sections[0]
	moved.Text = "Đã có 120 hộ tham gia phân loại rác."
	pages[0].Sections = pages[0].Sections[1:]
	pages[1].Sections = append(pages[1].Sections, moved)
	save := map[string]any{
		"parentOutlineId": candidate.ID, "content": OutlineContent{Pages: pages},
		"baseWorkspaceVersion": active.Version, "idempotencyKey": newID(),
	}
	saved, ws, issues := decodeOutlineMutationResponse(t, post("/outline-drafts", save), http.StatusCreated)
	if ws.Version != active.Version+1 || ws.OutlineID.String() != saved.ID || ws.ApprovedOutlineID.Valid ||
		ws.DirectionSetID.Valid || ws.DirectionID != nil || saved.ID == candidate.ID || saved.Status != "draft" ||
		saved.ParentOutlineID != candidate.ID || saved.ContentHash == "" || saved.ContentHash == candidate.ContentHash {
		t.Fatalf("unexpected saved draft: %+v, workspace: %+v", saved, ws)
	}
	replay, replayWS, _ := decodeOutlineMutationResponse(t, post("/outline-drafts", save), http.StatusCreated)
	if replay.ID != saved.ID || replayWS.Version != ws.Version {
		t.Fatal("save replay created a new revision")
	}
	conflict := maps.Clone(save)
	conflict["baseWorkspaceVersion"] = ws.Version
	assertPlanningError(t, post("/outline-drafts", conflict), http.StatusConflict, "idempotency_conflict")
	stale := maps.Clone(save)
	stale["idempotencyKey"] = newID()
	assertPlanningError(t, post("/outline-drafts", stale), http.StatusConflict, "workspace_conflict")
	// A new API instance must restore the saved revision without a provider.
	reader := chi.NewRouter()
	NewService(pool, true, nil).Routes(reader)
	reopened := decodeWorkspaceResponse(t, planningTestRequest(t, ctx, reader, sc, http.MethodGet, "/workspace", nil))
	reloaded, warnings := decodeOutlineGetResponse(t, planningTestRequest(t, ctx, reader, sc, http.MethodGet, "/outlines/"+reopened.OutlineID.String(), nil))
	pages[1].Sections[2].Origin = "user"
	if !reflect.DeepEqual(reopened, ws) || !reflect.DeepEqual(reloaded, saved) || !reflect.DeepEqual(warnings, issues) ||
		!reflect.DeepEqual(reloaded.Pages, pages) || reloaded.DirectionID != "" || reloaded.DirectionSetID != "" ||
		reloaded.Style != "" || reloaded.Palette != "" || reloaded.AnalysisID != analysis.Result.ID {
		t.Fatalf("draft changed on reload: %+v, issues: %+v", reloaded, warnings)
	}
	var loaded struct{ Analysis Analysis }
	if err := json.Unmarshal(get("/analyses/"+reloaded.AnalysisID).Body.Bytes(), &loaded); err != nil ||
		len(loaded.Analysis.Units) != 4 || len(loaded.Analysis.Units[0].Facts) != 1 || len(reloaded.Pages[1].Sections[2].PreservedFactIDs) != 1 {
		t.Fatalf("missing analysis or preserved facts: %v", err)
	}
	fact := loaded.Analysis.Units[0].Facts[0]
	if fact.ID != reloaded.Pages[1].Sections[2].PreservedFactIDs[0] || fact.Evidence.SourceID != source.ID ||
		fact.Evidence.Quote != "Có 120 hộ tham gia." || loaded.Analysis.MainMessage != "Phân loại rác tại nguồn." {
		t.Fatalf("lost evidence for the moved section: %+v", fact)
	}
	other := scope{testutil.Owner(t, pool), sc.project, sc.artifact}
	denied := planningTestRequest(t, ctx, router, other, http.MethodGet, "/outlines/"+saved.ID, nil)
	assertPlanningError(t, denied, http.StatusNotFound, "not_found")
	if strings.Contains(denied.Body.String(), moved.Text) || strings.Contains(denied.Body.String(), fact.Evidence.Quote) {
		t.Fatal("non-owner received draft text or evidence")
	}
	foreignScope := newDirectionScope(t, ctx, pool, sc.owner)
	foreign := seedDirectionAnalysis(t, ctx, service, foreignScope)
	foreignSave := maps.Clone(save)
	foreignSave["baseWorkspaceVersion"], foreignSave["idempotencyKey"] = foreign.Version, newID()
	assertPlanningError(t, planningTestRequest(t, ctx, router, foreignScope, http.MethodPost, "/outline-drafts", foreignSave),
		http.StatusUnprocessableEntity, "invalid_references")

	assertPlanningError(t, post("/generation-batches", map[string]any{
		"approvedOutlineId": saved.ID, "contentHash": saved.ContentHash, "baseWorkspaceVersion": ws.Version, "idempotencyKey": newID(),
	}), http.StatusUnprocessableEntity, "outline_not_approved")

	approve := map[string]any{
		"contentHash": saved.ContentHash, "baseWorkspaceVersion": ws.Version, "idempotencyKey": newID(),
		"acknowledgments": []string{"custom_content"},
	}
	path := "/outlines/" + saved.ID + "/approve"
	// Block the workspace update after the snapshot write. Cancellation must
	// roll back both writes and leave the same request key retryable.
	blocker, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer blocker.Rollback(context.Background())
	if _, err = blocker.Exec(ctx, "SELECT 1 FROM planning_workspaces WHERE project_id=$1 AND artifact_id=$2 FOR UPDATE", sc.project, sc.artifact); err != nil {
		t.Fatal(err)
	}
	timeout, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	failed := planningTestRequest(t, timeout, router, sc, http.MethodPost, path, approve)
	cancel()
	if err = blocker.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	unapproved, _ := decodeOutlineGetResponse(t, get("/outlines/"+saved.ID))
	if failed.Code < 400 || unapproved.Status != "draft" || !reflect.DeepEqual(ws, decodeWorkspaceResponse(t, get("/workspace"))) {
		t.Fatal("cancelled approval persisted partial changes")
	}
	approved, approvedWS, _ := decodeOutlineMutationResponse(t, post(path, approve), http.StatusOK)
	if approved.Status != "approved" || approvedWS.ApprovedOutlineID.String() != saved.ID || approvedWS.Version != ws.Version+1 || approved.ContentHash != saved.ContentHash || !reflect.DeepEqual(approved.Pages, saved.Pages) {
		t.Fatal("approval changed reviewed content")
	}
	assertPlanningError(t, planningTestRequest(t, ctx, router, other, http.MethodGet, "/outlines/"+saved.ID, nil), http.StatusNotFound, "not_found")
	ws = approvedWS
	suggestPath := "/outlines/" + saved.ID + "/suggest-designs"
	request := map[string]any{"baseWorkspaceVersion": ws.Version, "contentHash": saved.ContentHash, "locale": "vi", "catalogVersion": "guided-v1"}
	response := post(suggestPath, request)
	var designs struct {
		ApprovedOutlineID    string
		ContentHash          string
		BaseWorkspaceVersion int64
		CatalogVersion       string
		Locale               string
		Recommendations      []struct{ LayoutID, VariantID, StyleID, Reason string }
	}
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &designs) != nil || designs.ApprovedOutlineID != saved.ID || designs.ContentHash != saved.ContentHash || designs.BaseWorkspaceVersion != ws.Version || designs.CatalogVersion != "guided-v1" || designs.Locale != "vi" || len(designs.Recommendations) != 3 {
		t.Fatalf("unexpected recommendations %d: %s", response.Code, response.Body.String())
	}
	seen := map[layouts.Selection]bool{}
	for _, rec := range designs.Recommendations {
		sel := layouts.Selection{LayoutID: rec.LayoutID, VariantID: rec.VariantID, StyleID: rec.StyleID}
		if seen[sel] || !sel.Valid() || sel.VariantID == "timeline" || !strings.Contains(rec.Reason, "2 trang") {
			t.Fatalf("bad suggestion %+v", rec)
		}
		seen[sel] = true
	}
	assertPlanningError(t, planningTestRequest(t, ctx, router, other, http.MethodPost, suggestPath, request), http.StatusNotFound, "not_found")
	for field, code := range map[string]string{"contentHash": "content_hash_mismatch", "catalogVersion": "catalog_conflict"} {
		bad := maps.Clone(request)
		bad[field] = "stale"
		assertPlanningError(t, post(suggestPath, bad), http.StatusConflict, code)
	}
	// Save a second revision, this time removing one required fact.
	var imageJobs int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM jobs WHERE project_id=$1", sc.project).Scan(&imageJobs); err != nil || imageJobs != 0 {
		t.Fatalf("Analyse/Suggest jobs=%d err=%v", imageJobs, err)
	}
	pages[1].Sections = pages[1].Sections[1:]
	next, nextWS, missing := decodeOutlineMutationResponse(t, post("/outline-drafts", map[string]any{
		"parentOutlineId": saved.ID, "content": OutlineContent{Pages: pages}, "baseWorkspaceVersion": ws.Version, "idempotencyKey": newID(),
	}), http.StatusCreated)
	incomplete, restored := decodeOutlineGetResponse(t, get("/outlines/"+next.ID))
	assertPlanningError(t, post(suggestPath, request), http.StatusConflict, "workspace_conflict")
	request["baseWorkspaceVersion"] = nextWS.Version
	assertPlanningError(t, post(suggestPath, request), http.StatusConflict, "approval_stale")
	assertPlanningError(t, post("/outlines/"+next.ID+"/suggest-designs", request), http.StatusUnprocessableEntity, "outline_not_approved")
	if nextWS.Version != ws.Version+1 || nextWS.ApprovedOutlineID.Valid || nextWS.OutlineID.String() != next.ID ||
		incomplete.ParentOutlineID != saved.ID || incomplete.Status != "draft" || !reflect.DeepEqual(missing, restored) || !slices.ContainsFunc(restored, func(i Issue) bool {
		return i.Code == "required_unit_missing" && i.UnitID == "sites"
	}) {
		t.Fatalf("missing coverage was lost on reload: %+v", restored)
	}
	// A retained unit ID cannot stand in for a fact removed from the copy.
	stripped := approved.Pages
	stripped[1].Sections[2].Text = "Không còn số liệu"
	stripped[1].Sections[2].PreservedFactIDs = nil
	broken, brokenWS, _ := decodeOutlineMutationResponse(t, post("/outline-drafts", map[string]any{
		"parentOutlineId": next.ID, "content": OutlineContent{Pages: stripped}, "baseWorkspaceVersion": nextWS.Version, "idempotencyKey": newID(),
	}), http.StatusCreated)
	assertPlanningError(t, post("/outlines/"+broken.ID+"/approve", map[string]any{
		"contentHash": broken.ContentHash, "baseWorkspaceVersion": brokenWS.Version, "idempotencyKey": newID(), "acknowledgments": []string{"custom_content"},
	}), http.StatusUnprocessableEntity, "approval_blocked")
	var clean bool
	err = pool.QueryRow(ctx, `SELECT NOT EXISTS (SELECT FROM jobs WHERE project_id=$1)
		AND NOT EXISTS (SELECT FROM generation_batches WHERE project_id=$1)
		AND NOT EXISTS (SELECT FROM planning_direction_sets WHERE project_id=$1)
		AND (SELECT count(*) FROM planning_outlines WHERE project_id=$1 AND direction_set_id IS NULL AND direction_id IS NULL) = 4
		AND NOT EXISTS (SELECT FROM planning_outlines WHERE project_id=$2)`, sc.project, foreignScope.project).Scan(&clean)
	if err != nil || !clean || adapter.submits() != 0 || before != document() {
		t.Fatalf("unexpected document, design, revision, batch or image write: %v", err)
	}
}

func TestIntegrationContentDraftRecovery(t *testing.T) {
	ctx := t.Context()
	pool := testutil.Database(t)
	sc := newDirectionScope(t, ctx, pool, testutil.Owner(t, pool))
	service := NewService(pool, true, MockAnalysisProvider{})
	current := seedDirectionAnalysis(t, ctx, service, sc)
	router := chi.NewRouter()
	service.Routes(router)
	enqueue := func(w workspace) job {
		t.Helper()
		return decodeOutlineJobResponse(t, planningTestRequest(t, ctx, router, sc, http.MethodPost, "/outline-jobs", map[string]any{
			"mode": "content-first", "analysisId": w.AnalysisID, "briefId": w.BriefID,
			"baseWorkspaceVersion": w.Version, "idempotencyKey": newID(),
		}))
	}
	first := runDraftJob(t, service, router, sc, enqueue(current).ID)
	if first.Result == nil {
		t.Fatalf("failed to create initial candidate: %+v", first.Error)
	}
	candidate, _ := decodeOutlineGetResponse(t, planningTestRequest(t, ctx, router, sc, http.MethodGet, "/outlines/"+first.Result.ID, nil))
	pages := candidate.Pages
	pages[0].Title = "Giữ bản chỉnh tay"
	saved, active, _ := decodeOutlineMutationResponse(t, planningTestRequest(t, ctx, router, sc, http.MethodPost, "/outline-drafts", map[string]any{
		"parentOutlineId": candidate.ID, "content": OutlineContent{Pages: pages},
		"baseWorkspaceVersion": current.Version, "idempotencyKey": newID(),
	}), http.StatusCreated)

	// The worker loses its provider after admission. A new request can retry.
	calls := 0
	service.provider = scriptedAnalysisProvider{complete: func(context.Context, AnalysisRequest) (AnalysisResponse, error) {
		calls++
		return AnalysisResponse{}, &AnalysisError{Code: "provider_unavailable", Retryable: true}
	}}
	analysis := decodeOutlineJobResponse(t, planningTestRequest(t, ctx, router, sc, "POST", "/content-analysis-jobs", map[string]any{
		"prompt": "Câu lạc bộ Real Madrid", "sourceId": nil, "locale": "vi", "outputLanguage": "vi", "sourceOnly": false,
		"overrides": map[string]any{}, "baseWorkspaceVersion": active.Version, "idempotencyKey": newID(),
	}))
	resultFailure := runDraftJob(t, service, router, sc, analysis.ID)
	var jobs int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM jobs WHERE project_id=$1", sc.project).Scan(&jobs); err != nil || jobs != 0 || calls != 1 || resultFailure.Error == nil || resultFailure.Error.Code != "provider_unavailable" {
		t.Fatalf("analysis failure=%+v text=%d jobs=%d err=%v", resultFailure.Error, calls, jobs, err)
	}
	service.provider = MockAnalysisProvider{}
	pending := enqueue(active)
	service.SetOutlineProvider(nil)
	failed := runDraftJob(t, service, router, sc, pending.ID)
	if failed.Error == nil || !failed.Error.Retryable || failed.Error.Code != "provider_unavailable" {
		t.Fatalf("expected retryable provider failure: %+v", failed.Error)
	}
	service.SetOutlineProvider(MockOutlineProvider{})
	retry := enqueue(active)
	// Simulate a restart after validation and before committing the candidate.
	// Reuse a real checkpoint shape and give it the retry's fresh candidate ID.
	candidateID := newID()
	_, err := pool.Exec(ctx, `UPDATE planning_jobs SET status='running', calls_started=1,
		lease_token=gen_random_uuid(), lease_expires_at=clock_timestamp()-interval '1 second',
		run_started_at=clock_timestamp()-interval '30 seconds',
		checkpoint=(SELECT snapshot || jsonb_build_object('id', $2::uuid) FROM planning_outlines WHERE id=$3)
		WHERE id=$1`, retry.ID, candidateID, candidate.ID)
	if err != nil {
		t.Fatal(err)
	}
	restarted := NewService(pool, true, nil)
	recovered := runDraftJob(t, restarted, router, sc, retry.ID)
	if recovered.Result == nil || recovered.Result.ID != candidateID.String() {
		t.Fatalf("worker could not recover checkpoint without a provider: %+v", recovered.Error)
	}
	result, _ := decodeOutlineGetResponse(t, planningTestRequest(t, ctx, router, sc, http.MethodGet, "/outlines/"+recovered.Result.ID, nil))
	after := decodeWorkspaceResponse(t, planningTestRequest(t, ctx, router, sc, http.MethodGet, "/workspace", nil))
	reloaded, _ := decodeOutlineGetResponse(t, planningTestRequest(t, ctx, router, sc, http.MethodGet, "/outlines/"+after.OutlineID.String(), nil))
	if result.ContentHash != candidate.ContentHash || result.Style != "" || result.Palette != "" || result.DirectionID != "" ||
		result.DirectionSetID != "" || !reflect.DeepEqual(active, after) || !reflect.DeepEqual(saved, reloaded) {
		t.Fatal("retry changed the checkpoint or replaced the active draft")
	}
}
