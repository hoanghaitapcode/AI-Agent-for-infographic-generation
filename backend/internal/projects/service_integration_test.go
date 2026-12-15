package projects

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/editing"
	"infocraft.local/api/internal/platform/httpapi"
	"infocraft.local/api/internal/platform/identity"
	"infocraft.local/api/internal/testutil"
)

func TestProjectAPIIntegration(t *testing.T) {
	pool := testutil.Database(t)
	owner, other := testutil.Owner(t, pool), testutil.Owner(t, pool)
	service := NewService(pool)
	router := chi.NewRouter()
	router.Use(httpapi.RequireUser)
	NewHandler(service).Routes(router)
	editing.NewHandler(editing.NewService(pool)).Routes(router)
	request := func(user pgtype.UUID, method, path, body string, status int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req = req.WithContext(identity.WithUserID(req.Context(), user))
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		if response.Code != status {
			t.Fatalf("%s %s: got %d, want %d; %s", method, path, response.Code, status, response.Body.String())
		}
		return response
	}
	response := request(owner, "POST", "/projects", `{"name":"  Dự án tiếng Việt  "}`, 201)
	var created Created
	if err := json.Unmarshal(response.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Project.Name != "Dự án tiếng Việt" {
		t.Fatal("name was not trimmed")
	}
	var spec struct {
		DocumentID pgtype.UUID `json:"documentId"`
		Revision   int         `json:"revision"`
		Elements   []any       `json:"elements"`
	}
	if err := json.Unmarshal(created.Document, &spec); err != nil {
		t.Fatal(err)
	}
	if !spec.DocumentID.Valid || spec.Revision != 1 || spec.Elements == nil {
		t.Fatalf("bad initial document: %s", created.Document)
	}
	ctx := context.Background()
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM documents d JOIN document_versions v
		ON v.document_id=d.id AND v.revision=d.revision WHERE d.project_id=$1
		AND d.revision=1 AND v.spec=d.spec AND d.spec->>'documentId'=d.id::text`, created.Project.ID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("expected document plus matching r1 snapshot: count=%d err=%v", count, err)
	}
	path := "/projects/" + testutil.ID(created.Project.ID)
	request(owner, "GET", path, "", 200)
	checkPreview := func(kind string, assetID pgtype.UUID) {
		t.Helper()
		result := request(owner, "GET", path+"/preview", "", 200)
		var preview struct {
			Kind    string      `json:"kind"`
			AssetID pgtype.UUID `json:"assetId"`
		}
		if err := json.Unmarshal(result.Body.Bytes(), &preview); err != nil || preview.Kind != kind || preview.AssetID != assetID {
			t.Fatalf("expected %s project preview: %s (%v)", kind, result.Body, err)
		}
	}
	checkPreview("empty", pgtype.UUID{})
	loaded := request(owner, "GET", path+"/document", "", 200)
	var doc map[string]any
	if err := json.Unmarshal(loaded.Body.Bytes(), &doc); err != nil || doc["revision"] != float64(1) {
		t.Fatal("GET document failed")
	}
	for _, route := range []struct{ method, path string }{{"GET", path}, {"DELETE", path}, {"GET", path + "/document"}, {"GET", path + "/preview"}} {
		request(other, route.method, route.path, "", 404)
		request(pgtype.UUID{}, route.method, route.path, "", 401)
	}
	list := request(other, "GET", "/projects", "", 200)
	if !strings.Contains(list.Body.String(), `"items":[]`) {
		t.Fatal("list exposed another owner's project")
	}
	request(owner, "POST", "/projects", `{"name":"Second"}`, 201)
	first := request(owner, "GET", "/projects?limit=1&offset=0", "", 200)
	second := request(owner, "GET", "/projects?limit=1&offset=1", "", 200)
	var page1, page2 struct {
		Items  []Project `json:"items"`
		Limit  int       `json:"limit"`
		Offset int       `json:"offset"`
	}
	if err := json.Unmarshal(first.Body.Bytes(), &page1); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(second.Body.Bytes(), &page2); err != nil {
		t.Fatal(err)
	}
	if len(page1.Items) != 1 || len(page2.Items) != 1 || page1.Items[0].ID == page2.Items[0].ID || page1.Limit != 1 || page2.Offset != 1 {
		t.Fatal("pagination did not return distinct pages")
	}
	request(owner, "GET", "/projects?limit=101", "", 400)
	request(owner, "GET", "/projects?offset=-1", "", 400)
	request(owner, "GET", "/projects/not-a-uuid", "", 400)
	request(owner, "POST", "/projects", `{"name":" "}`, 400)
	request(owner, "POST", "/projects", `{"name":"x","ownerId":"spoof"}`, 400)
	request(owner, "POST", "/projects", `{"name":"x"} {}`, 400)
	request(owner, "POST", "/projects", `{"name":"`+strings.Repeat("x", httpapi.MaxBodyBytes)+`"}`, 413)
	request(owner, "POST", "/projects", `{"name":"`+strings.Repeat("á", 121)+`"}`, 400)
	// Related jobs/assets must not prevent deleting a complete project.
	var asset pgtype.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO assets (project_id,storage_path,mime_type,size_bytes,content_hash,source)
		VALUES ($1, gen_random_uuid()::text, 'image/png', 1, repeat('a',64),'generated') RETURNING id`, created.Project.ID).Scan(&asset); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO jobs (project_id,document_id,kind,status,idempotency_key,target_id,base_revision,result_asset_id,request_payload)
		VALUES ($1,$2,'generate_image','succeeded',gen_random_uuid()::text,'image-1',1,$3,'{}')`, created.Project.ID, spec.DocumentID, asset); err != nil {
		t.Fatal(err)
	}
	checkPreview("image", asset)
	if _, err := pool.Exec(ctx, `UPDATE documents SET spec = jsonb_set(spec, '{elements}', '[{"kind":"text","text":"Tiêu đề"}]')
		WHERE id = $1`, spec.DocumentID); err != nil {
		t.Fatal(err)
	}
	checkPreview("document", pgtype.UUID{})
	if _, err := pool.Exec(ctx, `UPDATE documents SET spec = jsonb_set(spec, '{elements}',
		jsonb_build_array(jsonb_build_object('kind', 'image', 'assetId', $2::text))) WHERE id = $1`, spec.DocumentID, asset.String()); err != nil {
		t.Fatal(err)
	}
	checkPreview("image", asset)
	request(owner, "DELETE", path, "", http.StatusNoContent)
	request(owner, "GET", path, "", 404)
	request(owner, "GET", path+"/document", "", 404)
	request(owner, "DELETE", path, "", 404)
	if err := pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM documents WHERE project_id=$1) +
		(SELECT count(*) FROM document_versions WHERE document_id=$2) +
		(SELECT count(*) FROM assets WHERE project_id=$1) +
		(SELECT count(*) FROM jobs WHERE project_id=$1)`, created.Project.ID, spec.DocumentID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("cascade left rows: count=%d err=%v", count, err)
	}
}

// Fail only the snapshot write, after the project/document INSERTs have run.
// Wrapping a real transaction verifies rollback without changing DB schema.
type failSnapshotDB struct{ DB }
type failSnapshotTx struct{ pgx.Tx }
type failedRow struct{}

func (failedRow) Scan(...any) error { return errors.New("injected snapshot failure") }
func (db failSnapshotDB) Begin(ctx context.Context) (pgx.Tx, error) {
	tx, err := db.DB.Begin(ctx)
	if err != nil {
		return nil, err
	}
	return failSnapshotTx{tx}, nil
}
func (tx failSnapshotTx) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if strings.Contains(sql, "-- name: CreateDocumentVersion") {
		return failedRow{}
	}
	return tx.Tx.QueryRow(ctx, sql, args...)
}

func TestProjectCreationRollbackIntegration(t *testing.T) {
	pool := testutil.Database(t)
	owner := testutil.Owner(t, pool)
	_, err := NewService(failSnapshotDB{pool}).Create(context.Background(), owner, "Must roll back")
	if err == nil || err.Error() != "injected snapshot failure" {
		t.Fatalf("unexpected failure: %v", err)
	}
	var count int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM projects WHERE owner_id=$1", owner).Scan(&count); err != nil || count != 0 {
		t.Fatalf("failed create left data: count=%d err=%v", count, err)
	}
}
