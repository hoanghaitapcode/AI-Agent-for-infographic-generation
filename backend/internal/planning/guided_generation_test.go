package planning

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"infocraft.local/api/internal/images"
	"infocraft.local/api/internal/images/imagebilling"
	"infocraft.local/api/internal/testutil"
)

func guidedInput(t *testing.T, b *personalBatchHarness, prompt string, only bool, overrides map[string]any) (Analysis, Outline, workspace) {
	ctx, pool := b.ctx, b.pool
	sc := newDirectionScope(t, ctx, pool, b.sc.owner)
	b.sc = sc
	counter := &countingGuidedAnalysis{}
	svc := NewService(pool, true, counter)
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
	aid := run("/content-analysis-jobs", map[string]any{"prompt": prompt, "sourceId": nil, "locale": "vi", "outputLanguage": "vi", "sourceOnly": only, "overrides": overrides, "baseWorkspaceVersion": 0, "idempotencyKey": newID()})
	var a struct{ Analysis Analysis }
	if err := json.Unmarshal(planningTestRequest(t, ctx, r, sc, "GET", "/analyses/"+aid, nil).Body.Bytes(), &a); err != nil {
		t.Fatal(err)
	}
	if a.Analysis.Evaluation == nil || counter.calls != 1 {
		t.Fatalf("expected Decision and one mock Analysis call, got %d", counter.calls)
	}
	if a.Analysis.Evaluation.Decision == "clarify" {
		return a.Analysis, Outline{}, workspace{}
	}
	ws := decodeWorkspaceResponse(t, planningTestRequest(t, ctx, r, sc, "PUT", "/workspace", map[string]any{"sourceId": a.Analysis.SourceID, "briefId": a.Analysis.BriefID, "analysisId": aid, "directionId": nil, "directionSetId": nil, "baseWorkspaceVersion": 0, "idempotencyKey": newID()}))
	oid := run("/outline-jobs", map[string]any{"mode": "content-first", "briefId": a.Analysis.BriefID, "analysisId": aid, "baseWorkspaceVersion": ws.Version, "idempotencyKey": newID()})

	o, _ := decodeOutlineGetResponse(t, b.request(sc, "GET", "/outlines/"+oid, nil))
	if counter.calls != 1 {
		t.Fatal("outline repeated analysis")
	}
	return a.Analysis, o, ws
}

func TestGuidedEvaluationAndSource(t *testing.T) {
	testutil.RequireDatabase(t)
	const topic = "Câu lạc bộ Real Madrid"
	for _, tc := range []struct{ prompt, decision string }{
		{topic, "enrich"}, {topic, "source-only"}, {"Bóng đá", "clarify"}, {"Bước 1: Rửa tay. Bước 2: Lau khô. Bước 3: Đeo găng.", "proceed"},
	} {
		t.Run(tc.decision, func(t *testing.T) {
			b := newPersonalBatch(t, imagebilling.OpenAI)
			a, o, _ := guidedInput(t, b, tc.prompt, tc.decision == "source-only", map[string]any{})
			if a.Evaluation.Decision != tc.decision || a.ContentInput.Prompt != tc.prompt || b.count("SELECT count(*) FROM jobs WHERE project_id=$1", b.sc.project) != 0 || b.adapter.submits()+b.personal.submits() != 0 {
				t.Fatalf("decision=%s, check input and image activity", a.Evaluation.Decision)
			}
			if tc.decision == "clarify" {
				return
			}
			source, ai := 0, 0
			for _, p := range o.Pages {
				for _, s := range p.Sections {
					for _, line := range s.TextLabels {
						switch line.Origin {
						case "source":
							source++
							if !strings.Contains(tc.prompt, line.Text) || len(line.Evidence) == 0 {
								t.Fatal("lost source")
							}
						case "ai_enriched":
							ai++
							if len(line.Evidence) > 0 || strings.ContainsAny(line.Text, "0123456789") {
								t.Fatal("unsafe suggestion")
							}
						default:
							t.Fatal(line.Origin)
						}
					}
				}
			}
			if source != len(a.Units) || (tc.decision == "enrich") != (ai > 0) || tc.decision == "proceed" && source != 3 || tc.prompt == topic && source != 1 {
				t.Fatalf("source=%d ai=%d", source, ai)
			}
			t.Logf("source=%d ai=%d", source, ai)
		})
	}
}

func TestGuidedSplitAndReload(t *testing.T) {
	b := newPersonalBatch(t, imagebilling.OpenAI)
	_, o, ws := guidedInput(t, b, "Real Madrid ở Tây Ban Nha. Sân nhà Santiago Bernabéu. Thành lập năm 1902. Lịch sử câu lạc bộ.", true, map[string]any{})
	if o.PagePlan.Reason == "" || len(o.Pages) != 1 || len(o.Pages[0].Sections) != 4 {
		t.Fatal("expected auto plan with reason and four sections")
	}
	first := o.Pages[0]
	second := OutlinePage{ID: "history", Title: "Lịch sử", Sections: first.Sections[2:]}
	first.Sections = first.Sections[:2]
	o.Pages = []OutlinePage{first, second}
	o.SourceItems = nil
	o.PagePlan.Count = 2
	saved, _, _ := decodeOutlineMutationResponse(t, b.request(b.sc, "POST", "/outline-drafts", map[string]any{"parentOutlineId": o.ID, "content": OutlineContent{StructuredMetadata: o.StructuredMetadata, Pages: o.Pages}, "baseWorkspaceVersion": ws.Version, "idempotencyKey": newID()}), 201)
	got, _ := decodeOutlineGetResponse(t, b.request(b.sc, "GET", "/outlines/"+saved.ID, nil))
	if len(got.Pages) != 2 || !reflect.DeepEqual(got.Pages, saved.Pages) {
		t.Fatal("reload changed reviewed pages")
	}
	for i, p := range o.Pages {
		if got.Pages[i].ID != p.ID || !reflect.DeepEqual(got.Pages[i].Sections, p.Sections) {
			t.Fatal("changed page or section order", i)
		}
	}
}

func TestGuidedFourReviewedIdeas(t *testing.T) {
	b := newPersonalBatch(t, imagebilling.OpenAI)
	const prompt = "Madrid, Tây Ban Nha. Santiago Bernabéu. Năm 1902. Màu áo trắng."
	a, o, ws := guidedInput(t, b, prompt, true, map[string]any{"mustKeepNotes": []string{"Santiago Bernabéu", "1902"}})
	if len(a.Units) != 4 || len(o.Pages) != 1 || len(o.Pages[0].Sections) != 4 || o.PagePlan.Mode != "standard" {
		t.Fatal("expected four ideas on one standard page")
	}
	o.SourceItems = nil
	o.Pages[0].Sections[3].TextLabels[0].Text = "Real Madrid: Màu áo trắng."
	o, ws, _ = decodeOutlineMutationResponse(t, b.request(b.sc, "POST", "/outline-drafts", map[string]any{"parentOutlineId": o.ID, "content": OutlineContent{StructuredMetadata: o.StructuredMetadata, Pages: o.Pages}, "baseWorkspaceVersion": ws.Version, "idempotencyKey": newID()}), 201)
	o, _ = decodeOutlineGetResponse(t, b.request(b.sc, "GET", "/outlines/"+o.ID, nil))
	o, _, _ = decodeOutlineMutationResponse(t, b.request(b.sc, "POST", "/outlines/"+o.ID+"/approve", map[string]any{"contentHash": o.ContentHash, "baseWorkspaceVersion": ws.Version, "idempotencyKey": newID(), "acknowledgments": []string{"custom_content"}}), 200)
	for i, want := range []string{"Madrid, Tây Ban Nha.", "Santiago Bernabéu.", "Năm 1902.", "Real Madrid: Màu áo trắng."} {
		it := o.Pages[0].Sections[i].TextLabels[0]
		if it.Text != want {
			t.Fatal(it.Text)
		}
		if i == 1 || i == 2 {
			if len(a.Units[i].MustKeepIndexes) != 1 || len(it.Evidence) == 0 || it.Evidence[0].Quote != want || it.Evidence[0].SourceID != a.SourceID {
				t.Fatalf("missing evidence %d", i)
			}
		}
	}
}

func guidedDraft(t *testing.T, b *personalBatchHarness, pages int) (Outline, workspace) {
	_, o, ws := guidedInput(t, b, "Real Madrid", false, map[string]any{})
	sc, oid := b.sc, o.ID
	o.SourceItems = nil
	o.Pages[0].ID = "_page-1"
	o.Pages[0].Sections = o.Pages[0].Sections[:1]
	for n := 2; n <= pages; n++ {
		o.Pages = append(o.Pages, OutlinePage{
			ID: fmt.Sprintf("-page-%d", n), Title: fmt.Sprintf("Chapter %d", n),
			Sections: []OutlineSection{{
				ID:         fmt.Sprintf("intro-%d", n),
				TextLabels: []PrintItem{{ID: fmt.Sprintf("line-%d", n), Text: fmt.Sprintf("Reviewed line %d", n)}},
			}},
		})
	}
	o, ws, _ = decodeOutlineMutationResponse(t, b.request(sc, "POST", "/outline-drafts", map[string]any{"parentOutlineId": oid, "content": OutlineContent{StructuredMetadata: o.StructuredMetadata, Pages: o.Pages}, "baseWorkspaceVersion": ws.Version, "idempotencyKey": newID()}), 201)
	return o, ws
}

type countingGuidedAnalysis struct {
	MockAnalysisProvider
	calls int
}

func (a *countingGuidedAnalysis) Complete(ctx context.Context, req AnalysisRequest) (AnalysisResponse, error) {
	a.calls++
	return a.MockAnalysisProvider.Complete(ctx, req)
}

func TestGuidedStyleAfterRemovingAI(t *testing.T) {
	b := newPersonalBatch(t, imagebilling.OpenAI)
	b.restart(true, true)
	o, ws := guidedDraft(t, b, 1)
	parent, _ := decodeOutlineGetResponse(t, b.request(b.sc, "GET", "/outlines/"+o.ParentOutlineID, nil))
	if len(parent.Pages[0].Sections) < 2 || len(parent.Pages[0].Sections[1].TextLabels) == 0 ||
		b.count("SELECT count(*) FROM jobs WHERE project_id=$1", b.sc.project) != 0 || b.adapter.submits()+b.personal.submits() != 0 {
		t.Fatal("expected AI suggestion and no image activity during planning")
	}
	deleted := parent.Pages[0].Sections[1].TextLabels[0]
	if deleted.Origin != "ai_enriched" || deleted.Text == "" || len(o.Pages[0].Sections) != 1 {
		t.Fatal("expected one retained section and an AI deletion")
	}
	counter := &countingGuidedAnalysis{}
	b.service.provider = counter
	o, ws, _ = decodeOutlineMutationResponse(t, b.request(b.sc, "POST", "/outlines/"+o.ID+"/approve", map[string]any{"contentHash": o.ContentHash, "baseWorkspaceVersion": ws.Version, "idempotencyKey": newID(), "acknowledgments": []string{"custom_content"}}), 200)
	var plain string
	for i, style := range []string{"", "craft-handmade"} {
		b.requestBody = map[string]any{
			"approvedOutlineId": o.ID, "contentHash": o.ContentHash, "baseWorkspaceVersion": ws.Version,
			"idempotencyKey": newID(), "imageBilling": imagebilling.Selection{Source: imagebilling.Platform},
			"providerMode": "mock", "settings": guidedSettings{"1:1", "1k", "low"},
			"design": map[string]string{"layoutId": "bento-grid", "styleId": style},
		}
		batch := b.decode(b.post(), 202)
		b.advance(b.service, batch.ID)
		b.runOne()
		b.expect(b.advance(b.service, batch.ID), "completed:succeeded")
		if counter.calls != 0 || b.adapter.submits() != i+1 || b.personal.submits() != 0 || batch.ApprovedOutlineID != o.ID || batch.ContentHash != o.ContentHash || batch.BaseWorkspaceVersion != ws.Version || len(batch.Pages) != 1 || batch.Pages[0].PageID != "_page-1" {
			t.Fatal("changed snapshot, analysis or payer")
		}
		p := b.adapter.requests[i].Prompt
		_, labels, _ := strings.Cut(p, "## TEXT LABELS\n")
		const expected = `{"title":"Real Madrid","sections":[{"id":"s-label-1","textLabels":["Real Madrid"]}]}`
		if strings.Contains(p, deleted.Text) || labels != expected || strings.Count(p, "Text Placement:") != 1 || strings.Contains(p, "Style: craft-handmade") != (i == 1) {
			t.Fatalf("incorrect reviewed text or style %q", labels)
		}
		before, body, _ := strings.Cut(p, "## STYLE GUIDELINES")
		_, after, ok := strings.Cut(body, "## STRUCTURED CONTENT")
		if !ok {
			t.Fatal("missing structured content")
		}
		stable := strings.Replace(before, "Style: craft-handmade", "", 1) + after
		if i == 1 && stable != plain {
			t.Fatal("style changed non-style instructions or text")
		}
		plain = stable
		t.Logf("style=%q page=%s version=%d labels=%s", style, batch.Pages[0].PageID, ws.Version, labels)
	}
	o.SourceItems = nil
	o.Pages[0].Title = "Real Madrid cập nhật"
	_, edited, _ := decodeOutlineMutationResponse(t, b.request(b.sc, "POST", "/outline-drafts", map[string]any{"parentOutlineId": o.ID, "content": OutlineContent{StructuredMetadata: o.StructuredMetadata, Pages: o.Pages}, "baseWorkspaceVersion": ws.Version, "idempotencyKey": newID()}), 201)
	if edited.ApprovedOutlineID.Valid {
		t.Fatal("edited title retained approval")
	}
	b.requestBody["idempotencyKey"] = newID()
	assertPlanningError(t, b.post(), 409, "workspace_conflict")
	if b.count("SELECT count(*) FROM jobs WHERE project_id=$1", b.sc.project) != 2 {
		t.Fatal("stale generation created another job")
	}
}

func TestQuickWithGuidedDraft(t *testing.T) {
	b := newPersonalBatch(t, imagebilling.OpenAI)
	b.restart(true, true)
	o, ws := guidedDraft(t, b, 1)
	// Seed the empty project with a single unlocked image frame, as in Quick HTTP.
	if _, err := b.pool.Exec(b.ctx, `UPDATE documents SET spec=jsonb_set(spec,'{elements}','[{"id":"target","kind":"image","locks":{"content":false}}]') WHERE id=$1`, b.sc.artifact); err != nil {
		t.Fatal(err)
	}
	doc, _ := b.document(b.sc.artifact.String())
	params := images.GenerateImageParams{
		OwnerID: b.sc.owner.String(), ProjectID: b.sc.project.String(), ArtifactID: b.sc.artifact.String(),
		TargetID: doc.Elements[0].ID, BaseRevision: int64(doc.Revision), IdempotencyKey: newID().String(),
		Prompt: "Bóng đá", DesignLocale: "vi", ImageBilling: &b.billing,
	}
	if _, err := b.images.GenerateImageAdvanced(b.ctx, params); err != nil {
		t.Fatal(err)
	}
	b.runOne()
	reloaded, _ := decodeOutlineGetResponse(t, b.request(b.sc, "GET", "/outlines/"+o.ID, nil))
	current := decodeWorkspaceResponse(t, b.request(b.sc, "GET", "/workspace", nil))
	if !reflect.DeepEqual(o, reloaded) || !reflect.DeepEqual(ws, current) || b.personal.submits() != 1 || b.adapter.submits() != 0 ||
		b.count("SELECT count(*) FROM jobs WHERE project_id=$1", b.sc.project) != 1 || b.count("SELECT count(*) FROM generation_batches WHERE project_id=$1", b.sc.project) != 0 {
		t.Fatal("Quick changed guided state or dispatch count")
	}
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
	testutil.RequireDatabase(t)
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
			if tc.pages == 2 {
				b.requestBody = map[string]any{
					"approvedOutlineId": o.ID, "contentHash": o.ContentHash, "baseWorkspaceVersion": ws.Version,
					"idempotencyKey": newID(), "imageBilling": imagebilling.Selection{Source: imagebilling.Platform},
					"providerMode": "mock", "settings": guidedSettings{"2:3", "1k", "low"},
					"design": map[string]string{"layoutId": "bento-grid"},
				}
				assertPlanningError(t, b.post(), 422, "outline_not_approved")
				if b.count("SELECT count(*) FROM generation_batches WHERE project_id=$1", b.sc.project) != 0 || b.count("SELECT count(*) FROM jobs WHERE project_id=$1", b.sc.project) != 0 {
					t.Fatal("draft created a batch or image job")
				}
			}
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
			stranger := scope{testutil.Owner(t, b.pool), b.sc.project, b.sc.artifact}
			assertPlanningError(t, b.request(stranger, "GET", "/generation-batches/"+batch.ID, nil), 404, "not_found")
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
				for j, sibling := range batch.Pages {
					if j == i {
						continue
					}
					d, _ := b.document(sibling.OutputArtifactID)
					if j < i && (d.Revision != sibling.BaseRevision+1 || d.Elements[0].AssetID == nil || *d.Elements[0].AssetID != *sibling.AssetID) || j > i && (d.Revision != sibling.BaseRevision || d.Elements[0].AssetID != nil) {
						t.Fatalf("Apply %s changed %s", page.PageID, sibling.PageID)
					}
				}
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
