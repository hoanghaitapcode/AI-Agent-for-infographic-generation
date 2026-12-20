package planning

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"infocraft.local/api/internal/artifacts"
	"infocraft.local/api/internal/editing"
	"infocraft.local/api/internal/images"
	"infocraft.local/api/internal/layouts"
	"infocraft.local/api/internal/platform/dbgen"
	"infocraft.local/api/internal/testutil"
)

// scriptedImages is the controlled image provider. It runs behind the real
// image service and repository, so batches exercise real image jobs and assets.
type scriptedImages struct {
	mu       sync.Mutex
	requests []images.GenerateRequest
	prompts  []string
	keys     []string
	done     map[string]bool
	fail     map[int]bool // 1-based submit numbers whose result is a failure
	hold     bool
	maxOpen  int
}

func (a *scriptedImages) Submit(_ context.Context, request images.GenerateRequest) (images.GenerateResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.requests = append(a.requests, request)
	a.prompts, a.keys = append(a.prompts, request.Prompt), append(a.keys, request.IdempotencyKey)
	a.maxOpen = max(a.maxOpen, len(a.prompts)-len(a.done))
	return images.GenerateResult{ProviderJobID: fmt.Sprintf("scripted-%d", len(a.prompts)), Status: "queued"}, nil
}

func (a *scriptedImages) Poll(_ context.Context, id string) (images.GenerateResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	var number int
	fmt.Sscanf(id, "scripted-%d", &number)
	if a.hold {
		return images.GenerateResult{ProviderJobID: id, Status: "running"}, nil
	}
	if a.done == nil {
		a.done = map[string]bool{}
	}
	a.done[id] = true
	if a.fail[number] {
		return images.GenerateResult{ProviderJobID: id, Status: "failed", Error: "scripted failure"}, nil
	}
	// A distinct image per request gives every page its own asset.
	picture := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for i := range picture.Pix {
		picture.Pix[i] = uint8(number*37 + i)
	}
	picture.Set(0, 0, color.RGBA{uint8(number), 0, 0, 255})
	var data bytes.Buffer
	if err := png.Encode(&data, picture); err != nil {
		return images.GenerateResult{}, err
	}
	return images.GenerateResult{ProviderJobID: id, Status: "succeeded", ImageBytes: data.Bytes()}, nil
}

func (a *scriptedImages) submits() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.prompts)
}

func (a *scriptedImages) set(change func()) {
	a.mu.Lock()
	defer a.mu.Unlock()
	change()
}

// fixtureOutlines stands in for the approved outlines that S4-06 will store.
type fixtureOutlines map[string]ApprovedOutline

func (f fixtureOutlines) ApprovedOutline(_ context.Context, _ dbgen.DBTX, project, artifact, id pgtype.UUID) (ApprovedOutline, error) {
	outline, ok := f[project.String()+"/"+artifact.String()+"/"+id.String()]
	if !ok {
		return ApprovedOutline{}, pgx.ErrNoRows
	}
	return outline, nil
}

// lossyImages loses the response of its next image reservations.
type lossyImages struct {
	ImageJobs
	lose int
}

func (l *lossyImages) GenerateImageAdvanced(ctx context.Context, params images.GenerateImageParams) (*images.Job, error) {
	job, err := l.ImageJobs.GenerateImageAdvanced(ctx, params)
	if err == nil && l.lose > 0 {
		l.lose--
		return nil, errors.New("response lost")
	}
	return job, err
}

type batchHarness struct {
	t        *testing.T
	ctx      context.Context
	pool     *pgxpool.Pool
	service  *Service
	router   http.Handler
	sc       scope
	current  workspace
	adapter  *scriptedImages
	images   *images.Service
	outlines fixtureOutlines
}

func newBatchHarness(t *testing.T) *batchHarness {
	t.Helper()
	pool := testutil.Database(t)
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	t.Cleanup(cancel)
	h := &batchHarness{t: t, ctx: ctx, pool: pool, adapter: &scriptedImages{fail: map[int]bool{}}, outlines: fixtureOutlines{}}
	h.sc = newDirectionScope(t, ctx, pool, testutil.Owner(t, pool))
	h.images = images.NewService(images.NewFileStore(t.TempDir(), "/api/v1/assets/"), h.adapter, images.NewDBRepository(pool))
	h.service, h.router = h.newService(h.images)
	current := seedDirectionAnalysis(t, ctx, h.service, h.sc)
	set, err := h.service.createDirectionSet(ctx, h.sc, newID(), directionSetInput{AnalysisID: current.AnalysisID, BriefID: current.BriefID, Version: current.Version})
	if err != nil {
		t.Fatal(err)
	}
	setID, _ := parseID(set.ID)
	h.current, err = h.service.saveWorkspace(ctx, h.sc, newID(), workspaceInput{
		Version: current.Version, SourceID: current.SourceID, BriefID: current.BriefID, AnalysisID: current.AnalysisID,
		DirectionSetID: setID, DirectionID: pgtype.Text{String: "process", Valid: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// newService builds a service instance on the shared database, as a restarted
// process would.
func (h *batchHarness) newService(jobs ImageJobs) (*Service, http.Handler) {
	service := NewService(h.pool, true, &countedMock{})
	service.EnableGenerationBatches(jobs, h.outlines)
	router := chi.NewRouter()
	service.Routes(router)
	return service, router
}

// approve records an approved outline for the current inputs. It writes the
// workspace pointers that the S4-06 approval transaction owns.
func (h *batchHarness) approve(pages int) ApprovedOutline {
	h.t.Helper()
	id := newID()
	outline := ApprovedOutline{
		ID: id.String(), Status: "approved", ContentHash: "hash-" + id.String(),
		SourceID: h.current.SourceID.String(), BriefID: h.current.BriefID.String(), AnalysisID: h.current.AnalysisID.String(),
		DirectionSetID: h.current.DirectionSetID.String(), DirectionID: "process", Style: "friendly", Palette: "green",
	}
	for i := range pages {
		section := OutlineSection{ID: fmt.Sprintf("s%d", i+1), Heading: fmt.Sprintf("Bước %d", i+1), Text: fmt.Sprintf("Nội dung đã duyệt của trang %d.", i+1), Origin: "source"}
		if i == 0 {
			section.PreservedFactIDs = []string{"collect-a", "store-a"}
		}
		outline.Pages = append(outline.Pages, OutlinePage{ID: fmt.Sprintf("page-%d", i+1), Title: fmt.Sprintf("Trang %d: thu gom rác", i+1), Sections: []OutlineSection{section}})
	}
	h.outlines[h.sc.project.String()+"/"+h.sc.artifact.String()+"/"+outline.ID] = outline
	row, err := h.service.queries.SavePlanningWorkspace(h.ctx, dbgen.SavePlanningWorkspaceParams{
		ProjectID: h.sc.project, ArtifactID: h.sc.artifact, Version: h.current.Version + 1,
		SourceID: h.current.SourceID, BriefID: h.current.BriefID, AnalysisID: h.current.AnalysisID,
		DirectionSetID: h.current.DirectionSetID, DirectionID: pgtype.Text{String: "process", Valid: true},
		OutlineID: id, ApprovedOutlineID: id,
	})
	if err != nil {
		h.t.Fatal(err)
	}
	h.current = workspaceFromRow(row)
	return outline
}

func (h *batchHarness) startPayload(outline ApprovedOutline, key pgtype.UUID) map[string]any {
	return map[string]any{
		"approvedOutlineId": outline.ID, "contentHash": outline.ContentHash,
		"baseWorkspaceVersion": h.current.Version, "idempotencyKey": key,
	}
}

func (h *batchHarness) request(sc scope, method, suffix string, payload any) *httptest.ResponseRecorder {
	h.t.Helper()
	return planningTestRequest(h.t, h.ctx, h.router, sc, method, suffix, payload)
}

func (h *batchHarness) decode(response *httptest.ResponseRecorder, status int) GenerationBatch {
	h.t.Helper()
	if response.Code != status {
		h.t.Fatalf("expected HTTP %d, got HTTP %d: %s", status, response.Code, response.Body.String())
	}
	var value struct{ Batch GenerationBatch }
	if err := json.Unmarshal(response.Body.Bytes(), &value); err != nil {
		h.t.Fatal(err)
	}
	return value.Batch
}

func (h *batchHarness) start(pages int) GenerationBatch {
	h.t.Helper()
	return h.decode(h.request(h.sc, http.MethodPost, "/generation-batches", h.startPayload(h.approve(pages), newID())), http.StatusAccepted)
}

func (h *batchHarness) get(id string) GenerationBatch {
	h.t.Helper()
	return h.decode(h.request(h.sc, http.MethodGet, "/generation-batches/"+id, nil), http.StatusOK)
}

func (h *batchHarness) control(id, action string, page any) *httptest.ResponseRecorder {
	h.t.Helper()
	return h.request(h.sc, http.MethodPost, "/generation-batches/"+id+"/controls", map[string]any{"action": action, "pageId": page, "idempotencyKey": newID()})
}

func (h *batchHarness) apply(batch GenerationBatch, page int, revision int32, key pgtype.UUID) *httptest.ResponseRecorder {
	h.t.Helper()
	return h.request(h.sc, http.MethodPost, "/generation-batches/"+batch.ID+"/pages/"+batch.Pages[page].PageID+"/apply",
		map[string]any{"baseRevision": revision, "idempotencyKey": key})
}

// advance runs the coordinator of the given service on one batch.
func (h *batchHarness) advance(service *Service, id string) GenerationBatch {
	h.t.Helper()
	batchID, _ := parseID(id)
	if err := service.advanceBatch(h.ctx, h.sc, batchID); err != nil {
		h.t.Fatalf("advance batch: %v", err)
	}
	return h.get(id)
}

func (h *batchHarness) count(query string, args ...any) int {
	h.t.Helper()
	var n int
	if err := h.pool.QueryRow(h.ctx, query, args...).Scan(&n); err != nil {
		h.t.Fatal(err)
	}
	return n
}

func (h *batchHarness) artifactCount() int {
	return h.count(`SELECT count(*) FROM documents WHERE project_id=$1`, h.sc.project)
}

type storedDocument struct {
	Revision int32 `json:"revision"`
	Elements []struct {
		ID      string  `json:"id"`
		Kind    string  `json:"kind"`
		AssetID *string `json:"assetId"`
	} `json:"elements"`
}

func (h *batchHarness) document(artifact string) (storedDocument, string) {
	h.t.Helper()
	var raw []byte
	var name, prompt string
	if err := h.pool.QueryRow(h.ctx, `SELECT spec, name, last_prompt FROM documents WHERE id=$1 AND project_id=$2`, artifact, h.sc.project).Scan(&raw, &name, &prompt); err != nil {
		h.t.Fatal(err)
	}
	var document storedDocument
	if err := json.Unmarshal(raw, &document); err != nil {
		h.t.Fatal(err)
	}
	return document, name + "\x00" + prompt
}

func states(batch GenerationBatch) string {
	values := make([]string, len(batch.Pages))
	for i, page := range batch.Pages {
		values[i] = page.State
	}
	return batch.Status + ":" + strings.Join(values, ",")
}

func (h *batchHarness) expect(batch GenerationBatch, want string) {
	h.t.Helper()
	if got := states(batch); got != want {
		h.t.Fatalf("batch is %s, want %s", got, want)
	}
}

// The stored, hashed page is the compact draft. Only the provider gets the
// layout guidance, exactly once, without changing the approved copy.
func assertProcessPagePrompt(t *testing.T, page BatchPage, sent string) {
	t.Helper()
	const marker = "\n\n[Layout: linear-progression] "
	const intro = "\nLayout guidance only."
	if strings.Contains(page.Prompt, marker) || strings.Contains(page.Prompt, intro) {
		t.Fatalf("page %s: stored copy contains layout guidance", page.PageID)
	}
	if page.PromptHash != fmt.Sprintf("%x", sha256.Sum256([]byte(page.Prompt))) {
		t.Fatalf("page %s: hash does not match the stored prompt", page.PageID)
	}
	for _, part := range []string{"linear-progression", "Structure:", "Visual Elements:", "Text Placement:", page.Title} {
		if !strings.Contains(sent, part) {
			t.Fatalf("page %s: provider prompt lacks %q", page.PageID, part)
		}
	}
	for _, heading := range []string{"LAYOUT GUIDELINES", "STRUCTURED CONTENT", "TEXT LABELS"} {
		if strings.Count(sent, heading) != 1 {
			t.Fatalf("page %s: missing or repeated prompt block %q", page.PageID, heading)
		}
	}
	if strings.Contains(sent, intro) || strings.Contains(sent, marker) {
		t.Fatalf("page %s: duplicate legacy guidance", page.PageID)
	}
}

// S4-07-T01, T02, T09: pages are generated in order into new artifacts and an
// image reaches a document only through an explicit, idempotent apply.
func TestIntegrationBatchGeneratesAndAppliesApprovedPages(t *testing.T) {
	h := newBatchHarness(t)
	source, sourceMeta := h.document(h.sc.artifact.String())

	batch := h.start(1)
	h.expect(batch, "running:pending")
	if h.adapter.submits() != 0 || h.artifactCount() != 2 {
		t.Fatalf("start must allocate one artifact and call no provider: submits=%d artifacts=%d", h.adapter.submits(), h.artifactCount())
	}
	page := batch.Pages[0]
	if batch.CompilerVersion != "s4-r3" || batch.ProviderMode != "mock" || page.TargetID != batchFrameID || page.BaseRevision != 2 || page.Attempt != 0 ||
		!strings.Contains(page.Prompt, "Tiêu đề: Trang 1: thu gom rác") || !strings.Contains(page.Prompt, "Giữ nguyên từng dữ kiện: 120 | 25%") {
		t.Fatalf("unexpected page mapping: %+v", page)
	}
	output, meta := h.document(page.OutputArtifactID)
	if output.Revision != 2 || len(output.Elements) != 1 || output.Elements[0].ID != batchFrameID || output.Elements[0].AssetID != nil ||
		meta != "Trang 1: thu gom rác\x00"+page.Prompt {
		t.Fatalf("output artifact was not prepared with an empty frame: %+v %q", output, meta)
	}

	batch = h.advance(h.service, batch.ID)
	h.expect(batch, "completed:succeeded")
	page = batch.Pages[0]
	if page.AssetID == nil || page.ImageJobID == nil || page.Attempt != 1 || page.Application != "none" {
		t.Fatalf("page result is incomplete: %+v", page)
	}
	assertProcessPagePrompt(t, page, h.adapter.prompts[0])
	if h.count(`SELECT count(*) FROM jobs WHERE id=$1 AND request_payload->>'prompt'=$2
        AND request_payload->>'layoutId'='linear-progression'`, *page.ImageJobID, page.Prompt) != 1 {
		t.Fatal("job must persist the approved copy separately from the selected layout")
	}
	if output, _ = h.document(page.OutputArtifactID); output.Revision != 2 || output.Elements[0].AssetID != nil {
		t.Fatal("the image was saved before the user confirmed it")
	}
	if h.count(`SELECT count(*) FROM image_versions WHERE document_id=$1 AND job_id=$2 AND asset_id=$3 AND version_number=1`,
		page.OutputArtifactID, *page.ImageJobID, *page.AssetID) != 1 ||
		h.count(`SELECT count(*) FROM image_versions WHERE document_id=$1`, h.sc.artifact.String()) != 0 {
		t.Fatal("batch image version must belong only to the output artifact before apply")
	}

	key := newID()
	var applied struct {
		Batch    GenerationBatch
		Document storedDocument
	}
	response := h.apply(batch, 0, 2, key)
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &applied) != nil {
		t.Fatalf("apply returned HTTP %d: %s", response.Code, response.Body.String())
	}
	saved := applied.Batch.Pages[0]
	if applied.Document.Revision != 3 || applied.Document.Elements[0].AssetID == nil || *applied.Document.Elements[0].AssetID != *page.AssetID ||
		saved.Application != "applied" || saved.AppliedRevision == nil || *saved.AppliedRevision != 3 {
		t.Fatalf("apply did not commit the mapped asset: %s", response.Body.String())
	}
	// A repeated request and a second request for the same asset change nothing.
	for _, repeat := range []pgtype.UUID{key, newID()} {
		if response := h.apply(batch, 0, 2, repeat); response.Code != http.StatusOK {
			t.Fatalf("repeated apply returned HTTP %d: %s", response.Code, response.Body.String())
		}
	}
	if output, _ = h.document(page.OutputArtifactID); output.Revision != 3 || h.count(`SELECT count(*) FROM document_versions WHERE document_id=$1`, page.OutputArtifactID) != 3 {
		t.Fatal("a repeated apply created another revision")
	}

	// Five pages: strict order, one image request at a time.
	batch = h.advance(h.service, h.start(5).ID)
	h.expect(batch, "completed:succeeded,succeeded,succeeded,succeeded,succeeded")
	assets := map[string]bool{}
	for i, page := range batch.Pages {
		assertProcessPagePrompt(t, page, h.adapter.prompts[1+i])
		if !strings.Contains(page.Prompt, fmt.Sprintf("trang %d/5", i+1)) || int(page.Index) != i {
			t.Fatalf("page %d was generated out of order", i+1)
		}
		assets[*page.AssetID], assets[page.OutputArtifactID] = true, true
	}
	if len(assets) != 10 || h.adapter.maxOpen != 1 || h.adapter.submits() != 6 || h.artifactCount() != 7 {
		t.Fatalf("mapping is not one artifact and one asset per page: distinct=%d maxOpen=%d submits=%d artifacts=%d", len(assets), h.adapter.maxOpen, h.adapter.submits(), h.artifactCount())
	}
	if after, afterMeta := h.document(h.sc.artifact.String()); after.Revision != source.Revision || len(after.Elements) != len(source.Elements) || afterMeta != sourceMeta {
		t.Fatal("the source artifact changed")
	}
	var listed struct{ Items []GenerationBatch }
	if response := h.request(h.sc, http.MethodGet, "/generation-batches", nil); json.Unmarshal(response.Body.Bytes(), &listed) != nil || len(listed.Items) != 1 || listed.Items[0].ID != batch.ID {
		t.Fatalf("the latest batch is not recoverable after reload: %s", response.Body.String())
	}
}

// S4-07-T03, T04, T05, T12: nothing is allocated for a rejected or failed
// start, and a repeated start never allocates twice.
func TestIntegrationBatchStartIsAtomicAndIdempotent(t *testing.T) {
	h := newBatchHarness(t)
	rejected := func(payload map[string]any, status int, code string) *httptest.ResponseRecorder {
		t.Helper()
		response := h.request(h.sc, http.MethodPost, "/generation-batches", payload)
		assertPlanningError(t, response, status, code)
		if h.artifactCount() != 1 || h.adapter.submits() != 0 || h.count(`SELECT count(*) FROM generation_batches WHERE project_id=$1`, h.sc.project) != 0 {
			t.Fatalf("%s left an allocation or reached the provider", code)
		}
		return response
	}
	unapproved := map[string]any{"approvedOutlineId": newID(), "contentHash": "hash", "baseWorkspaceVersion": h.current.Version, "idempotencyKey": newID()}
	rejected(unapproved, http.StatusUnprocessableEntity, "outline_not_approved")

	outline := h.approve(2)
	payload := func(change func(map[string]any)) map[string]any {
		value := h.startPayload(outline, newID())
		change(value)
		return value
	}
	rejected(payload(func(v map[string]any) { v["contentHash"] = "another-hash" }), http.StatusConflict, "approval_stale")
	rejected(payload(func(v map[string]any) { v["approvedOutlineId"] = newID() }), http.StatusConflict, "approval_stale")
	rejected(payload(func(v map[string]any) { v["baseWorkspaceVersion"] = h.current.Version - 1 }), http.StatusConflict, "workspace_conflict")
	rejected(payload(func(v map[string]any) { delete(v, "contentHash") }), http.StatusBadRequest, "invalid_request")

	outlineKey := h.sc.project.String() + "/" + h.sc.artifact.String() + "/" + outline.ID
	long := outline
	long.Pages = append([]OutlinePage(nil), outline.Pages...)
	long.Pages[1].Sections = []OutlineSection{{ID: "s2", Heading: "Bước 2", Text: strings.Repeat("Nội dung rất dài. ", 150)}}
	h.outlines[outlineKey] = long
	var budget struct {
		Error struct{ Details map[string]any }
	}
	response := rejected(payload(func(map[string]any) {}), http.StatusUnprocessableEntity, "prompt_budget_exceeded")
	if json.Unmarshal(response.Body.Bytes(), &budget) != nil || budget.Error.Details["pageId"] != "page-2" {
		t.Fatalf("the over-budget page is not identified: %s", response.Body.String())
	}
	h.outlines[outlineKey] = outline

	// Unavailable image generation is reported by the capability and allocates nothing.
	_, closed := h.newService(images.NewService(nil, nil, images.NewDBRepository(h.pool)))
	open := h.router
	h.router = closed
	rejected(payload(func(map[string]any) {}), http.StatusServiceUnavailable, "generation_unavailable")
	var capability struct{ GenerationBatch batchCapability }
	if json.Unmarshal(h.request(h.sc, http.MethodGet, "/workspace", nil).Body.Bytes(), &capability) != nil || capability.GenerationBatch.Enabled || capability.GenerationBatch.ProviderMode != "unavailable" {
		t.Fatalf("unavailable capability is not reported: %+v", capability)
	}
	h.router = open
	if json.Unmarshal(h.request(h.sc, http.MethodGet, "/workspace", nil).Body.Bytes(), &capability) != nil || !capability.GenerationBatch.Enabled || capability.GenerationBatch.ProviderMode != "mock" {
		t.Fatalf("mock capability is not reported: %+v", capability)
	}

	// A fault at any allocation step rolls back every earlier step.
	for _, stage := range []string{"artifact", "frame", "commit"} {
		seen := 0
		h.service.batchFault = func(current string) error {
			if current == stage {
				if seen++; seen == 2 || stage == "commit" {
					return errors.New("injected fault")
				}
			}
			return nil
		}
		rejected(payload(func(map[string]any) {}), http.StatusInternalServerError, "internal_error")
	}
	h.service.batchFault = nil

	// Concurrent double submit and a later replay return one batch.
	key := newID()
	request := h.startPayload(outline, key)
	results := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() {
			results <- planningTestRequest(t, h.ctx, h.router, h.sc, http.MethodPost, "/generation-batches", request)
		}()
	}
	first, second := h.decode(<-results, http.StatusAccepted), h.decode(<-results, http.StatusAccepted)
	if first.ID != second.ID || len(first.Pages) != 2 || h.artifactCount() != 3 ||
		h.count(`SELECT count(*) FROM generation_batch_pages WHERE batch_id=$1`, first.ID) != 2 {
		t.Fatalf("double start allocated twice: %s %s artifacts=%d", first.ID, second.ID, h.artifactCount())
	}
	request["contentHash"] = "another-hash"
	assertPlanningError(t, h.request(h.sc, http.MethodPost, "/generation-batches", request), http.StatusConflict, "idempotency_conflict")
	var active struct {
		Error struct{ Details map[string]any }
	}
	response = h.request(h.sc, http.MethodPost, "/generation-batches", h.startPayload(outline, newID()))
	assertPlanningError(t, response, http.StatusConflict, "batch_active")
	if json.Unmarshal(response.Body.Bytes(), &active) != nil || active.Error.Details["batchId"] != first.ID || h.artifactCount() != 3 {
		t.Fatalf("a second run was allocated or the active one is not named: %s", response.Body.String())
	}

	// Mutable output preferences must not change an already queued page.
	if _, err := h.pool.Exec(h.ctx, `UPDATE documents SET last_layout_id='dashboard' WHERE id=$1`, first.Pages[0].OutputArtifactID); err != nil {
		t.Fatal(err)
	}
	// The response of the image reservation is lost: the next step repeats it
	// with the stored key and the provider is still called once.
	lossy := &lossyImages{ImageJobs: h.images, lose: 1}
	restarted, _ := h.newService(lossy)
	batchID, _ := parseID(first.ID)
	if err := restarted.advanceBatch(h.ctx, h.sc, batchID); err == nil {
		t.Fatal("the lost response was not reported")
	}
	reserved := h.get(first.ID)
	h.expect(reserved, "running:dispatching,pending")
	storedKey := *reserved.Pages[0].IdempotencyKey
	if h.adapter.submits() != 1 || reserved.Pages[0].ImageJobID != nil || storedKey != "batch:"+first.ID+":page-1:1" {
		t.Fatalf("reservation state is wrong: submits=%d %+v", h.adapter.submits(), reserved.Pages[0])
	}
	restarted, _ = h.newService(h.images)
	done := h.advance(restarted, first.ID)
	assertProcessPagePrompt(t, done.Pages[0], h.adapter.prompts[0])
	assertProcessPagePrompt(t, done.Pages[1], h.adapter.prompts[1])
	h.expect(done, "completed:succeeded,succeeded")
	if h.adapter.submits() != 2 || *done.Pages[0].IdempotencyKey != storedKey || done.Pages[0].Attempt != 1 ||
		h.count(`SELECT count(*) FROM jobs WHERE project_id=$1`, h.sc.project) != 2 {
		t.Fatalf("recovery created another image request: submits=%d %+v", h.adapter.submits(), done.Pages[0])
	}
	// A replay of the start after completion still returns the same batch.
	request["contentHash"] = outline.ContentHash
	if replay := h.decode(h.request(h.sc, http.MethodPost, "/generation-batches", request), http.StatusAccepted); replay.ID != first.ID || replay.Status != batchCompleted || h.artifactCount() != 3 {
		t.Fatalf("replay after completion changed the result: %+v", replay)
	}

	// Model an s4-r2 page awaiting dispatch at upgrade. Replay must not
	// recompile it or apply a second layout to its old inline instructions.
	legacyRequest := h.startPayload(h.approve(1), newID())
	legacy := h.decode(h.request(h.sc, http.MethodPost, "/generation-batches", legacyRequest), http.StatusAccepted)
	layout := layouts.ForFormat("process")
	inline := legacy.Pages[0].Prompt + "\n\n[Layout: " + layout.ID + "] " + layout.Instruction
	if _, err := h.pool.Exec(h.ctx, `UPDATE generation_batches SET compiler_version='s4-r2' WHERE id=$1`, legacy.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := h.pool.Exec(h.ctx, `UPDATE generation_batch_pages SET layout_id='', prompt=$2, prompt_hash=$3, design_snapshot=NULL WHERE batch_id=$1`,
		legacy.ID, inline, fmt.Sprintf("%x", sha256.Sum256([]byte(inline)))); err != nil {
		t.Fatal(err)
	}
	replay := h.decode(h.request(h.sc, http.MethodPost, "/generation-batches", legacyRequest), http.StatusAccepted)
	if replay.ID != legacy.ID || replay.CompilerVersion != "s4-r2" || replay.Pages[0].Prompt != inline {
		t.Fatal("replay recompiled an existing batch")
	}
	finished := h.advance(h.service, legacy.ID)
	h.expect(finished, "completed:succeeded")
	if h.adapter.submits() != 3 || h.adapter.prompts[2] != layouts.Expand(inline) ||
		h.count(`SELECT count(*) FROM jobs WHERE id=$1 AND request_payload->>'prompt'=$2 AND NOT (request_payload ? 'layoutId')`,
			*finished.Pages[0].ImageJobID, inline) != 1 {
		t.Fatal("legacy reservation must keep the original request and expand inline instructions once")
	}
}

// S4-07-T06, T07, T08: a restarted process continues from committed state,
// only the failed page is retried, and an unknown outcome is never retried.
func TestIntegrationBatchRecoversRetriesAndAbandons(t *testing.T) {
	h := newBatchHarness(t)
	batch := h.start(3)
	batchID, _ := parseID(batch.ID)

	// Restart after the reservation commit and before the image call.
	if _, err := h.service.stepBatch(h.ctx, h.sc, batchID); err != nil {
		t.Fatal(err)
	}
	h.expect(h.get(batch.ID), "running:dispatching,pending,pending")
	h.adapter.set(func() { h.adapter.hold = true })
	second, _ := h.newService(h.images)
	batch = h.advance(second, batch.ID)
	h.expect(batch, "running:generating,pending,pending")
	job := *batch.Pages[0].ImageJobID
	// Restart after the image call: the stored job is followed, not resubmitted.
	third, _ := h.newService(h.images)
	batch = h.advance(third, batch.ID)
	if h.expect(batch, "running:generating,pending,pending"); h.adapter.submits() != 1 || *batch.Pages[0].ImageJobID != job {
		t.Fatalf("restart resubmitted the page: submits=%d", h.adapter.submits())
	}

	// Pausing keeps the running request and its result, and dispatches nothing new.
	h.expect(h.decode(h.control(batch.ID, "pause", nil), http.StatusOK), "paused:generating,pending,pending")
	h.adapter.set(func() { h.adapter.hold, h.adapter.fail[2] = false, true })
	batch = h.advance(third, batch.ID)
	if h.expect(batch, "paused:succeeded,pending,pending"); h.adapter.submits() != 1 {
		t.Fatal("a paused batch dispatched a page")
	}
	firstAsset := *batch.Pages[0].AssetID
	h.decode(h.control(batch.ID, "resume", nil), http.StatusOK)

	// Page 2 fails: page 1 keeps its image and page 3 is not dispatched.
	batch = h.advance(third, batch.ID)
	h.expect(batch, "needs_attention:succeeded,failed,pending")
	if failed := batch.Pages[1]; h.adapter.submits() != 2 || failed.Error == nil || failed.Error.Code != "provider_error" || !failed.Error.Retryable || failed.Attempt != 1 {
		t.Fatalf("unexpected failure: submits=%d %+v", h.adapter.submits(), failed)
	}
	assertPlanningError(t, h.control(batch.ID, "retry_page", "page-1"), http.StatusConflict, "invalid_batch_state")
	assertPlanningError(t, h.control(batch.ID, "retry_page", "page-9"), http.StatusNotFound, "not_found")
	assertPlanningError(t, h.control(batch.ID, "retry_page", nil), http.StatusBadRequest, "invalid_request")
	h.expect(h.decode(h.control(batch.ID, "retry_page", "page-2"), http.StatusOK), "running:succeeded,pending,pending")
	batch = h.advance(third, batch.ID)
	h.expect(batch, "completed:succeeded,succeeded,succeeded")
	if h.adapter.submits() != 4 || *batch.Pages[0].AssetID != firstAsset || batch.Pages[0].Attempt != 1 || batch.Pages[1].Attempt != 2 ||
		*batch.Pages[1].IdempotencyKey != "batch:"+batch.ID+":page-2:2" || batch.Pages[2].Attempt != 1 {
		t.Fatalf("retry touched other pages: submits=%d %+v", h.adapter.submits(), batch.Pages)
	}

	// A page is attempted at most three times.
	h.adapter.set(func() { h.adapter.fail[5], h.adapter.fail[6], h.adapter.fail[7] = true, true, true })
	batch = h.advance(h.service, h.start(1).ID)
	for attempt := 1; attempt < batchMaxAttempts; attempt++ {
		h.expect(batch, "needs_attention:failed")
		h.decode(h.control(batch.ID, "retry_page", "page-1"), http.StatusOK)
		batch = h.advance(h.service, batch.ID)
	}
	if h.expect(batch, "needs_attention:failed"); batch.Pages[0].Attempt != batchMaxAttempts || h.adapter.submits() != 7 {
		t.Fatalf("unexpected attempts: %+v", batch.Pages[0])
	}
	assertPlanningError(t, h.control(batch.ID, "retry_page", "page-1"), http.StatusConflict, "attempt_limit_reached")
	h.expect(h.decode(h.control(batch.ID, "abandon", nil), http.StatusOK), "abandoned:failed")

	// Unknown provider outcome.
	h.adapter.set(func() { h.adapter.hold = true })
	batch = h.advance(h.service, h.start(2).ID)
	h.expect(batch, "running:generating,pending")
	// The image worker's reconcile marks a dispatch without evidence like this.
	if _, err := h.pool.Exec(h.ctx, `UPDATE jobs SET status='failed', execution_phase='unknown', error_code='provider_outcome_unknown',
		error_message='Provider outcome uncertain.' WHERE id=$1`, *batch.Pages[0].ImageJobID); err != nil {
		t.Fatal(err)
	}
	h.adapter.set(func() { h.adapter.hold = false })
	batch = h.advance(h.service, batch.ID)
	h.expect(batch, "needs_attention:unknown,pending")
	if unknown := batch.Pages[0]; unknown.Error.Code != "provider_outcome_unknown" || unknown.Error.Retryable || unknown.ImageJobID == nil {
		t.Fatalf("unknown outcome lost its evidence: %+v", unknown)
	}
	assertPlanningError(t, h.control(batch.ID, "pause", nil), http.StatusConflict, "invalid_batch_state")
	assertPlanningError(t, h.control(batch.ID, "resume", nil), http.StatusConflict, "unknown_outcome_pending")
	assertPlanningError(t, h.control(batch.ID, "retry_page", "page-1"), http.StatusConflict, "unknown_outcome_pending")
	restarted, _ := h.newService(h.images)
	for range 2 {
		h.expect(h.advance(restarted, batch.ID), "needs_attention:unknown,pending")
	}
	if h.adapter.submits() != 8 {
		t.Fatalf("an unknown outcome was retried: submits=%d", h.adapter.submits())
	}
	// A new run cannot start while this one holds the slot.
	assertPlanningError(t, h.request(h.sc, http.MethodPost, "/generation-batches", h.startPayload(h.approve(1), newID())), http.StatusConflict, "batch_active")

	abandon := map[string]any{"action": "abandon", "pageId": nil, "idempotencyKey": newID()}
	for range 2 {
		ended := h.decode(h.request(h.sc, http.MethodPost, "/generation-batches/"+batch.ID+"/controls", abandon), http.StatusOK)
		h.expect(ended, "abandoned:unknown,cancelled")
	}
	assertPlanningError(t, h.control(batch.ID, "resume", nil), http.StatusConflict, "batch_closed")
	assertPlanningError(t, h.control(batch.ID, "retry_page", "page-2"), http.StatusConflict, "batch_closed")
	if h.expect(h.advance(restarted, batch.ID), "abandoned:unknown,cancelled"); h.adapter.submits() != 8 {
		t.Fatal("an abandoned batch dispatched a page")
	}
	// Starting again is a separate, explicit request.
	h.expect(h.decode(h.request(h.sc, http.MethodPost, "/generation-batches", h.startPayload(h.approve(1), newID())), http.StatusAccepted), "running:pending")
}

// S4-07-T10, T11: apply never overwrites a changed or locked target, never
// recreates a deleted one, and nothing is visible outside its owner and artifact.
func TestIntegrationBatchCoordinatorAdvancesPastUnknownBatches(t *testing.T) {
	h := newBatchHarness(t)
	// A full page of older batches remains eligible on every scan while its
	// image jobs have an unknown outcome. Give each batch a separate project.
	if _, err := h.pool.Exec(h.ctx, `
		WITH old_projects AS (
			INSERT INTO projects (owner_id, name)
			SELECT $1, 'Unknown image fixture' FROM generate_series(1, 50)
			RETURNING id
		), old_documents AS (
			INSERT INTO documents (project_id, spec)
			SELECT id, '{}'::jsonb FROM old_projects
			RETURNING id, project_id
		), old_jobs AS (
			INSERT INTO jobs (project_id, document_id, kind, status, idempotency_key, request_payload,
				target_id, base_revision, execution_phase, error_code)
			SELECT project_id, id, 'generate_image', 'failed', 'previous-request', '{}'::jsonb,
				'frame', 1, 'unknown', 'provider_outcome_unknown'
			FROM old_documents
			RETURNING id, project_id
		), old_batches AS (
			INSERT INTO generation_batches (id, owner_id, project_id, artifact_id, approved_outline_id,
				content_hash, base_workspace_version, compiler_version, provider_mode, status,
				idempotency_key, request_hash, created_at)
			SELECT gen_random_uuid(), $1, project_id, id, gen_random_uuid(),
				'old-outline', 1, 'fixture', 'mock', 'needs_attention',
				gen_random_uuid(), decode('ff', 'hex'), statement_timestamp() - interval '1 hour'
			FROM old_documents
			RETURNING id, project_id, artifact_id
		)
		INSERT INTO generation_batch_pages (batch_id, page_index, page_id, title, output_artifact_id,
			target_id, base_revision, prompt, prompt_hash, attempt, image_job_id, state, error)
		SELECT b.id, 0, 'page-1', 'Old page', b.artifact_id,
			'frame', 1, 'Old prompt', repeat('0', 64), 1, j.id, 'unknown',
			'{"code":"provider_outcome_unknown"}'::jsonb
		FROM old_batches b JOIN old_jobs j USING (project_id)`, h.sc.owner); err != nil {
		t.Fatalf("seed older batches with unknown outcomes: %v", err)
	}

	h.adapter.set(func() { h.adapter.hold = true })
	batch := h.start(1)
	h.service.advanceBatches(h.ctx)
	h.expect(h.get(batch.ID), "running:generating")
	if count := h.adapter.submits(); count != 1 {
		t.Fatalf("expected only the new batch to submit an image, got %d submissions", count)
	}
	if count := h.count(`SELECT count(*) FROM generation_batch_pages p JOIN generation_batches b ON b.id = p.batch_id
		WHERE b.owner_id = $1 AND p.state = 'unknown'`, h.sc.owner); count != 50 {
		t.Fatalf("expected all older batches to retain their unknown pages, got %d", count)
	}
}

func TestIntegrationBatchApplyConflictsAndOwnership(t *testing.T) {
	h := newBatchHarness(t)
	batch := h.advance(h.service, h.start(2).ID)
	h.expect(batch, "completed:succeeded,succeeded")
	output := batch.Pages[0].OutputArtifactID
	outputID, _ := parseID(output)
	documents := editing.NewService(h.pool).ForDocument(outputID)
	edit := func(revision int32, locked bool) {
		t.Helper()
		raw, err := documents.Get(h.ctx, h.sc.owner, h.sc.project)
		if err != nil {
			t.Fatal(err)
		}
		var spec map[string]any
		if err := json.Unmarshal(raw, &spec); err != nil {
			t.Fatal(err)
		}
		spec["elements"].([]any)[0].(map[string]any)["locks"].(map[string]any)["content"] = locked
		next, _ := json.Marshal(spec)
		if _, err := documents.Save(h.ctx, h.sc.owner, h.sc.project, revision, next); err != nil {
			t.Fatal(err)
		}
	}
	unchanged := func(revision int32) {
		t.Helper()
		if document, _ := h.document(output); document.Revision != revision || document.Elements[0].AssetID != nil {
			t.Fatalf("a rejected apply changed the document: %+v", document)
		}
		if page := h.get(batch.ID).Pages[0]; page.State != pageSucceeded || page.AssetID == nil || page.Application != "none" {
			t.Fatalf("a rejected apply lost the candidate: %+v", page)
		}
	}
	var conflict struct {
		Error struct{ Details map[string]any }
	}
	response := h.apply(batch, 0, 1, newID())
	assertPlanningError(t, response, http.StatusConflict, "revision_conflict")
	if json.Unmarshal(response.Body.Bytes(), &conflict) != nil || conflict.Error.Details["currentRevision"] != float64(2) {
		t.Fatalf("the current revision is not reported: %s", response.Body.String())
	}
	unchanged(2)
	edit(2, true)
	assertPlanningError(t, h.apply(batch, 0, 3, newID()), http.StatusConflict, "target_locked")
	unchanged(3)
	edit(3, false)
	assertPlanningError(t, h.apply(batch, 0, 3, newID()), http.StatusConflict, "revision_conflict")
	unchanged(4)
	assertPlanningError(t, h.request(h.sc, http.MethodPost, "/generation-batches/"+batch.ID+"/pages/page-9/apply",
		map[string]any{"baseRevision": 4, "idempotencyKey": newID()}), http.StatusNotFound, "not_found")
	// The retry with the current revision succeeds.
	if response := h.apply(batch, 0, 4, newID()); response.Code != http.StatusOK {
		t.Fatalf("apply returned HTTP %d: %s", response.Code, response.Body.String())
	}
	if document, _ := h.document(output); document.Revision != 5 || document.Elements[0].AssetID == nil || *document.Elements[0].AssetID != *batch.Pages[0].AssetID {
		t.Fatalf("apply did not save the image: %+v", document)
	}

	// A deleted output artifact is reported and never recreated.
	artifactService := artifacts.NewService(h.pool)
	deleted, _ := parseID(batch.Pages[1].OutputArtifactID)
	if err := artifactService.Delete(h.ctx, h.sc.owner, h.sc.project, deleted); err != nil {
		t.Fatal(err)
	}
	before := h.artifactCount()
	assertPlanningError(t, h.apply(batch, 1, 2, newID()), http.StatusConflict, "target_unavailable")
	if h.artifactCount() != before {
		t.Fatal("apply recreated a deleted artifact")
	}

	// Another account and another artifact of the same project see nothing.
	stranger := scope{testutil.Owner(t, h.pool), h.sc.project, h.sc.artifact}
	sibling := scope{h.sc.owner, h.sc.project, outputID}
	for _, sc := range []scope{stranger, sibling} {
		for _, call := range []struct {
			method, suffix string
			payload        any
		}{
			{http.MethodGet, "/generation-batches/" + batch.ID, nil},
			{http.MethodPost, "/generation-batches/" + batch.ID + "/controls", map[string]any{"action": "abandon", "pageId": nil, "idempotencyKey": newID()}},
			{http.MethodPost, "/generation-batches/" + batch.ID + "/pages/page-1/apply", map[string]any{"baseRevision": 5, "idempotencyKey": newID()}},
		} {
			assertPlanningError(t, h.request(sc, call.method, call.suffix, call.payload), http.StatusNotFound, "not_found")
		}
	}
	assertPlanningError(t, h.request(stranger, http.MethodGet, "/generation-batches", nil), http.StatusNotFound, "not_found")
	assertPlanningError(t, h.request(stranger, http.MethodPost, "/generation-batches", h.startPayload(h.approve(1), newID())), http.StatusNotFound, "not_found")

	// A page whose output artifact disappears before dispatch fails without a provider call.
	batch = h.start(2)
	gone, _ := parseID(batch.Pages[1].OutputArtifactID)
	if err := artifactService.Delete(h.ctx, h.sc.owner, h.sc.project, gone); err != nil {
		t.Fatal(err)
	}
	submits := h.adapter.submits()
	batch = h.advance(h.service, batch.ID)
	h.expect(batch, "needs_attention:succeeded,failed")
	if failed := batch.Pages[1]; failed.Error.Code != "target_unavailable" || failed.Error.Retryable || failed.Attempt != 0 || h.adapter.submits() != submits+1 {
		t.Fatalf("a deleted target reached the provider: %+v", failed)
	}
	assertPlanningError(t, h.apply(batch, 1, 2, newID()), http.StatusConflict, "page_not_ready")
	h.decode(h.control(batch.ID, "abandon", nil), http.StatusOK)

	// Deleting the source artifact stops a running batch for good.
	h.adapter.set(func() { h.adapter.hold = true })
	batch = h.advance(h.service, h.start(2).ID)
	h.expect(batch, "running:generating,pending")
	if err := artifactService.Delete(h.ctx, h.sc.owner, h.sc.project, h.sc.artifact); err != nil {
		t.Fatal(err)
	}
	h.adapter.set(func() { h.adapter.hold = false })
	submits, before = h.adapter.submits(), h.artifactCount()
	batchID, _ := parseID(batch.ID)
	if err := h.service.advanceBatch(h.ctx, h.sc, batchID); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("a batch survived its source artifact: %v", err)
	}
	h.service.advanceBatches(h.ctx)
	if h.adapter.submits() != submits || h.artifactCount() != before || h.count(`SELECT count(*) FROM generation_batches WHERE project_id=$1`, h.sc.project) != 0 {
		t.Fatal("work continued after the source artifact was deleted")
	}
}
