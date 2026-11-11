package planning

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"infocraft.local/api/internal/artifacts"
	"infocraft.local/api/internal/platform/dbgen"
	"infocraft.local/api/internal/platform/identity"
	"infocraft.local/api/internal/projects"
	"infocraft.local/api/internal/testutil"
)

func seedDirectionAnalysis(t *testing.T, ctx context.Context, service *Service, sc scope) workspace {
	t.Helper()
	quotes := []string{"Bước 1. Thu gom 120 kg.", "Bước 2. Lưu trữ 25% vật liệu.", "Bước 3. Đưa tới điểm thu gom."}
	savedSource, err := service.createSource(ctx, sc, newID(), sourceInput{Text: quotes[0] + "\n" + quotes[1] + "\n" + quotes[2]})
	if err != nil {
		t.Fatal(err)
	}
	savedBrief, err := service.createBrief(ctx, sc, newID(), briefContent{
		Goal: "guide", Audience: "Người dân", Detail: "standard", ContentLanguage: "vi",
		DesiredPageCount: json.RawMessage(`"auto"`), MustKeepNotes: []string{},
	})
	if err != nil {
		t.Fatal(err)
	}
	sourceID, _ := parseID(savedSource.ID)
	briefID, _ := parseID(savedBrief.ID)
	input := workspaceInput{SourceID: sourceID, BriefID: briefID}
	current, err := service.saveWorkspace(ctx, sc, newID(), input)
	if err != nil {
		t.Fatal(err)
	}
	analysisID := newID()
	units := []Unit{
		directionUnit("collect", "instruction", quotes[0], 0, "120"),
		directionUnit("store", "instruction", quotes[1], utf8.RuneCountInString(quotes[0])+1, "25%"),
		directionUnit("dropoff", "instruction", quotes[2], utf8.RuneCountInString(quotes[0])+utf8.RuneCountInString(quotes[1])+2),
	}
	for i := range units {
		units[i].Evidence[0].SourceID = savedSource.ID
		for j := range units[i].Facts {
			units[i].Facts[j].Evidence.SourceID = savedSource.ID
		}
	}
	snapshot := Analysis{
		ID: analysisID.String(), ProjectID: sc.project.String(), ArtifactID: sc.artifact.String(),
		CreatedAt: time.Now().UTC(), SourceID: savedSource.ID, BriefID: savedBrief.ID,
		AnalysisContent: AnalysisContent{Topic: "Thu gom rác", MainMessage: "Phân loại và thu gom", Units: units, Ambiguities: []Ambiguity{}, UnmetMustKeepNotes: []int{}},
		Provider:        ProviderMetadata{Mode: "mock", Model: "scripted-direction-fixture", PromptVersion: AnalysisPromptVersion, Calls: 1},
	}
	data, _ := json.Marshal(snapshot)
	if err := service.queries.InsertPlanningAnalysis(ctx, dbgen.InsertPlanningAnalysisParams{
		ID: analysisID, ProjectID: sc.project, ArtifactID: sc.artifact, SourceID: sourceID, BriefID: briefID, Snapshot: data,
	}); err != nil {
		t.Fatal(err)
	}
	// Represent the already accepted S4-03 result without calling any provider.
	job, err := service.enqueueAnalysis(ctx, sc, newID(), analysisJobInput{SourceID: sourceID, BriefID: briefID, Version: current.Version})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.pool.Exec(ctx, `UPDATE planning_jobs SET status='succeeded', result_type='analysis', result_id=$2 WHERE id=$1`, job.ID, analysisID); err != nil {
		t.Fatal(err)
	}
	input.Version, input.AnalysisID = current.Version, analysisID
	current, err = service.saveWorkspace(ctx, sc, newID(), input)
	if err != nil {
		t.Fatal(err)
	}
	return current
}

func planningTestRequest(t *testing.T, ctx context.Context, router http.Handler, sc scope, method, suffix string, payload any) *httptest.ResponseRecorder {
	t.Helper()
	var data []byte
	if payload != nil {
		var err error
		data, err = json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
	}
	request := httptest.NewRequestWithContext(identity.WithUserID(ctx, sc.owner), method,
		"/projects/"+sc.project.String()+"/artifacts/"+sc.artifact.String()+"/planning"+suffix, bytes.NewReader(data))
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}

func workspacePayload(current workspace, key pgtype.UUID, setID any, directionID any) map[string]any {
	return map[string]any{
		"baseWorkspaceVersion": current.Version, "sourceId": current.SourceID, "briefId": current.BriefID,
		"analysisId": current.AnalysisID, "directionSetId": setID, "directionId": directionID, "idempotencyKey": key,
	}
}

func decodeDirectionResponse(t *testing.T, response *httptest.ResponseRecorder) directionSet {
	t.Helper()
	if response.Code != http.StatusCreated && response.Code != http.StatusOK {
		t.Fatalf("direction request returned HTTP %d: %s", response.Code, response.Body.String())
	}
	var value struct{ DirectionSet directionSet }
	if err := json.Unmarshal(response.Body.Bytes(), &value); err != nil {
		t.Fatal(err)
	}
	return value.DirectionSet
}

func decodeWorkspaceResponse(t *testing.T, response *httptest.ResponseRecorder) workspace {
	t.Helper()
	if response.Code != http.StatusOK {
		t.Fatalf("workspace request returned HTTP %d: %s", response.Code, response.Body.String())
	}
	var value struct{ Workspace workspace }
	if err := json.Unmarshal(response.Body.Bytes(), &value); err != nil {
		t.Fatal(err)
	}
	return value.Workspace
}

func assertPlanningError(t *testing.T, response *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	var value struct{ Error JobError }
	if err := json.Unmarshal(response.Body.Bytes(), &value); err != nil {
		t.Fatal(err)
	}
	if response.Code != status || value.Error.Code != code {
		t.Fatalf("expected HTTP %d %s, got HTTP %d %s", status, code, response.Code, response.Body.String())
	}
}

func newDirectionScope(t *testing.T, ctx context.Context, pool *pgxpool.Pool, owner pgtype.UUID) scope {
	t.Helper()
	created, err := projects.NewService(pool).Create(ctx, owner, "Direction fixture")
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		ID pgtype.UUID `json:"documentId"`
	}
	if err := json.Unmarshal(created.Document, &document); err != nil {
		t.Fatal(err)
	}
	return scope{owner, created.Project.ID, document.ID}
}

func TestIntegrationDirectionsLifecycleAndOwnership(t *testing.T) {
	pool := testutil.Database(t)
	owner := testutil.Owner(t, pool)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	sc := newDirectionScope(t, ctx, pool, owner)
	provider := &countedMock{}
	service := NewService(pool, true, provider)
	current := seedDirectionAnalysis(t, ctx, service, sc)
	router := chi.NewRouter()
	service.Routes(router)
	key := newID()
	create := map[string]any{
		"analysisId": current.AnalysisID, "briefId": current.BriefID, "baseWorkspaceVersion": current.Version, "idempotencyKey": key,
	}
	set := decodeDirectionResponse(t, planningTestRequest(t, ctx, router, sc, http.MethodPost, "/direction-sets", create))
	if !reflect.DeepEqual(directionOptionFormats(set.DirectionSuggestions), []string{"process", "list", "statistics"}) || set.CatalogVersion != "s4-r1" {
		t.Fatalf("unexpected saved catalog: %+v", set)
	}
	afterCreate := decodeWorkspaceResponse(t, planningTestRequest(t, ctx, router, sc, http.MethodGet, "/workspace", nil))
	if afterCreate.Version != current.Version || afterCreate.DirectionSetID.Valid {
		t.Fatal("creating suggestions changed the active workspace")
	}
	selected := decodeWorkspaceResponse(t, planningTestRequest(t, ctx, router, sc, http.MethodPut, "/workspace", workspacePayload(current, newID(), set.ID, "process")))
	if selected.DirectionID == nil || *selected.DirectionID != "process" || selected.DirectionSetID.String() != set.ID || selected.Version != current.Version+1 {
		t.Fatalf("selection did not persist: %+v", selected)
	}
	if replay := decodeDirectionResponse(t, planningTestRequest(t, ctx, router, sc, http.MethodPost, "/direction-sets", create)); !reflect.DeepEqual(replay, set) {
		t.Fatal("replay changed the snapshot after the workspace version advanced")
	}
	create["baseWorkspaceVersion"] = selected.Version
	assertPlanningError(t, planningTestRequest(t, ctx, router, sc, http.MethodPost, "/direction-sets", create), http.StatusConflict, "idempotency_conflict")
	create["idempotencyKey"], create["baseWorkspaceVersion"] = newID(), current.Version
	assertPlanningError(t, planningTestRequest(t, ctx, router, sc, http.MethodPost, "/direction-sets", create), http.StatusConflict, "workspace_conflict")
	if stored := decodeDirectionResponse(t, planningTestRequest(t, ctx, router, sc, http.MethodGet, "/direction-sets/"+set.ID, nil)); !reflect.DeepEqual(stored, set) {
		t.Fatal("reading a stored set recomputed its content")
	}
	for _, pair := range []struct{ set, direction any }{{set.ID, "unavailable"}, {set.ID, nil}, {nil, "process"}, {newID(), "process"}} {
		assertPlanningError(t, planningTestRequest(t, ctx, router, sc, http.MethodPut, "/workspace", workspacePayload(selected, newID(), pair.set, pair.direction)), http.StatusUnprocessableEntity, "invalid_references")
	}
	other := scope{testutil.Owner(t, pool), sc.project, sc.artifact}
	assertPlanningError(t, planningTestRequest(t, ctx, router, other, http.MethodGet, "/direction-sets/"+set.ID, nil), http.StatusNotFound, "not_found")
	assertPlanningError(t, planningTestRequest(t, ctx, router, other, http.MethodPost, "/direction-sets", create), http.StatusNotFound, "not_found")
	artifact, err := artifacts.NewService(pool).Create(ctx, owner, sc.project, artifacts.Input{})
	if err != nil {
		t.Fatal(err)
	}
	sibling := scope{owner, sc.project, artifact.Artifact.ID}
	assertPlanningError(t, planningTestRequest(t, ctx, router, sibling, http.MethodGet, "/direction-sets/"+set.ID, nil), http.StatusNotFound, "not_found")
	siblingWorkspace := seedDirectionAnalysis(t, ctx, service, sibling)
	assertPlanningError(t, planningTestRequest(t, ctx, router, sibling, http.MethodPut, "/workspace", workspacePayload(siblingWorkspace, newID(), set.ID, "process")), http.StatusUnprocessableEntity, "invalid_references")
	unchanged := decodeWorkspaceResponse(t, planningTestRequest(t, ctx, router, sc, http.MethodGet, "/workspace", nil))
	if !reflect.DeepEqual(selected, unchanged) {
		t.Fatal("invalid requests changed the selected direction or workspace version")
	}
	// Outline rows belong to the next task. These references model an existing
	// approved snapshot and exercise this task's atomic invalidation contract.
	if _, err := pool.Exec(ctx, `UPDATE planning_workspaces SET outline_id=$3, approved_outline_id=$4 WHERE project_id=$1 AND artifact_id=$2`, sc.project, sc.artifact, newID(), newID()); err != nil {
		t.Fatal(err)
	}
	selected = decodeWorkspaceResponse(t, planningTestRequest(t, ctx, router, sc, http.MethodGet, "/workspace", nil))
	changeKey := newID()
	change := workspacePayload(selected, changeKey, set.ID, "list")
	changed := decodeWorkspaceResponse(t, planningTestRequest(t, ctx, router, sc, http.MethodPut, "/workspace", change))
	if changed.OutlineID.Valid || changed.ApprovedOutlineID.Valid || changed.DirectionID == nil || *changed.DirectionID != "list" {
		t.Fatal("changing direction retained obsolete outline or approval references")
	}
	if replay := decodeWorkspaceResponse(t, planningTestRequest(t, ctx, router, sc, http.MethodPut, "/workspace", change)); !reflect.DeepEqual(replay, changed) {
		t.Fatal("workspace replay increased the version or changed the selection")
	}
	assertPlanningError(t, planningTestRequest(t, ctx, router, sc, http.MethodPut, "/workspace", workspacePayload(selected, newID(), set.ID, "process")), http.StatusConflict, "workspace_conflict")
	updatedSource, err := service.createSource(ctx, sc, newID(), sourceInput{Text: "Nội dung mới."})
	if err != nil {
		t.Fatal(err)
	}
	upstreamChange := workspacePayload(changed, newID(), set.ID, "process")
	upstreamChange["sourceId"] = updatedSource.ID
	assertPlanningError(t, planningTestRequest(t, ctx, router, sc, http.MethodPut, "/workspace", upstreamChange), http.StatusUnprocessableEntity, "inconsistent_references")
	upstreamChange["idempotencyKey"], upstreamChange["directionId"] = newID(), "list"
	cleared := decodeWorkspaceResponse(t, planningTestRequest(t, ctx, router, sc, http.MethodPut, "/workspace", upstreamChange))
	if cleared.AnalysisID.Valid || cleared.DirectionSetID.Valid || cleared.DirectionID != nil {
		t.Fatal("changing the source did not clear echoed downstream references")
	}
	if old := decodeDirectionResponse(t, planningTestRequest(t, ctx, router, sc, http.MethodGet, "/direction-sets/"+set.ID, nil)); !reflect.DeepEqual(old, set) {
		t.Fatal("invalidation destroyed the old snapshot")
	}
	var revision, imageJobs int
	if err := pool.QueryRow(ctx, `SELECT revision, (SELECT count(*) FROM jobs WHERE project_id=$1) FROM documents WHERE project_id=$1 AND id=$2`, sc.project, sc.artifact).Scan(&revision, &imageJobs); err != nil {
		t.Fatal(err)
	}
	if revision != 1 || imageJobs != 0 || provider.calls.Load() != 0 {
		t.Fatal("direction creation or selection dispatched a provider or changed the document")
	}
}

func TestIntegrationDirectionsRejectStaleLineage(t *testing.T) {
	pool := testutil.Database(t)
	owner := testutil.Owner(t, pool)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	sc := newDirectionScope(t, ctx, pool, owner)
	service := NewService(pool, true, &countedMock{})
	current := seedDirectionAnalysis(t, ctx, service, sc)
	input := directionSetInput{AnalysisID: current.AnalysisID, BriefID: current.BriefID, Version: current.Version}
	key := newID()
	type outcome struct {
		set directionSet
		err error
	}
	results := make(chan outcome, 2)
	for range 2 {
		go func() {
			set, err := service.createDirectionSet(ctx, sc, key, input)
			results <- outcome{set, err}
		}()
	}
	first, second := <-results, <-results
	if first.err != nil || second.err != nil || !reflect.DeepEqual(first.set, second.set) {
		t.Fatalf("concurrent replay created inconsistent snapshots: %v, %v", first.err, second.err)
	}
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM planning_direction_sets WHERE project_id=$1 AND artifact_id=$2`, sc.project, sc.artifact).Scan(&count); err != nil || count != 1 {
		t.Fatalf("concurrent calls persisted %d snapshots: %v", count, err)
	}
	newBrief, err := service.createBrief(ctx, sc, newID(), briefContent{
		Goal: "summarize", Audience: "Người đọc mới", Detail: "concise", ContentLanguage: "vi",
		DesiredPageCount: json.RawMessage(`"auto"`), MustKeepNotes: []string{},
	})
	if err != nil {
		t.Fatal(err)
	}
	briefID, _ := parseID(newBrief.ID)
	changed, err := service.saveWorkspace(ctx, sc, newID(), workspaceInput{
		Version: current.Version, SourceID: current.SourceID, BriefID: briefID, AnalysisID: current.AnalysisID,
	})
	if err != nil {
		t.Fatal(err)
	}
	router := chi.NewRouter()
	service.Routes(router)
	assertPlanningError(t, planningTestRequest(t, ctx, router, sc, http.MethodPut, "/workspace", workspacePayload(changed, newID(), first.set.ID, "list")), http.StatusUnprocessableEntity, "inconsistent_references")
	assertPlanningError(t, planningTestRequest(t, ctx, router, sc, http.MethodPost, "/direction-sets", map[string]any{
		"analysisId": current.AnalysisID, "briefId": current.BriefID, "baseWorkspaceVersion": changed.Version, "idempotencyKey": newID(),
	}), http.StatusUnprocessableEntity, "inconsistent_references")
	stored := decodeDirectionResponse(t, planningTestRequest(t, ctx, router, sc, http.MethodGet, "/direction-sets/"+first.set.ID, nil))
	if !reflect.DeepEqual(stored, first.set) {
		t.Fatal("brief changes altered the historical direction set")
	}
}
