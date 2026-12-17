package images

import (
	"bytes"
	"context"
	"encoding/json"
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
	"infocraft.local/api/internal/promptpipeline"
	"infocraft.local/api/internal/platform/identity"
	"infocraft.local/api/internal/testutil"
)

type studioCountingAnalyzer struct{ calls int }

func (a *studioCountingAnalyzer) Analyze(ctx context.Context, in promptpipeline.Input) (promptpipeline.Design, error) {
	a.calls++
	return (promptpipeline.MockAnalyzer{}).Analyze(ctx, in)
}

func TestIntegrationStudioDesignSuggestAndPrivateGenerate(t *testing.T) {
	pool := testutil.Database(t)
	ctx := context.Background()
	owner := testutil.Owner(t, pool)
	other := testutil.Owner(t, pool)
	var project, artifact string
	if err := pool.QueryRow(ctx, "INSERT INTO projects(owner_id,name) VALUES($1,'Studio design fixture') RETURNING id::text", owner).Scan(&project); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, "INSERT INTO documents(project_id,revision,spec) VALUES($1,1,$2::jsonb) RETURNING id::text", project, byokDoc).Scan(&artifact); err != nil {
		t.Fatal(err)
	}

	repo := NewDBRepository(pool)
	store := NewFileStore(t.TempDir(), "/api/v1/assets/")
	analyzer := &studioCountingAnalyzer{}
	platform := &noPlatformExecutor{}
	vault := &fakeBillingVault{owner: testutil.ID(owner), provider: credentials.ProviderOpenAI, apiKey: "fixture-credential", id: "account-credential-id"}
	var sent []GenerateRequest
	var fixture bytes.Buffer
	if err := png.Encode(&fixture, image.NewRGBA(image.Rect(0, 0, 16, 16))); err != nil {
		t.Fatal(err)
	}
	newService := func() (*JobWorker, *chi.Mux) {
		svc := NewService(store, nil, repo)
		svc.SetDesignCache(promptpipeline.NewDesignCache(pool, analyzer))
		worker := NewJobWorker(svc, repo, platform, store, NewFileStagingStore(t.TempDir()), WorkerConfig{})
		svc.SetImageBilling(vault, map[imagebilling.Provider]BYOKExecutor{
			imagebilling.OpenAI: func(_ context.Context, key string, request GenerateRequest, _ string) (ImageResult, error) {
				if key != vault.apiKey {
					t.Fatal("selected key was replaced")
				}
				sent = append(sent, request)
				return ImageResult{ImageBytes: fixture.Bytes(), MIMEType: "image/png"}, nil
			},
		}, true)
		h := NewHandler(svc)
		r := chi.NewRouter()
		r.Post("/projects/{id}/images/suggest-designs", h.SuggestDesigns)
		r.Post("/projects/{id}/artifacts/{artifactId}/images/generate", h.GenerateImageHandler)
		r.Get("/jobs/{jobId}", h.GetJobHandler)
		return worker, r
	}
	do := func(r http.Handler, actor pgtype.UUID, method, path string, body any, status int, out any) {
		t.Helper()
		encoded, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		request := httptest.NewRequest(method, path, bytes.NewReader(encoded))
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		r.ServeHTTP(response, request.WithContext(identity.WithUserID(request.Context(), actor)))
		if response.Code != status {
			t.Fatalf("%s %s: got %d: %s, want %d", method, path, response.Code, response.Body.String(), status)
		}
		if out != nil {
			if err := json.Unmarshal(response.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
	}

	const text = "Hoạt động tái chế: 120 hộ gia đình tham gia tại 3 điểm thu gom."
	_, firstRouter := newService()
	suggestionPath := "/projects/" + project + "/images/suggest-designs"
	payload := map[string]string{"prompt": text, "locale": "vi"}
	do(firstRouter, other, http.MethodPost, suggestionPath, payload, http.StatusNotFound, nil)
	var suggestion struct {
		AnalysisID      string
		Recommendations []promptpipeline.Recommendation
	}
	do(firstRouter, owner, http.MethodPost, suggestionPath, payload, http.StatusOK, &suggestion)
	if len(suggestion.Recommendations) != 3 || suggestion.AnalysisID == "" || analyzer.calls != 1 || len(sent) != 0 {
		t.Fatal("suggestion did not return three designs without image dispatch")
	}
	generatePath := "/projects/" + project + "/artifacts/" + artifact + "/images/generate"
	generate := map[string]any{
		"prompt": text, "locale": "vi", "analysisId": suggestion.AnalysisID, "targetId": "target",
		"baseRevision": 1, "idempotencyKey": "studio-design-1", "layoutId": "dashboard",
		"styleId": "craft-handmade", "imageBilling": imagebilling.Selection{Source: imagebilling.User, Provider: imagebilling.OpenAI, CredentialID: vault.id},
	}
	var accepted, replay, finished struct{ JobID, Status string }
	do(firstRouter, owner, http.MethodPost, generatePath, generate, http.StatusAccepted, &accepted)
	restartedWorker, restartedRouter := newService()
	do(restartedRouter, owner, http.MethodPost, generatePath, generate, http.StatusAccepted, &replay)
	if accepted.JobID == "" || replay.JobID != accepted.JobID || analyzer.calls != 1 || len(sent) != 0 {
		t.Fatal("replay did not preserve the original queued job")
	}
	if worked, err := restartedWorker.ProcessOne(ctx); err != nil || !worked {
		t.Fatalf("worker: worked=%v, err=%v", worked, err)
	}
	do(restartedRouter, owner, http.MethodGet, "/jobs/"+accepted.JobID, nil, http.StatusOK, &finished)
	if finished.Status != "succeeded" || len(sent) != 1 || analyzer.calls != 1 || platform.calls != 0 || !sent[0].Compiled {
		t.Fatalf("job status=%s, image calls=%d, analysis calls=%d, platform calls=%d", finished.Status, len(sent), analyzer.calls, platform.calls)
	}
	for _, want := range []string{"120", "3 điểm thu gom", "Dashboard", "craft-handmade"} {
		if !strings.Contains(strings.ToLower(sent[0].Prompt), strings.ToLower(want)) {
			t.Errorf("compiled prompt lacks %q", want)
		}
	}
}
