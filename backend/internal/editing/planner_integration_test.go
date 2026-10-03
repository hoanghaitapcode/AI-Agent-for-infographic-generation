package editing_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/editing"
	"infocraft.local/api/internal/platform/httpserver"
	"infocraft.local/api/internal/platform/identity"
	"infocraft.local/api/internal/platform/textprovider"
	"infocraft.local/api/internal/projects"
	"infocraft.local/api/internal/testutil"
)

func TestEditProposalsIntegration(t *testing.T) {
	pool := testutil.Database(t)
	owner, other := testutil.Owner(t, pool), testutil.Owner(t, pool)
	ctx := context.Background()
	created, err := projects.NewService(pool).Create(ctx, owner, "Planner integration")
	if err != nil {
		t.Fatal(err)
	}
	initial, _ := editing.Parse(created.Document)
	raw, err := os.ReadFile("../../../docs/contracts/fixtures/document-example.json")
	if err != nil {
		t.Fatal(err)
	}
	spec, err := editing.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	spec.DocumentID = initial.DocumentID
	service := editing.NewService(pool)
	saved, err := service.Save(ctx, owner, created.Project.ID, 1, marshal(t, spec))
	if err != nil {
		t.Fatal(err)
	}
	router := httpserver.NewWithTextProvider(pool, nil, textprovider.LiteralMock{})
	request := func(user pgtype.UUID, suffix, body string, status int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest("POST", "/api/v1/projects/"+testutil.ID(created.Project.ID)+suffix, strings.NewReader(body))
		r = r.WithContext(identity.WithUserID(r.Context(), user))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("status %d want %d: %s", w.Code, status, w.Body.String())
		}
		return w
	}
	body := `{"baseRevision":2,"targetId":"title-01","instruction":"Đổi tiêu đề thành: Có xác nhận"}`
	request(pgtype.UUID{}, "/edit-proposals", body, 401)
	request(other, "/edit-proposals", body, 404)
	request(owner, "/edit-proposals", strings.Replace(body, "Có xác nhận", strings.Repeat("a", 2001), 1), 422)
	request(owner, "/edit-proposals", strings.Replace(body, "Đổi tiêu đề thành: Có xác nhận", "Đổi toàn layout và ảnh", 1), 422)
	request(owner, "/edit-proposals", strings.Replace(body, `"baseRevision":2`, `"baseRevision":1`, 1), 409)
	response := request(owner, "/edit-proposals", body, 200)
	var proposal editing.EditProposal
	if err := json.Unmarshal(response.Body.Bytes(), &proposal); err != nil {
		t.Fatal(err)
	}
	current, err := service.Get(ctx, owner, created.Project.ID)
	if err != nil {
		t.Fatal(err)
	}
	var before, after any
	_ = json.Unmarshal(saved, &before)
	_ = json.Unmarshal(current, &after)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("proposal wrote document")
	}
	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM document_versions WHERE document_id=$1", initial.DocumentID).Scan(&count); err != nil || count != 2 {
		t.Fatalf("proposal wrote snapshot %d %v", count, err)
	}
	apply := string(marshal(t, proposal.EditRequest))
	request(owner, "/edit-operations", strings.Replace(apply, "title-01", "other", 1), 422)
	request(other, "/edit-operations", apply, 404)
	request(owner, "/edit-operations", apply, 200)
	request(owner, "/edit-operations", apply, 409)
	// A proposal is not a capability to bypass a later lock.
	newBody := strings.Replace(body, `"baseRevision":2`, `"baseRevision":3`, 1)
	response = request(owner, "/edit-proposals", newBody, 200)
	if err := json.Unmarshal(response.Body.Bytes(), &proposal); err != nil {
		t.Fatal(err)
	}
	current, _ = service.Get(ctx, owner, created.Project.ID)
	locked, _ := editing.Parse(current)
	locked.Elements[0]["locks"].(map[string]any)["content"] = true
	if _, err := service.Save(ctx, owner, created.Project.ID, 3, marshal(t, locked)); err != nil {
		t.Fatal(err)
	}
	request(owner, "/edit-operations", string(marshal(t, proposal.EditRequest)), 409)
	proposal.BaseRevision = 4
	request(owner, "/edit-operations", string(marshal(t, proposal.EditRequest)), 422)
}
