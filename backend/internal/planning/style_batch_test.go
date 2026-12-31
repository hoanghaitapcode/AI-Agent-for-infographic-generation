package planning

import (
	"github.com/go-chi/chi/v5"
	"infocraft.local/api/internal/images/imagebilling"
	"infocraft.local/api/internal/testutil"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func TestStylePersonalBatch(t *testing.T) {
	b := newPersonalBatch(t, imagebilling.Gemini)
	b.requestBody["styleId"] = "unknown-style"
	assertPlanningError(t, b.post(), http.StatusBadRequest, "invalid_request")
	b.requestBody["styleId"] = "chalkboard"
	batch := b.decode(b.post(), 202)
	b.requestBody["styleId"] = "origami"
	assertPlanningError(t, b.post(), 409, "idempotency_conflict")
	b.service.SetBatchStylesEnabled(false)
	assertPlanningError(t, b.post(), http.StatusConflict, "idempotency_conflict")
	b.requestBody["styleId"] = "chalkboard"
	if b.decode(b.post(), 202).ID != batch.ID {
		t.Fatal("replay changed batch")
	}
	b.requestBody["idempotencyKey"] = newID()
	assertPlanningError(t, b.post(), http.StatusBadRequest, "invalid_request")
	b.advance(b.service, batch.ID)
	b.runOne()
	b.restart(false, false)
	b.advance(b.service, batch.ID)
	b.runOne()
	b.expect(b.advance(b.service, batch.ID), "completed:succeeded,succeeded")
	if len(b.personal.prompts) != 2 || b.adapter.submits() != 0 {
		t.Fatal("unexpected billing")
	}
	for _, p := range b.personal.prompts {
		if strings.Count(p, "STYLE GUIDELINES") != 1 || !strings.Contains(p, "chalkboard") || !strings.Contains(p, "linear-progression") ||
			strings.Count(p, "Text Placement:\n") != 1 || strings.Count(p, "## Typography") != 1 {
			t.Fatal("style or layout lost")
		}
	}
}

func TestStyleBatch82(t *testing.T) {
	h := newBatchHarness(t)
	h.sc = newDirectionScope(t, h.ctx, h.pool, testutil.Owner(t, h.pool))
	h.service.SetOutlineProvider(MockOutlineProvider{})
	h.service.EnableGenerationBatches(h.images, h.service)
	id, v := setupCandidateForDraftTests(t, h.ctx, h.service, h.router.(*chi.Mux), h.sc)
	c, _ := decodeOutlineGetResponse(t, h.request(h.sc, "GET", "/outlines/"+id, nil))
	if len(c.Pages) == 1 {
		c.Pages = append(c.Pages, OutlinePage{Title: "Trang bổ sung", Sections: []OutlineSection{{ID: "added", Heading: "Ghi nhớ", Text: "Kiểm tra lại kết quả.", Origin: "user"}}})
	}
	if len(c.Pages) != 2 {
		t.Fatal(len(c.Pages))
	}
	ids := []string{"_page-1", "-page-2"}
	for i := range c.Pages {
		c.Pages[i].ID = ids[i]
	}
	draft, ws, _ := decodeOutlineMutationResponse(t, h.request(h.sc, "POST", "/outline-drafts", map[string]any{"parentOutlineId": id, "content": OutlineContent{Pages: c.Pages, Repetitions: c.Repetitions, OmittedUnits: c.OmittedUnits}, "baseWorkspaceVersion": v, "idempotencyKey": newID()}), 201)
	start := func(version int64) *GenerationBatch {
		r := h.request(h.sc, "POST", "/generation-batches", map[string]any{"styleId": "chalkboard", "approvedOutlineId": draft.ID, "contentHash": draft.ContentHash, "baseWorkspaceVersion": version, "idempotencyKey": newID()})
		if version == ws.Version {
			assertPlanningError(t, r, http.StatusUnprocessableEntity, "outline_not_approved")
			return nil
		}
		b := h.decode(r, 202)
		return &b
	}
	jobs := func() int { return h.count("SELECT count(*) FROM jobs WHERE project_id=$1", h.sc.project) }
	start(ws.Version)
	if jobs() != 0 || h.count("SELECT count(*) FROM generation_batches WHERE project_id=$1", h.sc.project) != 0 || h.adapter.submits() != 0 {
		t.Fatal("draft side effects")
	}
	t.Log("82.1 draft rejected 422; no jobs or batch")
	_, approved, _ := decodeOutlineMutationResponse(t, h.request(h.sc, "POST", "/outlines/"+draft.ID+"/approve", map[string]any{"contentHash": draft.ContentHash, "baseWorkspaceVersion": ws.Version, "acknowledgments": []string{"custom_content", "ambiguities", "unmet_notes"}, "idempotencyKey": newID()}), 200)
	source, meta := h.document(h.sc.artifact.String())
	b := *start(approved.Version)
	h.expect(b, "running:pending,pending")
	if b.StyleID != "chalkboard" || h.get(b.ID).StyleID != b.StyleID || h.get(b.ID).ID != b.ID {
		t.Fatal("reload")
	}
	stranger := scope{testutil.Owner(t, h.pool), h.sc.project, h.sc.artifact}
	assertPlanningError(t, h.request(stranger, "GET", "/generation-batches/"+b.ID, nil), 404, "not_found")
	b = h.advance(h.service, b.ID)
	h.expect(b, "completed:succeeded,succeeded")
	if h.count("SELECT count(*) FROM jobs WHERE project_id=$1 AND request_payload->>'styleId'='chalkboard'", h.sc.project) != 2 {
		t.Fatal("style not frozen on both jobs")
	}
	if jobs() != 2 || h.adapter.submits() != 2 || b.Pages[0].ImageJobID == nil || b.Pages[1].ImageJobID == nil || *b.Pages[0].ImageJobID == *b.Pages[1].ImageJobID {
		t.Fatal("jobs")
	}
	for step := 0; step <= 2; step++ {
		for j, p := range b.Pages {
			d, _ := h.document(p.OutputArtifactID)
			if p.PageID != ids[j] || p.AssetID == nil || len(d.Elements) != 1 {
				t.Fatal("mapping")
			}
			if j < step {
				if d.Revision != 3 || d.Elements[0].AssetID == nil || *d.Elements[0].AssetID != *p.AssetID {
					t.Fatal("applied", j)
				}
			} else if d.Revision != 2 || d.Elements[0].AssetID != nil {
				t.Fatal("premature", j)
			}
		}
		if d, m := h.document(h.sc.artifact.String()); !reflect.DeepEqual(d, source) || m != meta {
			t.Fatal("source modified")
		}
		if step < 2 {
			if r := h.apply(b, step, 2, newID()); r.Code != 200 {
				t.Fatalf("%d %s", r.Code, r.Body.String())
			}
		}
	}
	t.Logf("82.2/3 batch=%s jobs=%s,%s ids=%v apply isolated, source unchanged, other account 404", b.ID, *b.Pages[0].ImageJobID, *b.Pages[1].ImageJobID, ids)
}
