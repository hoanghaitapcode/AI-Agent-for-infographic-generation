package editing_test

import (
	"context"
	"encoding/json"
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

func TestEditOperationsIntegration(t *testing.T) {
	pool := testutil.Database(t)
	owner, other := testutil.Owner(t, pool), testutil.Owner(t, pool)
	ctx := context.Background()
	created, err := projects.NewService(pool).Create(ctx, owner, "Scoped operation test")
	if err != nil {
		t.Fatal(err)
	}
	initial, err := editing.Parse(created.Document)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("../../../docs/contracts/fixtures/document-example.json")
	if err != nil {
		t.Fatal(err)
	}
	fixture, err := editing.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	fixture.DocumentID = initial.DocumentID
	service := editing.NewService(pool)
	saved, err := service.Save(ctx, owner, created.Project.ID, 1, marshal(t, fixture))
	if err != nil {
		t.Fatal(err)
	}
	router := httpserver.New(pool, nil)
	path := "/api/v1/projects/" + testutil.ID(created.Project.ID) + "/edit-operations"
	request := func(user pgtype.UUID, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", path, strings.NewReader(body))
		r = r.WithContext(identity.WithUserID(r.Context(), user))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		return w
	}
	body := `{"baseRevision":2,"targetId":"title-01","operations":[{"type":"replace_text","targetId":"title-01","text":"Tiêu đề mới"}]}`
	assertStatus := func(user pgtype.UUID, payload string, status int) *httptest.ResponseRecorder {
		t.Helper()
		w := request(user, payload)
		if w.Code != status {
			t.Fatalf("status=%d want=%d body=%s", w.Code, status, w.Body.String())
		}
		return w
	}
	assertStatus(pgtype.UUID{}, body, 401)
	assertStatus(other, body, 404)
	for _, payload := range []string{
		`{`, body + `{}`, strings.Replace(body, `"text":`, `"unknown":1,"text":`, 1),
		strings.Replace(body, `"baseRevision":2`, `"baseRevision":"2"`, 1),
		strings.Replace(body, `"text":"Tiêu đề mới"`, `"text":123`, 1),
	} {
		assertStatus(owner, payload, 400)
	}
	assertStatus(owner, strings.Replace(body, `Tiêu đề mới`, strings.Repeat("x", 1<<20), 1), 413)
	for _, payload := range []string{
		strings.ReplaceAll(body, "title-01", "absent"),
		strings.ReplaceAll(body, "title-01", "panel-01"),
		strings.ReplaceAll(body, "title-01", "illustration-01"),
		strings.Replace(body, "title-01", "different-scope", 1),
		strings.Replace(body, `,"text":"Tiêu đề mới"`, "", 1),
		strings.Replace(body, `Tiêu đề mới`, strings.Repeat("🌱", 5001), 1),
	} {
		assertStatus(owner, payload, 422)
	}
	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM document_versions WHERE document_id=$1", initial.DocumentID).Scan(&count); err != nil || count != 2 {
		t.Fatalf("invalid requests wrote snapshots: %d %v", count, err)
	}

	start := make(chan struct{})
	results := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() { <-start; results <- request(owner, body) }()
	}
	close(start)
	counts := map[int]int{}
	var success []byte
	for range 2 {
		w := <-results
		counts[w.Code]++
		if w.Code == 200 {
			success = w.Body.Bytes()
		}
		if w.Code == 409 && !strings.Contains(w.Body.String(), `"currentRevision":3`) {
			t.Fatal(w.Body.String())
		}
	}
	if counts[200] != 1 || counts[409] != 1 {
		t.Fatal(counts)
	}
	before, _ := editing.Parse(saved)
	after, err := editing.Parse(success)
	if err != nil {
		t.Fatal(err)
	}
	if after.Revision != 3 || after.Elements[0]["text"] != "Tiêu đề mới" {
		t.Fatal("wrong result")
	}
	after.Elements[0]["text"] = before.Elements[0]["text"]
	after.Revision = before.Revision
	if !reflect.DeepEqual(after, before) {
		t.Fatal("changed outside selected text")
	}
	var snapshot []byte
	if err := pool.QueryRow(ctx, "SELECT spec FROM document_versions WHERE document_id=$1 AND revision=2", initial.DocumentID).Scan(&snapshot); err != nil {
		t.Fatal(err)
	}
	old, _ := editing.Parse(snapshot)
	if !reflect.DeepEqual(old, before) {
		t.Fatal("changed old snapshot")
	}
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM document_versions WHERE document_id=$1", initial.DocumentID).Scan(&count); err != nil || count != 3 {
		t.Fatalf("snapshot count %d %v", count, err)
	}
	assertStatus(owner, body, 409)

	// Reserve the next snapshot only within this test's own document, forcing a
	// real INSERT failure after UPDATE. Check rollback of both spec and timestamp.
	var touchBefore, touchAfter time.Time
	if err := pool.QueryRow(ctx, "SELECT updated_at FROM projects WHERE id=$1", created.Project.ID).Scan(&touchBefore); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "INSERT INTO document_versions(document_id,revision,spec) VALUES($1,4,$2)", initial.DocumentID, success); err != nil {
		t.Fatal(err)
	}
	assertStatus(owner, strings.Replace(body, `"baseRevision":2`, `"baseRevision":3`, 1), 500)
	current, err := service.Get(ctx, owner, created.Project.ID)
	if err != nil {
		t.Fatal(err)
	}
	var a, b any
	_ = json.Unmarshal(current, &a)
	_ = json.Unmarshal(success, &b)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("failed snapshot changed document")
	}
	if err := pool.QueryRow(ctx, "SELECT updated_at FROM projects WHERE id=$1", created.Project.ID).Scan(&touchAfter); err != nil || !touchBefore.Equal(touchAfter) {
		t.Fatalf("timestamp changed %v", err)
	}
	if _, err := pool.Exec(ctx, "DELETE FROM document_versions WHERE document_id=$1 AND revision=4", initial.DocumentID); err != nil {
		t.Fatal(err)
	}

	locked, _ := editing.Parse(current)
	locked.Elements[0]["locks"].(map[string]any)["content"] = true
	if _, err := service.Save(ctx, owner, created.Project.ID, 3, marshal(t, locked)); err != nil {
		t.Fatal(err)
	}
	assertStatus(owner, strings.Replace(body, `"baseRevision":2`, `"baseRevision":4`, 1), 422)
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM document_versions WHERE document_id=$1", initial.DocumentID).Scan(&count); err != nil || count != 4 {
		t.Fatalf("lock failure wrote revision: %d %v", count, err)
	}
}
