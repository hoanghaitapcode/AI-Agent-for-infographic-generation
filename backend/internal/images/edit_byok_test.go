package images_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"infocraft.local/api/internal/artifacts"
	"infocraft.local/api/internal/images"
	"infocraft.local/api/internal/images/byokprovider"
	"infocraft.local/api/internal/images/credentials"
	"infocraft.local/api/internal/images/imagebilling"
	"infocraft.local/api/internal/images/provider"
	"infocraft.local/api/internal/projects"
	"infocraft.local/api/internal/testutil"
)

func testBYOKEditPostgresDurableBilling(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	owner, other := testutil.Owner(t, pool), testutil.Owner(t, pool)
	created, err := projects.NewService(pool).Create(ctx, owner, "BYOK Edit billing")
	if err != nil {
		t.Fatal(err)
	}
	project := created.Project.ID
	artifactService := artifacts.NewService(pool)
	initial, err := artifactService.Create(ctx, owner, project, artifacts.Input{})
	if err != nil {
		t.Fatal(err)
	}
	artifact := initial.Artifact.ID
	vault, err := credentials.NewVault(credentials.NewPostgresStore(pool), "fixture", map[string]string{
		"fixture": base64.StdEncoding.EncodeToString(make([]byte, 32)),
	})
	if err != nil {
		t.Fatal(err)
	}
	store := images.NewFileStore(t.TempDir(), "/api/v1/assets/")
	staging := images.NewFileStagingStore(t.TempDir())
	systemInput, systemOutput := createValidPNG(10, 10), createValidPNG(11, 11)
	platform := &recordingImageEditor{result: systemOutput}
	edits := map[imagebilling.Provider]images.BYOKEditExecutor{}
	gen := map[imagebilling.Provider]images.BYOKExecutor{
		imagebilling.OpenAI: func(context.Context, string, images.GenerateRequest, string) (images.ImageResult, error) {
			t.Error("Edit routed to Generate")
			return images.ImageResult{}, fmt.Errorf("unexpected Generate call")
		},
	}
	create := func(admission bool, system bool) (*images.Service, *images.JobWorker, http.Handler) {
		r := images.NewDBRepository(pool)
		svc := images.NewService(store, nil, r)
		var executor images.Executor
		if system {
			svc.SetProviderMode("mock")
			executor = platform
		} else {
			svc.SetProviderMode("unavailable")
		}
		w := images.NewJobWorker(svc, r, executor, store, staging, images.DefaultWorkerConfig())
		svc.SetImageBillingWithEdit(vault, gen, edits, admission)
		handler := chi.NewRouter()
		handler.Get("/capabilities", images.NewHandler(svc).CapabilitiesHandler)
		handler.Mount("/", editTestRouter(svc))
		return svc, w, handler
	}
	svc, worker, api := create(true, true)
	sourceAsset := editTestUpload(t, svc, owner, project, systemInput)
	artifactPath := "/projects/" + project.String() + "/artifacts/" + artifact.String()
	editPath := artifactPath + "/images/edit"
	send := func(api http.Handler, path string, input map[string]any, status int) *httptest.ResponseRecorder {
		t.Helper()
		out := editTestRequest(t, api, owner, http.MethodPost, path, input, status)
		for _, field := range []string{"fixture-key-", "imageBilling", "credentialId", "imageBillingOwnerId"} {
			if strings.Contains(out.Body.String(), field) {
				t.Fatalf("sensitive data in %s response", path)
			}
		}
		return out
	}
	complete := func(api http.Handler, w *images.JobWorker, job images.Job) images.Job {
		t.Helper()
		if processed, err := w.ProcessOne(ctx); err != nil || !processed {
			t.Fatalf("process edit: %t (%v)", processed, err)
		}
		response := editTestRequest(t, api, owner, http.MethodGet, "/jobs/"+job.ID, nil, http.StatusOK)
		if strings.Contains(response.Body.String(), "fixture-key-") || strings.Contains(response.Body.String(), "credentialId") {
			t.Fatal("job status exposed credentials")
		}
		return editTestJob(t, response)
	}
	systemReq := map[string]any{"sourceAssetId": sourceAsset, "prompt": "System edit", "idempotencyKey": "i2-system"}
	systemJob := editTestJob(t, send(api, editPath, systemReq, http.StatusAccepted))
	systemDone := complete(api, worker, systemJob)
	if systemDone.Status != "succeeded" || systemDone.VersionID == "" || len(platform.calls) != 1 ||
		!bytes.Equal(platform.calls[0].source, systemInput) {
		t.Fatalf("platform Edit regression: %+v", systemDone)
	}
	previous := systemDone
	inputBytes := systemOutput
	for i, p := range []imagebilling.Provider{imagebilling.GPTi2, imagebilling.OpenAI, imagebilling.Gemini} {
		t.Run(string(p), func(t *testing.T) {
			const prompt = "Đổi nền sang xanh, giữ nguyên chữ"
			// Exercise both layout and freeform edits with personal keys.
			withLayout := p == imagebilling.OpenAI
			matchesPrompt := func(sent string) bool {
				if strings.Count(sent, "\n\nBlend changes naturally") != 1 {
					return false
				}
				if !withLayout {
					return strings.HasPrefix(sent, prompt+"\n\nBlend changes naturally")
				}
				return strings.HasPrefix(sent, prompt+"\n\n[Layout: linear-progression] [Variant: process] ") &&
					strings.Count(sent, "[Layout: ") == 1 && strings.Count(sent, "Layout guidance only.") == 1 &&
					strings.Contains(sent, "Selected variant: Process")
			}
			key := "fixture-key-" + string(p)
			meta, err := vault.Add(ctx, owner.String(), credentials.Provider(p), "Fixture", key)
			if err != nil {
				t.Fatal(err)
			}
			source := inputBytes
			output := createValidPNG(12+i, 12+i)
			returnedB64 := base64.StdEncoding.EncodeToString(output)
			var calls int
			var mu sync.Mutex
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				calls++
				mu.Unlock()
				if r.Method != http.MethodPost {
					t.Error("expected one edit POST")
				}
				if p == imagebilling.Gemini {
					if r.URL.Path != "/v1beta/interactions" || r.Header.Get("x-goog-api-key") != key || r.Header.Get("Authorization") != "" {
						t.Error("incorrect Gemini endpoint or key")
					}
					var request struct {
						Input []struct {
							Type string `json:"type"`
							Text string `json:"text"`
							MIME string `json:"mime_type"`
							Data []byte `json:"data"`
						} `json:"input"`
					}
					if err := json.NewDecoder(r.Body).Decode(&request); err != nil || len(request.Input) != 2 ||
						!matchesPrompt(request.Input[0].Text) || request.Input[1].Type != "image" ||
						request.Input[1].MIME != "image/png" || !bytes.Equal(request.Input[1].Data, source) {
						t.Error("Gemini did not receive the fixed source and prompt")
					}
					fmt.Fprintf(w, `{"status":"completed","steps":[{"type":"model_output","content":[{"type":"image","mime_type":"image/png","data":%q}]}]}`, returnedB64)
					return
				}
				endpoint := "/v1/images/edits"
				if p == imagebilling.GPTi2 {
					endpoint = "/v1/images/jobs/edits"
				}
				if r.URL.Path != endpoint || r.Header.Get("Authorization") != "Bearer "+key ||
					(p == imagebilling.GPTi2 && r.Header.Get("Idempotency-Key") == "") {
					t.Error("wrong edit endpoint, credential or operation key")
				}
				if err := r.ParseMultipartForm(1 << 20); err != nil {
					t.Error(err)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				defer r.MultipartForm.RemoveAll()
				f, header, err := r.FormFile("image[]")
				if err != nil {
					t.Error(err)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				got, err := io.ReadAll(f)
				f.Close()
				if err != nil || !bytes.Equal(got, source) || header.Header.Get("Content-Type") != "image/png" || !matchesPrompt(r.FormValue("prompt")) {
					t.Error("provider did not receive the fixed source and prompt")
				}
				if p == imagebilling.OpenAI && (r.FormValue("size") != "" || r.FormValue("quality") != "") {
					t.Error("OpenAI edit must not inherit GPTi2 options")
				}
				fmt.Fprintf(w, `{"data":[{"b64_json":%q}]}`, returnedB64)
			}))
			defer server.Close()
			switch p {
			case imagebilling.GPTi2:
				edits[p] = func(ctx context.Context, key string, req images.GenerateRequest, dedupe string, source []byte, mime string, pollKey func(context.Context) (string, error)) (images.ImageResult, error) {
					a := provider.NewPersonalGPTi2Adapter(provider.Config{APIKey: key, BaseURL: server.URL + "/v1", HTTPClient: server.Client()})
					return a.EditWithPollKey(ctx, req, dedupe, source, mime, pollKey)
				}
			case imagebilling.OpenAI:
				a, err := byokprovider.NewOpenAI("fixture-model", server.URL+"/v1", server.Client())
				if err != nil {
					t.Fatal(err)
				}
				edits[p] = images.PersonalImageEditExecutor(a)
			case imagebilling.Gemini:
				a, err := byokprovider.NewGemini("fixture-model", server.URL+"/v1beta", server.Client())
				if err != nil {
					t.Fatal(err)
				}
				edits[p] = images.PersonalImageEditExecutor(a)
			}
			_, _, enabledAPI := create(true, false)
			capability := editTestRequest(t, enabledAPI, owner, http.MethodGet, "/capabilities", nil, http.StatusOK)
			var caps images.CapabilitiesResponse
			if err := json.Unmarshal(capability.Body.Bytes(), &caps); err != nil || caps.ImageEdit.Available ||
				!strings.Contains(fmt.Sprint(caps.ImageEdit.BYOKProviders), string(p)) {
				t.Fatalf("wrong edit capabilities with system off: %s", capability.Body)
			}
			req := map[string]any{"sourceVersionId": previous.VersionID, "prompt": prompt, "idempotencyKey": "i2-" + string(p),
				"imageBilling": map[string]any{"source": "user", "provider": p, "credentialId": meta.ID}}
			if withLayout {
				req["layoutId"], req["variantId"] = "linear-progression", "process"
			}
			job := editTestJob(t, send(enabledAPI, editPath, req, http.StatusAccepted))
			if withLayout {
				req["variantId"] = "timeline"
				send(enabledAPI, editPath, req, http.StatusConflict)
				delete(req, "variantId")
				req["layoutId"] = "bento-grid"
				send(enabledAPI, editPath, req, http.StatusConflict)
				req["layoutId"], req["variantId"] = "linear-progression", "process"
			}
			req["imageBilling"] = map[string]any{"source": "platform"}
			send(enabledAPI, editPath, req, http.StatusConflict)
			req["imageBilling"] = map[string]any{"source": "user", "provider": p, "credentialId": meta.ID}
			genParams := images.GenerateImageParams{
				OwnerID: owner.String(), ProjectID: project.String(), ArtifactID: artifact.String(),
				TargetID: "frame", BaseRevision: 1, Prompt: prompt, IdempotencyKey: req["idempotencyKey"].(string),
			}
			if _, err := svc.GenerateImageAdvanced(ctx, genParams); err != images.ErrIdempotencyConflict {
				t.Fatalf("Generate replayed a private Edit: %v", err)
			}
			svc, worker, api = create(false, false) // restart with new BYOK admission and platform off
			if replay := editTestJob(t, send(api, editPath, req, http.StatusAccepted)); replay.ID != job.ID {
				t.Fatal("same private edit was not replayed")
			}
			var raw []byte
			var providerName string
			if err := pool.QueryRow(ctx, "SELECT request_payload, provider FROM jobs WHERE id=$1", editTestUUID(t, job.ID)).Scan(&raw, &providerName); err != nil {
				t.Fatal(err)
			}
			if providerName != "byok_"+string(p) || bytes.Contains(raw, []byte(key)) || !bytes.Contains(raw, []byte(meta.ID)) {
				t.Fatal("wrong frozen provider or credential data")
			}
			done := complete(api, worker, job)
			mu.Lock()
			num := calls
			mu.Unlock()
			if done.Status != "succeeded" || done.VersionID == "" || done.ResultAssetID == nil ||
				done.SourceVersionID != previous.VersionID || done.ProviderJobID != "" || num != 1 || len(platform.calls) != 1 {
				t.Fatalf("private edit failed, repeated or used fallback: %+v (calls %d)", done, num)
			}
			if err := vault.Revoke(ctx, owner.String(), meta.ID); err != nil {
				t.Fatal(err)
			}
			if replay := editTestJob(t, send(api, editPath, req, http.StatusAccepted)); replay.ID != done.ID || replay.Status != "succeeded" {
				t.Fatal("revoked key changed the accepted edit's replay")
			}
			_, _, enabledAPI = create(true, false)
			req["idempotencyKey"] = "i2-new-" + string(p)
			send(enabledAPI, editPath, req, http.StatusNotFound)
			stored, err := svc.ResolveSourceVersion(ctx, owner, project, artifact, editTestUUID(t, done.VersionID))
			if err != nil || stored.Operation != "edit" || stored.ParentVersionID == nil || *stored.ParentVersionID != previous.VersionID {
				t.Fatalf("lost private edit lineage: %+v (%v)", stored, err)
			}
			_, actual, err := svc.GetAssetData(ctx, owner.String(), *done.ResultAssetID)
			if err != nil || !bytes.Equal(actual, output) {
				t.Fatal("did not persist the correct provider result")
			}
			previous, inputBytes = done, output
		})
	}

	t.Run("revoke before dispatch, wrong owner or provider, no fallback", func(t *testing.T) {
		key, err := vault.Add(ctx, owner.String(), credentials.ProviderOpenAI, "Revocable", "fixture-key-revocable")
		if err != nil {
			t.Fatal(err)
		}
		foreign, err := vault.Add(ctx, other.String(), credentials.ProviderOpenAI, "Foreign", "fixture-key-foreign")
		if err != nil {
			t.Fatal(err)
		}
		edits[imagebilling.OpenAI] = func(context.Context, string, images.GenerateRequest, string, []byte, string, func(context.Context) (string, error)) (images.ImageResult, error) {
			t.Error("provider called despite revocation or credential mismatch")
			return images.ImageResult{}, fmt.Errorf("unexpected provider call")
		}
		_, worker, api := create(true, true)
		req := map[string]any{"sourceAssetId": sourceAsset, "prompt": "Revoked edit", "idempotencyKey": "revoked-job"}
		req["imageBilling"] = map[string]any{"source": "user", "provider": "openai", "credentialId": foreign.ID}
		send(api, editPath, req, http.StatusNotFound)
		req["imageBilling"] = map[string]any{"source": "user", "provider": "gemini", "credentialId": key.ID}
		send(api, editPath, req, http.StatusNotFound)
		req["imageBilling"] = map[string]any{"source": "user", "provider": "openai", "credentialId": key.ID, "apiKey": "fixture-key-injected"}
		send(api, editPath, req, http.StatusBadRequest)
		req["imageBilling"] = map[string]any{"source": "user", "provider": "openai", "credentialId": key.ID}
		job := editTestJob(t, send(api, editPath, req, http.StatusAccepted))
		// Reusing the same key with a different valid source is a conflict.
		req["sourceAssetId"] = *systemDone.ResultAssetID
		send(api, editPath, req, http.StatusConflict)
		if err := vault.Revoke(ctx, owner.String(), key.ID); err != nil {
			t.Fatal(err)
		}
		completed := complete(api, worker, job)
		if completed.Status != "failed" || completed.ErrorCode == nil || *completed.ErrorCode != "image_credential_not_found" ||
			completed.ResultAssetID != nil || len(platform.calls) != 1 {
			t.Fatalf("revoked edit ran or fell back: %+v", completed)
		}
	})
	stored, err := artifactService.Get(ctx, owner, project, artifact)
	if err != nil || !bytes.Equal(stored.Document, initial.Document) {
		t.Fatal("editing changed the document before Apply")
	}
}
