package images

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"infocraft.local/api/internal/designplanner"
	"infocraft.local/api/internal/platform/identity"
	"infocraft.local/api/internal/testutil"
)

func TestIntegrationPreviewBeforeApproval(t *testing.T) {
	db := testutil.Database(t)
	owner := testutil.Owner(t, db)
	var project, artifact string
	qualityCheck(t, db.QueryRow(t.Context(), "INSERT INTO projects(owner_id,name) VALUES($1,'Preview') RETURNING id::text", owner).Scan(&project))
	qualityCheck(t, db.QueryRow(t.Context(), "INSERT INTO documents(project_id,revision,spec) VALUES($1,1,$2::jsonb) RETURNING id::text", project, byokDoc).Scan(&artifact))
	h := NewHandler(nil)
	r := chi.NewRouter()
	h.ContentRoutes(r, db, nil, true)
	path := "/projects/" + project + "/artifacts/" + artifact + "/content"
	call := func(method, extra string, body any, code int, out any) {
		t.Helper()
		b, err := json.Marshal(body)
		qualityCheck(t, err)
		req := httptest.NewRequest(method, path+extra, bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		resp := httptest.NewRecorder()
		r.ServeHTTP(resp, req.WithContext(identity.WithUserID(req.Context(), owner)))
		if resp.Code != code {
			t.Fatalf("%s got %d: %s", extra, resp.Code, resp.Body.String())
		}
		if out != nil {
			qualityCheck(t, json.Unmarshal(resp.Body.Bytes(), out))
		}
	}
	var snap contentSnapshot
	call("POST", "/analyze", map[string]any{"input": contentInput{Prompt: "Bốn mùa trong năm", Language: "vi", Detail: "standard"}}, 200, &snap)
	opts := map[string]any{"version": snap.Version, "options": map[string]string{"size": "2560x1088", "styleId": "claymation"}}
	type preview struct {
		Aspect  string
		Plans   []designplanner.Plan
		Crowded bool
	}
	var before preview
	call("POST", "/plans", opts, 200, &before)
	if before.Aspect != "2.35:1" || len(before.Plans) == 0 || before.Plans[0].StyleID != "claymation" || before.Crowded {
		t.Fatal(before)
	}
	var read contentSnapshot
	call("GET", "", nil, 200, &read)
	if read.Approved || read.Version != snap.Version {
		t.Fatal("preview modified the draft")
	}
	for i := range snap.Draft.Sections[0].Items {
		snap.Draft.Sections[0].Items[i].Description = strings.Repeat("a", 310)
	}
	call("PUT", "", map[string]any{"draft": snap.Draft, "version": snap.Version}, 200, &snap)
	call("POST", "/plans", opts, 409, nil)
	opts["version"] = snap.Version
	var edited preview
	call("POST", "/plans", opts, 200, &edited)
	if !edited.Crowded {
		t.Fatal("no fitting suggestion must be disclosed")
	}
	call("POST", "/approve", map[string]any{"draft": snap.Draft, "version": snap.Version}, 200, &snap)
	if !snap.Approved {
		t.Fatal("approval lost")
	}
	opts["version"] = snap.Version
	var approved preview
	call("POST", "/plans", opts, 200, &approved)
	if !approved.Crowded || approved.Plans[0].Selection != edited.Plans[0].Selection {
		t.Fatal("approval changed recommendation")
	}

	r = chi.NewRouter()
	h.ContentRoutes(r, db, nil, false)
	raw := "Kỹ sư phần mềm\n\nCông cụ:\n- Git\n- Docker\n\nMôi trường:\n- Startup"
	request := map[string]any{"version": snap.Version, "input": contentInput{Prompt: raw, Language: "vi"}}
	call("POST", "/import", request, 200, &snap)
	if snap.Approved || len(snap.Draft.Sections) != 2 || snap.Draft.Sections[0].Items[1].Label != "Docker" {
		t.Fatalf("invalid import: %+v", snap)
	}
	call("POST", "/import", request, 409, nil)
	opts["version"] = snap.Version
	call("POST", "/plans", opts, 200, &before)
	call("POST", "/approve", map[string]any{"version": snap.Version, "draft": snap.Draft}, 200, &snap)
	request["version"] = snap.Version
	call("POST", "/analyze", request, 502, nil) // manual draft must not be a cache hit for Gemini
}
