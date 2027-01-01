package planning

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"infocraft.local/api/internal/artifacts"
	"infocraft.local/api/internal/billing"
	"infocraft.local/api/internal/billing/testkit"
	"infocraft.local/api/internal/images"
	"infocraft.local/api/internal/images/imagebilling"
	"infocraft.local/api/internal/platform/identity"
	"infocraft.local/api/internal/projects"
)

func TestBatchQuoteRequest(t *testing.T) {
	router := chi.NewRouter()
	NewService(nil, true, MockAnalysisProvider{}).Routes(router)
	sc := scope{newID(), newID(), newID()}
	for _, token := range []any{nil, 42, "", "  ", "token-for-platform"} {
		body := map[string]any{
			"approvedOutlineId": newID(), "contentHash": "approved", "baseWorkspaceVersion": 1, "idempotencyKey": newID(),
			"quoteToken": token, "imageBilling": map[string]any{"source": "user", "provider": "gpti2", "credentialId": newID()},
		}
		resp := planningTestRequest(t, t.Context(), router, sc, http.MethodPost, "/generation-batches", body)
		assertPlanningError(t, resp, http.StatusBadRequest, "invalid_request")
	}
}

func TestBatchQuoteRejectsProviderAndPriceOverrides(t *testing.T) {
	s := NewService(nil, true, MockAnalysisProvider{})
	ctx := identity.WithUserID(t.Context(), newID())
	for _, name := range []string{"imageBilling", "quoteToken", "model", "quality", "priceVnd", "idempotencyKey"} {
		input, err := json.Marshal(map[string]any{
			"approvedOutlineId": newID(), "baseWorkspaceVersion": 1, "contentHash": "approved", name: "surprise",
		})
		if err != nil {
			t.Fatal(err)
		}
		_, err = s.PrepareBatchQuote(ctx, billing.Request{ProjectID: newID().String(), ArtifactID: newID().String(), Operation: "batch", Input: input})
		var issue *billing.Error
		if !errors.As(err, &issue) || issue.Code != "invalid_request" {
			t.Fatalf("expected invalid_request for %s, got %v", name, err)
		}
	}
}

func TestBatchQuoteStyleAdmission(t *testing.T) {
	// Without an image provider, valid requests reach the availability check.
	ctx := identity.WithUserID(t.Context(), newID())
	for _, test := range []struct {
		name    string
		enabled bool
		styleID string
		want    string
	}{
		{"empty style", true, "", "generation_unavailable"},
		{"empty style when disabled", false, "", "generation_unavailable"},
		{"known style", true, "chalkboard", "generation_unavailable"},
		{"disabled style", false, "chalkboard", "invalid_request"},
		{"unknown style", true, "unknown-style", "invalid_request"},
	} {
		t.Run(test.name, func(t *testing.T) {
			s := NewService(nil, true, MockAnalysisProvider{})
			s.SetBatchStylesEnabled(test.enabled)
			input, err := json.Marshal(map[string]any{
				"approvedOutlineId": newID(), "baseWorkspaceVersion": 1, "contentHash": "approved", "styleId": test.styleID,
			})
			if err != nil {
				t.Fatal(err)
			}
			_, err = s.PrepareBatchQuote(ctx, billing.Request{ProjectID: newID().String(), ArtifactID: newID().String(), Operation: "batch", Input: input})
			var issue *billing.Error
			if !errors.As(err, &issue) || issue.Code != test.want {
				t.Fatalf("expected %s, got %v", test.want, err)
			}
		})
	}
}

func TestIntegrationPersonalBatchWithSpendingDisabled(t *testing.T) {
	b := newPersonalBatch(t, imagebilling.GPTi2)
	b.restart(true, true)
	wallet := billing.New(b.pool, billing.Config{SpendingEnabled: false})
	b.images.SetProviderMode("real")
	b.images.SetBilling(wallet)
	b.service.SetBilling(wallet)
	batch := b.decode(b.post(), 202)
	for range batch.Pages {
		b.advance(b.service, batch.ID)
		b.runOne()
	}
	done := b.advance(b.service, batch.ID)
	b.expect(done, "completed:succeeded,succeeded")
	if b.adapter.submits() != 0 || b.personal.submits() != 2 {
		t.Fatal("personal batch changed billing source")
	}
	for _, page := range done.Pages {
		job, _, err := b.images.GetJobStatus(b.ctx, b.sc.owner.String(), *page.ImageJobID)
		if err != nil || job.CreditCharge != nil {
			t.Fatalf("personal page incorrectly billed: %v", err)
		}
	}
}

func TestIntegrationActiveBatchProtectsSourceAndOutputs(t *testing.T) {
	h := newBatchHarness(t)
	wallet := testkit.Service(h.pool)
	h.service.SetBilling(wallet)
	docs, project := artifacts.NewService(h.pool), projects.NewService(h.pool)
	docs.SetBilling(wallet)
	project.SetBilling(wallet)
	batch := h.start(1)
	output, _ := parseID(batch.Pages[0].OutputArtifactID)
	for _, state := range []string{"running", "paused"} {
		if state == "paused" {
			h.decode(h.control(batch.ID, "pause", nil), 200)
		}
		if err := docs.Delete(h.ctx, h.sc.owner, h.sc.project, h.sc.artifact); !errors.Is(err, billing.InProgress) {
			t.Fatalf("delete %s batch source: %v", state, err)
		}
		if err := docs.Delete(h.ctx, h.sc.owner, h.sc.project, output); !errors.Is(err, billing.InProgress) {
			t.Fatalf("delete %s batch page: %v", state, err)
		}
		if err := project.Delete(h.ctx, h.sc.owner, h.sc.project); !errors.Is(err, billing.InProgress) {
			t.Fatalf("delete %s batch project: %v", state, err)
		}
	}
	h.decode(h.control(batch.ID, "abandon", nil), 200)
	if err := project.Delete(h.ctx, h.sc.owner, h.sc.project); err != nil {
		t.Fatalf("abandoned batch still blocking deletion: %v", err)
	}
}

func TestIntegrationBatchQuote(t *testing.T) {
	h := newBatchHarness(t)
	wallet := testkit.Service(h.pool)
	h.service.SetBilling(wallet)
	store := images.NewFileStore(t.TempDir(), "/api/v1/assets/")
	repo := images.NewDBRepository(h.pool)
	h.images = images.NewService(store, h.adapter, repo)
	h.images.SetBilling(wallet)
	executor := &batchPaymentExecutor{adapter: h.adapter}
	worker := images.NewJobWorker(h.images, repo, executor, store, images.NewFileStagingStore(t.TempDir()), images.DefaultWorkerConfig())
	h.service.EnableGenerationBatches(h.images, h.outlines)
	payload := h.startPayload(h.approve(2), newID())
	post := func() *httptest.ResponseRecorder {
		return h.request(h.sc, http.MethodPost, "/generation-batches", payload)
	}
	payload["quoteToken"] = "unexpected-mock-token"
	assertPlanningError(t, post(), 400, "invalid_request")
	delete(payload, "quoteToken")
	h.images.SetProviderMode("real")
	assertPlanningError(t, post(), 400, "quote_required")

	ctx := identity.WithUserID(h.ctx, h.sc.owner)
	key := payload["idempotencyKey"]
	delete(payload, "idempotencyKey")
	input, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	payload["idempotencyKey"] = key
	items, err := h.service.PrepareBatchQuote(ctx, billing.Request{ProjectID: h.sc.project.String(), ArtifactID: h.sc.artifact.String(), Operation: "batch", Input: input})
	if err != nil || len(items) != 2 || items[0].Binding == items[1].Binding || !items[0].Compiled {
		t.Fatalf("expected two distinct compiled page items, got %d (%v)", len(items), err)
	}
	quote, err := wallet.Quote(ctx, h.sc.owner.String(), h.sc.project.String(), "batch", items)
	if err != nil {
		t.Fatal(err)
	}
	payload["quoteToken"] = quote.QuoteToken
	payload["styleId"] = "chalkboard"
	assertPlanningError(t, post(), 409, "quote_mismatch")
	delete(payload, "styleId")
	assertPlanningError(t, post(), 409, "insufficient_credits")
	if h.artifactCount() != 1 || h.adapter.submits() != 0 {
		t.Fatal("quote or denied start created output artifacts or called the provider")
	}
	testkit.Fund(t, h.pool, h.sc.owner, quote.Lines[0].Credits)
	batch := h.decode(post(), http.StatusAccepted)
	h.expect(batch, "running:pending,pending")
	payload["quoteToken"] = "expired-or-rotated"
	if replay := h.decode(post(), http.StatusAccepted); replay.ID != batch.ID {
		t.Fatal("replay duplicated the batch")
	}
	runPage := func(cost int64) {
		t.Helper()
		executor.cost = cost
		if ok, err := worker.ProcessOne(ctx); err != nil || !ok {
			t.Fatalf("paid page worker processed=%v err=%v", ok, err)
		}
	}
	// A crash after the hold and job commit must replay the same reservation.
	lossy, _ := h.newService(&lossyImages{ImageJobs: h.images, lose: 1})
	lossy.SetBilling(wallet)
	batchID, _ := parseID(batch.ID)
	if err := lossy.advanceBatch(ctx, h.sc, batchID); err == nil {
		t.Fatal("expected a lost reservation response")
	}
	h.expect(h.get(batch.ID), "running:dispatching,pending")
	h.expect(h.advance(h.service, batch.ID), "running:generating,pending")
	runPage(quote.Lines[0].Credits)
	stopped := h.advance(h.service, batch.ID)
	h.expect(stopped, "needs_attention:succeeded,failed")
	failed := stopped.Pages[1]
	if failed.Error == nil || failed.Error.Code != "insufficient_credits" || !failed.Error.Retryable ||
		failed.Attempt != 0 || failed.ImageJobID != nil || failed.IdempotencyKey == nil {
		t.Fatalf("denied page charged or consumed an attempt: %+v", failed)
	}
	// Repeated denials cannot exhaust the provider's retry budget.
	for range batchMaxAttempts {
		h.decode(h.control(batch.ID, "retry_page", failed.PageID), 200)
		denied := h.advance(h.service, batch.ID)
		h.expect(denied, "needs_attention:succeeded,failed")
		if denied.Pages[1].Attempt != 0 || *denied.Pages[1].IdempotencyKey == *failed.IdempotencyKey {
			t.Fatal("denied page reused a stale key or consumed a provider attempt")
		}
		failed = denied.Pages[1]
	}
	testkit.Fund(t, h.pool, h.sc.owner, quote.Lines[1].Credits)
	// A restarted coordinator cannot auto-retry a page just because funds arrived.
	restarted, _ := h.newService(h.images)
	restarted.SetBilling(wallet)
	h.expect(h.advance(restarted, batch.ID), "needs_attention:succeeded,failed")
	h.decode(h.control(batch.ID, "retry_page", failed.PageID), 200)
	retry := h.advance(restarted, batch.ID)
	h.expect(retry, "running:succeeded,generating")
	if *retry.Pages[1].IdempotencyKey == *failed.IdempotencyKey || retry.Pages[1].Attempt != 1 {
		t.Fatal("retry must use a new dispatch key without spending a provider attempt on the rejection")
	}
	runPage(quote.Lines[1].Credits)
	completed := h.advance(restarted, batch.ID)
	h.expect(completed, "completed:succeeded,succeeded")
	if h.adapter.submits() != 2 {
		t.Fatalf("provider received %d calls", h.adapter.submits())
	}
	for index, page := range completed.Pages {
		job, _, err := h.images.GetJobStatus(h.ctx, h.sc.owner.String(), *page.ImageJobID)
		if err != nil || job.CreditCharge == nil || job.CreditCharge.State != "captured" ||
			job.CreditCharge.ChargedCredits == nil || *job.CreditCharge.ChargedCredits != quote.Lines[index].Credits {
			t.Fatalf("page %d not charged at its authorized price: %v", index, err)
		}
	}
}

type batchPaymentExecutor struct {
	adapter *scriptedImages
	cost    int64
}

func (e *batchPaymentExecutor) Execute(ctx context.Context, req images.GenerateRequest, key string) (images.ImageResult, error) {
	if req.OnAccepted == nil || key == "" || !req.Compiled {
		return images.ImageResult{}, errors.New("missing paid batch context")
	}
	submitted, err := e.adapter.Submit(ctx, req)
	if err != nil {
		return images.ImageResult{}, err
	}
	id := "batch-test-" + newID().String()
	if err := req.OnAccepted(id, &e.cost); err != nil {
		return images.ImageResult{}, err
	}
	result, err := e.adapter.Poll(ctx, submitted.ProviderJobID)
	return images.ImageResult{
		ProviderJobID: id, ActualProviderJobID: id, FinalPriceVND: &e.cost, SubmittedPriceVND: &e.cost,
		ImageBytes: result.ImageBytes, MIMEType: "image/png",
	}, err
}
