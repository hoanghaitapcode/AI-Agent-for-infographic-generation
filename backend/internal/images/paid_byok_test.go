package images

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/billing"
	"infocraft.local/api/internal/images/credentials"
	"infocraft.local/api/internal/images/imagebilling"
	"infocraft.local/api/internal/platform/identity"
	"infocraft.local/api/internal/promptpipeline"
)

func TestWalletDisabledSpendingDoesNotBlockGPTi2BYOK(t *testing.T) {
	svc, repo, worker, vault, platform, p := byokSetup(t)
	// The wallet cannot read a balance, issue a quote, or charge an image.
	svc.SetBilling(billing.New(nil, billing.Config{}))
	svc.SetProviderMode("real")
	p.web = true
	vault.provider = credentials.ProviderGPTi2
	p.ImageBilling.Provider = imagebilling.GPTi2
	var calls int
	svc.SetImageBilling(vault, map[imagebilling.Provider]BYOKExecutor{
		imagebilling.GPTi2: func(_ context.Context, key string, r GenerateRequest, _ string) (ImageResult, error) {
			calls++
			if r.OnAccepted != nil || key != vault.apiKey {
				t.Fatal("dispatched with wrong billing source")
			}
			return ImageResult{}, errors.New("synthetic failure")
		},
	}, true)
	ctx := context.Background()
	p.QuoteToken = "unrelated"
	if _, err := svc.GenerateImageAdvanced(ctx, p); !errors.Is(err, billing.InvalidRequest) {
		t.Fatalf("accepted wallet token for BYOK: %v", err)
	}
	p.QuoteToken = ""
	job, err := svc.GenerateImageAdvanced(ctx, p)
	if err != nil || job.CreditCharge != nil {
		t.Fatalf("BYOK blocked or charged: %v %v", err, job)
	}
	if ok, err := worker.ProcessOne(ctx); !ok || err != nil {
		t.Fatalf("no BYOK dispatch: %t %v", ok, err)
	}
	if calls != 1 || platform.calls != 0 || len(repo.AllJobs()) != 1 {
		t.Fatal("failed private request was resubmitted or fell back to platform")
	}
}

func TestPaidQuotePreparationNeverCallsAnalyzer(t *testing.T) {
	var owner pgtype.UUID
	if err := owner.Scan("10000000-0000-0000-0000-000000000001"); err != nil {
		t.Fatal(err)
	}
	ctx := identity.WithUserID(context.Background(), owner)
	repo := NewMemoryRepository()
	project, artifact := "20000000-0000-0000-0000-000000000001", "30000000-0000-0000-0000-000000000001"
	repo.SetProjectOwner(project, owner.String())
	repo.SetDocument(project, artifact, []byte(byokDoc))
	svc := NewService(nil, nil, repo)
	svc.SetProviderMode("real")
	svc.SetBilling(billing.New(nil, billing.Config{}))
	analyzer := &studioCountingAnalyzer{}
	svc.SetDesignCache(promptpipeline.NewDesignCache(nil, analyzer))
	h := NewHandler(svc)
	in := map[string]any{"targetId": "target", "baseRevision": 1, "locale": "vi", "prompt": "Vẽ cây"}
	request := func() ([]billing.Item, error) {
		body, _ := json.Marshal(in)
		return h.PrepareQuote(ctx, billing.Request{Operation: "generate", ProjectID: project, ArtifactID: artifact, Input: body})
	}
	if _, err := request(); err == nil {
		t.Fatal("missing design snapshot should not trigger inference at quote time")
	}
	in["contentMode"] = "quick"
	items, err := request()
	if err != nil || len(items) != 1 || !items[0].Compiled || items[0].Prompt == in["prompt"] {
		t.Fatalf("quick prompt not prepared: %+v %v", items, err)
	}
	delete(in, "locale")
	in["analysisId"] = "invalid"
	if _, err := request(); !errors.Is(err, billing.InvalidRequest) {
		t.Fatalf("invalid analysis ID: %v", err)
	}
	in["analysisId"] = "40000000-0000-0000-0000-000000000001"
	implicit, err := request()
	if err != nil || len(implicit) != 1 {
		t.Fatalf("analysis quote: %v", err)
	}
	in["locale"] = "en"
	explicit, err := request()
	if err != nil || len(explicit) != 1 || implicit[0].Binding != explicit[0].Binding || implicit[0].Prompt != explicit[0].Prompt {
		t.Fatalf("analysis must default to English: %v", err)
	}
	for _, key := range []string{"targetElementId", "artifactId", "model", "imageBilling", "credentialId", "quoteToken", "idempotencyKey", "priceVnd"} {
		in[key] = "override"
		if _, err := request(); !errors.Is(err, billing.InvalidRequest) {
			t.Fatalf("%s: %v", key, err)
		}
		delete(in, key)
	}
	if analyzer.calls != 0 || len(repo.AllJobs()) != 0 {
		t.Fatal("quoting performed work with side effects")
	}
}
