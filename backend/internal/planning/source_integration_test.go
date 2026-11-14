package planning

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"infocraft.local/api/internal/testutil"
)

// S4-01a source contracts at the HTTP interface: verbatim storage with a
// server-computed hash, field limits, idempotent retries, two-tab conflicts,
// ownership, and atomic downstream invalidation. Saving a source never calls
// a provider and never changes the document.
func TestIntegrationS4SourceContracts(t *testing.T) {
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

	// S4-01a-T01: an accented article is stored verbatim, hashed on its bytes,
	// read back through the API, and bound without touching the document.
	document, meta := h.document(h.sc.artifact.String())
	article := "Tái chế đúng cách: 120 hộ tham gia.\nNăm 2025, khối lượng ghi nhận đạt 12.400 kg."
	first := saveSource(article, newID())
	sum := sha256.Sum256([]byte(article))
	if first.Text != article || first.ContentHash != hex.EncodeToString(sum[:]) || first.Kind != "text" || first.ParentSourceID.Valid {
		t.Fatalf("the source was not stored verbatim: %+v", first)
	}
	var read struct{ Source source }
	if response := h.request(h.sc, http.MethodGet, "/sources/"+first.ID, nil); response.Code != http.StatusOK ||
		json.Unmarshal(response.Body.Bytes(), &read) != nil || read.Source.Text != article || read.Source.ContentHash != first.ContentHash {
		t.Fatalf("reading the source back returned HTTP %d: %s", response.Code, response.Body.String())
	}
	bind := func(version int64, refs map[string]any) *httptest.ResponseRecorder {
		payload := map[string]any{"baseWorkspaceVersion": version, "sourceId": nil, "briefId": nil, "analysisId": nil, "directionSetId": nil, "directionId": nil, "idempotencyKey": newID()}
		for name, value := range refs {
			payload[name] = value
		}
		return h.request(h.sc, http.MethodPut, "/workspace", payload)
	}
	bound := decodeWorkspaceResponse(t, bind(0, map[string]any{"sourceId": first.ID}))
	if bound.SourceID.String() != first.ID || bound.Version != 1 {
		t.Fatalf("the workspace is not bound to the saved source: %+v", bound)
	}
	if after, afterMeta := h.document(h.sc.artifact.String()); after.Revision != document.Revision || len(after.Elements) != len(document.Elements) || afterMeta != meta {
		t.Fatal("saving and binding a source changed the document")
	}

	// S4-01a-T02: blank input is a field error and creates nothing, even when
	// the request bypasses the form.
	for _, blank := range []string{"", "   \n\t "} {
		assertPlanningError(t, h.request(h.sc, http.MethodPost, "/sources", sourcePayload(blank, newID())), http.StatusBadRequest, "invalid_request")
	}
	assertPlanningError(t, h.request(h.sc, http.MethodPost, "/sources", map[string]any{
		"title": "Bài viết", "text": nil, "parentSourceId": nil, "idempotencyKey": newID(),
	}), http.StatusBadRequest, "invalid_request")
	if rows("planning_sources") != 1 {
		t.Fatalf("rejected sources left %d rows", rows("planning_sources"))
	}

	// S4-01a-T03: 50,000 code points fit the byte cap, 50,001 and requests over
	// 1 MiB are rejected with nothing truncated.
	atLimit := strings.Repeat("ạ", 50_000)
	// "ạ" is three UTF-8 bytes: the byte cap must still admit the full limit.
	if saved := saveSource(atLimit, newID()); saved.Text != atLimit || len(saved.Text) != 150_000 {
		t.Fatal("a source at the limit was changed")
	}
	assertPlanningError(t, h.request(h.sc, http.MethodPost, "/sources", sourcePayload(atLimit+"ạ", newID())), http.StatusRequestEntityTooLarge, "source_too_large")
	assertPlanningError(t, h.request(h.sc, http.MethodPost, "/sources", sourcePayload(strings.Repeat("a", 1<<20), newID())), http.StatusRequestEntityTooLarge, "payload_too_large")
	if rows("planning_sources") != 2 {
		t.Fatalf("rejected sources left %d rows", rows("planning_sources"))
	}

	// S4-01a-T04: emoji, decomposed accents and CRLF are stored byte for byte,
	// and the hash covers the exact bytes received.
	raw := "📌 Các hộ phân loại rác.\r\nNăm 2025 có 120 hộ tham gia. <script>alert(1)</script>"
	key := newID()
	created := saveSource(raw, key)
	rawSum := sha256.Sum256([]byte(raw))
	if response := h.request(h.sc, http.MethodGet, "/sources/"+created.ID, nil); json.Unmarshal(response.Body.Bytes(), &read) != nil ||
		read.Source.Text != raw || created.Text != raw || created.ContentHash != hex.EncodeToString(rawSum[:]) {
		t.Fatalf("the source was normalized or hashed differently: %q", read.Source.Text)
	}

	// S4-01a-T05: a retry with the same key returns the same source instead of
	// creating a second row, and a different payload on that key is rejected.
	if again := saveSource(raw, key); again.ID != created.ID || rows("planning_sources") != 3 {
		t.Fatal("a retried save created another source")
	}
	assertPlanningError(t, h.request(h.sc, http.MethodPost, "/sources", sourcePayload(raw+" khác", key)), http.StatusConflict, "idempotency_conflict")

	// S4-01a-T06: of two tabs binding from the same version, the second gets a
	// conflict, keeps its own source readable, and never overwrites the winner.
	tabB := saveSource("Nguồn của tab B.", newID())
	if bound := decodeWorkspaceResponse(t, bind(1, map[string]any{"sourceId": tabB.ID})); bound.SourceID.String() != tabB.ID || bound.Version != 2 {
		t.Fatalf("tab B could not bind: %+v", bound)
	}
	assertPlanningError(t, bind(1, map[string]any{"sourceId": created.ID}), http.StatusConflict, "workspace_conflict")
	if current := decodeWorkspaceResponse(t, h.request(h.sc, http.MethodGet, "/workspace", nil)); current.SourceID.String() != tabB.ID || current.Version != 2 {
		t.Fatal("the losing tab overwrote the workspace")
	}
	if response := h.request(h.sc, http.MethodGet, "/sources/"+created.ID, nil); response.Code != http.StatusOK {
		t.Fatalf("the losing tab lost its source: HTTP %d", response.Code)
	}

	// S4-01a-T07/T08: another account reaches none of this — no read, no write,
	// no workspace bind — and saving never called a provider.
	stranger := scope{testutil.Owner(t, h.pool), h.sc.project, h.sc.artifact}
	for _, call := range []struct {
		method, suffix string
		payload        map[string]any
	}{
		{http.MethodGet, "/sources/" + created.ID, nil},
		{http.MethodPost, "/sources", sourcePayload("Nguồn lạ.", newID())},
		{http.MethodPut, "/workspace", map[string]any{
			"baseWorkspaceVersion": 0, "sourceId": created.ID, "briefId": nil, "analysisId": nil,
			"directionSetId": nil, "directionId": nil, "idempotencyKey": newID(),
		}},
	} {
		assertPlanningError(t, h.request(stranger, call.method, call.suffix, call.payload), http.StatusNotFound, "not_found")
	}
	if document, _ := h.document(h.sc.artifact.String()); document.Revision != 1 || provider.calls.Load() != 0 || h.adapter.submits() != 0 {
		t.Fatal("saving sources changed the document or called a provider")
	}
}

// S4-01a-AC03: replacing the source after approval clears analysis, direction,
// outline and approval in one step, while the brief, the old snapshots, the
// finished batch and the document stay untouched.
func TestIntegrationS4SourceChangeInvalidatesDownstream(t *testing.T) {
	h := newBatchHarness(t)
	batch := h.advance(h.service, h.start(1).ID)
	h.expect(batch, "completed:succeeded")
	before := h.current
	artifactsBefore := h.artifactCount()
	newSource, err := h.service.createSource(h.ctx, h.sc, newID(), sourceInput{Title: "Bài đã thay", Text: "Bài viết đã thay."})
	if err != nil {
		t.Fatal(err)
	}
	changed := decodeWorkspaceResponse(t, h.request(h.sc, http.MethodPut, "/workspace", map[string]any{
		"baseWorkspaceVersion": h.current.Version, "sourceId": newSource.ID, "briefId": h.current.BriefID,
		"analysisId": h.current.AnalysisID, "directionSetId": h.current.DirectionSetID, "directionId": h.current.DirectionID,
		"idempotencyKey": newID(),
	}))
	if changed.Version != before.Version+1 || changed.SourceID.String() != newSource.ID || changed.BriefID != before.BriefID ||
		changed.AnalysisID.Valid || changed.DirectionSetID.Valid || changed.DirectionID != nil ||
		changed.OutlineID.Valid || changed.ApprovedOutlineID.Valid {
		t.Fatalf("a new source did not clear exactly the downstream references: %+v", changed)
	}
	h.current = changed
	// The replaced snapshots stay readable under the same scope.
	for _, suffix := range []string{
		"/sources/" + before.SourceID.String(), "/sources/" + newSource.ID,
		"/briefs/" + before.BriefID.String(), "/analyses/" + before.AnalysisID.String(),
		"/direction-sets/" + before.DirectionSetID.String(),
	} {
		if response := h.request(h.sc, http.MethodGet, suffix, nil); response.Code != http.StatusOK {
			t.Errorf("GET %s returned HTTP %d after invalidation", suffix, response.Code)
		}
	}
	kept := h.get(batch.ID)
	if h.expect(kept, "completed:succeeded"); kept.ApprovedOutlineID != before.ApprovedOutlineID.String() ||
		kept.Pages[0].Prompt != batch.Pages[0].Prompt || *kept.Pages[0].AssetID != *batch.Pages[0].AssetID {
		t.Fatal("the finished batch lost its input or result")
	}
	stale := map[string]any{"approvedOutlineId": before.ApprovedOutlineID, "contentHash": batch.ContentHash, "baseWorkspaceVersion": h.current.Version, "idempotencyKey": newID()}
	assertPlanningError(t, h.request(h.sc, http.MethodPost, "/generation-batches", stale), http.StatusUnprocessableEntity, "outline_not_approved")
	if document, _ := h.document(h.sc.artifact.String()); document.Revision != 1 || h.artifactCount() != artifactsBefore {
		t.Fatal("changing the source changed a document or created an artifact")
	}
}
