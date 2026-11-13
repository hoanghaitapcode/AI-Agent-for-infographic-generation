package planning

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"infocraft.local/api/internal/testutil"
)

// S4-08-T01 on the parts that exist: a pasted article goes through source,
// brief, analysis, direction, generation and apply over the HTTP interface,
// against PostgreSQL, the real planning worker and the real image module.
//
// Outline generation, editing and approval (S4-05, S4-06) are not implemented.
// A labelled outline of the dev corpus stands in for them, so this test is
// evidence for the steps around the outline and not for T01 as a whole.
func TestIntegrationS4ArticleToAppliedImages(t *testing.T) {
	article := loadDevCorpus(t).article(t, "collection-report")
	labelled := article.Outlines[0]
	var analysisCalls atomic.Int32
	// The scripted model returns the labelled analysis for whichever source was saved.
	provider := scriptedAnalysisProvider{complete: func(_ context.Context, request AnalysisRequest) (AnalysisResponse, error) {
		analysisCalls.Add(1)
		if request.Input.SourceText != article.Text || request.Input.SourceTitle != article.Title {
			t.Error("the analysis request does not carry the saved article")
		}
		return AnalysisResponse{Raw: article.output(t, request.Input.SourceID), Model: "scripted-corpus"}, nil
	}}
	h := newEmptyBatchHarness(t, provider)
	post := func(method, suffix string, payload map[string]any, status int, target any) {
		t.Helper()
		response := h.request(h.sc, method, suffix, payload)
		if response.Code != status {
			t.Fatalf("%s %s returned HTTP %d: %s", method, suffix, response.Code, response.Body.String())
		}
		if err := json.Unmarshal(response.Body.Bytes(), target); err != nil {
			t.Fatal(err)
		}
	}
	bind := func(refs map[string]any) workspace {
		t.Helper()
		payload := map[string]any{
			"baseWorkspaceVersion": h.current.Version, "sourceId": nil, "briefId": nil, "analysisId": nil,
			"directionSetId": nil, "directionId": nil, "idempotencyKey": newID(),
		}
		for name, value := range refs {
			payload[name] = value
		}
		var saved struct{ Workspace workspace }
		post(http.MethodPut, "/workspace", payload, http.StatusOK, &saved)
		if saved.Workspace.Version != h.current.Version+1 {
			t.Fatalf("a bind must advance the workspace by one version, got %d", saved.Workspace.Version)
		}
		h.current = saved.Workspace
		return saved.Workspace
	}
	sourceDocument, sourceMeta := h.document(h.sc.artifact.String())

	// 1. Source and brief are saved as written.
	var savedSource struct{ Source source }
	post(http.MethodPost, "/sources", map[string]any{"title": article.Title, "text": article.Text, "parentSourceId": nil, "idempotencyKey": newID()}, http.StatusCreated, &savedSource)
	sum := sha256.Sum256([]byte(article.Text))
	if savedSource.Source.Text != article.Text || savedSource.Source.ContentHash != hex.EncodeToString(sum[:]) {
		t.Fatal("the source was not stored verbatim with the hash of its bytes")
	}
	var savedBrief struct{ Brief brief }
	post(http.MethodPost, "/briefs", map[string]any{"content": article.Brief, "idempotencyKey": newID()}, http.StatusCreated, &savedBrief)
	if savedBrief.Brief.Goal != article.Brief.Goal || !slices.Equal(savedBrief.Brief.MustKeepNotes, article.Brief.MustKeepNotes) {
		t.Fatalf("the brief was changed on save: %+v", savedBrief.Brief)
	}
	refs := map[string]any{"sourceId": savedSource.Source.ID, "briefId": savedBrief.Brief.ID}
	bind(refs)

	// 2. Analysis runs in the worker and is bound only by an explicit request.
	var enqueued struct{ Job job }
	post(http.MethodPost, "/analysis-jobs", map[string]any{
		"sourceId": savedSource.Source.ID, "briefId": savedBrief.Brief.ID, "baseWorkspaceVersion": h.current.Version, "idempotencyKey": newID(),
	}, http.StatusAccepted, &enqueued)
	workerCtx, stopWorkers := context.WithCancel(h.ctx)
	workers := make(chan struct{})
	go func() {
		defer close(workers)
		h.service.RunWorkers(workerCtx)
	}()
	defer func() {
		stopWorkers()
		<-workers
	}()
	finished := enqueued.Job
	for finished.Status == "queued" || finished.Status == "running" {
		if h.ctx.Err() != nil {
			t.Fatal("the analysis job did not finish")
		}
		time.Sleep(20 * time.Millisecond)
		var polled struct{ Job job }
		post(http.MethodGet, "/jobs/"+enqueued.Job.ID, nil, http.StatusOK, &polled)
		finished = polled.Job
	}
	if finished.Status != "succeeded" || finished.Result == nil || finished.Result.ResourceType != "analysis" {
		t.Fatalf("the analysis job ended as %+v", finished)
	}
	var unbound struct{ Workspace workspace }
	post(http.MethodGet, "/workspace", nil, http.StatusOK, &unbound)
	if unbound.Workspace.AnalysisID.Valid || unbound.Workspace.Version != h.current.Version {
		t.Fatal("a finished job bound its result without a request")
	}
	var analysed struct{ Analysis Analysis }
	post(http.MethodGet, "/analyses/"+finished.Result.ID, nil, http.StatusOK, &analysed)
	want, _ := json.Marshal(article.analysis(t, savedSource.Source.ID))
	got, _ := json.Marshal(analysed.Analysis.AnalysisContent)
	if string(got) != string(want) || analysed.Analysis.SourceID != savedSource.Source.ID || analysed.Analysis.BriefID != savedBrief.Brief.ID ||
		analysed.Analysis.Provider.Mode != "mock" || analysed.Analysis.Provider.Calls != 1 {
		t.Fatalf("the stored analysis differs from the labels or lost its lineage: %s", got)
	}
	refs["analysisId"] = finished.Result.ID
	bind(refs)

	// 3. Directions come from the catalog, without another model call.
	var suggested struct{ DirectionSet directionSet }
	post(http.MethodPost, "/direction-sets", map[string]any{
		"analysisId": finished.Result.ID, "briefId": savedBrief.Brief.ID, "baseWorkspaceVersion": h.current.Version, "idempotencyKey": newID(),
	}, http.StatusCreated, &suggested)
	if formats := directionOptionFormats(suggested.DirectionSet.DirectionSuggestions); !slices.Equal(formats, article.Expected.Directions.Options) {
		t.Fatalf("suggested %v, labels say %v", formats, article.Expected.Directions.Options)
	}
	refs["directionSetId"], refs["directionId"] = suggested.DirectionSet.ID, labelled.DirectionID
	selected := bind(refs)
	if selected.OutlineID.Valid || selected.ApprovedOutlineID.Valid {
		t.Fatal("selecting a direction produced an outline")
	}

	// 4. Stand-in for S4-05/S4-06: the labelled outline becomes the approved one.
	approved := h.approveOutline(labelled.approved())
	if h.adapter.submits() != 0 || h.artifactCount() != 1 || analysisCalls.Load() != 1 {
		t.Fatalf("planning reached the image provider, created artifacts or repeated the analysis: submits=%d artifacts=%d calls=%d",
			h.adapter.submits(), h.artifactCount(), analysisCalls.Load())
	}

	// 5. Generation uses the approved copy and the references of this lineage.
	batch := h.decode(h.request(h.sc, http.MethodPost, "/generation-batches", h.startPayload(approved, newID())), http.StatusAccepted)
	if batch.ApprovedOutlineID != approved.ID || batch.ContentHash != approved.ContentHash || batch.BaseWorkspaceVersion != h.current.Version || len(batch.Pages) != len(labelled.Pages) {
		t.Fatalf("the batch does not record its approved input: %+v", batch)
	}
	batch = h.advance(h.service, batch.ID)
	h.expect(batch, "completed:succeeded,succeeded")
	for index, page := range batch.Pages {
		for _, copy := range []string{article.Expected.MainMessage, article.Brief.Audience, "Tiêu đề: " + labelled.Pages[index].Title} {
			if !strings.Contains(page.Prompt, copy) {
				t.Errorf("prompt of %s is missing %q", page.PageID, copy)
			}
		}
		for _, section := range labelled.Pages[index].Sections {
			if !strings.Contains(page.Prompt, section.Text) {
				t.Errorf("prompt of %s is missing approved copy %q", page.PageID, section.Text)
			}
		}
	}
	for _, literal := range []string{"15/01/2025", "3 điểm", "30/06/2025", "8 điểm"} {
		if !strings.Contains(batch.Pages[0].Prompt, literal) {
			t.Errorf("page 1 lost fact literal %q", literal)
		}
	}
	for _, literal := range []string{"12.400 kg", "3.150 kg", "18%", "42%"} {
		if !strings.Contains(batch.Pages[1].Prompt, literal) {
			t.Errorf("page 2 lost fact literal %q", literal)
		}
	}

	// 6. Each image is saved by its own request, then everything is read back.
	for index := range batch.Pages {
		if response := h.apply(batch, index, 2, newID()); response.Code != http.StatusOK {
			t.Fatalf("apply of page %d returned HTTP %d: %s", index+1, response.Code, response.Body.String())
		}
	}
	reloaded := h.get(batch.ID)
	for _, page := range reloaded.Pages {
		output, meta := h.document(page.OutputArtifactID)
		if page.Application != "applied" || page.AppliedRevision == nil || *page.AppliedRevision != 3 || output.Revision != 3 ||
			len(output.Elements) != 1 || output.Elements[0].AssetID == nil || *output.Elements[0].AssetID != *page.AssetID ||
			!strings.HasPrefix(meta, page.Title+"\x00") {
			t.Fatalf("page %s was not saved into its own artifact: %+v", page.PageID, page)
		}
	}
	var final struct {
		Workspace       workspace
		GenerationBatch batchCapability
	}
	post(http.MethodGet, "/workspace", nil, http.StatusOK, &final)
	if final.Workspace.Version != h.current.Version || final.Workspace.ApprovedOutlineID.String() != approved.ID ||
		final.Workspace.SourceID.String() != savedSource.Source.ID || !final.GenerationBatch.Enabled {
		t.Fatalf("generation changed the planning workspace: %+v", final.Workspace)
	}
	if after, meta := h.document(h.sc.artifact.String()); after.Revision != sourceDocument.Revision || len(after.Elements) != len(sourceDocument.Elements) || meta != sourceMeta {
		t.Fatal("the artifact that holds the plan was changed")
	}
	if h.adapter.submits() != 2 || analysisCalls.Load() != 1 || h.artifactCount() != 3 {
		t.Fatalf("unexpected effects: image submits=%d analysis calls=%d artifacts=%d", h.adapter.submits(), analysisCalls.Load(), h.artifactCount())
	}

	// S4-08-T06 on the same data: another account reaches none of it.
	stranger := scope{testutil.Owner(t, h.pool), h.sc.project, h.sc.artifact}
	for _, suffix := range []string{
		"/workspace", "/sources/" + savedSource.Source.ID, "/briefs/" + savedBrief.Brief.ID, "/jobs/" + enqueued.Job.ID,
		"/analyses/" + finished.Result.ID, "/direction-sets/" + suggested.DirectionSet.ID, "/generation-batches/" + batch.ID,
	} {
		assertPlanningError(t, h.request(stranger, http.MethodGet, suffix, nil), http.StatusNotFound, "not_found")
	}
}

// Backend contracts of S4-01a (source) and S4-02 (brief) at the HTTP
// interface: limits, verbatim storage, idempotent retries, conflicts,
// ownership and atomic invalidation of downstream references.
func TestIntegrationS4SourceAndBriefContracts(t *testing.T) {
	provider := &countedMock{}
	h := newEmptyBatchHarness(t, provider)
	rows := func(table string) int {
		return h.count(`SELECT count(*) FROM `+table+` WHERE project_id=$1 AND artifact_id=$2`, h.sc.project, h.sc.artifact)
	}
	sourcePayload := func(text string, key any) map[string]any {
		return map[string]any{"title": "Bài viết", "text": text, "parentSourceId": nil, "idempotencyKey": key}
	}
	saveSource := func(text string, key any) source {
		t.Helper()
		response := h.request(h.sc, http.MethodPost, "/sources", sourcePayload(text, key))
		var saved struct{ Source source }
		if response.Code != http.StatusCreated || json.Unmarshal(response.Body.Bytes(), &saved) != nil {
			t.Fatalf("saving a source returned HTTP %d: %s", response.Code, response.Body.String())
		}
		return saved.Source
	}

	// S4-01a-T02: nothing is stored for blank text.
	for _, blank := range []string{"", "   \n\t "} {
		assertPlanningError(t, h.request(h.sc, http.MethodPost, "/sources", sourcePayload(blank, newID())), http.StatusBadRequest, "invalid_request")
	}
	// S4-01a-T03: the limit is 50,000 code points and nothing is truncated.
	atLimit := strings.Repeat("ạ", 50_000)
	if saved := saveSource(atLimit, newID()); saved.Text != atLimit {
		t.Fatal("a source at the limit was changed")
	}
	assertPlanningError(t, h.request(h.sc, http.MethodPost, "/sources", sourcePayload(atLimit+"ạ", newID())), http.StatusRequestEntityTooLarge, "source_too_large")
	assertPlanningError(t, h.request(h.sc, http.MethodPost, "/sources", sourcePayload(strings.Repeat("a", 1<<20), newID())), http.StatusRequestEntityTooLarge, "payload_too_large")
	if rows("planning_sources") != 1 {
		t.Fatalf("rejected sources left %d rows", rows("planning_sources")-1)
	}

	// S4-01a-T04: emoji, decomposed accents and CRLF are stored byte for byte.
	raw := "📌 Các hộ phân loại rác.\r\nNăm 2025 có 120 hộ tham gia. <script>alert(1)</script>"
	key := newID()
	first := saveSource(raw, key)
	sum := sha256.Sum256([]byte(raw))
	var read struct{ Source source }
	if response := h.request(h.sc, http.MethodGet, "/sources/"+first.ID, nil); json.Unmarshal(response.Body.Bytes(), &read) != nil ||
		read.Source.Text != raw || first.Text != raw || first.ContentHash != hex.EncodeToString(sum[:]) {
		t.Fatalf("the source was normalized or hashed differently: %q", read.Source.Text)
	}
	// S4-01a-T05: a retry with the same key returns the same source.
	if again := saveSource(raw, key); again.ID != first.ID || rows("planning_sources") != 2 {
		t.Fatal("a retried save created another source")
	}
	assertPlanningError(t, h.request(h.sc, http.MethodPost, "/sources", sourcePayload(raw+" khác", key)), http.StatusConflict, "idempotency_conflict")

	// S4-01a-T06: the second of two tabs binding from the same version loses.
	other := saveSource("Nguồn của tab B.", newID())
	bind := func(version int64, refs map[string]any) *httptest.ResponseRecorder {
		payload := map[string]any{"baseWorkspaceVersion": version, "sourceId": nil, "briefId": nil, "analysisId": nil, "directionSetId": nil, "directionId": nil, "idempotencyKey": newID()}
		for name, value := range refs {
			payload[name] = value
		}
		return h.request(h.sc, http.MethodPut, "/workspace", payload)
	}
	if bound := decodeWorkspaceResponse(t, bind(0, map[string]any{"sourceId": other.ID})); bound.SourceID.String() != other.ID || bound.Version != 1 {
		t.Fatalf("tab B could not bind: %+v", bound)
	}
	assertPlanningError(t, bind(0, map[string]any{"sourceId": first.ID}), http.StatusConflict, "workspace_conflict")
	if current := decodeWorkspaceResponse(t, h.request(h.sc, http.MethodGet, "/workspace", nil)); current.SourceID.String() != other.ID || current.Version != 1 {
		t.Fatal("the losing tab overwrote the workspace")
	}

	// S4-02-T01, T02: a brief is echoed exactly; no model is involved.
	briefPayload := func(change func(map[string]any), key any) map[string]any {
		content := map[string]any{"goal": "summarize", "audience": "Người đọc phổ thông", "detail": "standard", "contentLanguage": "vi", "desiredPageCount": "auto", "mustKeepNotes": []string{}}
		change(content)
		return map[string]any{"content": content, "idempotencyKey": key}
	}
	saveBrief := func(change func(map[string]any), key any) brief {
		t.Helper()
		response := h.request(h.sc, http.MethodPost, "/briefs", briefPayload(change, key))
		var saved struct{ Brief brief }
		if response.Code != http.StatusCreated || json.Unmarshal(response.Body.Bytes(), &saved) != nil {
			t.Fatalf("saving a brief returned HTTP %d: %s", response.Code, response.Body.String())
		}
		return saved.Brief
	}
	briefKey := newID()
	defaults := saveBrief(func(map[string]any) {}, briefKey)
	if defaults.Goal != "summarize" || defaults.Audience != "Người đọc phổ thông" || defaults.Detail != "standard" || defaults.ContentLanguage != "vi" ||
		string(defaults.DesiredPageCount) != `"auto"` || len(defaults.MustKeepNotes) != 0 {
		t.Fatalf("default brief was changed: %+v", defaults)
	}
	notes := []string{"ý 1", "ý 2", "ý 3", "ý 4", "ý 5", "ý 6", "ý 7", "ý 8", "ý 9", "ý 10"}
	custom := saveBrief(func(content map[string]any) {
		content["goal"], content["audience"], content["detail"], content["desiredPageCount"], content["mustKeepNotes"] = "guide", "Học sinh lớp 6", "concise", 5, notes
	}, newID())
	var readBrief struct{ Brief brief }
	if response := h.request(h.sc, http.MethodGet, "/briefs/"+custom.ID, nil); json.Unmarshal(response.Body.Bytes(), &readBrief) != nil ||
		readBrief.Brief.Goal != "guide" || readBrief.Brief.Audience != "Học sinh lớp 6" || readBrief.Brief.Detail != "concise" ||
		string(readBrief.Brief.DesiredPageCount) != "5" || !slices.Equal(readBrief.Brief.MustKeepNotes, notes) {
		t.Fatalf("custom brief did not keep its values and order: %+v", readBrief.Brief)
	}
	// S4-02-T06: a retried save is one snapshot.
	if again := saveBrief(func(map[string]any) {}, briefKey); again.ID != defaults.ID || rows("planning_briefs") != 2 {
		t.Fatal("a retried brief save created another snapshot")
	}
	// S4-02-T03, T04: invalid values are rejected, never coerced.
	long := strings.Repeat("ạ", 301)
	for name, change := range map[string]func(map[string]any){
		"empty audience":    func(c map[string]any) { c["audience"] = "  " },
		"long audience":     func(c map[string]any) { c["audience"] = long },
		"long note":         func(c map[string]any) { c["mustKeepNotes"] = []string{long} },
		"eleven notes":      func(c map[string]any) { c["mustKeepNotes"] = append(slices.Clone(notes), "ý 11") },
		"null note":         func(c map[string]any) { c["mustKeepNotes"] = []any{nil} },
		"zero pages":        func(c map[string]any) { c["desiredPageCount"] = 0 },
		"six pages":         func(c map[string]any) { c["desiredPageCount"] = 6 },
		"page count string": func(c map[string]any) { c["desiredPageCount"] = "5" },
		"unknown goal":      func(c map[string]any) { c["goal"] = "sell" },
		"unknown detail":    func(c map[string]any) { c["detail"] = "long" },
		"english content":   func(c map[string]any) { c["contentLanguage"] = "en" },
		"missing field":     func(c map[string]any) { delete(c, "detail") },
		"unknown field":     func(c map[string]any) { c["tone"] = "fun" },
	} {
		response := h.request(h.sc, http.MethodPost, "/briefs", briefPayload(change, newID()))
		if response.Code != http.StatusBadRequest {
			t.Errorf("%s: expected HTTP 400, got HTTP %d: %s", name, response.Code, response.Body.String())
		}
	}
	if rows("planning_briefs") != 2 {
		t.Fatalf("rejected briefs left %d rows", rows("planning_briefs")-2)
	}

	// S4-03-T07 (admission part): a repeated enqueue is one job.
	bound := decodeWorkspaceResponse(t, bind(1, map[string]any{"sourceId": other.ID, "briefId": defaults.ID}))
	enqueue := map[string]any{"sourceId": other.ID, "briefId": defaults.ID, "baseWorkspaceVersion": bound.Version, "idempotencyKey": newID()}
	var jobs [2]struct{ Job job }
	for i := range jobs {
		response := h.request(h.sc, http.MethodPost, "/analysis-jobs", enqueue)
		if response.Code != http.StatusAccepted || json.Unmarshal(response.Body.Bytes(), &jobs[i]) != nil {
			t.Fatalf("enqueue returned HTTP %d: %s", response.Code, response.Body.String())
		}
	}
	if jobs[0].Job.ID != jobs[1].Job.ID || h.count(`SELECT count(*) FROM planning_jobs WHERE project_id=$1`, h.sc.project) != 1 {
		t.Fatal("a repeated enqueue created another job")
	}
	// The job is removed so no worker of a later test picks it up.
	if _, err := h.pool.Exec(h.ctx, `DELETE FROM planning_jobs WHERE id=$1`, jobs[0].Job.ID); err != nil {
		t.Fatal(err)
	}

	// S4-01a-T08, S4-02-T08: another account reads and writes nothing here.
	stranger := scope{testutil.Owner(t, h.pool), h.sc.project, h.sc.artifact}
	for _, call := range []struct {
		method, suffix string
		payload        map[string]any
	}{
		{http.MethodGet, "/sources/" + first.ID, nil},
		{http.MethodGet, "/briefs/" + custom.ID, nil},
		{http.MethodPost, "/sources", sourcePayload("Nguồn lạ.", newID())},
		{http.MethodPost, "/briefs", briefPayload(func(map[string]any) {}, newID())},
	} {
		assertPlanningError(t, h.request(stranger, call.method, call.suffix, call.payload), http.StatusNotFound, "not_found")
	}
	if document, _ := h.document(h.sc.artifact.String()); document.Revision != 1 || provider.calls.Load() != 0 || h.adapter.submits() != 0 {
		t.Fatal("saving sources and briefs changed the document or called a provider")
	}
}

// S4-02-T05 and the matching source rule of S4-01a: replacing the brief or the
// source after approval clears analysis, direction, outline and approval in one
// step, and leaves the document, the old snapshots and a finished batch alone.
func TestIntegrationS4InputChangeInvalidatesDownstream(t *testing.T) {
	h := newBatchHarness(t)
	batch := h.advance(h.service, h.start(1).ID)
	h.expect(batch, "completed:succeeded")
	before := h.current
	artifactsBefore := h.artifactCount()
	replace := func(change func(map[string]any)) workspace {
		t.Helper()
		payload := map[string]any{
			"baseWorkspaceVersion": h.current.Version, "sourceId": h.current.SourceID, "briefId": h.current.BriefID,
			"analysisId": h.current.AnalysisID, "directionSetId": h.current.DirectionSetID, "directionId": h.current.DirectionID, "idempotencyKey": newID(),
		}
		change(payload)
		h.current = decodeWorkspaceResponse(t, h.request(h.sc, http.MethodPut, "/workspace", payload))
		return h.current
	}
	newBrief, err := h.service.createBrief(h.ctx, h.sc, newID(), briefContent{
		Goal: "summarize", Audience: "Người đọc mới", Detail: "concise", ContentLanguage: "vi",
		DesiredPageCount: json.RawMessage(`2`), MustKeepNotes: []string{},
	})
	if err != nil {
		t.Fatal(err)
	}
	// The stale downstream references are echoed, as a form that only changed the brief would.
	changed := replace(func(payload map[string]any) { payload["briefId"] = newBrief.ID })
	if changed.Version != before.Version+1 || changed.BriefID.String() != newBrief.ID || changed.SourceID != before.SourceID ||
		changed.AnalysisID.Valid || changed.DirectionSetID.Valid || changed.DirectionID != nil || changed.OutlineID.Valid || changed.ApprovedOutlineID.Valid {
		t.Fatalf("a new brief did not clear exactly the downstream references: %+v", changed)
	}
	newSource, err := h.service.createSource(h.ctx, h.sc, newID(), sourceInput{Text: "Bài viết đã thay."})
	if err != nil {
		t.Fatal(err)
	}
	replaced := replace(func(payload map[string]any) { payload["sourceId"] = newSource.ID })
	if replaced.SourceID.String() != newSource.ID || replaced.BriefID.String() != newBrief.ID || replaced.AnalysisID.Valid {
		t.Fatalf("a new source did not keep the brief: %+v", replaced)
	}
	// History and results stay readable, and nothing new can start from the old approval.
	for _, suffix := range []string{"/sources/" + before.SourceID.String(), "/briefs/" + before.BriefID.String(), "/analyses/" + before.AnalysisID.String(), "/direction-sets/" + before.DirectionSetID.String()} {
		if response := h.request(h.sc, http.MethodGet, suffix, nil); response.Code != http.StatusOK {
			t.Errorf("GET %s returned HTTP %d after invalidation", suffix, response.Code)
		}
	}
	kept := h.get(batch.ID)
	if h.expect(kept, "completed:succeeded"); kept.ApprovedOutlineID != before.ApprovedOutlineID.String() || kept.Pages[0].Prompt != batch.Pages[0].Prompt || *kept.Pages[0].AssetID != *batch.Pages[0].AssetID {
		t.Fatal("the finished batch lost its input or result")
	}
	stale := map[string]any{"approvedOutlineId": before.ApprovedOutlineID, "contentHash": batch.ContentHash, "baseWorkspaceVersion": h.current.Version, "idempotencyKey": newID()}
	assertPlanningError(t, h.request(h.sc, http.MethodPost, "/generation-batches", stale), http.StatusUnprocessableEntity, "outline_not_approved")
	if document, _ := h.document(h.sc.artifact.String()); document.Revision != 1 || h.artifactCount() != artifactsBefore {
		t.Fatal("changing the inputs changed a document or created an artifact")
	}
}
