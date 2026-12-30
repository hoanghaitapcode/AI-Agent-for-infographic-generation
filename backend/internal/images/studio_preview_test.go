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
	h.ConfigureStudio(db, nil, true)
	h.Routes(r, nil)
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
	call("GET", "", nil, 200, &snap)
	if snap.Version != 0 || snap.Approved {
		t.Fatal("new artifacts must start with an empty draft")
	}
	call("POST", "/analyze", map[string]any{"input": contentInput{Prompt: "Bốn mùa trong năm", Language: "vi", Detail: "standard"}}, 200, &snap)
	brief := snap.Input
	brief.Audience = "Học sinh"
	brief.Goal = "Nhận biết các mùa"
	oldVersion := snap.Version
	call("POST", "/analyze", map[string]any{"version": snap.Version, "input": brief}, 200, &snap)
	if snap.Version <= oldVersion || snap.Draft.Audience != brief.Audience || snap.Draft.Goal != brief.Goal {
		t.Fatal("new brief reused stale content")
	}
	invalid := brief
	invalid.Goal = strings.Repeat("á", 401)
	call("POST", "/analyze", map[string]any{"version": snap.Version, "input": invalid}, 400, nil)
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
	h.ConfigureStudio(db, nil, false)
	h.Routes(r, nil)
	raw := "Kỹ sư phần mềm\n\nCông cụ:\n- Git\n- Docker\n\nMôi trường:\n- Startup"
	request := map[string]any{"version": snap.Version, "input": contentInput{Prompt: raw, Language: "vi", Audience: "Sinh viên", Goal: "Chọn nghề"}}
	call("POST", "/import", request, 200, &snap)
	if snap.Draft.Audience != "Sinh viên" || snap.Draft.Goal != "Chọn nghề" || snap.Approved || len(snap.Draft.Sections) != 2 || snap.Draft.Sections[0].Items[1].Label != "Docker" {
		t.Fatalf("invalid import: %+v", snap)
	}
	call("POST", "/import", request, 409, nil)
	opts["version"] = snap.Version
	call("POST", "/plans", opts, 200, &before)
	call("POST", "/approve", map[string]any{"version": snap.Version, "draft": snap.Draft}, 200, &snap)
	snap.Draft.Title = "Kỹ sư phần mềm 70%"
	var withIssues struct {
		contentSnapshot
		Warnings []quantityWarning `json:"quantityWarnings"`
	}
	call("POST", "/approve", map[string]any{"version": snap.Version, "draft": snap.Draft}, 200, &withIssues)
	if !withIssues.Approved || len(withIssues.Warnings) != 1 {
		t.Fatal("warning must not prevent approval")
	}
	withIssues.Warnings = nil
	call("GET", "", nil, 200, &withIssues)
	if len(withIssues.Warnings) != 1 || withIssues.Warnings[0].Path != "title" {
		t.Fatal("reopen lost warning")
	}
	request["version"] = withIssues.Version
	call("POST", "/analyze", request, 502, nil) // manual draft must not be a cache hit for Gemini
}
