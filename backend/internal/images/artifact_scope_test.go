package images_test

import (
	"context"
	"errors"
	"testing"

	"infocraft.local/api/internal/images"
)

type artifactScopeRepository struct {
	*images.MemoryRepository
	owners    map[string]string
	documents map[string]map[string][]byte
}

func (r *artifactScopeRepository) VerifyProjectOwner(_ context.Context, projectID, ownerID string) bool {
	owner, ok := r.owners[projectID]
	return ok && owner == ownerID
}

func (r *artifactScopeRepository) ArtifactDocument(ctx context.Context, projectID, ownerID, artifactID string) ([]byte, error) {
	if !r.VerifyProjectOwner(ctx, projectID, ownerID) {
		return nil, images.ErrProjectNotFound
	}
	spec, ok := r.documents[projectID][artifactID]
	if !ok {
		return nil, images.ErrProjectNotFound
	}
	return spec, nil
}

type artifactScopeAdapter struct {
	submissions []images.GenerateRequest
}

func (a *artifactScopeAdapter) Submit(_ context.Context, request images.GenerateRequest) (images.GenerateResult, error) {
	a.submissions = append(a.submissions, request)
	return images.GenerateResult{ProviderJobID: "fake-provider-job", Status: "queued"}, nil
}

func (*artifactScopeAdapter) Poll(context.Context, string) (images.GenerateResult, error) {
	return images.GenerateResult{}, errors.New("unexpected provider poll")
}

const artifactScopeSpec = `{"revision":7,"elements":[{"id":"image-target","kind":"image","locks":{"content":false}}]}`

func newArtifactScopeService() (*images.Service, *artifactScopeRepository, *artifactScopeAdapter) {
	repo := &artifactScopeRepository{
		MemoryRepository: images.NewMemoryRepository(),
		owners:           map[string]string{"project-a": "owner-a", "project-b": "owner-a", "project-c": "owner-b"},
		documents: map[string]map[string][]byte{
			"project-a": {"artifact-a": []byte(artifactScopeSpec), "artifact-b": []byte(artifactScopeSpec)},
			"project-b": {"artifact-other-project": []byte(artifactScopeSpec)},
			"project-c": {"artifact-other-owner": []byte(artifactScopeSpec)},
		},
	}
	adapter := &artifactScopeAdapter{}
	return images.NewService(nil, adapter, repo), repo, adapter
}

func TestGenerateImageArtifactScopeRejectsUnavailable(t *testing.T) {
	for _, test := range []struct {
		name, owner, project, artifact string
	}{
		{"wrong owner", "owner-b", "project-a", "artifact-a"},
		{"missing project", "owner-a", "missing-project", "artifact-a"},
		{"missing artifact", "owner-a", "project-a", "missing-artifact"},
		{"artifact from another project", "owner-a", "project-a", "artifact-other-project"},
		{"artifact from another owner", "owner-a", "project-a", "artifact-other-owner"},
	} {
		t.Run(test.name, func(t *testing.T) {
			svc, repo, adapter := newArtifactScopeService()
			job, err := svc.GenerateImage(context.Background(), test.owner, test.project, "image-target", 7, "prompt", "key", test.artifact)
			if !errors.Is(err, images.ErrProjectNotFound) || job != nil {
				t.Fatalf("job=%v err=%v; want nil job and ErrProjectNotFound", job, err)
			}
			if len(adapter.submissions) != 0 {
				t.Fatal("unavailable artifact submitted to provider")
			}
			if _, err := repo.GetJobByIdempotencyKey(context.Background(), test.project, "key"); !errors.Is(err, images.ErrJobNotFound) {
				t.Fatalf("rejected request persisted a job: %v", err)
			}
		})
	}
}

func TestGenerateImageArtifactScopeRejectsChangedTarget(t *testing.T) {
	for _, test := range []struct {
		name, spec string
	}{
		{"revision mismatch", `{"revision":8,"elements":[{"id":"image-target","kind":"image"}]}`},
		{"locked target", `{"revision":7,"elements":[{"id":"image-target","kind":"image","locks":{"content":true}}]}`},
		{"missing target", `{"revision":7,"elements":[{"id":"another-image","kind":"image"}]}`},
		{"non-image target", `{"revision":7,"elements":[{"id":"image-target","kind":"text"}]}`},
		{"malformed document", `{`},
	} {
		t.Run(test.name, func(t *testing.T) {
			svc, repo, adapter := newArtifactScopeService()
			repo.documents["project-a"]["artifact-a"] = []byte(test.spec)
			job, err := svc.GenerateImage(context.Background(), "owner-a", "project-a", "image-target", 7, "prompt", "key", "artifact-a")
			if !errors.Is(err, images.ErrDocumentChanged) || job != nil {
				t.Fatalf("job=%v err=%v; want nil job and ErrDocumentChanged", job, err)
			}
			if len(adapter.submissions) != 0 {
				t.Fatal("invalid artifact target submitted to provider")
			}
			if _, err := repo.GetJobByIdempotencyKey(context.Background(), "project-a", "key"); !errors.Is(err, images.ErrJobNotFound) {
				t.Fatalf("rejected request persisted a job: %v", err)
			}
		})
	}
}

func TestGenerateImageArtifactScopeJobAndIdempotency(t *testing.T) {
	svc, repo, adapter := newArtifactScopeService()
	ctx := context.Background()
	generate := func(artifact string) (*images.Job, error) {
		return svc.GenerateImage(ctx, "owner-a", "project-a", "image-target", 7, "prompt", "key", artifact)
	}
	job, err := generate("artifact-a")
	if err != nil {
		t.Fatal(err)
	}
	if job.DocumentID != "artifact-a" || job.ProjectID != "project-a" {
		t.Fatalf("job has wrong scope: %+v", job)
	}
	persisted, err := repo.GetJobByID(ctx, job.ID)
	if err != nil || persisted.DocumentID != "artifact-a" {
		t.Fatalf("persisted job=%+v err=%v", persisted, err)
	}
	if len(adapter.submissions) != 1 || adapter.submissions[0].Prompt != "prompt" || (adapter.submissions[0].IdempotencyKey != "key" && adapter.submissions[0].IdempotencyKey != job.ProviderRequestKey) {
		t.Fatalf("unexpected provider submissions: %+v", adapter.submissions)
	}
	retry, err := generate("artifact-a")
	if err != nil || retry == nil || retry.ID != job.ID || retry.DocumentID != "artifact-a" {
		t.Fatalf("retry job=%+v err=%v; want original scoped job", retry, err)
	}
	if len(adapter.submissions) != 1 {
		t.Fatal("same-document retry duplicated provider submission")
	}
	conflict, err := generate("artifact-b")
	if !errors.Is(err, images.ErrIdempotencyConflict) || conflict != nil {
		t.Fatalf("job=%v err=%v; want nil job and ErrIdempotencyConflict", conflict, err)
	}
	if len(adapter.submissions) != 1 {
		t.Fatal("cross-document key reuse submitted to provider")
	}
	stored, err := repo.GetJobByIdempotencyKey(ctx, "project-a", "key")
	if err != nil || stored.ID != job.ID || stored.DocumentID != "artifact-a" {
		t.Fatalf("conflict changed original job: %+v err=%v", stored, err)
	}
}
