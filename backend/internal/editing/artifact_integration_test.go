package editing_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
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

func TestArtifactDocumentIsolationIntegration(t *testing.T) {
	pool := testutil.Database(t)
	ctx := context.Background()
	owner, other := testutil.Owner(t, pool), testutil.Owner(t, pool)
	created, err := projects.NewService(pool).Create(ctx, owner, "Artifact isolation")
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := projects.NewService(pool).Create(ctx, owner, "Same owner, different project")
	if err != nil {
		t.Fatal(err)
	}
	first, err := editing.Parse(created.Document)
	if err != nil {
		t.Fatal(err)
	}
	var secondID pgtype.UUID
	if err := pool.QueryRow(ctx, `SELECT gen_random_uuid()`).Scan(&secondID); err != nil {
		t.Fatal(err)
	}
	second := first
	second.DocumentID = secondID
	secondRaw := marshal(t, second)
	// Force equal timestamps: the UUID is the deterministic oldest-document tie breaker.
	if _, err := pool.Exec(ctx, `INSERT INTO documents(id,project_id,revision,spec,created_at)
		SELECT $1,project_id,1,$2,created_at FROM documents WHERE id=$3`, secondID, secondRaw, first.DocumentID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO document_versions(document_id,revision,spec) VALUES($1,1,$2)`, secondID, secondRaw); err != nil {
		t.Fatal(err)
	}
	var oldest pgtype.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM documents WHERE project_id=$1 ORDER BY created_at,id LIMIT 1`, created.Project.ID).Scan(&oldest); err != nil {
		t.Fatal(err)
	}
	selected := secondID
	if selected == oldest {
		selected = first.DocumentID
	}
	service := editing.NewService(pool)
	selectedRaw, err := service.ForDocument(selected).Get(ctx, owner, created.Project.ID)
	if err != nil {
		t.Fatal(err)
	}
	selectedSpec, err := editing.Parse(selectedRaw)
	if err != nil {
		t.Fatal(err)
	}
	// Give the chosen artifact a known unlocked text target using a regular save.
	selectedSpec.Elements = []map[string]any{{
		"id": "title", "kind": "text", "role": "heading", "text": "Artifact title",
		"frame": map[string]any{"x": 10, "y": 10, "width": 200, "height": 40},
		"locks": map[string]any{"position": false, "size": false, "content": false},
		"style": map[string]any{"fontSize": 24, "fontWeight": "600", "color": "#111827", "textAlign": "left"},
	}}
	router := httpserver.NewWithTextProvider(pool, nil, textprovider.LiteralMock{})
	projectPath := "/api/v1/projects/" + testutil.ID(created.Project.ID)
	artifactPath := projectPath + "/artifacts/" + testutil.ID(selected)
	request := func(user pgtype.UUID, method, path string, body any, status int) *httptest.ResponseRecorder {
		t.Helper()
		var raw []byte
		if body != nil {
			raw = marshal(t, body)
		}
		r := httptest.NewRequest(method, path, strings.NewReader(string(raw)))
		r = r.WithContext(identity.WithUserID(r.Context(), user))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s: status=%d want=%d body=%s", method, path, w.Code, status, w.Body.String())
		}
		return w
	}
	saveBody := map[string]any{"baseRevision": 1, "spec": selectedSpec}
	request(other, "GET", artifactPath+"/document", nil, 404)
	request(pgtype.UUID{}, "GET", artifactPath+"/document", nil, 401)
	legacy := request(owner, "GET", projectPath+"/document", nil, 200)
	legacySpec, err := editing.Parse(legacy.Body.Bytes())
	if err != nil || legacySpec.DocumentID != oldest || legacySpec.Revision != 1 {
		t.Fatalf("legacy selected wrong artifact: %s (%v)", legacy.Body, err)
	}
	// A legacy write must change only the oldest document, even if revisions coincide.
	request(owner, "PUT", projectPath+"/document", map[string]any{"baseRevision": 1, "spec": legacySpec}, 200)
	request(owner, "PUT", artifactPath+"/document", saveBody, 200)
	request(owner, "PUT", artifactPath+"/document", saveBody, 409)
	proposal := map[string]any{"baseRevision": 2, "targetId": "title", "instruction": "Đổi tiêu đề thành: Proposed title"}
	request(owner, "POST", artifactPath+"/edit-proposals", proposal, 200)
	op := map[string]any{"baseRevision": 2, "targetId": "title", "operations": []any{map[string]any{"type": "replace_text", "targetId": "title", "text": "Changed title"}}}
	request(owner, "POST", artifactPath+"/edit-operations", op, 200)
	request(owner, "POST", artifactPath+"/edit-operations", op, 409)
	request(owner, "POST", artifactPath+"/restore", map[string]any{"sourceRevision": 2, "baseRevision": 3}, 200)
	request(owner, "POST", artifactPath+"/restore", map[string]any{"sourceRevision": 2, "baseRevision": 3}, 409)
	version := request(owner, "GET", artifactPath+"/versions/2", nil, 200)
	historical, err := editing.Parse(version.Body.Bytes())
	if err != nil || historical.DocumentID != selected || historical.Elements[0]["text"] != "Artifact title" {
		t.Fatalf("wrong snapshot: %s (%v)", version.Body, err)
	}
	var list struct {
		Items []struct {
			Revision int32 `json:"revision"`
		} `json:"items"`
	}
	response := request(owner, "GET", artifactPath+"/versions", nil, 200)
	if err := json.Unmarshal(response.Body.Bytes(), &list); err != nil || len(list.Items) != 4 || list.Items[0].Revision != 4 {
		t.Fatalf("wrong artifact history: %s (%v)", response.Body, err)
	}
	response = request(owner, "GET", projectPath+"/versions", nil, 200)
	if err := json.Unmarshal(response.Body.Bytes(), &list); err != nil || len(list.Items) != 2 {
		t.Fatalf("legacy histories mixed: %s (%v)", response.Body, err)
	}
	// Same owner is insufficient: the URL project must contain the artifact.
	wrongPath := "/api/v1/projects/" + testutil.ID(foreign.Project.ID) + "/artifacts/" + testutil.ID(selected)
	for _, base := range []string{wrongPath, artifactPath} {
		user := owner
		if base == artifactPath {
			user = other
		}
		request(user, "GET", base+"/document", nil, 404)
		request(user, "PUT", base+"/document", saveBody, 404)
		request(user, "GET", base+"/versions", nil, 404)
		request(user, "GET", base+"/versions/2", nil, 404)
		request(user, "POST", base+"/edit-proposals", proposal, 404)
		request(user, "POST", base+"/edit-operations", op, 404)
		request(user, "POST", base+"/restore", map[string]any{"sourceRevision": 2, "baseRevision": 4}, 404)
	}
	var untouchedRevision int32
	if err := pool.QueryRow(ctx, `SELECT revision FROM documents WHERE id=$1`, oldest).Scan(&untouchedRevision); err != nil || untouchedRevision != 2 {
		t.Fatalf("sibling was changed: revision=%d err=%v", untouchedRevision, err)
	}
	current, err := service.ForDocument(selected).Get(ctx, owner, created.Project.ID)
	if err != nil {
		t.Fatal(err)
	}
	final, err := editing.Parse(current)
	if err != nil || final.Revision != 4 || final.Elements[0]["text"] != "Artifact title" {
		t.Fatalf("restore escaped scope: %s (%v)", current, err)
	}
}
