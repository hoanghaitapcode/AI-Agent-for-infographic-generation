package images

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/images/credentials"
	"infocraft.local/api/internal/images/imagebilling"
	"infocraft.local/api/internal/platform/dbgen"
)

const byokDoc = `{"revision":1,"elements":[{"id":"target","kind":"image","locks":{"content":false}}]}`

type fakeBillingVault struct {
	owner, id, apiKey        string
	provider                 credentials.Provider
	revoked                  bool
	validations, resolutions int
}

func (v *fakeBillingVault) matches(owner string, provider credentials.Provider, id string) bool {
	return !v.revoked && v.owner == owner && v.provider == provider && v.id == id
}
func (v *fakeBillingVault) Validate(_ context.Context, owner string, provider credentials.Provider, id string) error {
	v.validations++
	if v.matches(owner, provider, id) {
		return nil
	}
	return credentials.ErrNotFound
}
func (v *fakeBillingVault) Resolve(_ context.Context, owner string, provider credentials.Provider, id string) (string, error) {
	v.resolutions++
	if v.matches(owner, provider, id) {
		return v.apiKey, nil
	}
	return "", credentials.ErrNotFound
}

type noPlatformExecutor struct {
	calls int
}

func (e *noPlatformExecutor) Execute(context.Context, GenerateRequest, string) (ImageResult, error) {
	e.calls++
	return ImageResult{}, errors.New("platform must not execute a personal job")
}

func byokSetup(t *testing.T) (*Service, *MemoryRepository, *JobWorker, *fakeBillingVault, *noPlatformExecutor, GenerateImageParams) {
	t.Helper()
	repo := NewMemoryRepository()
	repo.SetProjectOwner("project", "owner")
	repo.SetDocument("project", "artifact", []byte(byokDoc))
	store := NewFileStore(t.TempDir(), "/api/v1/assets/")
	service := NewService(store, nil, repo) // no platform provider, by design
	platform := &noPlatformExecutor{}
	worker := NewJobWorker(service, repo, platform, store, NewFileStagingStore(t.TempDir()), WorkerConfig{})
	vault := &fakeBillingVault{owner: "owner", provider: credentials.ProviderOpenAI, apiKey: "fake-plaintext-key", id: "account-credential-id"}
	params := GenerateImageParams{
		OwnerID: "owner", ProjectID: "project", ArtifactID: "artifact", TargetID: "target",
		BaseRevision: 1, Prompt: "Vẽ cây", IdempotencyKey: "request-key",
		ImageBilling: &imagebilling.Selection{Source: imagebilling.User, Provider: imagebilling.OpenAI, CredentialID: vault.id},
	}
	return service, repo, worker, vault, platform, params
}

func TestBYOKReplayUsesFrozenOptionsBeforeCredentialAndCapabilityChecks(t *testing.T) {
	ctx := context.Background()
	svc, repo, _, vault, platform, params := byokSetup(t)
	svc.SetImageBilling(vault, map[imagebilling.Provider]BYOKExecutor{
		imagebilling.OpenAI: func(context.Context, string, GenerateRequest, string) (ImageResult, error) {
			t.Fatal("submit handler must not call provider")
			return ImageResult{}, nil
		},
	}, true)
	params.Size, params.Quality = "1024x1024", "low"
	first, err := svc.GenerateImageAdvanced(ctx, params)
	if err != nil || first.Status != "queued" || !strings.HasPrefix(first.RequestFingerprint, "v2:") || first.ProviderMode != "real" {
		t.Fatalf("new job: %+v %v", first, err)
	}
	vault.revoked = true
	svc.SetImageBilling(nil, nil, false) // simulated restart with BYOK no longer enabled
	replayed, err := svc.GenerateImageAdvanced(ctx, params)
	if err != nil || replayed.ID != first.ID || vault.validations != 1 || vault.resolutions != 0 {
		t.Fatalf("replay: %+v %v, validates %d", replayed, err, vault.validations)
	}
	for _, edit := range []func(*GenerateImageParams){
		func(p *GenerateImageParams) { p.Size = "1536x1024" },
		func(p *GenerateImageParams) { p.Quality = "high" },
		func(p *GenerateImageParams) { p.ImageBilling = nil },
		func(p *GenerateImageParams) {
			p.ImageBilling = &imagebilling.Selection{Source: imagebilling.User, Provider: imagebilling.OpenAI, CredentialID: "another"}
		},
		func(p *GenerateImageParams) {
			p.ImageBilling = &imagebilling.Selection{Source: imagebilling.User, Provider: imagebilling.Gemini, CredentialID: vault.id}
		},
	} {
		changed := params
		edit(&changed)
		if _, err := svc.GenerateImageAdvanced(ctx, changed); !errors.Is(err, ErrIdempotencyConflict) {
			t.Fatalf("changed frozen request: %v", err)
		}
	}
	newAttempt := params
	newAttempt.IdempotencyKey = "new-request"
	if _, err := svc.GenerateImageAdvanced(ctx, newAttempt); !errors.Is(err, ErrProviderUnavailable) {
		t.Fatalf("unavailable new attempt: %v", err)
	}
	if len(repo.AllJobs()) != 1 || platform.calls != 0 {
		t.Fatal("replay created work or used platform")
	}
	public, err := json.Marshal(first)
	if err != nil || bytes.Contains(public, []byte(vault.id)) || bytes.Contains(public, []byte(vault.apiKey)) || bytes.Contains(public, []byte("imageBillingOwnerId")) {
		t.Fatalf("private binding exposed in job JSON: %v", err)
	}
}

func TestLegacyPlatformReplayDoesNotRequireAProviderOrAllowPrivateSwitch(t *testing.T) {
	ctx := context.Background()
	svc, repo, _, _, _, params := byokSetup(t)
	prompt := params.Prompt
	res, err := repo.ReserveGeneration(ctx, GenerationScope{OwnerID: params.OwnerID, ProjectID: params.ProjectID}, NormalizedGenerationInput{
		ArtifactID: params.ArtifactID, TargetID: params.TargetID, BaseRevision: params.BaseRevision,
		Prompt: prompt, IdempotencyKey: params.IdempotencyKey,
		Fingerprint: computeRequestFingerprint(params.ProjectID, params.ArtifactID, params.TargetID, params.BaseRevision, prompt),
	}, ProviderInfo{ProviderName: "mock", ProviderMode: "mock"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GenerateImageAdvanced(ctx, params); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("switching old job to personal: %v", err)
	}
	for _, selection := range []*imagebilling.Selection{nil, {Source: imagebilling.Platform}} {
		params.ImageBilling = selection
		got, err := svc.GenerateImageAdvanced(ctx, params)
		if err != nil || got.ID != res.Job.ID {
			t.Fatalf("legacy platform replay: %v", err)
		}
	}
	params.Size = "1024x1024"
	if _, err := svc.GenerateImageAdvanced(ctx, params); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("legacy size change: %v", err)
	}
}

func TestBYOKWorkerExecutesOnlyBoundKeyAndNeverRetriesAmbiguous(t *testing.T) {
	for _, mode := range []string{"success", "revoked", "ownership_changed", "timeout"} {
		t.Run(mode, func(t *testing.T) {
			ctx := context.Background()
			svc, repo, worker, vault, platform, params := byokSetup(t)
			var calls int
			var fixture bytes.Buffer
			if err := png.Encode(&fixture, image.NewRGBA(image.Rect(0, 0, 50, 50))); err != nil {
				t.Fatal(err)
			}
			svc.SetImageBilling(vault, map[imagebilling.Provider]BYOKExecutor{
				imagebilling.OpenAI: func(_ context.Context, secret string, req GenerateRequest, providerKey string) (ImageResult, error) {
					calls++
					if secret != vault.apiKey || req.Prompt != params.Prompt || providerKey == "" || req.IdempotencyKey != providerKey || providerKey == secret {
						t.Fatal("wrong execution identity or payload")
					}
					if mode == "timeout" {
						return ImageResult{}, &ClassifiedError{Code: "provider_timeout", Message: "upstream echoed " + secret}
					}
					return ImageResult{ImageBytes: fixture.Bytes(), MIMEType: "image/png"}, nil
				},
			}, true)
			job, err := svc.GenerateImageAdvanced(ctx, params)
			if err != nil {
				t.Fatal(err)
			}
			if mode == "revoked" {
				vault.revoked = true
			}
			if mode == "ownership_changed" {
				repo.SetProjectOwner("project", "different-owner")
			}
			if done, err := worker.ProcessOne(ctx); !done || err != nil {
				t.Fatalf("process: %v %v", done, err)
			}
			if done, err := worker.ProcessOne(ctx); done || err != nil {
				t.Fatalf("unexpected second dispatch: %v %v", done, err)
			}
			got, err := repo.GetJobByID(ctx, job.ID)
			if err != nil || platform.calls != 0 {
				t.Fatalf("job query or platform dispatch: %v %d", err, platform.calls)
			}
			switch mode {
			case "success":
				if calls != 1 || got.Status != "succeeded" || got.ResultAssetID == nil {
					t.Fatalf("job did not publish result: %+v", got)
				}
			case "timeout":
				if calls != 1 || got.Status != "failed" || got.ErrorCode == nil || *got.ErrorCode != "provider_outcome_unknown" || got.Retryable || strings.Contains(got.ErrorMessage, vault.apiKey) {
					t.Fatalf("unexpected ambiguous result: %+v", got)
				}
			default:
				if calls != 0 || got.Status != "failed" || got.ErrorCode == nil || *got.ErrorCode != "image_credential_not_found" {
					t.Fatalf("invalid credential dispatched: %+v", got)
				}
			}
		})
	}
}

func TestBYOKCannotReserveWithoutWorkerOrVerifyAnotherOwnerCredential(t *testing.T) {
	ctx := context.Background()
	svc, repo, worker, vault, _, params := byokSetup(t)
	svc.SetImageBilling(vault, map[imagebilling.Provider]BYOKExecutor{
		imagebilling.OpenAI: func(context.Context, string, GenerateRequest, string) (ImageResult, error) {
			t.Fatal("no calls expected")
			return ImageResult{}, nil
		},
	}, true)
	svc.SetWorker(nil)
	if _, err := svc.GenerateImageAdvanced(ctx, params); !errors.Is(err, ErrProviderUnavailable) {
		t.Fatalf("without worker: %v", err)
	}
	svc.SetWorker(worker)
	vault.owner = "different-owner"
	if _, err := svc.GenerateImageAdvanced(ctx, params); !errors.Is(err, ErrImageCredentialNotFound) {
		t.Fatalf("foreign key: %v", err)
	}
	if len(repo.AllJobs()) != 0 || vault.resolutions != 0 {
		t.Fatal("invalid credential created job or decrypted key")
	}
}

func TestBYOKJobMappingFailsClosedAndRequiresPrivateProviderMarker(t *testing.T) {
	row := dbgen.Job{
		Provider:           "byok_openai",
		RequestPayload:     []byte(`{"prompt":"Infographic","size":"1024x1024","quality":"low","providerMode":"real","imageBilling":{"source":"user","provider":"openai","credentialId":"credential"},"imageBillingOwnerId":"owner"}`),
		RequestFingerprint: pgtype.Text{String: "v2:synthetic", Valid: true},
	}
	got := mapDBJobToJob(row)
	if !got.isBYOK() || got.billingInvalid || got.billing.Provider != imagebilling.OpenAI || got.billing.CredentialID != "credential" ||
		got.billingOwnerID != "owner" || got.Size != "1024x1024" || got.Quality != "low" || got.ProviderMode != "real" {
		t.Fatal("persisted private job did not retain binding")
	}
	row.Provider = "gpti2" // mismatched durable marker must not permit fallback.
	if invalid := mapDBJobToJob(row); !invalid.isBYOK() || !invalid.billingInvalid {
		t.Fatal("mismatched marker did not fail closed")
	}
	row.Provider = "byok_openai"
	row.RequestPayload = []byte(`{"prompt":"Infographic"}`)
	if invalid := mapDBJobToJob(row); !invalid.isBYOK() || !invalid.billingInvalid {
		t.Fatal("missing binding did not fail closed")
	}
}

func TestImageBillingHTTPRejectsExplicitNullAndRawCredentials(t *testing.T) {
	svc, _, _, _, _, _ := byokSetup(t)
	router := chi.NewRouter()
	router.Post("/projects/{id}/images/generate", NewHandler(svc).GenerateImageHandler)
	for _, input := range []string{`null`, `{"source":"platform","apiKey":"secret-not-for-job"}`} {
		response := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, "/projects/00000000-0000-0000-0000-000000000001/images/generate",
			strings.NewReader(`{"targetId":"target","imageBilling":`+input+`}`))
		router.ServeHTTP(response, r)
		if response.Code != http.StatusBadRequest || strings.Contains(response.Body.String(), "secret-not-for-job") {
			t.Fatalf("invalid billing request: %d %s", response.Code, response.Body)
		}
	}
}

func TestBYOKDisabledAdmissionDrainsWithoutChangingPayer(t *testing.T) {
	ctx := context.Background()
	svc, repo, worker, vault, platform, params := byokSetup(t)
	var fixture bytes.Buffer
	if err := png.Encode(&fixture, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	calls := 0
	executors := map[imagebilling.Provider]BYOKExecutor{
		imagebilling.OpenAI: func(_ context.Context, key string, _ GenerateRequest, _ string) (ImageResult, error) {
			if key != vault.apiKey {
				t.Fatal("job payer changed")
			}
			calls++
			return ImageResult{ImageBytes: fixture.Bytes(), MIMEType: "image/png"}, nil
		},
	}
	svc.SetImageBilling(vault, executors, true)
	reserved, err := svc.GenerateImageAdvanced(ctx, params)
	if err != nil {
		t.Fatal(err)
	}

	svc.SetImageBilling(vault, executors, false)
	if len(svc.ImageBillingProviders()) != 0 {
		t.Fatal("paused providers advertised for new jobs")
	}
	fresh := params
	fresh.IdempotencyKey = "new-job-while-disabled"
	if _, err := svc.GenerateImageAdvanced(ctx, fresh); !errors.Is(err, ErrProviderUnavailable) {
		t.Fatalf("fresh job accepted while disabled: %v", err)
	}
	if replay, err := svc.GenerateImageAdvanced(ctx, params); err != nil || replay.ID != reserved.ID {
		t.Fatalf("same-key replay no longer returns reserved job: %v", err)
	}
	if processed, err := worker.ProcessOne(ctx); !processed || err != nil {
		t.Fatalf("cannot drain reserved job: %v", err)
	}
	completed, err := repo.GetJobByID(ctx, reserved.ID)
	if err != nil || completed.Status != "succeeded" || calls != 1 || platform.calls != 0 || len(repo.AllJobs()) != 1 {
		t.Fatalf("drain did not complete exactly one bound job: job=%+v err=%v providerCalls=%d platformCalls=%d",
			completed, err, calls, platform.calls)
	}
}
