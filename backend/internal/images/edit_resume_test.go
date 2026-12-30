package images_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"infocraft.local/api/internal/billing"
	"infocraft.local/api/internal/billing/testkit"
	"infocraft.local/api/internal/images"
	"infocraft.local/api/internal/images/provider"
	"infocraft.local/api/internal/platform/identity"
	"infocraft.local/api/internal/testutil"
)

// Both workers use the real GPTi2 adapter. Only the remote provider is simulated.
type interruptedEditTransport struct {
	stopFirst context.CancelFunc
	result    []byte
	requests  []string
}

func (p *interruptedEditTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Body != nil {
		defer r.Body.Close()
	}
	p.requests = append(p.requests, r.Method+" "+r.URL.Path)
	response := httptest.NewRecorder()
	switch len(p.requests) {
	case 1:
		response.WriteHeader(http.StatusAccepted)
		fmt.Fprint(response, `{"id":"saved_edit","status":"queued","price_vnd":110}`)
	case 2:
		p.stopFirst()
		return nil, context.Canceled
	default:
		fmt.Fprintf(response, `{"id":"saved_edit","status":"succeeded","model":"gpt-image-2","price_vnd":90,"data":[{"b64_json":%q}]}`, base64.StdEncoding.EncodeToString(p.result))
	}
	return response.Result(), nil
}

func testResumeEditAfterLeaseExpiry(t *testing.T, pool *pgxpool.Pool) {
	owner := testutil.Owner(t, pool)
	ctx := identity.WithUserID(t.Context(), owner)
	var project, artifact pgtype.UUID
	if err := pool.QueryRow(ctx, "INSERT INTO projects(owner_id,name) VALUES($1,'Resume paid edit') RETURNING id", owner).Scan(&project); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, "INSERT INTO documents(project_id,revision,spec) VALUES($1,7,$2::jsonb) RETURNING id", project, artifactScopeSpec).Scan(&artifact); err != nil {
		t.Fatal(err)
	}
	testkit.Fund(t, pool, owner, 110)
	wallet := testkit.Service(pool)
	firstCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	transport := &interruptedEditTransport{stopFirst: cancel, result: createValidPNG(13, 13)}
	store := images.NewFileStore(t.TempDir(), "/api/v1/assets/")
	stage := images.NewFileStagingStore(t.TempDir())
	start := func() (*images.Service, *images.JobWorker) {
		adapter := provider.NewGPTi2Adapter(provider.Config{
			BaseURL: "https://provider.invalid/v1", APIKey: "fixture", HTTPClient: &http.Client{Transport: transport},
		})
		repo := images.NewDBRepository(pool)
		svc := images.NewService(store, adapter, repo)
		svc.SetProviderMode("real")
		svc.SetBilling(wallet)
		return svc, images.NewJobWorker(svc, repo, adapter, store, stage, images.DefaultWorkerConfig())
	}

	svc, first := start()
	source := editTestUpload(t, svc, owner, project, createValidPNG(10, 10))
	body := map[string]any{"sourceAssetId": source, "prompt": "Change the background"}
	input, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	items, err := images.NewHandler(svc).PrepareQuote(ctx, billing.Request{
		Operation: "edit", ProjectID: project.String(), ArtifactID: artifact.String(), Input: input,
	})
	if err != nil {
		t.Fatal(err)
	}
	quote, err := wallet.Quote(ctx, owner.String(), project.String(), "edit", items)
	if err != nil {
		t.Fatal(err)
	}
	body["quoteToken"], body["idempotencyKey"] = quote.QuoteToken, "resume-paid-edit"
	path := "/projects/" + project.String() + "/artifacts/" + artifact.String() + "/images/edit"
	job := editTestJob(t, editTestRequest(t, editTestRouter(svc), owner, http.MethodPost, path, body, http.StatusAccepted))
	if ok, err := first.ProcessOne(firstCtx); err != nil || !ok {
		t.Fatalf("interrupted edit: processed=%v err=%v", ok, err)
	}

	// Expire only the lease. The first worker must have saved the ID and phase itself.
	tag, err := pool.Exec(ctx, `UPDATE jobs SET lease_expires_at=statement_timestamp()-interval '1 second'
		WHERE id=$1 AND status='running' AND execution_phase='edit_polling'
		AND provider_job_id='saved_edit' AND lease_token IS NOT NULL AND dispatched_at IS NOT NULL`, job.ID)
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("expected a durable edit checkpoint: %v", err)
	}
	restarted, second := start()
	if ok, err := second.ProcessOne(ctx); err != nil || !ok {
		t.Fatalf("resumed edit: processed=%v err=%v", ok, err)
	}
	want := []string{"POST /v1/images/jobs/edits", "GET /v1/images/jobs/saved_edit", "GET /v1/images/jobs/saved_edit"}
	if !slices.Equal(transport.requests, want) {
		t.Fatalf("requests = %v, want %v", transport.requests, want)
	}
	done, _, err := restarted.GetJobStatus(ctx, owner.String(), job.ID)
	if err != nil || done.Status != "succeeded" || done.VersionID == "" || done.ResultAssetID == nil {
		t.Fatalf("resumed edit did not produce an image version: %v", err)
	}
	charge := done.CreditCharge
	if charge == nil || charge.State != "captured" || charge.ChargedCredits == nil || *charge.ChargedCredits != 90 {
		t.Fatalf("wrong final charge: %+v", charge)
	}
	var versions, holds, captures int
	err = pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM image_versions WHERE job_id=$1),
		count(*) FILTER (WHERE kind='hold'), count(*) FILTER (WHERE kind='capture')
		FROM credit_entries WHERE job_id=$1`, job.ID).Scan(&versions, &holds, &captures)
	if err != nil || versions != 1 || holds != 1 || captures != 1 {
		t.Fatalf("versions=%d holds=%d captures=%d err=%v", versions, holds, captures, err)
	}
}
