package planning

import (
	"context"
	"encoding/json"
	"github.com/go-chi/chi/v5"
	"infocraft.local/api/internal/images/imagebilling"
	"infocraft.local/api/internal/testutil"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestStructuredLifecycle(t *testing.T) {
	ctx := t.Context()
	b := newPersonalBatch(t, imagebilling.OpenAI)
	b.restart(true, true)
	pool := b.pool
	sc := newDirectionScope(t, ctx, pool, b.sc.owner)
	svc := NewService(pool, true, MockAnalysisProvider{})
	svc.EnableGenerationBatches(b.images, svc)
	r := chi.NewRouter()
	svc.Routes(r)
	b.sc, b.service, b.router = sc, svc, r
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
	load := func(id string) Outline {
		o, _ := decodeOutlineGetResponse(t, planningTestRequest(t, ctx, r, sc, "GET", "/outlines/"+id, nil))
		return o
	}
	o := load(oid)
	save := func(c OutlineContent) []Issue {
		c.SourceItems = nil // Only the server retains originals.
		resp := planningTestRequest(t, ctx, r, sc, "POST", "/outline-drafts", map[string]any{"parentOutlineId": o.ID, "content": c, "baseWorkspaceVersion": ws.Version, "idempotencyKey": newID()})
		var issues []Issue
		o, ws, issues = decodeOutlineMutationResponse(t, resp, 201)
		o = load(o.ID)
		return issues
	}
	content := func() OutlineContent { return OutlineContent{StructuredMetadata: o.StructuredMetadata, Pages: o.Pages} }
	save(content())
	if o.SchemaVersion != structuredVersion || o.Pages[0].Sections[1].TextLabels[0].Origin != "ai_enriched" {
		t.Fatal(o)
	}
	original := o.Pages[0].Sections[0].TextLabels[0]
	before := o.ContentHash
	o.Brief.Goal, o.Brief.Audience = "guide", "Fans"
	o.Brief.Topic, o.Brief.MainMessage = "Madrid", "Fans unite"
	save(content())
	if o.Brief.Goal != "guide" || o.Brief.Audience != "Fans" || o.Brief.Topic != "Madrid" || o.Brief.MainMessage != "Fans unite" || o.ContentHash == before {
		t.Fatalf("reviewed brief was lost or unhashed: %+v", o.Brief)
	}
	s := o.Pages[0].Sections
	s[0].TextLabels[0].Text = "Sửa tay"
	s[0], s[1] = s[1], s[0]
	issues := save(content())
	if len(issues) < 3 || o.Pages[0].Sections[1].TextLabels[0].Origin != "user_edited" || o.Pages[0].Sections[0].Origin != "ai_enriched" {
		t.Fatal(issues, o)
	}
	o.Brief.MustKeepNotes = []string{"99 danh hiệu"}
	has := func(code string) bool {
		return slices.ContainsFunc(issues, func(i Issue) bool { return i.Code == code })
	}
	issues = save(content())
	if !has("missing_source") || !has("missing_coverage") {
		t.Fatalf("expected separate evidence and coverage blockers: %+v", issues)
	}
	assertPlanningError(t, planningTestRequest(t, ctx, r, sc, "POST", "/outlines/"+o.ID+"/approve", map[string]any{
		"contentHash": o.ContentHash, "baseWorkspaceVersion": ws.Version, "idempotencyKey": newID(), "acknowledgments": []string{"custom_content"},
	}), 422, "approval_blocked")
	confirmed := content()
	confirmed.Acknowledgments = []string{"unmet_notes"}
	issues = save(confirmed)
	if !has("missing_source") || !has("missing_coverage") {
		t.Fatal("confirmation fabricated support for absent number")
	}
	o.Brief.MustKeepNotes = []string{"Sửa tay"}
	confirmed = content()
	confirmed.Acknowledgments = []string{"unmet_notes"}
	issues = save(confirmed)
	if has("missing_source") || !has("user_edited_review") || !has("missing_coverage") {
		t.Fatalf("confirmation must retain origin warning and coverage blocker: %+v", issues)
	}
	o.Pages[0].Sections[1].TextLabels[0].Text = "Sửa tay Real Madrid"
	confirmed = content()
	confirmed.Acknowledgments = []string{"unmet_notes"}
	issues = save(confirmed)
	if has("missing_coverage") || !has("user_edited_review") {
		t.Fatalf("restored literal lost its coverage or provenance: %+v", issues)
	}
	o.Pages[0].Sections[1].TextLabels[0].Text = "Sửa tay"
	save(content())

	extra, err := svc.createSource(ctx, sc, newID(), sourceInput{Title: "Sân", Text: "Sân nhà Santiago Bernabéu. Ý khác. Sân nhà Santiago Bernabéu."})
	if err != nil {
		t.Fatal(err)
	}
	preview := func(payload map[string]any) (OutlineContent, []PrintItem) {
		resp := planningTestRequest(t, ctx, r, sc, "POST", "/outlines/"+o.ID+"/preview", payload)
		var data struct {
			Content     OutlineContent
			Suggestions []PrintItem
			Duplicates  []string
		}
		if resp.Code != 200 || json.Unmarshal(resp.Body.Bytes(), &data) != nil {
			t.Fatal(resp.Code, resp.Body.String())
		}
		if !slices.Contains(data.Duplicates, "Sân nhà Santiago Bernabéu.") {
			t.Fatalf("suppressed duplicates were not reported: %v", data.Duplicates)
		}
		return data.Content, data.Suggestions
	}
	c, suggestions := preview(map[string]any{"sourceId": extra.ID, "pageCount": 2})
	if len(suggestions) != 2 || len(c.Pages) != 2 || len(load(o.ID).Pages) != 1 {
		t.Fatal(c, suggestions)
	}
	c, _ = preview(map[string]any{"sourceId": extra.ID, "selectedUnitIds": suggestions[0].UnitIDs})
	save(c)
	s = o.Pages[0].Sections
	if len(s) != 3 || s[2].TextLabels[0].Evidence[0].SourceID != extra.ID || s[1].TextLabels[0].Text != "Sửa tay" {
		t.Fatal(s)
	}
	o.Pages[0].Sections = s[1:]
	save(content())
	_, suggestions = preview(map[string]any{"sourceId": extra.ID})
	if len(suggestions) != 1 || len(o.Pages[0].Sections) != 2 {
		t.Fatal(suggestions, o)
	}
	stadium := o.Pages[0].Sections[1].TextLabels[0]
	o.Brief.MustKeepNotes = []string{"Santiago Bernabéu"}
	o.Pages[0].Sections = []OutlineSection{{ID: "empty", Heading: "Title"}}
	issues = save(content())
	if has("missing_source") || !has("missing_coverage") {
		t.Fatal(issues)
	}
	restore := func(item PrintItem) OutlineSection {
		return OutlineSection{ID: "restored-" + item.ID, TextLabels: []PrintItem{item}}
	}
	o.Pages[0].Sections = []OutlineSection{restore(original), restore(stadium)}
	o.Pages[0].Sections[0].TextLabels[0].Text = "fake"
	forged := planningTestRequest(t, ctx, r, sc, "POST", "/outline-drafts", map[string]any{"parentOutlineId": o.ID, "content": content(), "baseWorkspaceVersion": ws.Version, "idempotencyKey": newID()})
	if forged.Code < 400 || forged.Code >= 500 {
		t.Fatal(forged.Code)
	}
	o.Pages[0].Sections[0].TextLabels[0] = original
	issues = save(content())
	if has("missing_coverage") || has("missing_source") || o.Pages[0].Sections[0].TextLabels[0].Origin != "source" {
		t.Fatal(issues)
	}
	approve := func(id, hash string, version int64, key string, acks ...string) *httptest.ResponseRecorder {
		return planningTestRequest(t, ctx, r, sc, "POST", "/outlines/"+id+"/approve", map[string]any{"contentHash": hash, "baseWorkspaceVersion": version, "idempotencyKey": key, "acknowledgments": acks})
	}
	o.Pages[0].Sections[0].TextLabels[0].Text = strings.Repeat("a", 901) + " Real Madrid"
	save(content())
	assertPlanningError(t, approve(o.ID, o.ContentHash, ws.Version, newID().String(), "custom_content"), 422, "approval_blocked")
	o.Pages[0].Sections[0].TextLabels[0].Text = "Sửa tay Real Madrid"
	save(content())
	key := newID().String()
	assertPlanningError(t, approve(o.ID, o.ContentHash, ws.Version, key), 422, "acknowledgment_required")
	if load(o.ID).Status != "draft" {
		t.Fatal("failed approval mutated draft")
	}
	key = newID().String()
	version := ws.Version
	approved, appWS, _ := decodeOutlineMutationResponse(t, approve(o.ID, o.ContentHash, version, key, "custom_content"), 200)
	if approved.Status != "approved" || appWS.ApprovedOutlineID.String() != o.ID || !reflect.DeepEqual(approved.Pages, o.Pages) || !reflect.DeepEqual(approved, load(o.ID)) {
		t.Fatal("approval changed reviewed lines or evidence")
	}
	_, replay, _ := decodeOutlineMutationResponse(t, approve(o.ID, o.ContentHash, version, key, "custom_content"), 200)
	if replay.Version != version+1 {
		t.Fatal("replay advanced version")
	}
	assertPlanningError(t, approve(oid, o.ContentHash, version, key, "custom_content"), 409, "idempotency_conflict")
	assertPlanningError(t, approve(o.ID, o.ContentHash, version, newID().String(), "custom_content"), 409, "workspace_conflict")
	b.requestBody = map[string]any{
		"approvedOutlineId": approved.ID, "contentHash": approved.ContentHash, "baseWorkspaceVersion": appWS.Version,
		"idempotencyKey": newID(), "imageBilling": imagebilling.Selection{Source: imagebilling.Platform},
		"providerMode": "mock", "settings": guidedSettings{"1:1", "1k", "low"},
		"design": map[string]string{"layoutId": "bento-grid"},
	}
	batch := b.decode(b.post(), 202)
	b.advance(svc, batch.ID)
	b.runOne()
	b.expect(b.advance(svc, batch.ID), "completed:succeeded")
	_, labels, _ := strings.Cut(b.adapter.requests[0].Prompt, "## TEXT LABELS\n")
	if strings.Count(labels, "Santiago Bernabéu") != 1 || strings.Contains(b.adapter.requests[0].Prompt, "Ý khác") {
		t.Fatal("unexpected selected copy", labels)
	}
	ws = appWS
	o.Brief.Audience = "New audience"
	save(content())
	if ws.ApprovedOutlineID.Valid || approved.ContentHash == o.ContentHash || !reflect.DeepEqual(load(approved.ID), approved) {
		t.Fatal("brief change did not preserve the approved revision")
	}
	assertPlanningError(t, approve(o.ID, approved.ContentHash, ws.Version, newID().String(), "custom_content"), 409, "content_hash_mismatch")
	o.Pages[0].Sections[1].TextLabels[0].Evidence[0].Quote = "fake"
	bad := planningTestRequest(t, ctx, r, sc, "POST", "/outline-drafts", map[string]any{"parentOutlineId": o.ID, "content": content(), "baseWorkspaceVersion": ws.Version, "idempotencyKey": newID()})
	if bad.Code < 400 || bad.Code >= 500 {
		t.Fatal(bad.Code)
	}
}

type failedEnrichment struct{ MockOutlineProvider }

func (failedEnrichment) Complete(context.Context, OutlineRequest) (OutlineResponse, error) {
	return OutlineResponse{Raw: []byte("[]")}, nil
}

func TestStageContentReplacement(t *testing.T) {
	testutil.RequireDatabase(t)
	t.Run("saved draft", func(t *testing.T) { stageReplacement(t, true) })
	t.Run("unsaved candidate", func(t *testing.T) { stageReplacement(t, false) })
}

func stageReplacement(t *testing.T, saved bool) {
	ctx := t.Context()
	pool := testutil.Database(t)
	sc := newDirectionScope(t, ctx, pool, testutil.Owner(t, pool))
	svc := NewService(pool, true, MockAnalysisProvider{})
	r := chi.NewRouter()
	svc.Routes(r)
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
	load := func(id string) Outline {
		o, _ := decodeOutlineGetResponse(t, planningTestRequest(t, ctx, r, sc, "GET", "/outlines/"+id, nil))
		return o
	}
	o := load(oid)
	save := func(c OutlineContent) []Issue {
		c.SourceItems = nil // Only the server retains originals.
		resp := planningTestRequest(t, ctx, r, sc, "POST", "/outline-drafts", map[string]any{"parentOutlineId": o.ID, "content": c, "baseWorkspaceVersion": ws.Version, "idempotencyKey": newID()})
		var issues []Issue
		o, ws, issues = decodeOutlineMutationResponse(t, resp, 201)
		o = load(o.ID)
		return issues
	}
	content := func() OutlineContent { return OutlineContent{StructuredMetadata: o.StructuredMetadata, Pages: o.Pages} }

	if saved {
		save(content())
	}
	old := ws
	nextID := run("/content-analysis-jobs", map[string]any{"prompt": "Câu lạc bộ Real Madrid", "sourceId": nil, "locale": "vi", "outputLanguage": "vi", "sourceOnly": false, "overrides": map[string]any{}, "baseWorkspaceVersion": ws.Version, "idempotencyKey": newID()})
	if err := json.Unmarshal(planningTestRequest(t, ctx, r, sc, "GET", "/analyses/"+nextID, nil).Body.Bytes(), &a); err != nil {
		t.Fatal(err)
	}
	stage := func() job {
		body := map[string]any{"mode": "content-first", "briefId": a.Analysis.BriefID, "analysisId": nextID, "baseWorkspaceVersion": old.Version, "idempotencyKey": newID()}
		j := decodeOutlineJobResponse(t, planningTestRequest(t, ctx, r, sc, "POST", "/outline-jobs", body))
		return runDraftJob(t, svc, r, sc, j.ID)
	}
	checkOld := func() {
		current := decodeWorkspaceResponse(t, planningTestRequest(t, ctx, r, sc, "GET", "/workspace", nil))
		if current.Version != old.Version || current.OutlineID != old.OutlineID || current.ApprovedOutlineID != old.ApprovedOutlineID || current.AnalysisID != old.AnalysisID {
			t.Fatal(current)
		}
	}
	svc.SetOutlineProvider(failedEnrichment{})
	if j := stage(); j.Status != "failed" {
		t.Fatal(j)
	}
	checkOld()
	svc.SetOutlineProvider(MockOutlineProvider{})
	j := stage()
	if j.Result == nil {
		t.Fatal(j.Error)
	}
	checkOld()
	o = load(j.Result.ID)
	ws = decodeWorkspaceResponse(t, planningTestRequest(t, ctx, r, sc, "PUT", "/workspace", map[string]any{"sourceId": a.Analysis.SourceID, "briefId": a.Analysis.BriefID, "analysisId": nextID, "directionId": nil, "directionSetId": nil, "baseWorkspaceVersion": old.Version, "idempotencyKey": newID()}))
	save(content())
	if ws.OutlineID == old.OutlineID || ws.AnalysisID.String() != nextID || ws.OutlineID.String() != o.ID {
		t.Fatal(ws)
	}
}
