package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/editing"
	"infocraft.local/api/internal/platform/httpserver"
	"infocraft.local/api/internal/platform/identity"
	"infocraft.local/api/internal/testutil"
)

// Minimal valid 1x1 PNG bytes
var validPNG = []byte{
	0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d,
	0x49, 0x48, 0x44, 0x52, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
	0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0x63, 0x34, 0x00, 0x00, 0x00,
	0x0a, 0x49, 0x44, 0x41, 0x54, 0x78, 0x9c, 0x63, 0x00, 0x01, 0x00, 0x00,
	0x05, 0x00, 0x01, 0x0d, 0x0a, 0x2d, 0xb4, 0x00, 0x00, 0x00, 0x00, 0x49,
	0x45, 0x4e, 0x44, 0xae, 0x42, 0x60, 0x82,
}

// TestIntegrationWeek2CrossTrackAcceptance verifies the end-to-end multi-track flow:
// - Auth enforcement (401 unauthenticated)
// - Create project -> r1 + snapshot r1 in DB
// - Edit document & save -> r2 + snapshot r2 in DB
// - Multi-tab conflict -> stale baseRevision returns 409
// - Lock enforcement -> violation returns 422
// - Version history -> lists r3, r2, r1 descending
// - Snapshot restore -> r1 restored as r5 via Save service, r1..r4 preserved
// - Multi-account isolation -> Owner 2 gets 404 for project, document, versions, restore, and assets
func TestIntegrationWeek2CrossTrackAcceptance(t *testing.T) {
	t.Setenv("ASSET_STORAGE_DIR", t.TempDir())
	pool := testutil.Database(t)
	owner1 := testutil.Owner(t, pool)
	owner2 := testutil.Owner(t, pool)

	var currentOwner pgtype.UUID = owner1

	// Dynamic auth middleware for testing that injects currentOwner if set
	authMiddleware := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var empty pgtype.UUID
			if currentOwner == empty {
				// Simulate unauthenticated
				next.ServeHTTP(w, r)
				return
			}
			next.ServeHTTP(w, r.WithContext(identity.WithUserID(r.Context(), currentOwner)))
		})
	}

	handler := httpserver.New(pool, authMiddleware)
	server := httptest.NewServer(handler)
	defer server.Close()

	client := server.Client()
	ctx := context.Background()

	// 1. Unauthenticated request -> 401
	var emptyUUID pgtype.UUID
	currentOwner = emptyUUID
	unauthReq, _ := http.NewRequestWithContext(ctx, "GET", server.URL+"/api/v1/projects", nil)
	unauthRes, err := client.Do(unauthReq)
	if err != nil {
		t.Fatalf("unauth request failed: %v", err)
	}
	defer unauthRes.Body.Close()
	if unauthRes.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 unauthenticated, got %d", unauthRes.StatusCode)
	}

	// 2. Owner 1 creates project -> creates document r1 and snapshot r1
	currentOwner = owner1
	createPayload := []byte(`{"name":"Infographic Tuần 2 Acceptance"}`)
	createReq, _ := http.NewRequestWithContext(ctx, "POST", server.URL+"/api/v1/projects", bytes.NewReader(createPayload))
	createReq.Header.Set("Content-Type", "application/json")
	createRes, err := client.Do(createReq)
	if err != nil {
		t.Fatalf("create project failed: %v", err)
	}
	defer createRes.Body.Close()
	if createRes.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(createRes.Body)
		t.Fatalf("expected 201 created, got %d: %s", createRes.StatusCode, string(body))
	}

	var createdData struct {
		Project struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"project"`
		Document json.RawMessage `json:"document"`
	}
	if err := json.NewDecoder(createRes.Body).Decode(&createdData); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	projectID := createdData.Project.ID

	// Verify database state: revision=1, 1 snapshot
	var rev1, snapCount1 int
	err = pool.QueryRow(ctx, `SELECT d.revision, (SELECT count(*) FROM document_versions v WHERE v.document_id = d.id)
		FROM documents d WHERE project_id = $1`, projectID).Scan(&rev1, &snapCount1)
	if err != nil || rev1 != 1 || snapCount1 != 1 {
		t.Fatalf("db state after create: rev=%d snapshots=%d err=%v", rev1, snapCount1, err)
	}

	// 3. Edit document -> Save with baseRevision=1 -> creates r2 and snapshot r2
	initialDoc, err := editing.Parse(createdData.Document)
	if err != nil {
		t.Fatalf("parse created doc: %v", err)
	}

	// Add an element to document
	modifiedDoc := initialDoc
	modifiedDoc.Elements = append(modifiedDoc.Elements, map[string]any{
		"id":   "heading-01",
		"kind": "text",
		"role": "heading",
		"text": "Nội dung phiên bản 2 đã chỉnh sửa",
		"frame": map[string]any{
			"x":        float64(80),
			"y":        float64(60),
			"width":    float64(920),
			"height":   float64(100),
			"rotation": float64(0),
			"opacity":  float64(1),
		},
		"style": map[string]any{
			"fontSize":   float64(32),
			"fontWeight": "600",
			"color":      "#1A1A2E",
			"textAlign":  "center",
		},
		"locks": map[string]any{
			"position": false,
			"size":     false,
			"content":  false,
		},
	})

	saveBody, _ := json.Marshal(map[string]any{
		"baseRevision": 1,
		"spec":         modifiedDoc,
	})

	saveReq, _ := http.NewRequestWithContext(ctx, "PUT", fmt.Sprintf("%s/api/v1/projects/%s/document", server.URL, projectID), bytes.NewReader(saveBody))
	saveReq.Header.Set("Content-Type", "application/json")
	saveRes, err := client.Do(saveReq)
	if err != nil {
		t.Fatalf("save document failed: %v", err)
	}
	defer saveRes.Body.Close()
	if saveRes.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(saveRes.Body)
		t.Fatalf("expected 200 on save, got %d: %s", saveRes.StatusCode, string(body))
	}
	// Subsequent writes must use the committed spec revision returned by Save.
	if err := json.NewDecoder(saveRes.Body).Decode(&modifiedDoc); err != nil {
		t.Fatalf("decode saved revision 2: %v", err)
	}

	// Verify database state: revision=2, 2 snapshots
	var rev2, snapCount2 int
	err = pool.QueryRow(ctx, `SELECT d.revision, (SELECT count(*) FROM document_versions v WHERE v.document_id = d.id)
		FROM documents d WHERE project_id = $1`, projectID).Scan(&rev2, &snapCount2)
	if err != nil || rev2 != 2 || snapCount2 != 2 {
		t.Fatalf("db state after save: rev=%d snapshots=%d err=%v", rev2, snapCount2, err)
	}

	// 4. Multi-tab conflict: second tab attempts to save with stale baseRevision=1 -> 409
	staleBody, _ := json.Marshal(map[string]any{
		"baseRevision": 1, // Stale!
		"spec":         initialDoc,
	})

	conflictReq, _ := http.NewRequestWithContext(ctx, "PUT", fmt.Sprintf("%s/api/v1/projects/%s/document", server.URL, projectID), bytes.NewReader(staleBody))
	conflictReq.Header.Set("Content-Type", "application/json")
	conflictRes, err := client.Do(conflictReq)
	if err != nil {
		t.Fatalf("conflict save request: %v", err)
	}
	defer conflictRes.Body.Close()
	if conflictRes.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 conflict on stale baseRevision, got %d", conflictRes.StatusCode)
	}

	var conflictData struct {
		Error struct {
			Code            string `json:"code"`
			CurrentRevision int    `json:"currentRevision"`
		} `json:"error"`
	}
	if err := json.NewDecoder(conflictRes.Body).Decode(&conflictData); err != nil {
		t.Fatalf("decode conflict response: %v", err)
	}
	if conflictData.Error.Code != "revision_conflict" || conflictData.Error.CurrentRevision != 2 {
		t.Fatalf("unexpected conflict payload: %+v", conflictData)
	}

	// Verify revision not changed
	var revAfterConflict int
	_ = pool.QueryRow(ctx, "SELECT revision FROM documents WHERE project_id = $1", projectID).Scan(&revAfterConflict)
	if revAfterConflict != 2 {
		t.Fatalf("revision should remain 2 after conflict, got %d", revAfterConflict)
	}

	// 5. Lock enforcement: add locked element, then attempt to modify locked property -> 422
	docWithLock := modifiedDoc
	docWithLock.Elements = append(docWithLock.Elements, map[string]any{
		"id":   "locked-el-1",
		"kind": "text",
		"role": "heading",
		"text": "Phần tử bị khóa vị trí",
		"frame": map[string]any{
			"x":        float64(10),
			"y":        float64(10),
			"width":    float64(100),
			"height":   float64(50),
			"rotation": float64(0),
			"opacity":  float64(1),
		},
		"style": map[string]any{
			"fontSize":   float64(16),
			"fontWeight": "400",
			"color":      "#333333",
			"textAlign":  "left",
		},
		"locks": map[string]any{
			"position": true,
			"size":     false,
			"content":  false,
		},
	})

	lockSaveBody, _ := json.Marshal(map[string]any{
		"baseRevision": 2,
		"spec":         docWithLock,
	})

	lockReq, _ := http.NewRequestWithContext(ctx, "PUT", fmt.Sprintf("%s/api/v1/projects/%s/document", server.URL, projectID), bytes.NewReader(lockSaveBody))
	lockReq.Header.Set("Content-Type", "application/json")
	lockRes, err := client.Do(lockReq)
	if err != nil {
		t.Fatalf("lock save request failed: %v", err)
	}
	if lockRes.StatusCode != http.StatusOK {
		lockRes.Body.Close()
		t.Fatalf("expected 200 when adding locked element, got %d", lockRes.StatusCode)
	}
	if err := json.NewDecoder(lockRes.Body).Decode(&docWithLock); err != nil {
		lockRes.Body.Close()
		t.Fatalf("decode saved revision 3: %v", err)
	}
	lockRes.Body.Close()

	// Now try to modify locked position with baseRevision=3 -> should be rejected with 422
	violatingDoc := docWithLock
	violatingDoc.Elements[1]["frame"].(map[string]any)["x"] = float64(500) // Violated locked position!
	violatingBody, _ := json.Marshal(map[string]any{
		"baseRevision": 3,
		"spec":         violatingDoc,
	})

	violateReq, _ := http.NewRequestWithContext(ctx, "PUT", fmt.Sprintf("%s/api/v1/projects/%s/document", server.URL, projectID), bytes.NewReader(violatingBody))
	violateReq.Header.Set("Content-Type", "application/json")
	violateRes, err := client.Do(violateReq)
	if err != nil {
		t.Fatalf("lock violation request: %v", err)
	}
	defer violateRes.Body.Close()
	if violateRes.StatusCode != http.StatusUnprocessableEntity {
		body, _ := io.ReadAll(violateRes.Body)
		t.Fatalf("expected 422 on lock violation, got %d: %s", violateRes.StatusCode, string(body))
	}

	// 6. Version History List: GET /api/v1/projects/{id}/versions
	histReq, _ := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("%s/api/v1/projects/%s/versions?limit=10&offset=0", server.URL, projectID), nil)
	histRes, err := client.Do(histReq)
	if err != nil {
		t.Fatalf("get versions request: %v", err)
	}
	defer histRes.Body.Close()
	if histRes.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on get versions, got %d", histRes.StatusCode)
	}

	var histData struct {
		Items []struct {
			Revision int `json:"revision"`
		} `json:"items"`
	}
	if err := json.NewDecoder(histRes.Body).Decode(&histData); err != nil {
		t.Fatalf("decode history response: %v", err)
	}
	if len(histData.Items) != 3 {
		t.Fatalf("expected exactly 3 versions (r3, r2, r1), got %d", len(histData.Items))
	}
	// Verify descending order
	if histData.Items[0].Revision != 3 || histData.Items[1].Revision != 2 || histData.Items[2].Revision != 1 {
		t.Fatalf("expected descending order r3, r2, r1, got %v", histData.Items)
	}

	// Read-only snapshot preview: GET /api/v1/projects/{id}/versions/1
	prevReq, _ := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("%s/api/v1/projects/%s/versions/1", server.URL, projectID), nil)
	prevRes, err := client.Do(prevReq)
	if err != nil {
		t.Fatalf("get snapshot r1 request: %v", err)
	}
	defer prevRes.Body.Close()
	if prevRes.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on get snapshot r1, got %d", prevRes.StatusCode)
	}
	var previewDoc editing.Spec
	if err := json.NewDecoder(prevRes.Body).Decode(&previewDoc); err != nil {
		t.Fatalf("decode snapshot r1: %v", err)
	}
	if previewDoc.Revision != 1 {
		t.Fatalf("expected snapshot revision 1, got %d", previewDoc.Revision)
	}

	// 7. Restore snapshot r1 with baseRevision=4
	// First unlock locked element with baseRevision=3 so restore passes ValidateLocks
	unlockDoc := docWithLock
	unlockDoc.Elements[1]["locks"].(map[string]any)["position"] = false
	unlockDoc.Elements[1]["frame"].(map[string]any)["x"] = float64(10) // Keep original frame position
	unlockBody, _ := json.Marshal(map[string]any{
		"baseRevision": 3,
		"spec":         unlockDoc,
	})
	unlockReq, _ := http.NewRequestWithContext(ctx, "PUT", fmt.Sprintf("%s/api/v1/projects/%s/document", server.URL, projectID), bytes.NewReader(unlockBody))
	unlockReq.Header.Set("Content-Type", "application/json")
	unlockRes, err := client.Do(unlockReq)
	if err != nil {
		t.Fatalf("unlock request failed: %v", err)
	}
	unlockRes.Body.Close()
	if unlockRes.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on unlock, got %d", unlockRes.StatusCode)
	}

	// Current revision is now 4. Restore r1 with baseRevision=4 -> creates r5!
	restoreBody := []byte(`{"sourceRevision":1,"baseRevision":4}`)
	restoreReq, _ := http.NewRequestWithContext(ctx, "POST", fmt.Sprintf("%s/api/v1/projects/%s/restore", server.URL, projectID), bytes.NewReader(restoreBody))
	restoreReq.Header.Set("Content-Type", "application/json")
	restoreRes, err := client.Do(restoreReq)
	if err != nil {
		t.Fatalf("restore request: %v", err)
	}
	defer restoreRes.Body.Close()
	if restoreRes.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(restoreRes.Body)
		t.Fatalf("expected 200 on restore, got %d: %s", restoreRes.StatusCode, string(body))
	}

	// Verify database: revision=5, 5 snapshots, snapshot r1 still intact
	var revAfterRestore, totalSnaps int
	err = pool.QueryRow(ctx, `SELECT d.revision, (SELECT count(*) FROM document_versions v WHERE v.document_id = d.id)
		FROM documents d WHERE project_id = $1`, projectID).Scan(&revAfterRestore, &totalSnaps)
	if err != nil || revAfterRestore != 5 || totalSnaps != 5 {
		t.Fatalf("expected rev=5, snaps=5, got rev=%d snaps=%d err=%v", revAfterRestore, totalSnaps, err)
	}

	// 8. Asset persistence & Owner isolation
	// Upload an asset as Owner 1
	var bodyBuf bytes.Buffer
	mw := multipart.NewWriter(&bodyBuf)
	_ = mw.WriteField("projectId", projectID)
	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", `form-data; name="file"; filename="test.png"`)
	h.Set("Content-Type", "image/png")
	part, err := mw.CreatePart(h)
	if err != nil {
		t.Fatalf("create multipart part: %v", err)
	}
	_, _ = part.Write(validPNG)
	_ = mw.Close()

	uploadReq, _ := http.NewRequestWithContext(ctx, "POST", server.URL+"/api/v1/assets/upload", &bodyBuf)
	uploadReq.Header.Set("Content-Type", mw.FormDataContentType())
	uploadRes, err := client.Do(uploadReq)
	if err != nil {
		t.Fatalf("asset upload request: %v", err)
	}
	defer uploadRes.Body.Close()
	if uploadRes.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(uploadRes.Body)
		t.Fatalf("expected 201 on asset upload, got %d: %s", uploadRes.StatusCode, string(body))
	}

	var uploadData struct {
		AssetID string `json:"assetId"`
	}
	_ = json.NewDecoder(uploadRes.Body).Decode(&uploadData)
	assetID := uploadData.AssetID
	if assetID == "" {
		t.Fatalf("expected assetId in upload response")
	}

	// Owner 1 can get asset
	o1AssetReq, _ := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("%s/api/v1/assets/%s", server.URL, assetID), nil)
	o1AssetRes, err := client.Do(o1AssetReq)
	if err != nil {
		t.Fatalf("owner1 asset request: %v", err)
	}
	o1AssetRes.Body.Close()
	if o1AssetRes.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for owner1 asset access, got %d", o1AssetRes.StatusCode)
	}

	// 9. Multi-account isolation: Owner 2 cannot access Owner 1's project, document, versions, restore, or asset
	currentOwner = owner2

	// Project GET -> 404
	o2ProjReq, _ := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("%s/api/v1/projects/%s", server.URL, projectID), nil)
	o2ProjRes, _ := client.Do(o2ProjReq)
	o2ProjRes.Body.Close()
	if o2ProjRes.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for non-owner project access, got %d", o2ProjRes.StatusCode)
	}

	// Document GET -> 404
	o2DocReq, _ := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("%s/api/v1/projects/%s/document", server.URL, projectID), nil)
	o2DocRes, _ := client.Do(o2DocReq)
	o2DocRes.Body.Close()
	if o2DocRes.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for non-owner document access, got %d", o2DocRes.StatusCode)
	}

	// Document PUT -> 404
	o2DocPutReq, _ := http.NewRequestWithContext(ctx, "PUT", fmt.Sprintf("%s/api/v1/projects/%s/document", server.URL, projectID), bytes.NewReader(saveBody))
	o2DocPutReq.Header.Set("Content-Type", "application/json")
	o2DocPutRes, _ := client.Do(o2DocPutReq)
	o2DocPutRes.Body.Close()
	if o2DocPutRes.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for non-owner document PUT, got %d", o2DocPutRes.StatusCode)
	}

	// Versions GET -> 404
	o2VerReq, _ := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("%s/api/v1/projects/%s/versions", server.URL, projectID), nil)
	o2VerRes, _ := client.Do(o2VerReq)
	o2VerRes.Body.Close()
	if o2VerRes.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for non-owner versions access, got %d", o2VerRes.StatusCode)
	}

	// Versions revision GET -> 404
	o2VerRevReq, _ := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("%s/api/v1/projects/%s/versions/1", server.URL, projectID), nil)
	o2VerRevRes, _ := client.Do(o2VerRevReq)
	o2VerRevRes.Body.Close()
	if o2VerRevRes.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for non-owner version revision access, got %d", o2VerRevRes.StatusCode)
	}

	// Restore POST -> 404
	o2RestoreReq, _ := http.NewRequestWithContext(ctx, "POST", fmt.Sprintf("%s/api/v1/projects/%s/restore", server.URL, projectID), bytes.NewReader(restoreBody))
	o2RestoreReq.Header.Set("Content-Type", "application/json")
	o2RestoreRes, _ := client.Do(o2RestoreReq)
	o2RestoreRes.Body.Close()
	if o2RestoreRes.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for non-owner restore, got %d", o2RestoreRes.StatusCode)
	}

	// Asset GET -> 404
	o2AssetReq, _ := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("%s/api/v1/assets/%s", server.URL, assetID), nil)
	o2AssetRes, _ := client.Do(o2AssetReq)
	o2AssetRes.Body.Close()
	if o2AssetRes.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for non-owner asset access, got %d", o2AssetRes.StatusCode)
	}
}
