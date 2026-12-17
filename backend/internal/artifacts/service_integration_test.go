package artifacts

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"infocraft.local/api/internal/platform/identity"
	"infocraft.local/api/internal/testutil"
)

// All database tests share the same missing/configured-but-broken DB policy.
func database(t *testing.T) *pgxpool.Pool {
	t.Helper()
	return testutil.Database(t)
}

func TestArtifactAPIIntegration(t *testing.T) {
	pool := database(t)
	ctx := context.Background()
	owner, other := testutil.Owner(t, pool), testutil.Owner(t, pool)
	var project, secondProject pgtype.UUID
	for i, target := range []*pgtype.UUID{&project, &secondProject} {
		if err := pool.QueryRow(ctx, `INSERT INTO projects (owner_id,name) VALUES ($1,$2) RETURNING id`, owner, []string{"Legacy project", "Other project"}[i]).Scan(target); err != nil {
			t.Fatal(err)
		}
	}
	router := chi.NewRouter()
	NewHandler(NewService(pool)).Routes(router)
	base := "/projects/" + testutil.ID(project) + "/artifacts"
	request := func(user pgtype.UUID, method, path, body string, status int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req = req.WithContext(identity.WithUserID(req.Context(), user))
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		if response.Code != status {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, response.Code, status, response.Body.String())
		}
		return response
	}
	if got := request(owner, "GET", base, "", 200).Body.String(); !strings.Contains(got, `"items":[]`) {
		t.Fatal(got)
	}
	var first, second Result
	if err := json.Unmarshal(request(owner, "POST", base, `{"name":"  First  ","prompt":"draft"}`, 201).Body.Bytes(), &first); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(request(owner, "POST", base, `{}`, 201).Body.Bytes(), &second); err != nil {
		t.Fatal(err)
	}
	if first.Artifact.Name != "First" || second.Artifact.Name != "Artifact" || second.Artifact.Prompt != "" || first.Artifact.ID == second.Artifact.ID {
		t.Fatalf("bad metadata: %+v %+v", first, second)
	}
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM documents d JOIN document_versions v ON v.document_id=d.id AND v.revision=d.revision WHERE d.project_id=$1 AND d.revision=1 AND d.spec=v.spec AND d.spec->>'documentId'=d.id::text AND d.spec->>'schemaVersion'='1' AND d.spec->'elements'='[]'::jsonb`, project).Scan(&count); err != nil || count != 2 {
		t.Fatalf("initial documents/versions: %d %v", count, err)
	}
	path := base + "/" + testutil.ID(first.Artifact.ID)
	request(owner, "PATCH", path, `{"name":"Renamed","prompt":"saved draft","styleId":"chalkboard"}`, 200)
	var loaded Result
	if err := json.Unmarshal(request(owner, "GET", path, "", 200).Body.Bytes(), &loaded); err != nil {
		t.Fatal(err)
	}
	if loaded.Artifact.Name != "Renamed" || loaded.Artifact.Prompt != "saved draft" || loaded.Artifact.Revision != 1 || string(loaded.Document) != string(first.Document) {
		t.Fatal("PATCH changed document or failed to save metadata")
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM document_versions WHERE document_id=$1`, first.Artifact.ID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("PATCH created version: %d %v", count, err)
	}
	long := strings.Repeat("ạ", 10000)
	request(owner, "PATCH", path, `{"prompt":"`+long+`","layoutId":"linear-progression","variantId":"process"}`, 200)
	request(owner, "PATCH", path, `{"name":"Renamed"}`, 200)
	if err := json.Unmarshal(request(owner, "GET", path, "", 200).Body.Bytes(), &loaded); err != nil || loaded.Artifact.StyleID != "chalkboard" || loaded.Artifact.Prompt != long || loaded.Artifact.VariantID != "process" || loaded.Artifact.LayoutID != "linear-progression" {
		t.Fatal("draft lost", err)
	}
	request(owner, "PATCH", path, `{"prompt":"hi","styleId":"unknown"}`, 400)
	request(owner, "PATCH", path, `{"prompt":"hi","styleId":""}`, 200)
	var cleared Result
	if err := json.Unmarshal(request(owner, "GET", path, "", 200).Body.Bytes(), &cleared); err != nil || cleared.Artifact.StyleID != "" {
		t.Fatal("style not cleared", err)
	}
	request(owner, "PATCH", path, `{"prompt":"hi","layoutId":"hub-spoke","variantId":"process"}`, 400)
	request(owner, "PATCH", path, `{"prompt":""}`, 200)
	request(owner, "PATCH", path, `{}`, 400)
	request(owner, "PATCH", path, `{"name":" "}`, 400)
	request(owner, "PATCH", path, `{"prompt":"`+strings.Repeat("x", 10001)+`"}`, 400)
	request(owner, "POST", base, `{"ownerId":"spoof"}`, 400)
	request(owner, "GET", "/projects/not-a-uuid/artifacts", "", 400)
	request(owner, "GET", base+"/not-a-uuid", "", 400)
	for _, route := range []struct{ method, path, body string }{
		{"GET", base, ""}, {"POST", base, `{}`}, {"GET", path, ""}, {"PATCH", path, `{"name":"X"}`}, {"DELETE", path, ""},
	} {
		request(other, route.method, route.path, route.body, 404)
		request(pgtype.UUID{}, route.method, route.path, route.body, 401)
	}
	wrongPath := "/projects/" + testutil.ID(secondProject) + "/artifacts/" + testutil.ID(first.Artifact.ID)
	for _, method := range []string{"GET", "PATCH", "DELETE"} {
		body := ""
		if method == "PATCH" {
			body = `{"name":"X"}`
		}
		request(owner, method, wrongPath, body, 404)
	}
	var asset pgtype.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO assets (project_id,storage_path,mime_type,size_bytes,content_hash,source) VALUES ($1,gen_random_uuid()::text,'image/png',1,repeat('a',64),'generated') RETURNING id`, project).Scan(&asset); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO jobs (project_id,document_id,kind,status,idempotency_key,target_id,base_revision,result_asset_id,request_payload) VALUES ($1,$2,'generate_image','succeeded',gen_random_uuid()::text,'image-1',1,$3,'{}')`, project, first.Artifact.ID, asset); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE documents SET spec=jsonb_set(spec,'{elements}',$2::jsonb) WHERE id=$1`, first.Artifact.ID, `[{"kind":"image","assetId":"`+testutil.ID(asset)+`"}]`); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(request(owner, "GET", path, "", 200).Body.Bytes(), &loaded); err != nil {
		t.Fatal(err)
	}
	if loaded.Artifact.PreviewAssetID == nil || *loaded.Artifact.PreviewAssetID != asset {
		t.Fatal("missing image preview")
	}
	var list struct {
		Items []Metadata `json:"items"`
	}
	if err := json.Unmarshal(request(owner, "GET", base, "", 200).Body.Bytes(), &list); err != nil || len(list.Items) != 2 {
		t.Fatalf("list: %+v %v", list, err)
	}
	request(owner, "DELETE", path, "", 204)
	request(owner, "DELETE", path, "", 404)
	request(owner, "GET", path, "", 404)
	request(owner, "GET", base+"/"+testutil.ID(second.Artifact.ID), "", 200)
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM jobs WHERE document_id=$1)+(SELECT count(*) FROM document_versions WHERE document_id=$1)`, first.Artifact.ID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("cascade: %d %v", count, err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM assets WHERE id=$1`, asset).Scan(&count); err != nil || count != 1 {
		t.Fatalf("shared asset removed: %d %v", count, err)
	}
}

type failVersionDB struct{ DB }
type failVersionTx struct{ pgx.Tx }

func (db failVersionDB) Begin(ctx context.Context) (pgx.Tx, error) {
	tx, err := db.DB.Begin(ctx)
	if err != nil {
		return nil, err
	}
	return failVersionTx{tx}, nil
}

func (tx failVersionTx) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if strings.Contains(sql, "INSERT INTO public.document_versions") {
		return pgconn.CommandTag{}, errors.New("injected version failure")
	}
	return tx.Tx.Exec(ctx, sql, args...)
}

func TestCreateRollbackIntegration(t *testing.T) {
	pool := database(t)
	owner := testutil.Owner(t, pool)
	ctx := context.Background()
	var project pgtype.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO projects (owner_id,name) VALUES ($1,'Rollback') RETURNING id`, owner).Scan(&project); err != nil {
		t.Fatal(err)
	}
	_, err := NewService(failVersionDB{pool}).Create(ctx, owner, project, Input{})
	if err == nil || err.Error() != "injected version failure" {
		t.Fatalf("unexpected error: %v", err)
	}
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM documents WHERE project_id=$1`, project).Scan(&count); err != nil || count != 0 {
		t.Fatalf("failed create persisted: %d %v", count, err)
	}
}
