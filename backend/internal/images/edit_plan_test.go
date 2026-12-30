package images_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"infocraft.local/api/internal/billing"
	"infocraft.local/api/internal/images"
	"infocraft.local/api/internal/platform/identity"
)

func TestEditQuoteMatchesDispatch(t *testing.T) {
	owner := editTestUUID(t, "10000000-0000-0000-0000-000000000001")
	project := editTestUUID(t, "20000000-0000-0000-0000-000000000001")
	const artifact = "30000000-0000-0000-0000-000000000001"
	ctx := identity.WithUserID(t.Context(), owner)
	repo := images.NewMemoryRepository()
	repo.SetProjectOwner(project.String(), owner.String())
	repo.SetDocument(project.String(), artifact, nil)
	store := images.NewFileStore(t.TempDir(), "/assets/")
	svc := images.NewService(store, nil, repo)
	svc.SetProviderMode("real")
	svc.SetBilling(billing.New(nil, billing.Config{}))
	editor := &recordingImageEditor{result: createValidPNG(12, 12)}
	worker := images.NewJobWorker(svc, repo, editor, store, images.NewFileStagingStore(t.TempDir()), images.DefaultWorkerConfig())
	source := editTestUpload(t, svc, owner, project, createValidPNG(64, 48))
	reference := editTestUpload(t, svc, owner, project, createValidPNG(16, 16))
	region := images.EditRegion{Right: 5000, Bottom: 5000, Composition: &images.Composition{
		Mode: "references", AssetIDs: []string{reference},
	}}
	body := map[string]any{"prompt": "Recolor", "sourceAssetId": source, "region": region}
	handler := images.NewHandler(svc)
	quote := func() ([]billing.Item, error) {
		t.Helper()
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		return handler.PrepareQuote(ctx, billing.Request{Operation: "edit", ProjectID: project.String(), ArtifactID: artifact, Input: raw})
	}
	for _, field := range []string{"imageBilling", "idempotencyKey", "quoteToken", "styleId", "sourceVersionId"} {
		body[field] = reference
		if _, err := quote(); !errors.Is(err, billing.InvalidRequest) {
			t.Fatalf("quote accepted %s or returned the wrong error: %v", field, err)
		}
		delete(body, field)
	}
	items, err := quote()
	if err != nil || len(items) != 1 || !items[0].Edit || items[0].AdditionalReferences != 1 {
		t.Fatalf("expected one quoted edit with one reference: %+v, %v", items, err)
	}
	if len(editor.calls) != 0 || len(repo.AllJobs()) != 0 {
		t.Fatal("quote submitted an edit")
	}
	// Dispatch the same request without a wallet to exercise independent prompt construction.
	svc.SetProviderMode("mock")
	path := "/projects/" + project.String() + "/artifacts/" + artifact + "/images/edit"
	body["idempotencyKey"] = "compare"
	editTestRequest(t, editTestRouter(svc), owner, http.MethodPost, path, body, http.StatusAccepted)
	if ok, err := worker.ProcessOne(ctx); !ok || err != nil || len(editor.calls) != 1 {
		t.Fatalf("edit did not reach provider once: %v", err)
	}
	call := editor.calls[0]
	if call.prompt != items[0].Prompt || call.size != items[0].Size || len(call.references) != items[0].AdditionalReferences {
		t.Fatalf("dispatched prompt, size or references differ from quote: %+v", items[0])
	}
}
