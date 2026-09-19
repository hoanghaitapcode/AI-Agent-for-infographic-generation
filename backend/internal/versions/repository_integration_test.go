package versions_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/editing"
	"infocraft.local/api/internal/platform/httpserver"
	"infocraft.local/api/internal/platform/identity"
	"infocraft.local/api/internal/projects"
	"infocraft.local/api/internal/testutil"
	"infocraft.local/api/internal/versions"
)

func TestVersionAPIIntegration(t *testing.T) {
	pool := testutil.Database(t)
	owner, other := testutil.Owner(t, pool), testutil.Owner(t, pool)
	ctx := context.Background()
	project, err := projects.NewService(pool).Create(ctx, owner, "Versions")
	if err != nil {
		t.Fatal(err)
	}
	draft, err := editing.Parse(project.Document)
	if err != nil {
		t.Fatal(err)
	}
	draft.Canvas["backgroundColor"] = "#000000"
	raw, err := json.Marshal(draft)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := editing.NewService(pool).Save(ctx, owner, project.Project.ID, 1, raw)
	if err != nil {
		t.Fatal(err)
	}
	router := httpserver.New(pool, nil)
	path := "/api/v1/projects/" + testutil.ID(project.Project.ID) + "/versions"
	get := func(user pgtype.UUID, url string, status int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest("GET", url, nil)
		req = req.WithContext(identity.WithUserID(req.Context(), user))
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		if response.Code != status {
			t.Fatalf("GET %s: status=%d want=%d body=%s", url, response.Code, status, response.Body.String())
		}
		return response
	}
	list := get(owner, path, 200)
	var page struct {
		Items  []versions.Summary `json:"items"`
		Limit  int                `json:"limit"`
		Offset int                `json:"offset"`
	}
	if err := json.Unmarshal(list.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 2 || page.Items[0].Revision != 2 || page.Items[1].Revision != 1 || page.Items[0].CreatedAt.IsZero() || page.Limit != 20 || page.Offset != 0 {
		t.Fatalf("bad version list: %s", list.Body.String())
	}
	if strings.Contains(list.Body.String(), `"spec"`) || strings.Contains(list.Body.String(), `"elements"`) {
		t.Fatal("list returned full snapshots")
	}
	list = get(owner, path+"?limit=1&offset=1", 200)
	if err := json.Unmarshal(list.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || page.Items[0].Revision != 1 || page.Limit != 1 || page.Offset != 1 {
		t.Fatal("bad version pagination")
	}
	if !strings.Contains(get(owner, path+"?offset=10", 200).Body.String(), `"items":[]`) {
		t.Fatal("empty page is not []")
	}
	for _, test := range []struct {
		rev      string
		expected []byte
	}{{"1", project.Document}, {"2", saved}} {
		response := get(owner, path+"/"+test.rev, 200)
		var actual, expected any
		if err := json.Unmarshal(response.Body.Bytes(), &actual); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(test.expected, &expected); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(actual, expected) {
			t.Fatalf("r%s snapshot changed", test.rev)
		}
	}
	for _, suffix := range []string{"", "/1", "/2"} {
		get(other, path+suffix, 404)
		get(pgtype.UUID{}, path+suffix, 401)
	}
	get(owner, "/api/v1/projects/"+testutil.ID(other)+"/versions", 404)
	get(owner, path+"/3", 404)
	for _, suffix := range []string{"/0", "/-1", "/bad", "/2147483648", "?limit=101", "?offset=-1"} {
		get(owner, path+suffix, 400)
	}
	if err := projects.NewService(pool).Delete(ctx, owner, project.Project.ID); err != nil {
		t.Fatal(err)
	}
	get(owner, path, 404)
	get(owner, path+"/1", 404)
}
