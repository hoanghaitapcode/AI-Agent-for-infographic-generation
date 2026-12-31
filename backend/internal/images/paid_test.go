package images_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/billing"
	"infocraft.local/api/internal/billing/testkit"
	"infocraft.local/api/internal/images"
	"infocraft.local/api/internal/images/imagebilling"
	"infocraft.local/api/internal/platform/identity"
	"infocraft.local/api/internal/testutil"
)

type paidExecutor struct {
	calls       int
	fail        bool
	missingCost bool
	badOutput   bool
}

func (e *paidExecutor) Execute(_ context.Context, req images.GenerateRequest, _ string) (images.ImageResult, error) {
	e.calls++
	if req.OnAccepted == nil || req.Size != "1024x1024" || req.Quality != "low" {
		return images.ImageResult{}, fmt.Errorf("missing pinned dispatch settings")
	}
	id := fmt.Sprintf("paid-test-%d", e.calls)
	submitted, final := int64(50), int64(40)
	if err := req.OnAccepted(id, &submitted); err != nil {
		return images.ImageResult{}, err
	}
	if e.fail {
		return images.ImageResult{}, fmt.Errorf("provider rejected edit")
	}
	result := images.ImageResult{ActualProviderJobID: id, ProviderJobID: id, SubmittedPriceVND: &submitted, FinalPriceVND: &final, ImageBytes: createValidPNG(14+e.calls, 14)}
	if e.missingCost {
		result.FinalPriceVND = nil
	}
	if e.badOutput {
		result.ImageBytes = []byte("not an image")
	}
	return result, nil
}
func (e *paidExecutor) Edit(ctx context.Context, req images.GenerateRequest, key string, b []byte, mime string) (images.ImageResult, error) {
	if len(b) == 0 || mime != "image/png" {
		return images.ImageResult{}, fmt.Errorf("missing edit source")
	}
	return e.Execute(ctx, req, key)
}

func TestIntegrationPaidImages(t *testing.T) {
	pool := testutil.Database(t)
	t.Run("ResumeEditAfterLeaseExpiry", func(t *testing.T) {
		testResumeEditAfterLeaseExpiry(t, pool)
	})
	owner := testutil.Owner(t, pool)
	ctx := identity.WithUserID(context.Background(), owner)
	var project, artifact string
	if err := pool.QueryRow(ctx, "INSERT INTO projects(owner_id,name) VALUES($1,'Paid images') RETURNING id::text", owner).Scan(&project); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, "INSERT INTO documents(project_id,revision,spec) VALUES($1,7,$2::jsonb) RETURNING id::text", project, artifactScopeSpec).Scan(&artifact); err != nil {
		t.Fatal(err)
	}
	wallet := testkit.Service(pool)
	testkit.Fund(t, pool, owner, 150)
	store := images.NewFileStore(t.TempDir(), "/api/v1/assets/")
	stage := images.NewFileStagingStore(t.TempDir())
	exec := &paidExecutor{}
	var live *images.Service
	setup := func() (*images.JobWorker, http.Handler) {
		repo := images.NewDBRepository(pool)
		svc := images.NewService(store, &artifactScopeAdapter{}, repo)
		svc.SetProviderMode("real")
		svc.SetBilling(wallet)
		live = svc
		worker := images.NewJobWorker(svc, repo, exec, store, stage, images.DefaultWorkerConfig())
		h := images.NewHandler(svc)
		r := chi.NewRouter()
		r.Route("/api/v1", func(r chi.Router) { wallet.Routes(r, h.PrepareQuote, nil) })
		r.Post("/projects/{id}/images/generate", h.GenerateImageHandler)
		r.Post("/projects/{id}/artifacts/{artifactId}/images/generate", h.GenerateImageHandler)
		r.Mount("/", editTestRouter(svc))
		return worker, r
	}
	_, router := setup()
	quote := func(operation string, body map[string]any) string {
		t.Helper()
		fields := maps.Clone(body)
		fields["operation"], fields["projectId"], fields["artifactId"] = operation, project, artifact
		raw, err := json.Marshal(fields)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/api/v1/billing/quotes", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		var q billing.Quote
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &q) != nil || q.QuoteToken == "" {
			t.Fatalf("quote failed %d: %s", rec.Code, rec.Body)
		}
		return q.QuoteToken
	}
	path := "/projects/" + project + "/artifacts/" + artifact + "/images/"
	readJob := func(body []byte) images.Job {
		t.Helper()
		var j images.Job
		if err := json.Unmarshal(body, &j); err != nil || j.ID == "" {
			t.Fatalf("invalid job response: %s", body)
		}
		return j
	}
	post := func(op string, b map[string]any, status int) images.Job {
		rec := editTestRequest(t, router, owner, "POST", path+op, b, status)
		if status == 202 {
			return readJob(rec.Body.Bytes())
		}
		return images.Job{}
	}
	check := func(j images.Job, state string, reserved int64, charged int64) {
		t.Helper()
		c := j.CreditCharge
		if c == nil || c.State != state || c.ReservedCredits != reserved || (charged < 0) != (c.ChargedCredits == nil) || (charged >= 0 && *c.ChargedCredits != charged) {
			t.Fatalf("charge=%+v, expected %s %d %d", c, state, reserved, charged)
		}
	}
	gen := map[string]any{"prompt": "Vẽ sơ đồ nước", "targetId": "image-target", "baseRevision": 7, "locale": "vi", "contentMode": "quick"}
	token := quote("generate", gen)
	gen["idempotencyKey"] = "gen"
	post("generate", gen, 400)
	projectBody := maps.Clone(gen)
	projectBody["artifactId"] = artifact
	projectBody["imageBilling"] = map[string]string{"source": "platform"}
	response := editTestRequest(t, router, owner, "POST", "/projects/"+project+"/images/generate", projectBody, 400)
	if !strings.Contains(response.Body.String(), "quote_required") {
		t.Fatalf("project route bypassed quote: %s", response.Body)
	}
	gen["quoteToken"] = token
	gen["prompt"] = "This input was not approved"
	post("generate", gen, 409)
	gen["prompt"] = "Vẽ sơ đồ nước"
	j := post("generate", gen, 202)
	check(j, "held", 50, -1)
	gen["idempotencyKey"] = "reuse"
	post("generate", gen, 409)
	gen["idempotencyKey"] = "gen"
	w, router := setup()
	run := func(id string) images.Job {
		t.Helper()
		if ok, err := w.ProcessOne(ctx); err != nil || !ok {
			t.Fatalf("worker=%v %v", ok, err)
		}
		return readJob(editTestRequest(t, router, owner, "GET", "/jobs/"+id, nil, 200).Body.Bytes())
	}
	genResult := run(j.ID)
	check(genResult, "captured", 50, 40)
	if genResult.VersionID == "" {
		t.Fatal("no committed version")
	}
	check(post("generate", gen, 202), "captured", 50, 40)
	if genResult.ResultAssetID == nil {
		t.Fatal("no image returned")
	}
	edit := map[string]any{"prompt": "Đổi màu", "sourceAssetId": *genResult.ResultAssetID}
	edit["quoteToken"] = quote("edit", edit)
	edit["idempotencyKey"] = "edit"
	edited := post("edit", edit, 202)
	check(edited, "held", 110, -1)
	// A failed reservation leaves neither a job nor a consumed approval.
	retry := map[string]any{"prompt": "Sửa nền", "sourceVersionId": genResult.VersionID}
	retry["quoteToken"] = quote("edit", retry)
	retry["idempotencyKey"] = "retry"
	post("edit", retry, 409)
	exec.fail = true
	check(run(edited.ID), "released", 110, 0)
	exec.fail, exec.badOutput = false, true
	bad := post("edit", retry, 202)
	check(run(bad.ID), "released", 110, 0)
	exec.badOutput, exec.missingCost = false, true
	wait := map[string]any{"prompt": "Sửa nền", "sourceVersionId": genResult.VersionID}
	wait["quoteToken"] = quote("edit", wait)
	wait["idempotencyKey"] = "awaiting-cost"
	waiting := run(post("edit", wait, 202).ID)
	if waiting.Status != "succeeded" {
		t.Fatalf("missing price blocked delivery: %+v", waiting)
	}
	check(waiting, "awaiting_cost", 110, -1)
	rec := editTestRequest(t, router, owner, "GET", "/projects/"+project+"/artifacts/"+artifact+"/jobs/latest?kind=edit_image", nil, 200)
	var latest struct {
		Job images.Job `json:"job"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &latest); err != nil || latest.Job.ID != waiting.ID {
		t.Fatalf("latest response: %s", rec.Body.String())
	}
	check(latest.Job, "awaiting_cost", 110, -1)
	// A quote covers the exact selection and every input image. Replaying the
	// accepted request must not create another hold or provider job.
	testkit.Fund(t, pool, owner, 170)
	exec.missingCost = false
	area := &images.EditRegion{Right: 5000, Bottom: 5000, Composition: &images.Composition{
		Mode: "references", AssetIDs: []string{*waiting.ResultAssetID}, RegionNumbers: []int{1},
	}}
	composite := map[string]any{"sourceAssetId": *genResult.ResultAssetID, "prompt": "Apply reference", "region": area}
	composite["quoteToken"] = quote("edit", composite)
	composite["idempotencyKey"] = "paid-composition"
	area.Right++
	post("edit", composite, 409)
	area.Right--
	area.Composition.AssetIDs[0] = *genResult.ResultAssetID
	post("edit", composite, 409)
	area.Composition.AssetIDs[0] = *waiting.ResultAssetID
	composed := post("edit", composite, 202)
	check(composed, "held", 170, -1)
	check(run(composed.ID), "captured", 170, 40)
	check(post("edit", composite, 202), "captured", 170, 40)
	// Requests entering the service outside the web handlers retain their
	// existing behavior even when the owner's entire wallet is held.
	var projID, artID, versionID pgtype.UUID
	if projID.Scan(project) != nil || artID.Scan(artifact) != nil || versionID.Scan(genResult.VersionID) != nil {
		t.Fatal("bad identifiers")
	}
	internalGen, err := live.GenerateImage(ctx, owner.String(), project, "image-target", 7, "tree", "nonweb-gen", artifact)
	if err != nil || internalGen.CreditCharge != nil {
		t.Fatalf("internal generation: %v", err)
	}
	internalEdit, err := live.EditImage(ctx, images.EditImageParams{OwnerID: owner, ProjectID: projID, ArtifactID: artID, SourceVersionID: versionID, Prompt: "edit", IdempotencyKey: "nonweb-edit"})
	if err != nil || internalEdit.CreditCharge != nil {
		t.Fatalf("internal edit: %v", err)
	}
	var holds int
	if err = pool.QueryRow(ctx, "SELECT count(*) FROM image_usage WHERE job_id=$1 OR job_id=$2", internalGen.ID, internalEdit.ID).Scan(&holds); err != nil || holds != 0 {
		t.Fatalf("internal jobs charged: %d, %v", holds, err)
	}
	if exec.calls != 5 {
		t.Fatalf("provider received %d jobs", exec.calls)
	}
}

func TestRejectWalletTokenWithoutOnDemand(t *testing.T) {
	svc, repo, adapter := newArtifactScopeService()
	p := images.GenerateImageParams{OwnerID: "owner-a", ProjectID: "project-a", ArtifactID: "artifact-a", BaseRevision: 7, TargetID: "image-target", Prompt: "flower", IdempotencyKey: "test", QuoteToken: "unexpected"}
	for _, mode := range []string{"mock", "real"} {
		svc.SetProviderMode(mode)
		for _, selection := range []*imagebilling.Selection{nil, {Source: imagebilling.User, Provider: imagebilling.GPTi2, CredentialID: "private"}} {
			p.ImageBilling = selection
			if job, err := svc.GenerateImageAdvanced(context.Background(), p); job != nil || err == nil {
				t.Fatalf("%s accepted token without paying: %v", mode, job)
			}
		}
	}
	if len(adapter.submissions) != 0 || len(repo.AllJobs()) != 0 {
		t.Fatal("invalid token reached the provider")
	}
}

func TestRejectUnexpectedEditToken(t *testing.T) {
	svc := images.NewService(nil, nil, images.NewMemoryRepository())
	actor := editTestUUID(t, "10000000-0000-0000-0000-000000000001")
	rec := editTestRequest(t, editTestRouter(svc), actor, http.MethodPost, "/projects/20000000-0000-0000-0000-000000000001/artifacts/30000000-0000-0000-0000-000000000001/images/edit", map[string]any{"prompt": "Change color", "sourceAssetId": "40000000-0000-0000-0000-000000000001", "quoteToken": "unexpected"}, 400)
	if !strings.Contains(rec.Body.String(), "invalid_request") {
		t.Fatalf("wrong edit error %s", rec.Body.String())
	}
}
