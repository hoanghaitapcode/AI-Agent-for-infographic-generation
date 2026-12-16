package planning

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/images"
	"infocraft.local/api/internal/images/credentials"
	"infocraft.local/api/internal/images/imagebilling"
	"infocraft.local/api/internal/platform/dbgen"
	"infocraft.local/api/internal/testutil"
)

func TestBatchBillingFingerprint(t *testing.T) {
	in := batchInput{OutlineID: newID(), ContentHash: "hash", Version: 42}
	legacy, err := payloadHash(struct {
		OutlineID   pgtype.UUID
		ContentHash string
		Version     int64
	}{in.OutlineID, in.ContentHash, in.Version})
	if err != nil {
		t.Fatal(err)
	}
	for _, platform := range []*imagebilling.Selection{nil, {Source: imagebilling.Platform}} {
		in.ImageBilling = platform
		if got, err := in.fingerprint(); err != nil || !bytes.Equal(got, legacy) {
			t.Fatal("explicit/implicit platform billing must preserve legacy replay hashes")
		}
	}
	in.ImageBilling = &imagebilling.Selection{Source: imagebilling.User, Provider: imagebilling.OpenAI, CredentialID: newID().String()}
	if got, err := in.fingerprint(); err != nil || bytes.Equal(got, legacy) {
		t.Fatal("personal billing must change the fingerprint")
	}
	if _, err := batchBilling(dbgen.GenerationBatch{BillingSource: "user", BillingProvider: "openai"}); err == nil {
		t.Fatal("missing stored credential must not become platform billing")
	}
}

type personalBatchHarness struct {
	*batchHarness
	vault       *credentials.Vault
	store       images.AssetStore
	staging     images.StagingStore
	worker      *images.JobWorker
	requestBody map[string]any
	billing     imagebilling.Selection
	executors   map[imagebilling.Provider]images.BYOKExecutor
	personal    *scriptedImages
	unknown     bool
	rateLimited bool
}

func newPersonalBatch(t *testing.T, provider imagebilling.Provider) *personalBatchHarness {
	t.Helper()
	h := newBatchHarness(t)
	vault, err := credentials.NewVault(credentials.NewPostgresStore(h.pool), "test", map[string]string{
		"test": base64.StdEncoding.EncodeToString(make([]byte, 32)),
	})
	if err != nil {
		t.Fatal(err)
	}
	meta, err := vault.Add(h.ctx, h.sc.owner.String(), credentials.Provider(provider), "test", "fake-batch-secret")
	if err != nil {
		t.Fatal(err)
	}
	b := &personalBatchHarness{
		batchHarness: h, vault: vault, store: images.NewFileStore(t.TempDir(), "/assets/"),
		staging: images.NewFileStagingStore(t.TempDir()), personal: &scriptedImages{},
		billing:     imagebilling.Selection{Source: imagebilling.User, Provider: provider, CredentialID: meta.ID},
		executors:   map[imagebilling.Provider]images.BYOKExecutor{},
		requestBody: h.startPayload(h.approve(2), newID()),
	}
	b.requestBody["imageBilling"] = b.billing
	for _, p := range []imagebilling.Provider{imagebilling.GPTi2, imagebilling.OpenAI, imagebilling.Gemini} {
		b.executors[p] = func(ctx context.Context, key string, req images.GenerateRequest, op string) (images.ImageResult, error) {
			if p != provider || key != "fake-batch-secret" || op == "" {
				t.Fatal("wrong provider, credential or operation ID")
			}
			job, err := b.personal.Submit(ctx, req)
			if err != nil {
				return images.ImageResult{}, err
			}
			if b.rateLimited {
				return images.ImageResult{}, &images.ClassifiedError{Code: "rate_limit_exceeded", Message: key}
			}
			if b.unknown {
				return images.ImageResult{}, &images.ClassifiedError{Code: "provider_outcome_unknown", Message: key}
			}
			result, err := b.personal.Poll(ctx, job.ProviderJobID)
			return images.ImageResult{ImageBytes: result.ImageBytes, MIMEType: "image/png"}, err
		}
	}
	b.restart(false, true)
	return b
}

// Replace service, coordinator and worker together. Only PostgreSQL and the
// synthetic storage/provider fixtures survive; no external network requests.
func (b *personalBatchHarness) restart(platform, admitBatch bool) {
	r := images.NewDBRepository(b.pool)
	var adapter images.ImageAdapter
	if platform {
		adapter = b.adapter
	}
	b.images = images.NewService(b.store, adapter, r)
	b.worker = images.NewJobWorker(b.images, r, images.NewAdapterExecutor(adapter), b.store, b.staging, images.DefaultWorkerConfig())
	b.images.SetImageBilling(b.vault, b.executors, true)
	b.service, b.router = b.newService(b.images)
	b.service.SetBatchBYOKEnabled(admitBatch)
}

func (b *personalBatchHarness) runOne() {
	b.t.Helper()
	if ok, err := b.worker.ProcessOne(b.ctx); err != nil || !ok {
		b.t.Fatalf("worker processed=%v err=%v", ok, err)
	}
}

func (b *personalBatchHarness) post() *httptest.ResponseRecorder {
	b.t.Helper()
	r := b.request(b.sc, http.MethodPost, "/generation-batches", b.requestBody)
	if strings.Contains(r.Body.String(), "fake-batch-secret") {
		b.t.Fatal("credential leaked in batch response")
	}
	return r
}

func (b *personalBatchHarness) revoke() {
	b.t.Helper()
	if err := b.vault.Revoke(b.ctx, b.sc.owner.String(), b.billing.CredentialID); err != nil {
		b.t.Fatal(err)
	}
}

func TestIntegrationBatchBYOK(t *testing.T) {
	pool := testutil.Database(t)
	t.Run("migration preserves legacy rows and guards rollback", func(t *testing.T) {
		ctx := t.Context()
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(context.Background())
		raw, err := os.ReadFile("../../db/migrations/00020_batch_image_billing.sql")
		if err != nil {
			t.Fatal(err)
		}
		up, down, ok := strings.Cut(strings.ReplaceAll(string(raw), "public.", "pg_temp."), "-- +goose Down")
		if !ok {
			t.Fatal("missing down migration")
		}
		run := func(sql string) {
			t.Helper()
			if _, err := tx.Exec(ctx, sql); err != nil {
				t.Fatal(err)
			}
		}
		run("CREATE TEMP TABLE generation_batches (owner_id uuid, provider_mode text); INSERT INTO pg_temp.generation_batches VALUES (gen_random_uuid(),'mock')")
		run(up)
		var legacy bool
		if err := tx.QueryRow(ctx, "SELECT billing_source='platform' AND billing_provider='' AND billing_credential_id IS NULL FROM pg_temp.generation_batches").Scan(&legacy); err != nil || !legacy {
			t.Fatal("legacy platform batch not preserved", err)
		}
		run(down)
		run(up)
		run("INSERT INTO pg_temp.generation_batches VALUES(gen_random_uuid(),'real','user','openai',gen_random_uuid())")
		if _, err := tx.Exec(ctx, down); err == nil || !strings.Contains(err.Error(), "Cannot remove billing metadata") {
			t.Fatalf("unsafe rollback: %v", err)
		}
	})
	for _, provider := range []imagebilling.Provider{imagebilling.GPTi2, imagebilling.OpenAI, imagebilling.Gemini} {
		t.Run(string(provider), func(t *testing.T) {
			b := newPersonalBatch(t, provider)
			var workspace struct{ GenerationBatch batchCapability }
			if err := json.Unmarshal(b.request(b.sc, http.MethodGet, "/workspace", nil).Body.Bytes(), &workspace); err != nil {
				t.Fatal(err)
			}
			c := workspace.GenerationBatch
			if !c.Enabled || c.ProviderMode != "unavailable" || !slices.Contains(c.BYOKProviders, provider) {
				t.Fatalf("personal-only capability: %+v", c)
			}
			delete(b.requestBody, "imageBilling")
			assertPlanningError(t, b.post(), 503, "generation_unavailable")
			b.requestBody["imageBilling"] = b.billing
			batch := b.decode(b.post(), 202)
			if batch.ImageBilling == nil || *batch.ImageBilling != b.billing || batch.ProviderMode != "real" {
				t.Fatal("missing personal selection")
			}
			if _, err := b.pool.Exec(b.ctx, "UPDATE generation_batches SET billing_credential_id=gen_random_uuid() WHERE id=$1", batch.ID); err == nil {
				t.Fatal("accepted batch changed credentials")
			}
			b.requestBody["imageBilling"] = imagebilling.Selection{Source: imagebilling.Platform}
			assertPlanningError(t, b.post(), 409, "idempotency_conflict")
			changed := b.billing
			changed.CredentialID = newID().String()
			b.requestBody["imageBilling"] = changed
			assertPlanningError(t, b.post(), 409, "idempotency_conflict")
			b.requestBody["imageBilling"] = b.billing

			// Lose the reservation response, then disable new batches. The
			// original must replay, including the same already-reserved job.
			lossy, _ := b.newService(&lossyImages{ImageJobs: b.images, lose: 1})
			id, _ := parseID(batch.ID)
			if err := lossy.advanceBatch(b.ctx, b.sc, id); err == nil {
				t.Fatal("expected lost reservation response")
			}
			b.expect(b.get(batch.ID), "running:dispatching,pending")
			b.restart(false, false)
			if replay := b.decode(b.post(), 202); replay.ID != batch.ID {
				t.Fatal("replay allocated a new batch")
			}
			b.expect(b.advance(b.service, batch.ID), "running:generating,pending")
			b.runOne()
			b.restart(true, false) // a platform executor appearing must not switch the payer
			b.expect(b.advance(b.service, batch.ID), "running:succeeded,generating")
			b.runOne()
			done := b.advance(b.service, batch.ID)
			b.expect(done, "completed:succeeded,succeeded")
			if b.adapter.submits() != 0 || b.personal.submits() != 2 || b.count("SELECT count(*) FROM jobs WHERE project_id=$1", b.sc.project) != 2 {
				t.Fatal("lost or repeated provider call")
			}
			for i, page := range done.Pages {
				assertProcessPagePrompt(t, page, b.personal.prompts[i])
				if page.Attempt != 1 || page.Application != "none" || page.ImageJobID == nil || b.count(
					"SELECT count(*) FROM jobs WHERE id=$1 AND provider=$2 AND request_payload->'imageBilling'->>'credentialId'=$3 AND request_payload->>'imageBillingOwnerId'=$4 AND request_payload::text NOT LIKE '%fake-batch-secret%'",
					*page.ImageJobID, "byok_"+string(provider), b.billing.CredentialID, b.sc.owner.String()) != 1 {
					t.Fatalf("page %d lost billing or leaked a key", i)
				}
			}
			b.revoke()
			if replay := b.decode(b.post(), 202); replay.ID != batch.ID || replay.Status != batchCompleted || replay.ImageBilling == nil || *replay.ImageBilling != b.billing {
				t.Fatal("revoke changed replay")
			}
			b.decode(b.apply(done, 0, done.Pages[0].BaseRevision, newID()), 200)
		})
	}

	t.Run("admission and old platform replay", func(t *testing.T) {
		b := newPersonalBatch(t, imagebilling.OpenAI)
		b.restart(true, false)
		assertPlanningError(t, b.post(), 503, "generation_unavailable")
		b.restart(true, true)
		foreign, err := b.vault.Add(b.ctx, testutil.Owner(t, b.pool).String(), credentials.ProviderOpenAI, "foreign", "foreign-test-key")
		if err != nil {
			t.Fatal(err)
		}
		for _, billing := range []any{nil, map[string]string{"source": "platform", "apiKey": "fake-batch-secret"}, map[string]string{"source": "user", "provider": "openai"}} {
			b.requestBody["imageBilling"] = billing
			assertPlanningError(t, b.post(), 400, "invalid_request")
		}
		for _, billing := range []imagebilling.Selection{
			{Source: imagebilling.User, Provider: imagebilling.OpenAI, CredentialID: foreign.ID},
			{Source: imagebilling.User, Provider: imagebilling.Gemini, CredentialID: b.billing.CredentialID},
		} {
			b.requestBody["imageBilling"] = billing
			assertPlanningError(t, b.post(), 404, "image_credential_not_found")
		}
		b.requestBody["imageBilling"] = b.billing
		b.revoke()
		assertPlanningError(t, b.post(), 404, "image_credential_not_found")
		if b.artifactCount() != 1 || b.count("SELECT count(*) FROM generation_batches WHERE project_id=$1", b.sc.project) != 0 {
			t.Fatal("rejected start allocated output")
		}

		delete(b.requestBody, "imageBilling")
		batch := b.decode(b.post(), 202)
		b.requestBody["imageBilling"] = imagebilling.Selection{Source: imagebilling.Platform}
		if replay := b.decode(b.post(), 202); replay.ID != batch.ID || replay.ImageBilling != nil {
			t.Fatal("legacy platform replay changed")
		}
		b.advance(b.service, batch.ID)
		b.runOne()
		b.restart(true, true)
		b.advance(b.service, batch.ID)
		b.runOne()
		b.expect(b.advance(b.service, batch.ID), "completed:succeeded,succeeded")
		if b.adapter.submits() != 2 || b.personal.submits() != 0 {
			t.Fatal("platform batch changed billing")
		}
	})

	t.Run("revoked between pages", func(t *testing.T) {
		b := newPersonalBatch(t, imagebilling.OpenAI)
		batch := b.decode(b.post(), 202)
		b.advance(b.service, batch.ID)
		b.runOne()
		b.revoke()
		b.restart(true, true)
		failed := b.advance(b.service, batch.ID)
		b.expect(failed, "needs_attention:succeeded,failed")
		p := failed.Pages[1]
		if p.Error == nil || p.Error.Code != "image_credential_not_found" || p.Error.Retryable || p.ImageJobID != nil ||
			b.personal.submits() != 1 || b.adapter.submits() != 0 {
			t.Fatal("revoked page did not fail closed")
		}
	})

	t.Run("revoked after reservation", func(t *testing.T) {
		b := newPersonalBatch(t, imagebilling.OpenAI)
		batch := b.decode(b.post(), 202)
		b.advance(b.service, batch.ID)
		b.revoke()
		b.restart(true, true)
		b.runOne()
		failed := b.advance(b.service, batch.ID)
		b.expect(failed, "needs_attention:failed,pending")
		if failed.Pages[0].Error == nil || failed.Pages[0].Error.Code != "image_credential_not_found" ||
			b.personal.submits() != 0 || b.adapter.submits() != 0 {
			t.Fatal("worker did not recheck revoked credential")
		}
	})

	t.Run("explicit retry retains payer", func(t *testing.T) {
		b := newPersonalBatch(t, imagebilling.Gemini)
		b.rateLimited = true
		batch := b.decode(b.post(), 202)
		b.advance(b.service, batch.ID)
		b.runOne()
		failed := b.advance(b.service, batch.ID)
		b.expect(failed, "needs_attention:failed,pending")
		if failed.Pages[0].Error == nil || !failed.Pages[0].Error.Retryable || failed.Pages[0].Error.Code != "rate_limit_exceeded" {
			t.Fatal("missing retryable failure")
		}
		b.rateLimited = false
		b.restart(true, false)
		retried := b.decode(b.control(batch.ID, "retry_page", "page-1"), 200)
		if retried.ImageBilling == nil || *retried.ImageBilling != b.billing {
			t.Fatal("retry changed payer")
		}
		b.advance(b.service, batch.ID)
		b.runOne()
		b.advance(b.service, batch.ID)
		b.runOne()
		done := b.advance(b.service, batch.ID)
		b.expect(done, "completed:succeeded,succeeded")
		if done.Pages[0].Attempt != 2 || b.adapter.submits() != 0 || b.personal.submits() != 3 {
			t.Fatal("unexpected retry dispatch")
		}
	})
	t.Run("unknown outcome blocks retry", func(t *testing.T) {
		b := newPersonalBatch(t, imagebilling.OpenAI)
		b.unknown = true
		batch := b.decode(b.post(), 202)
		b.advance(b.service, batch.ID)
		b.runOne()
		b.restart(true, true)
		b.expect(b.advance(b.service, batch.ID), "needs_attention:unknown,pending")
		assertPlanningError(t, b.control(batch.ID, "retry_page", "page-1"), 409, "unknown_outcome_pending")
		b.expect(b.advance(b.service, batch.ID), "needs_attention:unknown,pending")
		if b.personal.submits() != 1 || b.adapter.submits() != 0 {
			t.Fatal("replayed ambiguous request")
		}
	})
}
