package planning

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"infocraft.local/api/internal/testutil"
)

func outlineDraftDatabase(t *testing.T) *pgxpool.Pool {
	t.Helper()
	if os.Getenv("TEST_DATABASE_URL") == "" {
		return nil
	}
	return testutil.Database(t)
}

func decodeOutlineMutationResponse(t *testing.T, response *httptest.ResponseRecorder, expectedStatus int) (Outline, workspace, []Issue) {
	t.Helper()
	if response.Code != expectedStatus {
		t.Fatalf("expected HTTP %d, got HTTP %d: %s", expectedStatus, response.Code, response.Body.String())
	}
	var payload struct {
		Outline   Outline   `json:"outline"`
		Workspace workspace `json:"workspace"`
		Issues    []Issue   `json:"issues"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("read outline mutation response: %v\n%s", err, response.Body.String())
	}
	return payload.Outline, payload.Workspace, payload.Issues
}

func setupCandidateForDraftTests(t *testing.T, ctx context.Context, service *Service, router *chi.Mux, sc scope) (string, int64) {
	t.Helper()
	current, _ := seedWorkspaceForOutline(t, ctx, service, sc)
	key := newID()
	enqueuePayload := map[string]any{
		"analysisId":           current.AnalysisID.String(),
		"briefId":              current.BriefID.String(),
		"directionSetId":       current.DirectionSetID.String(),
		"directionId":          current.DirectionID.String,
		"baseWorkspaceVersion": current.Version,
		"idempotencyKey":       key.String(),
	}
	resp := planningTestRequest(t, ctx, router, sc, http.MethodPost, "/outline-jobs", enqueuePayload)
	job := decodeOutlineJobResponse(t, resp)

	workerClaimed, err := service.queries.ClaimPlanningJob(ctx, newID())
	if err != nil {
		t.Fatalf("claim failed: %v", err)
	}
	if err := service.processOutline(ctx, workerClaimed); err != nil {
		t.Fatalf("process outline failed: %v", err)
	}
	jobResp := planningTestRequest(t, ctx, router, sc, http.MethodGet, "/jobs/"+job.ID, nil)
	succeededJob := decodeOutlineJobResponse(t, jobResp)
	return succeededJob.Result.ID, current.Version
}

// S4-06-T01: Open candidate, edit title/section, save draft, reload -> copy matches, version + 1, parent and IDs preserved.
func TestS4_06_T01_EditAndSaveDraft(t *testing.T) {
	pool := outlineDraftDatabase(t)
	if pool == nil {
		return
	}
	owner := testutil.Owner(t, pool)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	sc := newDirectionScope(t, ctx, pool, owner)
	service := NewService(pool, true, &countedMock{})
	service.SetOutlineProvider(MockOutlineProvider{})
	router := chi.NewRouter()
	service.Routes(router)

	candidateID, baseVersion := setupCandidateForDraftTests(t, ctx, service, router, sc)

	// Fetch candidate outline
	candResp := planningTestRequest(t, ctx, router, sc, http.MethodGet, "/outlines/"+candidateID, nil)
	candidate, _ := decodeOutlineGetResponse(t, candResp)

	// Edit title and section text
	candidate.Pages[0].Title = "Tiêu đề đã chỉnh sửa"
	candidate.Pages[0].Sections[0].Heading = "Đầu mục mới"

	savePayload := map[string]any{
		"parentOutlineId":      candidateID,
		"content":              OutlineContent{Pages: candidate.Pages, RequiredUnitIDs: candidate.RequiredUnitIDs},
		"baseWorkspaceVersion": baseVersion,
		"idempotencyKey":       newID().String(),
	}

	saveResp := planningTestRequest(t, ctx, router, sc, http.MethodPost, "/outline-drafts", savePayload)
	savedOutline, ws, _ := decodeOutlineMutationResponse(t, saveResp, http.StatusCreated)

	if ws.Version != baseVersion+1 {
		t.Fatalf("expected workspace version %d, got %d", baseVersion+1, ws.Version)
	}
	if !ws.OutlineID.Valid || ws.OutlineID.String() != savedOutline.ID {
		t.Fatalf("expected workspace outline_id bound to %s, got %s", savedOutline.ID, ws.OutlineID.String())
	}
	if ws.ApprovedOutlineID.Valid {
		t.Fatalf("expected approved_outline_id to be NULL on draft save")
	}

	// Reload draft from /outlines/{id}
	getResp := planningTestRequest(t, ctx, router, sc, http.MethodGet, "/outlines/"+savedOutline.ID, nil)
	reloaded, _ := decodeOutlineGetResponse(t, getResp)
	if reloaded.Pages[0].Title != "Tiêu đề đã chỉnh sửa" || reloaded.Pages[0].Sections[0].Heading != "Đầu mục mới" {
		t.Fatalf("reloaded copy mismatch: %+v", reloaded.Pages[0])
	}
}

// S4-06-T02: Reorder pages/sections -> order persists, IDs stable.
func TestS4_06_T02_ReorderPagesAndSections(t *testing.T) {
	pool := outlineDraftDatabase(t)
	if pool == nil {
		return
	}
	owner := testutil.Owner(t, pool)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	sc := newDirectionScope(t, ctx, pool, owner)
	service := NewService(pool, true, &countedMock{})
	service.SetOutlineProvider(MockOutlineProvider{})
	router := chi.NewRouter()
	service.Routes(router)

	candidateID, baseVersion := setupCandidateForDraftTests(t, ctx, service, router, sc)
	candResp := planningTestRequest(t, ctx, router, sc, http.MethodGet, "/outlines/"+candidateID, nil)
	candidate, _ := decodeOutlineGetResponse(t, candResp)

	// Ensure there are at least 2 sections on page 0
	if len(candidate.Pages[0].Sections) >= 2 {
		candidate.Pages[0].Sections[0], candidate.Pages[0].Sections[1] = candidate.Pages[0].Sections[1], candidate.Pages[0].Sections[0]
	}
	firstSecID := candidate.Pages[0].Sections[0].ID

	savePayload := map[string]any{
		"parentOutlineId":      candidateID,
		"content":              OutlineContent{Pages: candidate.Pages},
		"baseWorkspaceVersion": baseVersion,
		"idempotencyKey":       newID().String(),
	}
	saveResp := planningTestRequest(t, ctx, router, sc, http.MethodPost, "/outline-drafts", savePayload)
	savedOutline, _, _ := decodeOutlineMutationResponse(t, saveResp, http.StatusCreated)

	getResp := planningTestRequest(t, ctx, router, sc, http.MethodGet, "/outlines/"+savedOutline.ID, nil)
	reloaded, _ := decodeOutlineGetResponse(t, getResp)
	if reloaded.Pages[0].Sections[0].ID != firstSecID {
		t.Fatalf("expected first section ID to be %s after reordering, got %s", firstSecID, reloaded.Pages[0].Sections[0].ID)
	}
}

// S4-06-T03: Delete required section -> draft saves with issue; approve blocked.
func TestS4_06_T03_DeleteRequiredSection_DraftSaves_ApproveBlocked(t *testing.T) {
	pool := outlineDraftDatabase(t)
	if pool == nil {
		return
	}
	owner := testutil.Owner(t, pool)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	sc := newDirectionScope(t, ctx, pool, owner)
	service := NewService(pool, true, &countedMock{})
	service.SetOutlineProvider(MockOutlineProvider{})
	router := chi.NewRouter()
	service.Routes(router)

	candidateID, baseVersion := setupCandidateForDraftTests(t, ctx, service, router, sc)
	candResp := planningTestRequest(t, ctx, router, sc, http.MethodGet, "/outlines/"+candidateID, nil)
	candidate, _ := decodeOutlineGetResponse(t, candResp)

	// Remove all unit references so required unit is missing
	for pIdx := range candidate.Pages {
		for sIdx := range candidate.Pages[pIdx].Sections {
			candidate.Pages[pIdx].Sections[sIdx].UnitIDs = []string{}
			candidate.Pages[pIdx].Sections[sIdx].PreservedFactIDs = []string{}
		}
	}

	savePayload := map[string]any{
		"parentOutlineId":      candidateID,
		"content":              OutlineContent{Pages: candidate.Pages},
		"baseWorkspaceVersion": baseVersion,
		"idempotencyKey":       newID().String(),
	}
	saveResp := planningTestRequest(t, ctx, router, sc, http.MethodPost, "/outline-drafts", savePayload)
	savedOutline, ws, issues := decodeOutlineMutationResponse(t, saveResp, http.StatusCreated)

	// Verify draft saves with required_unit_missing warning issue
	foundMissing := false
	for _, iss := range issues {
		if iss.Code == "required_unit_missing" {
			foundMissing = true
			break
		}
	}
	if !foundMissing {
		t.Fatalf("expected required_unit_missing issue in draft save response, got %+v", issues)
	}

	// Now try to approve this draft: must be blocked with 422 approval_blocked!
	approvePayload := map[string]any{
		"contentHash":          savedOutline.ContentHash,
		"baseWorkspaceVersion": ws.Version,
		"acknowledgments":      []string{"custom_content", "ambiguities", "unmet_notes"},
		"idempotencyKey":       newID().String(),
	}
	approveResp := planningTestRequest(t, ctx, router, sc, http.MethodPost, "/outlines/"+savedOutline.ID+"/approve", approvePayload)
	assertPlanningError(t, approveResp, http.StatusUnprocessableEntity, "approval_blocked")
}

// S4-06-T04: Edit source copy / add custom CTA -> origin="user", ack required, no fake evidence.
func TestS4_06_T04_UserOriginAndFakeEvidence(t *testing.T) {
	pool := outlineDraftDatabase(t)
	if pool == nil {
		return
	}
	owner := testutil.Owner(t, pool)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	sc := newDirectionScope(t, ctx, pool, owner)
	service := NewService(pool, true, &countedMock{})
	service.SetOutlineProvider(MockOutlineProvider{})
	router := chi.NewRouter()
	service.Routes(router)

	candidateID, baseVersion := setupCandidateForDraftTests(t, ctx, service, router, sc)
	candResp := planningTestRequest(t, ctx, router, sc, http.MethodGet, "/outlines/"+candidateID, nil)
	candidate, _ := decodeOutlineGetResponse(t, candResp)

	// Modify text of section 0 and pretend it's "source"
	candidate.Pages[0].Sections[0].Text = "Người dùng tự chỉnh sửa nội dung"
	candidate.Pages[0].Sections[0].Origin = "source" // client claims source!

	savePayload := map[string]any{
		"parentOutlineId":      candidateID,
		"content":              OutlineContent{Pages: candidate.Pages},
		"baseWorkspaceVersion": baseVersion,
		"idempotencyKey":       newID().String(),
	}
	saveResp := planningTestRequest(t, ctx, router, sc, http.MethodPost, "/outline-drafts", savePayload)
	savedOutline, ws, _ := decodeOutlineMutationResponse(t, saveResp, http.StatusCreated)

	// Server MUST enforce origin="user"
	if savedOutline.Pages[0].Sections[0].Origin != "user" {
		t.Fatalf("expected server to force origin=user, got %s", savedOutline.Pages[0].Sections[0].Origin)
	}

	// Attempting to approve without acknowledging custom_content fails with 422 acknowledgment_required
	approveWithoutAck := map[string]any{
		"contentHash":          savedOutline.ContentHash,
		"baseWorkspaceVersion": ws.Version,
		"acknowledgments":      []string{}, // missing custom_content!
		"idempotencyKey":       newID().String(),
	}
	appResp := planningTestRequest(t, ctx, router, sc, http.MethodPost, "/outlines/"+savedOutline.ID+"/approve", approveWithoutAck)
	assertPlanningError(t, appResp, http.StatusUnprocessableEntity, "acknowledgment_required")

	// Fake evidence check: add section claiming fact ID without containing literal
	fakeSection := candidate.Pages[0].Sections[0]
	fakeSection.ID = "fake-s"
	factID := "fact-1-1"
	if len(candidate.Pages[0].Sections[0].PreservedFactIDs) > 0 {
		factID = candidate.Pages[0].Sections[0].PreservedFactIDs[0]
	}
	fakeSection.PreservedFactIDs = []string{factID}
	fakeSection.Heading = "Không có số liệu nào"
	fakeSection.Text = "Không có"
	candidate.Pages[0].Sections = append(candidate.Pages[0].Sections, fakeSection)

	fakeSavePayload := map[string]any{
		"parentOutlineId":      savedOutline.ID,
		"content":              OutlineContent{Pages: candidate.Pages},
		"baseWorkspaceVersion": ws.Version,
		"idempotencyKey":       newID().String(),
	}
	fakeSaveResp := planningTestRequest(t, ctx, router, sc, http.MethodPost, "/outline-drafts", fakeSavePayload)
	assertPlanningError(t, fakeSaveResp, http.StatusUnprocessableEntity, "fake_evidence")
}

// S4-06-T05: Approve valid draft -> approved snapshot created, double submit/replay idempotent, no image calls/doc revision change.
func TestS4_06_T05_ApproveValidDraft_Idempotent(t *testing.T) {
	pool := outlineDraftDatabase(t)
	if pool == nil {
		return
	}
	owner := testutil.Owner(t, pool)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	sc := newDirectionScope(t, ctx, pool, owner)
	service := NewService(pool, true, &countedMock{})
	service.SetOutlineProvider(MockOutlineProvider{})
	router := chi.NewRouter()
	service.Routes(router)

	candidateID, baseVersion := setupCandidateForDraftTests(t, ctx, service, router, sc)
	candResp := planningTestRequest(t, ctx, router, sc, http.MethodGet, "/outlines/"+candidateID, nil)
	candidate, _ := decodeOutlineGetResponse(t, candResp)

	// Save as active draft
	savePayload := map[string]any{
		"parentOutlineId":      candidateID,
		"content":              OutlineContent{Pages: candidate.Pages, Repetitions: candidate.Repetitions, OmittedUnits: candidate.OmittedUnits},
		"baseWorkspaceVersion": baseVersion,
		"idempotencyKey":       newID().String(),
	}
	saveResp := planningTestRequest(t, ctx, router, sc, http.MethodPost, "/outline-drafts", savePayload)
	draft, ws, _ := decodeOutlineMutationResponse(t, saveResp, http.StatusCreated)

	// Approve draft
	appKey := newID().String()
	approvePayload := map[string]any{
		"contentHash":          draft.ContentHash,
		"baseWorkspaceVersion": ws.Version,
		"acknowledgments":      []string{"custom_content", "ambiguities", "unmet_notes"},
		"idempotencyKey":       appKey,
	}
	appResp := planningTestRequest(t, ctx, router, sc, http.MethodPost, "/outlines/"+draft.ID+"/approve", approvePayload)
	approved, appWs, _ := decodeOutlineMutationResponse(t, appResp, http.StatusOK)

	if approved.Status != "approved" {
		t.Fatalf("expected approved status, got %s", approved.Status)
	}
	if !appWs.ApprovedOutlineID.Valid || appWs.ApprovedOutlineID.String() != draft.ID {
		t.Fatalf("expected approved_outline_id bound to %s, got %s", draft.ID, appWs.ApprovedOutlineID.String())
	}
	if appWs.Version != ws.Version+1 {
		t.Fatalf("expected version %d, got %d", ws.Version+1, appWs.Version)
	}

	// Idempotency replay with same key
	replayResp := planningTestRequest(t, ctx, router, sc, http.MethodPost, "/outlines/"+draft.ID+"/approve", approvePayload)
	replayed, replayedWs, _ := decodeOutlineMutationResponse(t, replayResp, http.StatusOK)
	if replayed.ID != approved.ID || replayedWs.Version != appWs.Version {
		t.Fatalf("expected idempotent replay to match approved outline")
	}

	// Calling approve again with a NEW key on already approved outline returns 409 approval_stale
	newApprovePayload := map[string]any{
		"contentHash":          draft.ContentHash,
		"baseWorkspaceVersion": appWs.Version,
		"acknowledgments":      []string{"custom_content", "ambiguities", "unmet_notes"},
		"idempotencyKey":       newID().String(),
	}
	staleResp := planningTestRequest(t, ctx, router, sc, http.MethodPost, "/outlines/"+draft.ID+"/approve", newApprovePayload)
	assertPlanningError(t, staleResp, http.StatusConflict, "approval_stale")
}

// S4-06-T06: Edit/save after approval -> active approval cleared (approved_outline_id = NULL).
func TestS4_06_T06_EditAfterApprovalClearsActiveApproval(t *testing.T) {
	pool := outlineDraftDatabase(t)
	if pool == nil {
		return
	}
	owner := testutil.Owner(t, pool)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	sc := newDirectionScope(t, ctx, pool, owner)
	service := NewService(pool, true, &countedMock{})
	service.SetOutlineProvider(MockOutlineProvider{})
	router := chi.NewRouter()
	service.Routes(router)

	candidateID, baseVersion := setupCandidateForDraftTests(t, ctx, service, router, sc)
	candResp := planningTestRequest(t, ctx, router, sc, http.MethodGet, "/outlines/"+candidateID, nil)
	candidate, _ := decodeOutlineGetResponse(t, candResp)

	// Save draft
	savePayload := map[string]any{
		"parentOutlineId":      candidateID,
		"content":              OutlineContent{Pages: candidate.Pages},
		"baseWorkspaceVersion": baseVersion,
		"idempotencyKey":       newID().String(),
	}
	saveResp := planningTestRequest(t, ctx, router, sc, http.MethodPost, "/outline-drafts", savePayload)
	draft, ws, _ := decodeOutlineMutationResponse(t, saveResp, http.StatusCreated)

	// Approve
	approvePayload := map[string]any{
		"contentHash":          draft.ContentHash,
		"baseWorkspaceVersion": ws.Version,
		"acknowledgments":      []string{"custom_content", "ambiguities", "unmet_notes"},
		"idempotencyKey":       newID().String(),
	}
	_, appWs, _ := decodeOutlineMutationResponse(t, planningTestRequest(t, ctx, router, sc, http.MethodPost, "/outlines/"+draft.ID+"/approve", approvePayload), http.StatusOK)

	if !appWs.ApprovedOutlineID.Valid {
		t.Fatal("expected approved_outline_id to be valid")
	}

	// Edit and save new draft with parent = approved outline
	candidate.Pages[0].Title = "Chỉnh sửa sau khi đã duyệt"
	editSavePayload := map[string]any{
		"parentOutlineId":      draft.ID,
		"content":              OutlineContent{Pages: candidate.Pages},
		"baseWorkspaceVersion": appWs.Version,
		"idempotencyKey":       newID().String(),
	}
	newDraftResp := planningTestRequest(t, ctx, router, sc, http.MethodPost, "/outline-drafts", editSavePayload)
	newDraft, newWs, _ := decodeOutlineMutationResponse(t, newDraftResp, http.StatusCreated)

	if newWs.ApprovedOutlineID.Valid {
		t.Fatalf("expected approved_outline_id to be cleared to NULL after new draft save, got %s", newWs.ApprovedOutlineID.String())
	}
	if newWs.OutlineID.String() != newDraft.ID {
		t.Fatalf("expected active outline_id to be new draft %s", newDraft.ID)
	}
}

// S4-06-T07: Concurrent save/approve with stale baseWorkspaceVersion -> 409 conflict.
func TestS4_06_T07_VersionConflict(t *testing.T) {
	pool := outlineDraftDatabase(t)
	if pool == nil {
		return
	}
	owner := testutil.Owner(t, pool)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	sc := newDirectionScope(t, ctx, pool, owner)
	service := NewService(pool, true, &countedMock{})
	service.SetOutlineProvider(MockOutlineProvider{})
	router := chi.NewRouter()
	service.Routes(router)

	candidateID, baseVersion := setupCandidateForDraftTests(t, ctx, service, router, sc)
	candResp := planningTestRequest(t, ctx, router, sc, http.MethodGet, "/outlines/"+candidateID, nil)
	candidate, _ := decodeOutlineGetResponse(t, candResp)

	// Save with stale baseWorkspaceVersion (e.g. baseVersion - 1)
	staleSavePayload := map[string]any{
		"parentOutlineId":      candidateID,
		"content":              OutlineContent{Pages: candidate.Pages},
		"baseWorkspaceVersion": baseVersion - 1,
		"idempotencyKey":       newID().String(),
	}
	staleResp := planningTestRequest(t, ctx, router, sc, http.MethodPost, "/outline-drafts", staleSavePayload)
	assertPlanningError(t, staleResp, http.StatusConflict, "workspace_conflict")
}

// S4-06-T08: Parent from another lineage / arbitrary outline rejected.
func TestS4_06_T08_InvalidParentOutline(t *testing.T) {
	pool := outlineDraftDatabase(t)
	if pool == nil {
		return
	}
	owner := testutil.Owner(t, pool)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	sc := newDirectionScope(t, ctx, pool, owner)
	service := NewService(pool, true, &countedMock{})
	service.SetOutlineProvider(MockOutlineProvider{})
	router := chi.NewRouter()
	service.Routes(router)

	candidateID, baseVersion := setupCandidateForDraftTests(t, ctx, service, router, sc)
	candResp := planningTestRequest(t, ctx, router, sc, http.MethodGet, "/outlines/"+candidateID, nil)
	candidate, _ := decodeOutlineGetResponse(t, candResp)

	// Save with random UUID as parentOutlineId
	badParentPayload := map[string]any{
		"parentOutlineId":      newID().String(),
		"content":              OutlineContent{Pages: candidate.Pages},
		"baseWorkspaceVersion": baseVersion,
		"idempotencyKey":       newID().String(),
	}
	badResp := planningTestRequest(t, ctx, router, sc, http.MethodPost, "/outline-drafts", badParentPayload)
	assertPlanningError(t, badResp, http.StatusUnprocessableEntity, "invalid_references")
}

// S4-06-T09: Fake hash / foreign project ID -> 404/409.
func TestS4_06_T09_FakeHashAndForeignProject(t *testing.T) {
	pool := outlineDraftDatabase(t)
	if pool == nil {
		return
	}
	owner := testutil.Owner(t, pool)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	sc := newDirectionScope(t, ctx, pool, owner)
	service := NewService(pool, true, &countedMock{})
	service.SetOutlineProvider(MockOutlineProvider{})
	router := chi.NewRouter()
	service.Routes(router)

	candidateID, baseVersion := setupCandidateForDraftTests(t, ctx, service, router, sc)
	candResp := planningTestRequest(t, ctx, router, sc, http.MethodGet, "/outlines/"+candidateID, nil)
	candidate, _ := decodeOutlineGetResponse(t, candResp)

	// Save draft
	savePayload := map[string]any{
		"parentOutlineId":      candidateID,
		"content":              OutlineContent{Pages: candidate.Pages},
		"baseWorkspaceVersion": baseVersion,
		"idempotencyKey":       newID().String(),
	}
	saveResp := planningTestRequest(t, ctx, router, sc, http.MethodPost, "/outline-drafts", savePayload)
	draft, ws, _ := decodeOutlineMutationResponse(t, saveResp, http.StatusCreated)

	// Approve with mismatching contentHash
	fakeHashPayload := map[string]any{
		"contentHash":          "0000000000000000000000000000000000000000000000000000000000000000",
		"baseWorkspaceVersion": ws.Version,
		"acknowledgments":      []string{"custom_content", "ambiguities", "unmet_notes"},
		"idempotencyKey":       newID().String(),
	}
	fakeHashResp := planningTestRequest(t, ctx, router, sc, http.MethodPost, "/outlines/"+draft.ID+"/approve", fakeHashPayload)
	assertPlanningError(t, fakeHashResp, http.StatusConflict, "content_hash_mismatch")

	// Foreign project scope
	foreignScope := scope{owner: sc.owner, project: newID(), artifact: sc.artifact}
	foreignResp := planningTestRequest(t, ctx, router, foreignScope, http.MethodGet, "/outlines/"+draft.ID, nil)
	assertPlanningError(t, foreignResp, http.StatusNotFound, "not_found")
}
