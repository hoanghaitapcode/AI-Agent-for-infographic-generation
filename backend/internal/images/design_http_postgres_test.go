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
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/images/credentials"
	"infocraft.local/api/internal/images/imagebilling"
	"infocraft.local/api/internal/platform/identity"
	"infocraft.local/api/internal/promptpipeline"
	"infocraft.local/api/internal/testutil"
)

type studioCountingAnalyzer struct {
	calls            int
	entered, release chan struct{}
}

func (a *studioCountingAnalyzer) Analyze(ctx context.Context, in promptpipeline.Input) (promptpipeline.Design, error) {
	a.calls++
	if in.Prompt == "Gợi ý chậm" {
		close(a.entered)
		select {
		case <-a.release:
			return promptpipeline.Design{}, context.DeadlineExceeded
		case <-time.After(10 * time.Second):
			return promptpipeline.Design{}, context.Canceled
		}
	}
	return (promptpipeline.MockAnalyzer{}).Analyze(ctx, in)
}

func TestIntegrationStudioDesignSuggestAndPrivateGenerate(t *testing.T) {
	testutil.RequireDatabase(t)
	const source = "Hoạt động tái chế: 120 hộ gia đình tham gia tại 3 điểm thu gom."
	t.Run("suggest-openai", func(t *testing.T) { runQuickFixture(t, imagebilling.OpenAI, true, source) })
	t.Run("suggest-gemini", func(t *testing.T) { runQuickFixture(t, imagebilling.Gemini, true, source) })
	t.Run("manual-gemini", func(t *testing.T) { runQuickFixture(t, imagebilling.Gemini, false, "Bóng đá") })
	t.Run("enhanced-gemini", func(t *testing.T) { runQuickFixture(t, imagebilling.Gemini, false, "Bóng đá trên sân cỏ") })
}

func runQuickFixture(t *testing.T, provider imagebilling.Provider, suggest bool, text string) {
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
	analyzer := &studioCountingAnalyzer{entered: make(chan struct{}), release: make(chan struct{})}
	platform := &noPlatformExecutor{}
	vault := &fakeBillingVault{owner: testutil.ID(owner), provider: credentials.ProviderOpenAI, apiKey: "fixture-credential", id: "account-credential-id"}
	if provider == imagebilling.Gemini {
		vault.provider = credentials.ProviderGemini
	}
	var sent []GenerateRequest
	var fixture bytes.Buffer
	if err := png.Encode(&fixture, image.NewRGBA(image.Rect(0, 0, 16, 16))); err != nil {
		t.Fatal(err)
	}
	newService := func() (*JobWorker, *chi.Mux) {
		svc := NewService(store, nil, repo)
		if suggest {
			svc.SetDesignCache(promptpipeline.NewDesignCache(pool, analyzer))
		}
		worker := NewJobWorker(svc, repo, platform, store, NewFileStagingStore(t.TempDir()), WorkerConfig{})
		svc.SetImageBilling(vault, map[imagebilling.Provider]BYOKExecutor{
			provider: func(_ context.Context, key string, request GenerateRequest, _ string) (ImageResult, error) {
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

	wantCalls := 0
	if suggest {
		wantCalls = 1
	}
	_, firstRouter := newService()
	var legacyID string
	if suggest {
		suggestionPath := "/projects/" + project + "/images/suggest-designs"
		payload := map[string]string{"prompt": text, "locale": "vi"}
		do(firstRouter, other, http.MethodPost, suggestionPath, payload, http.StatusNotFound, nil)
		var suggestion struct {
			AnalysisID      string
			Recommendations []promptpipeline.Recommendation
		}
		do(firstRouter, owner, http.MethodPost, suggestionPath, payload, http.StatusOK, &suggestion)
		do(firstRouter, owner, http.MethodPost, suggestionPath, payload, http.StatusOK, &suggestion)
		if len(suggestion.Recommendations) != 3 || suggestion.AnalysisID == "" || analyzer.calls != 1 || len(sent) != 0 {
			t.Fatal("suggestion did not return three designs without image dispatch")
		}
		legacyID = suggestion.AnalysisID
	}
	checkCounts := func(want int) {
		t.Helper()
		var jobs, outlines, batches int
		err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM jobs WHERE project_id=$1), (SELECT count(*) FROM planning_outlines WHERE project_id=$1), (SELECT count(*) FROM generation_batches WHERE project_id=$1)`, project).Scan(&jobs, &outlines, &batches)
		if err != nil || jobs != want || outlines != 0 || batches != 0 {
			t.Fatalf("jobs=%d outlines=%d batches=%d err=%v", jobs, outlines, batches, err)
		}
	}
	checkCounts(0)
	generatePath := "/projects/" + project + "/artifacts/" + artifact + "/images/generate"
	generate := map[string]any{
		"prompt": text, "locale": "vi", "targetId": "target",
		"baseRevision": 1, "idempotencyKey": "studio-design-1", "layoutId": "dashboard",
		"styleId": "craft-handmade", "imageBilling": imagebilling.Selection{Source: imagebilling.User, Provider: provider, CredentialID: vault.id},
	}
	var accepted, replay, finished struct{ JobID, Status string }
	if provider == imagebilling.OpenAI {
		generate["analysisId"] = legacyID
	}
	done := make(chan int, 1)
	if suggest {
		req := httptest.NewRequest("POST", "/projects/"+project+"/images/suggest-designs", strings.NewReader(`{"prompt":"Gợi ý chậm","locale":"vi"}`))
		req.Header.Set("Content-Type", "application/json")
		go func() {
			out := httptest.NewRecorder()
			firstRouter.ServeHTTP(out, req.WithContext(identity.WithUserID(req.Context(), owner)))
			done <- out.Code
		}()
		select {
		case <-analyzer.entered:
		case <-time.After(5 * time.Second):
			t.Fatal("missing cache miss")
		}
		wantCalls++
	}
	do(firstRouter, owner, http.MethodPost, generatePath, generate, http.StatusAccepted, &accepted)
	if suggest {
		close(analyzer.release)
		if status := <-done; status != http.StatusServiceUnavailable {
			t.Fatalf("delayed Suggest timeout returned %d", status)
		}
		// A later suggestion with different copy cannot change the queued attempt.
		do(firstRouter, owner, http.MethodPost, "/projects/"+project+"/images/suggest-designs", map[string]string{"prompt": "Bản thay thế", "locale": "vi"}, http.StatusOK, nil)
		wantCalls++
	}
	restartedWorker, restartedRouter := newService()
	do(restartedRouter, owner, http.MethodPost, generatePath, generate, http.StatusAccepted, &replay)
	if accepted.JobID == "" || replay.JobID != accepted.JobID || analyzer.calls != wantCalls || len(sent) != 0 {
		t.Fatal("replay did not preserve the original queued job")
	}
	if worked, err := restartedWorker.ProcessOne(ctx); err != nil || !worked {
		t.Fatalf("worker: worked=%v, err=%v", worked, err)
	}
	do(restartedRouter, owner, http.MethodGet, "/jobs/"+accepted.JobID, nil, http.StatusOK, &finished)
	checkCounts(1)
	if finished.Status != "succeeded" || len(sent) != 1 || analyzer.calls != wantCalls || platform.calls != 0 || !sent[0].Compiled {
		t.Fatalf("job status=%s, image calls=%d, analysis calls=%d, platform calls=%d", finished.Status, len(sent), analyzer.calls, platform.calls)
	}
	if !strings.Contains(sent[0].Prompt, text) || (text == "Bóng đá" && strings.Contains(sent[0].Prompt, "trên sân cỏ")) || strings.Contains(sent[0].Prompt, "Gợi ý chậm") || strings.Contains(sent[0].Prompt, "Bản thay thế") || (legacyID != "" && strings.Contains(sent[0].Prompt, legacyID)) {
		t.Fatal("queued input changed or included analysis ID")
	}
	for _, want := range []string{"Dashboard", "craft-handmade", "Text Placement:"} {
		if !strings.Contains(strings.ToLower(sent[0].Prompt), strings.ToLower(want)) {
			t.Errorf("compiled prompt lacks %q", want)
		}
	}
}
