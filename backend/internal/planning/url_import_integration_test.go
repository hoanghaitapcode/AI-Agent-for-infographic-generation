package planning

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"infocraft.local/api/internal/testutil"
)

// urlHarness wires a fixture HTTP server and the loopback seam into the
// empty planning harness, then runs the real workers.
type urlHarness struct {
	*batchHarness
	server *httptest.Server
	hits   atomic.Int32
	logs   *bytes.Buffer
}

func newURLHarness(t *testing.T, handler http.Handler) *urlHarness {
	t.Helper()
	h := newEmptyBatchHarness(t, &countedMock{})
	state := &urlHarness{batchHarness: h}
	state.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		state.hits.Add(1)
		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(state.server.Close)
	h.service.urlFetch = loopbackFetcher(literalResolver())
	state.logs = &bytes.Buffer{}
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(state.logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return state
}

func (h *urlHarness) startWorkers(t *testing.T) {
	t.Helper()
	ctx, stop := context.WithCancel(h.ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		h.service.RunWorkers(ctx)
	}()
	t.Cleanup(func() {
		stop()
		<-done
	})
}

func (h *urlHarness) enqueue(t *testing.T, rawURL string, key any) *httptest.ResponseRecorder {
	t.Helper()
	return h.request(h.sc, http.MethodPost, "/url-import-jobs", map[string]any{
		"url": rawURL, "baseWorkspaceVersion": h.current.Version, "idempotencyKey": key,
	})
}

func (h *urlHarness) awaitJob(t *testing.T, id string) job {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		response := h.request(h.sc, http.MethodGet, "/jobs/"+id, nil)
		if response.Code != http.StatusOK {
			t.Fatalf("GET job returned HTTP %d: %s", response.Code, response.Body.String())
		}
		var payload struct {
			Job job
		}
		if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		if payload.Job.Status == "succeeded" || payload.Job.Status == "failed" || payload.Job.Status == "cancelled" {
			return payload.Job
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("the url_import job did not reach a terminal state")
	return job{}
}

func (h *urlHarness) getSource(t *testing.T, id string) source {
	t.Helper()
	response := h.request(h.sc, http.MethodGet, "/sources/"+id, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("GET source returned HTTP %d: %s", response.Code, response.Body.String())
	}
	var payload struct {
		Source source
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	return payload.Source
}

const importedArticle = `<!doctype html><html><head><title>Trang tin</title></head><body>
<nav><a href="/">Trang chủ</a><a href="/x">Tin khác</a></nav>
<article><h1>Chương trình thu gom tái chế</h1>
<p>Ngày 15/01/2025, phường ghi nhận 120 hộ dân tham gia chương trình phân loại rác tại nguồn.</p>
<p>Khối lượng sáu tháng đầu năm đạt 12.400 kg, tăng 18% so với cùng kỳ năm trước.</p>
</article>
<footer><p>Bản quyền 2026.</p></footer>
<script>document.location='/steal'</script>
</body></html>`

func articleHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/article" {
			http.NotFound(w, r)
			return
		}
		if r.URL.Query().Get("sentinel") == "" {
			http.Error(w, "missing sentinel", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(importedArticle))
	}
}

// T01 + T12 + T11: fetch, confirm, reload — with the workspace untouched
// until the user binds, one job per key, no refetch, and no sentinel in logs.
func TestIntegrationURLImportConfirmFlow(t *testing.T) {
	h := newURLHarness(t, articleHandler())
	h.startWorkers(t)
	sentinel := "s3ntinel-query-VALUE"
	submitted := h.server.URL + "/article?sentinel=" + sentinel + "#section-2"
	key := newID()

	enqueued := h.enqueue(t, submitted, key)
	if enqueued.Code != http.StatusAccepted {
		t.Fatalf("enqueue returned HTTP %d: %s", enqueued.Code, enqueued.Body.String())
	}
	var first struct {
		Job job
	}
	if err := json.Unmarshal(enqueued.Body.Bytes(), &first); err != nil {
		t.Fatal(err)
	}
	if first.Job.Kind != "url_import" || first.Job.Status != "queued" || first.Job.SubmittedURL == "" {
		t.Fatalf("unexpected job: %+v", first.Job)
	}
	if strings.Contains(first.Job.SubmittedURL, "#") {
		t.Fatalf("submitted URL kept the fragment: %s", first.Job.SubmittedURL)
	}
	if !strings.Contains(first.Job.SubmittedURL, "sentinel=") {
		t.Fatalf("query must be preserved as data: %s", first.Job.SubmittedURL)
	}

	// T12: a double submit with the same key reserves exactly one job.
	again := h.enqueue(t, submitted, key)
	var replay struct {
		Job job
	}
	if again.Code != http.StatusAccepted || json.Unmarshal(again.Body.Bytes(), &replay) != nil || replay.Job.ID != first.Job.ID {
		t.Fatalf("replay returned HTTP %d: %s", again.Code, again.Body.String())
	}
	assertPlanningError(t, h.enqueue(t, h.server.URL+"/article?sentinel=other", key), http.StatusConflict, "idempotency_conflict")
	if count := h.count(`SELECT count(*) FROM planning_jobs WHERE project_id=$1 AND kind='url_import'`, h.sc.project); count != 1 {
		t.Fatalf("expected one url_import row, got %d", count)
	}

	finished := h.awaitJob(t, first.Job.ID)
	if finished.Status != "succeeded" || finished.Result == nil || finished.Result.ResourceType != "source" {
		t.Fatalf("job ended as %+v", finished)
	}
	if h.hits.Load() != 1 {
		t.Fatalf("the page was fetched %d times, want exactly once", h.hits.Load())
	}

	// T01: the snapshot is verbatim, hashed, and carries server provenance.
	saved := h.getSource(t, finished.Result.ID)
	expected, err := extractArticle([]byte(importedArticle))
	if err != nil {
		t.Fatal(err)
	}
	if saved.Kind != "url" || saved.Title != expected.Title || saved.Text != expected.Text {
		t.Fatalf("snapshot differs from the extraction: %+v", saved)
	}
	sum := sha256.Sum256([]byte(saved.Text))
	if saved.ContentHash != hex.EncodeToString(sum[:]) {
		t.Fatal("contentHash must cover the stored bytes")
	}
	provenance := saved.Provenance
	if provenance == nil || provenance.EditedByUser || provenance.ExtractorVersion != extractorVersion ||
		provenance.ExtractedContentHash != saved.ContentHash || provenance.FetchedAt.IsZero() ||
		!strings.HasPrefix(provenance.SubmittedURL, h.server.URL+"/article?sentinel=") ||
		strings.Contains(provenance.SubmittedURL, "#") || provenance.FinalURL == "" {
		t.Fatalf("unexpected provenance: %+v", provenance)
	}

	// BEFORE confirmation the workspace never moves.
	var workspaceBefore struct {
		Workspace workspace
	}
	if response := h.request(h.sc, http.MethodGet, "/workspace", nil); json.Unmarshal(response.Body.Bytes(), &workspaceBefore) != nil ||
		workspaceBefore.Workspace.Version != 0 || workspaceBefore.Workspace.SourceID.Valid {
		t.Fatalf("an unconfirmed import changed the workspace: %+v", workspaceBefore.Workspace)
	}
	// Recovery: the job is found by kind + key without re-creating anything.
	var recovered struct {
		Items []job
	}
	if response := h.request(h.sc, http.MethodGet, "/jobs?kind=url_import&idempotencyKey="+first.Job.IdempotencyKey+"&limit=1", nil); json.Unmarshal(response.Body.Bytes(), &recovered) != nil ||
		len(recovered.Items) != 1 || recovered.Items[0].ID != first.Job.ID {
		t.Fatalf("job recovery by key failed: %s", response.Body.String())
	}
	// Reloading the source does not refetch.
	if response := h.request(h.sc, http.MethodGet, "/sources/"+finished.Result.ID, nil); response.Code != http.StatusOK {
		t.Fatalf("reload returned HTTP %d", response.Code)
	}
	if h.hits.Load() != 1 {
		t.Fatalf("reload refetched the page (%d hits)", h.hits.Load())
	}

	// T02: editing the preview writes a child snapshot; the original is intact.
	editedText := saved.Text + "\n\nNgười dùng bổ sung một câu sau khi xem trước."
	editedKey := newID()
	editedResponse := h.request(h.sc, http.MethodPost, "/sources", map[string]any{
		"title": "Chương trình thu gom tái chế (biên tập)", "text": editedText,
		"parentSourceId": finished.Result.ID, "idempotencyKey": editedKey,
	})
	if editedResponse.Code != http.StatusCreated {
		t.Fatalf("edit returned HTTP %d: %s", editedResponse.Code, editedResponse.Body.String())
	}
	var editedPayload struct {
		Source source
	}
	if err := json.Unmarshal(editedResponse.Body.Bytes(), &editedPayload); err != nil {
		t.Fatal(err)
	}
	edited := editedPayload.Source
	if edited.ID == saved.ID || edited.Text != editedText || edited.ParentSourceID.String() != saved.ID {
		t.Fatalf("edited snapshot is wrong: %+v", edited)
	}
	if edited.Kind != "url" || edited.Provenance == nil || !edited.Provenance.EditedByUser ||
		edited.Provenance.SubmittedURL != provenance.SubmittedURL || edited.Provenance.ExtractorVersion != extractorVersion {
		t.Fatalf("provenance was not inherited with editedByUser: %+v", edited.Provenance)
	}
	parentAgain := h.getSource(t, saved.ID)
	if parentAgain.Text != saved.Text || parentAgain.ContentHash != saved.ContentHash ||
		parentAgain.Provenance.EditedByUser {
		t.Fatal("the original URL snapshot was modified by the edit")
	}

	// Confirmation binds exactly once and keeps the rest of the contract.
	bindResponse := h.request(h.sc, http.MethodPut, "/workspace", map[string]any{
		"baseWorkspaceVersion": 0, "sourceId": edited.ID, "briefId": nil, "analysisId": nil,
		"directionSetId": nil, "directionId": nil, "idempotencyKey": newID(),
	})
	bound := decodeWorkspaceResponse(t, bindResponse)
	if bound.Version != 1 || bound.SourceID.String() != edited.ID {
		t.Fatalf("bind failed: %+v", bound)
	}
	if document, _ := h.document(h.sc.artifact.String()); document.Revision != 1 {
		t.Fatal("import changed the document")
	}
	// T11: another account reaches nothing, and the sentinel never reaches logs.
	stranger := scope{testutil.Owner(t, h.pool), h.sc.project, h.sc.artifact}
	assertPlanningError(t, h.request(stranger, http.MethodGet, "/jobs/"+first.Job.ID, nil), http.StatusNotFound, "not_found")
	assertPlanningError(t, h.request(stranger, http.MethodGet, "/sources/"+finished.Result.ID, nil), http.StatusNotFound, "not_found")
	if strings.Contains(h.logs.String(), sentinel) || strings.Contains(h.logs.String(), "cookie") {
		t.Fatalf("logs leaked request data: %s", h.logs.String())
	}
}

// T07/T08: terminal failures carry the contract codes, keep retryable flags,
// and never create a partial source or move the workspace.
func TestIntegrationURLImportFailures(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/big":
			w.Header().Set("Content-Type", "text/html")
			w.Write(bytes.Repeat([]byte("a"), maxWireBytes+1024))
		case "/pdf":
			w.Header().Set("Content-Type", "application/pdf")
			w.Write([]byte("%PDF-1.7"))
		case "/tiny":
			w.Header().Set("Content-Type", "text/html")
			w.Write([]byte("<html><body><p>Hi.</p></body></html>"))
		case "/denied":
			w.WriteHeader(http.StatusForbidden)
		case "/unavailable":
			w.WriteHeader(http.StatusServiceUnavailable)
		default:
			http.NotFound(w, r)
		}
	})
	h := newURLHarness(t, handler)
	h.startWorkers(t)
	sourcesBefore := h.count(`SELECT count(*) FROM planning_sources WHERE project_id=$1`, h.sc.project)

	cases := []struct {
		path      string
		code      string
		retryable bool
	}{
		{"/big", "source_too_large", false},
		{"/pdf", "unsupported_content", false},
		{"/tiny", "article_not_extractable", false},
		{"/denied", "article_not_extractable", false},
		{"/unavailable", "upstream_unavailable", true},
	}
	for _, item := range cases {
		enqueued := h.enqueue(t, h.server.URL+item.path, newID())
		if enqueued.Code != http.StatusAccepted {
			t.Fatalf("%s: enqueue returned HTTP %d: %s", item.path, enqueued.Code, enqueued.Body.String())
		}
		var payload struct {
			Job job
		}
		if err := json.Unmarshal(enqueued.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		finished := h.awaitJob(t, payload.Job.ID)
		if finished.Status != "failed" || finished.Error == nil || finished.Error.Code != item.code || finished.Error.Retryable != item.retryable {
			t.Errorf("%s: got %+v, want %s retryable=%v", item.path, finished.Error, item.code, item.retryable)
		}
		if finished.Result != nil {
			t.Errorf("%s: a failed job must not carry a result", item.path)
		}
	}
	if sources := h.count(`SELECT count(*) FROM planning_sources WHERE project_id=$1`, h.sc.project); sources != sourcesBefore {
		t.Fatalf("failed imports created %d sources", sources-sourcesBefore)
	}
	var after struct {
		Workspace workspace
	}
	if response := h.request(h.sc, http.MethodGet, "/workspace", nil); json.Unmarshal(response.Body.Bytes(), &after) != nil ||
		after.Workspace.Version != 0 || after.Workspace.SourceID.Valid {
		t.Fatalf("failed imports changed the workspace: %+v", after.Workspace)
	}
}

// T03 over HTTP: the shared envelope rejects bad addresses before a job row
// exists — this harness keeps the production fetcher, so the strict port rule
// applies exactly as in production.
func TestIntegrationURLImportRejectsInvalidAddresses(t *testing.T) {
	h := newEmptyBatchHarness(t, &countedMock{})
	rejected := []string{
		"file:///etc/passwd",
		"ftp://example.com/a",
		"data:text/html,x",
		"http://user:pass@example.com/a",
		"http://example.com:8080/a",
		"not a url",
		"javascript:alert(1)",
	}
	for _, raw := range rejected {
		response := h.request(h.sc, http.MethodPost, "/url-import-jobs", map[string]any{
			"url": raw, "baseWorkspaceVersion": 0, "idempotencyKey": newID(),
		})
		assertPlanningError(t, response, http.StatusBadRequest, "invalid_request")
	}
	if count := h.count(`SELECT count(*) FROM planning_jobs WHERE project_id=$1`, h.sc.project); count != 0 {
		t.Fatalf("rejected addresses left %d job rows", count)
	}
	if sources := h.count(`SELECT count(*) FROM planning_sources WHERE project_id=$1`, h.sc.project); sources != 0 {
		t.Fatalf("rejected addresses left %d sources", sources)
	}
}
