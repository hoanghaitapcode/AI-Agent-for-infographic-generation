package planning

import (
	"encoding/json"
	"github.com/go-chi/chi/v5"
	"infocraft.local/api/internal/testutil"
	"net/http"
	"testing"
)

func TestContentAnalysisInvalidOptions(t *testing.T) {
	service := NewService(nil, true, MockAnalysisProvider{})
	router := chi.NewRouter()
	service.Routes(router)
	sc := scope{newID(), newID(), newID()}
	body := map[string]any{"prompt": "Real Madrid", "sourceId": nil, "locale": "vi", "outputLanguage": "vi", "overrides": map[string]string{"goal": "invent"}, "sourceOnly": false, "baseWorkspaceVersion": 0, "idempotencyKey": newID()}
	assertPlanningError(t, planningTestRequest(t, t.Context(), router, sc, http.MethodPost, "/content-analysis-jobs", body), 400, "invalid_request")
}

func TestContentAnalysisGuidedLifecycle(t *testing.T) {
	ctx := t.Context()
	pool := testutil.Database(t)
	sc := newDirectionScope(t, ctx, pool, testutil.Owner(t, pool))
	service := NewService(pool, true, MockAnalysisProvider{})
	router := chi.NewRouter()
	service.Routes(router)
	body := map[string]any{"prompt": "Hướng dẫn cho học sinh. Rửa tay. Lau khô. Đeo găng.", "sourceId": nil, "locale": "vi", "outputLanguage": "vi", "overrides": map[string]any{"audience": "Chuyên gia", "desiredPageCount": 2, "mustKeepNotes": []string{"Rửa tay"}}, "sourceOnly": false, "baseWorkspaceVersion": 0, "idempotencyKey": newID()}
	submit := func() job {
		return decodeOutlineJobResponse(t, planningTestRequest(t, ctx, router, sc, "POST", "/content-analysis-jobs", body))
	}
	done := runDraftJob(t, service, router, sc, submit().ID)
	if done.Result == nil {
		t.Fatalf("failed: %+v", done.Error)
	}
	var data struct {
		Analysis Analysis `json:"analysis"`
	}
	response := planningTestRequest(t, ctx, router, sc, "GET", "/analyses/"+done.Result.ID, nil)
	if err := json.Unmarshal(response.Body.Bytes(), &data); err != nil {
		t.Fatal(err)
	}
	a := data.Analysis
	e := a.Evaluation
	if e == nil || e.Brief.Goal != "guide" || e.Brief.Audience != "Chuyên gia" || e.Origins["audience"] != "override" || string(e.Brief.DesiredPageCount) != "2" || len(e.Brief.MustKeepNotes) != 1 {
		t.Fatalf("wrong brief: %+v", e)
	}
	activate := map[string]any{"sourceId": a.SourceID, "briefId": a.BriefID, "analysisId": a.ID, "directionSetId": nil, "directionId": nil, "baseWorkspaceVersion": 0, "idempotencyKey": newID()}
	ws := decodeWorkspaceResponse(t, planningTestRequest(t, ctx, router, sc, "PUT", "/workspace", activate))
	if ws.AnalysisID.String() != a.ID || ws.BriefID.String() != a.BriefID || ws.SourceID.String() != a.SourceID || ws.DirectionID != nil {
		t.Fatal(ws)
	}
	if submit().ID != done.ID {
		t.Fatal("duplicate job")
	}
	body["sourceOnly"] = true
	if planningTestRequest(t, ctx, router, sc, "POST", "/content-analysis-jobs", body).Code != 409 {
		t.Fatal("key accepted for changed options")
	}
}
