package images

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"infocraft.local/api/internal/images/credentials"
	"infocraft.local/api/internal/images/imagebilling"
	"infocraft.local/api/internal/testutil"
)

func TestBYOKPostgresDurableSelectionAndRevokedReplay(t *testing.T) {
	pool := testutil.Database(t)
	ctx := context.Background()
	owner := testutil.Owner(t, pool)
	ownerID := testutil.ID(owner)
	var project, artifact string
	if err := pool.QueryRow(ctx, "INSERT INTO projects(owner_id,name) VALUES($1,'BYOK fixture') RETURNING id::text", owner).Scan(&project); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, "INSERT INTO documents(project_id,revision,spec) VALUES($1,1,$2::jsonb) RETURNING id::text", project, byokDoc).Scan(&artifact); err != nil {
		t.Fatal(err)
	}

	vault, err := credentials.NewVault(credentials.NewPostgresStore(pool), "test", map[string]string{
		"test": base64.StdEncoding.EncodeToString(make([]byte, 32)),
	})
	if err != nil {
		t.Fatal(err)
	}
	const fake = "fixture-key-that-must-not-be-persisted-in-job"
	meta, err := vault.Add(ctx, ownerID, credentials.ProviderOpenAI, "Fixture", fake)
	if err != nil {
		t.Fatal(err)
	}

	store := NewFileStore(t.TempDir(), "/api/v1/assets/")
	create := func() (*Service, *JobWorker) {
		repo := NewDBRepository(pool)
		svc := NewService(store, nil, repo)
		worker := NewJobWorker(svc, repo, nil, store, NewFileStagingStore(t.TempDir()), WorkerConfig{})
		svc.SetImageBilling(vault, map[imagebilling.Provider]BYOKExecutor{
			imagebilling.OpenAI: func(context.Context, string, GenerateRequest, string) (ImageResult, error) {
				t.Fatal("revoked private credential dispatched")
				return ImageResult{}, nil
			},
		}, true)
		return svc, worker
	}
	svc, _ := create()
	params := GenerateImageParams{
		OwnerID: ownerID, ProjectID: project, ArtifactID: artifact, TargetID: "target",
		BaseRevision: 1, Prompt: "Infographic", IdempotencyKey: "private-db-replay",
		ImageBilling: &imagebilling.Selection{Source: imagebilling.User, Provider: imagebilling.OpenAI, CredentialID: meta.ID},
	}
	job, err := svc.GenerateImageAdvanced(ctx, params)
	if err != nil || job == nil {
		t.Fatalf("reserve: %v", err)
	}
	var provider, payload string
	if err := pool.QueryRow(ctx, "SELECT provider,request_payload::text FROM jobs WHERE id=$1", job.ID).Scan(&provider, &payload); err != nil {
		t.Fatal(err)
	}
	if provider != "byok_openai" || !strings.Contains(payload, meta.ID) || strings.Contains(payload, fake) {
		t.Fatal("incorrect durable binding")
	}
	if err := vault.Revoke(ctx, ownerID, meta.ID); err != nil {
		t.Fatal(err)
	}
	restarted, worker := create()
	replay, err := restarted.GenerateImageAdvanced(ctx, params)
	if err != nil || replay == nil || replay.ID != job.ID {
		t.Fatalf("replay revoked selection: %v", err)
	}
	if _, err := worker.ProcessOne(ctx); err != nil {
		t.Fatal(err)
	}
	state, err := NewDBRepository(pool).GetJobByIDAndOwner(ctx, job.ID, ownerID)
	if err != nil || state.ErrorCode == nil || *state.ErrorCode != "image_credential_not_found" {
		t.Fatalf("revoked job did not fail closed: %v", err)
	}
	params.IdempotencyKey = "new-private-db-attempt"
	if _, err := restarted.GenerateImageAdvanced(ctx, params); !errors.Is(err, ErrImageCredentialNotFound) {
		t.Fatalf("new revoked request: %v", err)
	}
}
