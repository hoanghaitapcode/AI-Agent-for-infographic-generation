package editing_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/editing"
	"infocraft.local/api/internal/platform/httpserver"
	"infocraft.local/api/internal/platform/identity"
	"infocraft.local/api/internal/projects"
	"infocraft.local/api/internal/testutil"
)

func marshal(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestDocumentSaveIntegration(t *testing.T) {
	pool := testutil.Database(t)
	owner, other := testutil.Owner(t, pool), testutil.Owner(t, pool)
	ctx := context.Background()
	created, err := projects.NewService(pool).Create(ctx, owner, "Document integration")
	if err != nil {
		t.Fatal(err)
	}
	initial, err := editing.Parse(created.Document)
	if err != nil {
		t.Fatalf("project created invalid spec: %v", err)
	}
	raw, err := os.ReadFile("../../../docs/contracts/fixtures/document-example.json")
	if err != nil {
		t.Fatal(err)
	}
	draft, err := editing.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	draft.DocumentID = initial.DocumentID
	router := httpserver.New(pool, nil)
	path := "/api/v1/projects/" + testutil.ID(created.Project.ID) + "/document"
	request := func(user pgtype.UUID, method string, body []byte) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(string(body)))
		req = req.WithContext(identity.WithUserID(req.Context(), user))
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		return response
	}
	put := func(user pgtype.UUID, spec editing.Spec, status int) *httptest.ResponseRecorder {
		t.Helper()
		response := request(user, "PUT", marshal(t, map[string]any{"baseRevision": spec.Revision, "spec": spec}))
		if response.Code != status {
			t.Fatalf("PUT status=%d want=%d body=%s", response.Code, status, response.Body.String())
		}
		return response
	}
	put(other, draft, 404)
	put(pgtype.UUID{}, draft, 401)
	response := put(owner, draft, 200)
	saved, err := editing.Parse(response.Body.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if saved.Revision != 2 {
		t.Fatalf("revision=%d", saved.Revision)
	}
	var snapshots int
	var snapshotMatches bool
	if err := pool.QueryRow(ctx, `SELECT count(*),bool_and(v.spec=d.spec) FILTER (WHERE v.revision=d.revision)
		FROM document_versions v JOIN documents d ON d.id=v.document_id WHERE d.id=$1`, saved.DocumentID).Scan(&snapshots, &snapshotMatches); err != nil || snapshots != 2 || !snapshotMatches {
		t.Fatalf("snapshots=%d match=%v err=%v", snapshots, snapshotMatches, err)
	}
	var updated time.Time
	if err := pool.QueryRow(ctx, "SELECT updated_at FROM projects WHERE id=$1", created.Project.ID).Scan(&updated); err != nil {
		t.Fatal(err)
	}
	if !updated.After(created.Project.UpdatedAt) {
		t.Fatal("save did not touch project")
	}
	// Two callers loaded r2; both are released together and only one may commit r3.
	start := make(chan struct{})
	responses := make(chan *httptest.ResponseRecorder, 2)
	for _, title := range []string{"Tab A", "Tab B"} {
		candidate, err := editing.Parse(response.Body.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		candidate.Elements[0]["text"] = title
		body := marshal(t, map[string]any{"baseRevision": 2, "spec": candidate})
		go func() { <-start; responses <- request(owner, "PUT", body) }()
	}
	close(start)
	counts := map[int]int{}
	for range 2 {
		r := <-responses
		counts[r.Code]++
		if r.Code == 409 {
			var conflict struct {
				Error struct {
					Code            string `json:"code"`
					CurrentRevision int    `json:"currentRevision"`
				} `json:"error"`
			}
			if err := json.Unmarshal(r.Body.Bytes(), &conflict); err != nil || conflict.Error.Code != "revision_conflict" || conflict.Error.CurrentRevision != 3 {
				t.Fatalf("bad conflict response: %s", r.Body.String())
			}
		}
	}
	if counts[200] != 1 || counts[409] != 1 {
		t.Fatalf("concurrent results: %v", counts)
	}
	currentResponse := request(owner, "GET", nil)
	if currentResponse.Code != 200 {
		t.Fatal(currentResponse.Body.String())
	}
	current, err := editing.Parse(currentResponse.Body.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if current.Revision != 3 {
		t.Fatalf("current revision=%d", current.Revision)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*),bool_and(v.spec=d.spec) FILTER (WHERE v.revision=d.revision)
		FROM document_versions v JOIN documents d ON d.id=v.document_id WHERE d.id=$1`, current.DocumentID).Scan(&snapshots, &snapshotMatches); err != nil || snapshots != 3 || !snapshotMatches {
		t.Fatalf("snapshots=%d match=%v err=%v", snapshots, snapshotMatches, err)
	}
	var old []byte
	if err := pool.QueryRow(ctx, "SELECT spec FROM document_versions WHERE document_id=$1 AND revision=2", current.DocumentID).Scan(&old); err != nil {
		t.Fatal(err)
	}
	previous, err := editing.Parse(old)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(previous, saved) {
		t.Fatal("r2 snapshot was changed")
	}
	// Invalid IDs, schema, locks and assets never create a revision.
	for _, test := range []struct {
		name string
		edit func(*editing.Spec)
	}{
		{"wrong document", func(s *editing.Spec) { s.DocumentID = other }},
		{"duplicate element", func(s *editing.Spec) { s.Elements[1]["id"] = s.Elements[0]["id"] }},
		{"locked content", func(s *editing.Spec) { s.Elements[1]["style"].(map[string]any)["fill"] = "#000000" }},
		{"missing asset", func(s *editing.Spec) { s.Elements[2]["assetId"] = testutil.ID(other) }},
	} {
		t.Run(test.name, func(t *testing.T) {
			candidate, err := editing.Parse(currentResponse.Body.Bytes())
			if err != nil {
				t.Fatal(err)
			}
			test.edit(&candidate)
			put(owner, candidate, 422)
		})
	}
	foreign, err := projects.NewService(pool).Create(ctx, other, "Foreign assets")
	if err != nil {
		t.Fatal(err)
	}
	var foreignAsset pgtype.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO assets (project_id,storage_path,mime_type,size_bytes,content_hash,source)
		VALUES ($1,gen_random_uuid()::text,'image/png',1,repeat('b',64),'upload') RETURNING id`, foreign.Project.ID).Scan(&foreignAsset); err != nil {
		t.Fatal(err)
	}
	assetDraft, err := editing.Parse(currentResponse.Body.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	assetDraft.Elements[2]["assetId"] = testutil.ID(foreignAsset)
	put(owner, assetDraft, 422)
	// Cause a real INSERT failure after document UPDATE by reserving the next
	// snapshot key in this test's document, then verify full transaction rollback.
	var beforeTouch time.Time
	if err := pool.QueryRow(ctx, "SELECT updated_at FROM projects WHERE id=$1", created.Project.ID).Scan(&beforeTouch); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "INSERT INTO document_versions(document_id,revision,spec) VALUES($1,4,$2)", current.DocumentID, marshal(t, current)); err != nil {
		t.Fatal(err)
	}
	put(owner, current, 500)
	var afterRaw []byte
	var afterTouch time.Time
	if err := pool.QueryRow(ctx, "SELECT d.spec,p.updated_at FROM documents d JOIN projects p ON p.id=d.project_id WHERE d.id=$1", current.DocumentID).Scan(&afterRaw, &afterTouch); err != nil {
		t.Fatal(err)
	}
	after, err := editing.Parse(afterRaw)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(after, current) || !afterTouch.Equal(beforeTouch) {
		t.Fatal("snapshot failure left partial updates")
	}
	if _, err := pool.Exec(ctx, "DELETE FROM document_versions WHERE document_id=$1 AND revision=4", current.DocumentID); err != nil {
		t.Fatal(err)
	}
	// A valid asset owned by this project can be persisted and read after creating
	// a fresh handler (no in-memory document state).
	var ownedAsset pgtype.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO assets (project_id,storage_path,mime_type,size_bytes,content_hash,source)
		VALUES ($1,gen_random_uuid()::text,'image/png',1,repeat('c',64),'upload') RETURNING id`, created.Project.ID).Scan(&ownedAsset); err != nil {
		t.Fatal(err)
	}
	assetDraft.Elements[2]["assetId"] = testutil.ID(ownedAsset)
	secondImage := make(map[string]any)
	for key, value := range assetDraft.Elements[2] {
		secondImage[key] = value
	}
	secondImage["id"] = "same-asset-second-image"
	assetDraft.Elements = append(assetDraft.Elements, secondImage)
	final := put(owner, assetDraft, 200)
	router = httpserver.New(pool, nil)
	reloaded := request(owner, "GET", nil)
	var finalValue, reloadValue any
	if err := json.Unmarshal(final.Body.Bytes(), &finalValue); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(reloaded.Body.Bytes(), &reloadValue); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(finalValue, reloadValue) {
		t.Fatal("fresh handler did not reload persisted document")
	}
	if request(other, "GET", nil).Code != http.StatusNotFound {
		t.Fatal("GET exposed foreign document")
	}
}
