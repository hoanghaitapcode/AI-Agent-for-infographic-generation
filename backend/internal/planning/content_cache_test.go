package planning

import (
	"testing"

	"github.com/go-chi/chi/v5"
	"infocraft.local/api/internal/testutil"
)

func TestContentAnalysisCacheScope(t *testing.T) {
	ctx := t.Context()
	pool := testutil.Database(t)
	sc := newDirectionScope(t, ctx, pool, testutil.Owner(t, pool))
	service := NewService(pool, true, MockAnalysisProvider{})
	router := chi.NewRouter()
	service.Routes(router)
	body := map[string]any{"prompt": "Real Madrid", "sourceId": nil, "locale": "vi", "outputLanguage": "vi", "overrides": map[string]string{}, "sourceOnly": false, "baseWorkspaceVersion": 0, "idempotencyKey": newID()}
	submit := func() job {
		return decodeOutlineJobResponse(t, planningTestRequest(t, ctx, router, sc, "POST", "/content-analysis-jobs", body))
	}
	first := runDraftJob(t, service, router, sc, submit().ID)
	if first.Result == nil {
		t.Fatal(first.Error)
	}
	body["idempotencyKey"] = newID()
	hit := submit()
	if hit.Status != "succeeded" || hit.ID == first.ID || hit.Result == nil || hit.InputRefs != first.InputRefs || submit().ID != hit.ID {
		t.Fatalf("cache or replay mismatch: %+v", hit)
	}
	body["sourceOnly"] = true
	if planningTestRequest(t, ctx, router, sc, "POST", "/content-analysis-jobs", body).Code != 409 {
		t.Fatal("cache replay accepted changed options")
	}
	body["sourceOnly"] = false
	for field, value := range map[string]any{"locale": "en", "outputLanguage": "en", "sourceOnly": true, "overrides": map[string]string{"audience": "Fans"}, "prompt": "Real Madrid CF", "sourceId": first.InputRefs.SourceID} {
		original := body[field]
		body[field] = value
		body["idempotencyKey"] = newID()
		miss := submit()
		if miss.Status != "queued" {
			t.Fatalf("%s reused stale result", field)
		}
		if runDraftJob(t, service, router, sc, miss.ID).Result == nil {
			t.Fatalf("%s did not resolve", field)
		}
		body[field] = original
	}
	activate := map[string]any{"sourceId": hit.InputRefs.SourceID, "briefId": hit.InputRefs.BriefID, "analysisId": hit.Result.ID, "directionSetId": nil, "directionId": nil, "baseWorkspaceVersion": 0, "idempotencyKey": newID()}
	if planningTestRequest(t, ctx, router, sc, "PUT", "/workspace", activate).Code != 422 {
		t.Fatal("stale cache result could be activated")
	}
	body["idempotencyKey"] = newID()
	latest := submit()
	if latest.Result == nil {
		t.Fatal("expected reuse")
	}
	activate["analysisId"] = latest.Result.ID
	activate["idempotencyKey"] = newID()
	ws := decodeWorkspaceResponse(t, planningTestRequest(t, ctx, router, sc, "PUT", "/workspace", activate))
	body["baseWorkspaceVersion"], body["idempotencyKey"] = ws.Version, newID()
	if submit().Status != "queued" {
		t.Fatal("reused after workspace change")
	}
}
