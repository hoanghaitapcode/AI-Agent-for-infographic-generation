package images_test

import (
	"context"
	"encoding/json"
	"testing"

	"infocraft.local/api/internal/artifacts"
	"infocraft.local/api/internal/editing"
	"infocraft.local/api/internal/images"
	"infocraft.local/api/internal/projects"
	"infocraft.local/api/internal/testutil"
)

type artifactResultAdapter struct {
	calls     int
	immediate bool
}

func (a *artifactResultAdapter) Submit(context.Context, images.GenerateRequest) (images.GenerateResult, error) {
	a.calls++
	if a.immediate {
		return images.GenerateResult{Status: "succeeded", ImageBytes: pngBytes}, nil
	}
	return images.GenerateResult{ProviderJobID: "isolated-test-provider", Status: "queued"}, nil
}
func (*artifactResultAdapter) Poll(context.Context, string) (images.GenerateResult, error) {
	return images.GenerateResult{ProviderJobID: "isolated-test-provider", Status: "succeeded", ImageBytes: pngBytes}, nil
}

func TestArtifactGenerationDatabaseIntegration(t *testing.T) {
	pool := testutil.Database(t)
	ctx := context.Background()
	owner := testutil.Owner(t, pool)
	created, err := projects.NewService(pool).Create(ctx, owner, "Artifact image integration")
	if err != nil {
		t.Fatal(err)
	}
	legacy, err := editing.Parse(created.Document)
	if err != nil {
		t.Fatal(err)
	}
	name := "Separate illustration"
	service := artifacts.NewService(pool)
	child, err := service.Create(ctx, owner, created.Project.ID, artifacts.Input{Name: &name})
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(child.Document, &doc); err != nil {
		t.Fatal(err)
	}
	doc["elements"] = []any{map[string]any{
		"id": "target-image", "kind": "image", "assetId": nil, "fit": "contain", "altText": "Test illustration",
		"frame": map[string]any{"x": 0, "y": 0, "width": 200, "height": 200},
		"locks": map[string]any{"position": false, "size": false, "content": false},
	}}
	raw, _ := json.Marshal(doc)
	if _, err := editing.NewService(pool).ForDocument(child.Artifact.ID).Save(ctx, owner, created.Project.ID, 1, raw); err != nil {
		t.Fatal(err)
	}
	adapter := &artifactResultAdapter{}
	imagesService := images.NewService(images.NewFileStore(t.TempDir(), "/api/v1/assets/"), adapter, images.NewDBRepository(pool))
	projectID, ownerID, artifactID := testutil.ID(created.Project.ID), testutil.ID(owner), testutil.ID(child.Artifact.ID)
	job, err := imagesService.GenerateImage(ctx, ownerID, projectID, "target-image", 2, "An independent illustration", "artifact-integration-key", artifactID)
	if err != nil {
		t.Fatal(err)
	}
	if job.DocumentID != artifactID {
		t.Fatal("job attached to wrong document")
	}
	latest, err := imagesService.LatestArtifactJob(ctx, projectID, ownerID, artifactID)
	if err != nil || latest == nil || latest.Status != "succeeded" || latest.ResultAssetID == nil || latest.VersionID == "" {
		t.Fatalf("latest artifact job missing: %+v %v", latest, err)
	}
	otherLatest, err := imagesService.LatestArtifactJob(ctx, projectID, ownerID, testutil.ID(legacy.DocumentID))
	if err != nil || otherLatest != nil {
		t.Fatalf("result leaked into first artifact: %+v %v", otherLatest, err)
	}
	if _, err := imagesService.GenerateImage(ctx, ownerID, projectID, "target-image", 2, "An independent illustration", "artifact-integration-key", artifactID); err != nil {
		t.Fatal(err)
	}
	if adapter.calls != 1 {
		t.Fatal("retry submitted a duplicate provider request")
	}
	adapter.immediate = true
	immediate, err := imagesService.GenerateImage(ctx, ownerID, projectID, "target-image", 2, "A synchronous result", "artifact-synchronous-key", artifactID)
	if err != nil || immediate.Status != "succeeded" || immediate.VersionID == "" || immediate.VersionID == latest.VersionID ||
		immediate.ResultAssetID == nil || *immediate.ResultAssetID != *latest.ResultAssetID {
		t.Fatalf("synchronous result did not create a separate version for the shared image: %+v %v", immediate, err)
	}
	if err := service.Delete(ctx, owner, created.Project.ID, child.Artifact.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := imagesService.GetJobStatus(ctx, ownerID, job.ID); err == nil {
		t.Fatal("artifact deletion retained its job")
	}
	if _, _, err := imagesService.GetAssetData(ctx, ownerID, *latest.ResultAssetID); err != nil {
		t.Fatalf("artifact deletion removed shared image: %v", err)
	}
	remaining, err := editing.NewService(pool).Get(ctx, owner, created.Project.ID)
	if err != nil {
		t.Fatal(err)
	}
	parsed, _ := editing.Parse(remaining)
	if parsed.DocumentID != legacy.DocumentID || parsed.Revision != 1 {
		t.Fatal("first artifact was changed")
	}
}
