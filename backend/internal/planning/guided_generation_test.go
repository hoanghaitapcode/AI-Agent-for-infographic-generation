package planning

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"infocraft.local/api/internal/images/imagebilling"
)

func guidedDraft(t *testing.T, b *personalBatchHarness, pages int) (Outline, workspace) {
	ctx, pool := b.ctx, b.pool
	sc := newDirectionScope(t, ctx, pool, b.sc.owner)
	b.sc = sc
	svc := NewService(pool, true, MockAnalysisProvider{})
	svc.EnableGenerationBatches(b.images, svc)
	svc.SetBatchBYOKEnabled(true)
	r := chi.NewRouter()
	svc.Routes(r)
	b.service, b.router = svc, r
	run := func(path string, payload map[string]any) string {
		j := decodeOutlineJobResponse(t, planningTestRequest(t, ctx, r, sc, "POST", path, payload))
		done := runDraftJob(t, svc, r, sc, j.ID)
		if done.Result == nil {
			t.Fatalf("%s failed %+v", path, done.Error)
		}
		return done.Result.ID
	}
	aid := run("/content-analysis-jobs", map[string]any{"prompt": "Real Madrid", "sourceId": nil, "locale": "vi", "outputLanguage": "vi", "sourceOnly": false, "overrides": map[string]any{}, "baseWorkspaceVersion": 0, "idempotencyKey": newID()})
	var a struct{ Analysis Analysis }
	if err := json.Unmarshal(planningTestRequest(t, ctx, r, sc, "GET", "/analyses/"+aid, nil).Body.Bytes(), &a); err != nil {
		t.Fatal(err)
	}
	ws := decodeWorkspaceResponse(t, planningTestRequest(t, ctx, r, sc, "PUT", "/workspace", map[string]any{"sourceId": a.Analysis.SourceID, "briefId": a.Analysis.BriefID, "analysisId": aid, "directionId": nil, "directionSetId": nil, "baseWorkspaceVersion": 0, "idempotencyKey": newID()}))
	oid := run("/outline-jobs", map[string]any{"mode": "content-first", "briefId": a.Analysis.BriefID, "analysisId": aid, "baseWorkspaceVersion": ws.Version, "idempotencyKey": newID()})

	o, _ := decodeOutlineGetResponse(t, b.request(sc, "GET", "/outlines/"+oid, nil))
	o.SourceItems = nil
	o.Pages[0].ID = "_page-1"
	o.Pages[0].Sections = o.Pages[0].Sections[:1]
	for n := 2; n <= pages; n++ {
		o.Pages = append(o.Pages, OutlinePage{
			ID: fmt.Sprintf("-page-%d", n), Title: fmt.Sprintf("Chapter %d", n),
			Sections: []OutlineSection{{
				ID: fmt.Sprintf("intro-%d", n),
				TextLabels: []PrintItem{{ID: fmt.Sprintf("line-%d", n), Text: fmt.Sprintf("Reviewed line %d", n)}},
			}},
		})
	}
	o, ws, _ = decodeOutlineMutationResponse(t, b.request(sc, "POST", "/outline-drafts", map[string]any{"parentOutlineId": oid, "content": OutlineContent{StructuredMetadata: o.StructuredMetadata, Pages: o.Pages}, "baseWorkspaceVersion": ws.Version, "idempotencyKey": newID()}), 201)
	return o, ws
}

func TestGuidedGeneration(t *testing.T) {
	b := newPersonalBatch(t, imagebilling.OpenAI)
	b.restart(true, true)
	o, ws := guidedDraft(t, b, 1)
	b.requestBody = map[string]any{"approvedOutlineId": o.ID, "contentHash": o.ContentHash, "baseWorkspaceVersion": ws.Version, "idempotencyKey": newID(), "design": map[string]string{"layoutId": "bento-grid"}, "settings": map[string]string{"aspectRatio": "1:1", "resolution": "1k", "quality": "high"}, "imageBilling": imagebilling.Selection{Source: imagebilling.Platform}}
	b.requestBody["providerMode"] = "real"
	assertPlanningError(t, b.post(), 409, "generation_unavailable")
	b.requestBody["providerMode"] = "mock"
	assertPlanningError(t, b.post(), 422, "outline_not_approved")
	_, ws, _ = decodeOutlineMutationResponse(t, b.request(b.sc, "POST", "/outlines/"+o.ID+"/approve", map[string]any{"contentHash": o.ContentHash, "baseWorkspaceVersion": ws.Version, "idempotencyKey": newID(), "acknowledgments": []string{"custom_content"}}), 200)
	assertPlanningError(t, b.post(), 409, "workspace_conflict")
	b.requestBody["baseWorkspaceVersion"] = ws.Version
	b.requestBody["contentHash"] = "obsolete"
	assertPlanningError(t, b.post(), 409, "approval_stale")
	b.requestBody["contentHash"] = o.ContentHash
	settings := b.requestBody["settings"].(map[string]string)
	settings["resolution"] = "4k"
	assertPlanningError(t, b.post(), 400, "invalid_request")
	settings["resolution"] = "1k"
	batch := b.decode(b.post(), 202)
	b.images.SetProviderMode("real")
	if b.decode(b.post(), 202).ID != batch.ID {
		t.Fatal("provider drift must not block replay")
	}
	b.images.SetProviderMode("mock")
	b.requestBody["imageBilling"] = b.billing
	assertPlanningError(t, b.post(), 409, "idempotency_conflict")
	b.advance(b.service, batch.ID)
	b.runOne()
	b.expect(b.advance(b.service, batch.ID), "completed:succeeded")
	if len(b.adapter.requests) != 1 || b.personal.submits() != 0 {
		t.Fatal("wrong payer or count")
	}
	req := b.adapter.requests[0]
	if req.Size != "1024x1024" || req.Quality != "high" || !strings.Contains(req.Prompt, "Real Madrid") {
		t.Fatalf("wrong provider request %+v", req)
	}
}

func TestGuidedProviderAndPageMapping(t *testing.T) {
	for _, tc := range []struct {
		pages    int
		provider imagebilling.Provider
	}{
		{1, imagebilling.OpenAI}, {2, ""}, {2, imagebilling.Gemini},
		{5, ""}, {5, imagebilling.GPTi2},
	} {
		t.Run(fmt.Sprintf("%d-%s", tc.pages, tc.provider), func(t *testing.T) {
			provider := tc.provider
			if provider == "" {
				provider = imagebilling.OpenAI // an available but unselected credential
			}
			b := newPersonalBatch(t, provider)
			b.restart(true, true)
			o, ws := guidedDraft(t, b, tc.pages)
			_, ws, _ = decodeOutlineMutationResponse(t, b.request(b.sc, "POST", "/outlines/"+o.ID+"/approve", map[string]any{
				"contentHash": o.ContentHash, "baseWorkspaceVersion": ws.Version,
				"idempotencyKey": newID(), "acknowledgments": []string{"custom_content"},
			}), 200)
			billing, selected, other := b.billing, b.personal, b.adapter
			if tc.provider == "" {
				billing = imagebilling.Selection{Source: imagebilling.Platform}
				selected, other = b.adapter, b.personal
			}
			settings := guidedSettings{"2:3", "1k", "low"}
			size, quality := "1024x1536", "low"
			if tc.provider == imagebilling.Gemini {
				settings = guidedSettings{"2:3", "auto", "auto"}
				size, quality = "", ""
			}
			b.requestBody = map[string]any{
				"approvedOutlineId": o.ID, "contentHash": o.ContentHash, "baseWorkspaceVersion": ws.Version,
				"idempotencyKey": newID(), "imageBilling": billing, "settings": settings,
				"design": map[string]string{"layoutId": "bento-grid", "styleId": "chalkboard"},
			}
			if tc.provider == "" {
				b.requestBody["providerMode"] = "mock"
			}
			batch := b.decode(b.post(), 202)
			if len(batch.Pages) != tc.pages || b.decode(b.post(), 202).ID != batch.ID {
				t.Fatal("page count or replay mismatch")
			}
			before, _ := b.document(b.sc.artifact.String())
			jobs := map[string]bool{}
			b.advance(b.service, batch.ID)
			for i, page := range o.Pages {
				current := b.get(batch.ID)
				id := current.Pages[i].ImageJobID
				if current.Settings == nil || *current.Settings != settings || current.Pages[i].PageID != page.ID || id == nil || jobs[*id] {
					t.Fatal("lost settings, page ID or job on reload")
				}
				jobs[*id] = true
				b.runOne()
				batch = b.advance(b.service, batch.ID)
				if selected.submits() != i+1 || other.submits() != 0 {
					t.Fatal("unexpected provider or request count")
				}
				req := selected.requests[i]
				if req.Size != size || req.Quality != quality || !strings.Contains(req.Prompt, page.Sections[0].TextLabels[0].Text) {
					t.Fatalf("wrong options or copy for %s", page.ID)
				}
			}
			for i, page := range batch.Pages {
				output, _ := b.document(page.OutputArtifactID)
				if output.Elements[0].AssetID != nil || output.Revision != page.BaseRevision {
					t.Fatal("output changed before Apply")
				}
				b.decode(b.apply(batch, i, page.BaseRevision, newID()), 200)
				output, _ = b.document(page.OutputArtifactID)
				if output.Elements[0].AssetID == nil || *output.Elements[0].AssetID != *page.AssetID {
					t.Fatal("wrong asset after Apply")
				}
			}
			after, _ := b.document(b.sc.artifact.String())
			if after.Revision != before.Revision {
				t.Fatal("source document changed")
			}
		})
	}
}
