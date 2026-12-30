package httpserver

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"infocraft.local/api/internal/artifacts"
	"infocraft.local/api/internal/editing"
	"infocraft.local/api/internal/images"
	"infocraft.local/api/internal/images/mock"
	"infocraft.local/api/internal/images/provider"
	infomcp "infocraft.local/api/internal/mcp"
	"infocraft.local/api/internal/platform/config"
	"infocraft.local/api/internal/platform/dbgen"
	"infocraft.local/api/internal/platform/identity"
	"infocraft.local/api/internal/testutil"
)

type bearerTransport string

func (b bearerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	request := r.Clone(r.Context())
	request.Header.Set("Authorization", "Bearer "+string(b))
	return http.DefaultTransport.RoundTrip(request)
}

func TestMCPPostgreSQLIntegration(t *testing.T) {
	pool := testutil.Database(t)
	owner, other := testutil.Owner(t, pool), testutil.Owner(t, pool)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	if _, err := pool.Exec(ctx, "UPDATE users SET status='active' WHERE id IN ($1,$2)", owner, other); err != nil {
		t.Fatal(err)
	}
	var project pgtype.UUID
	if err := pool.QueryRow(ctx, "INSERT INTO projects(owner_id,name) VALUES($1,'MCP Test') RETURNING id", owner).Scan(&project); err != nil {
		t.Fatal(err)
	}
	tokens, err := infomcp.ParseTokens(fmt.Sprintf(
		`[{"userId":"%s","sha256":"%x","expiresAt":"%s"},{"userId":"%s","sha256":"%x","expiresAt":"%s"},{"userId":"%s","sha256":"%x","expiresAt":"%s"}]`,
		owner, sha256.Sum256([]byte("test-a")), time.Now().Add(time.Hour).Format(time.RFC3339),
		other, sha256.Sum256([]byte("test-b")), time.Now().Add(time.Hour).Format(time.RFC3339),
		owner, sha256.Sum256([]byte("expired")), time.Now().Add(-time.Hour).Format(time.RFC3339),
	))
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.DefaultRuntimeConfig()
	cfg.RequireOrigin = true
	cfg.ImageProviderMode = config.ProviderModeMock
	store := images.NewFileStore(t.TempDir(), infomcp.AssetPrefix)
	webAuth := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") == "Bearer test-a" {
				r = r.WithContext(identity.WithUserID(r.Context(), owner))
			} else if r.Header.Get("Authorization") == "Bearer test-b" {
				r = r.WithContext(identity.WithUserID(r.Context(), other))
			}
			next.ServeHTTP(w, r)
		})
	}
	const fixture = "../../../testdata/placeholder.png"
	var plannerCalls atomic.Int32
	integrations := infomcp.Integrations{
		PlanJSON: func(ctx context.Context, instruction, data string) (string, error) {
			plannerCalls.Add(1)
			return `{"layout":"stacked","order":[1,0],"illustrationBrief":"Two blue water drops"}`, nil
		},
	}
	router, worker := NewRouterWithWorker(pool, webAuth, cfg, Adapters{
		MCPTokens: tokens, AssetStore: store, StagingStore: images.NewFileStagingStore(t.TempDir()),
		ImageAdapter: mock.NewMockAdapter(fixture), MCPIntegrations: integrations,
	})
	server := httptest.NewServer(router)
	defer server.Close()
	connect := func(endpoint, token string) *sdk.ClientSession {
		t.Helper()
		client := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "1"}, nil)
		session, err := client.Connect(ctx, &sdk.StreamableClientTransport{
			Endpoint: endpoint + infomcp.Path, HTTPClient: &http.Client{Transport: bearerTransport(token)},
			DisableStandaloneSSE: true, MaxRetries: -1,
		}, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = session.Close() })
		return session
	}
	a, b := connect(server.URL, "test-a"), connect(server.URL, "test-b")
	tools, err := a.ListTools(ctx, nil)
	if err != nil || len(tools.Tools) != 8 {
		t.Fatalf("tools=%v err=%v", tools, err)
	}
	var createDescription string
	for _, tool := range tools.Tools {
		if tool.Name == "create_infographic" {
			createDescription = tool.Description
		}
	}
	if !strings.Contains(createDescription, "free sample") || strings.Contains(createDescription, "platform billing") {
		t.Fatalf("incorrect mock billing description: %q", createDescription)
	}

	call := func(s *sdk.ClientSession, name string, args map[string]any) (*sdk.CallToolResult, error) {
		return s.CallTool(ctx, &sdk.CallToolParams{Name: name, Arguments: args})
	}
	input := map[string]any{"projectId": project.String(), "prompt": "Lợi ích của trà", "idempotencyKey": "one"}
	type response struct {
		data *sdk.CallToolResult
		err  error
	}
	responses := make(chan response, 2)
	for range 2 {
		go func() {
			data, err := call(a, "generate_infographic", input)
			responses <- response{data, err}
		}()
	}
	var jobID, artifactID string
	for range 2 {
		answer := <-responses
		if answer.err != nil || answer.data.IsError {
			t.Fatalf("generate: %+v", answer)
		}
		result := answer.data.StructuredContent.(map[string]any)
		if jobID == "" {
			jobID, artifactID = result["jobId"].(string), result["artifactId"].(string)
		} else if jobID != result["jobId"] || artifactID != result["artifactId"] {
			t.Fatalf("duplicate allocation: %v", result)
		}
	}
	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM documents WHERE project_id=$1", project).Scan(&count); err != nil || count != 1 {
		t.Fatalf("artifact count=%d err=%v", count, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE documents SET revision=revision+1,
		spec=jsonb_set(spec, '{revision}', to_jsonb(revision+1)) WHERE id=$1`, artifactID); err != nil {
		t.Fatal(err)
	}
	replay, err := call(a, "generate_infographic", input)
	if err != nil || replay.IsError || replay.StructuredContent.(map[string]any)["jobId"] != jobID {
		t.Fatalf("expected original job after revision change: %v %v", replay, err)
	}
	newInput := map[string]any{"projectId": project.String(), "artifactId": artifactID, "prompt": "Dùng lại khung ảnh", "idempotencyKey": "existing"}
	existing, err := call(a, "generate_infographic", newInput)
	if err != nil || existing.IsError || existing.StructuredContent.(map[string]any)["artifactId"] != artifactID {
		t.Fatalf("expected generation on supplied artifact: %v %v", existing, err)
	}
	input["prompt"] = "Đổi yêu cầu"
	conflict, err := call(a, "generate_infographic", input)
	if err != nil || !conflict.IsError || !strings.Contains(conflict.Content[0].(*sdk.TextContent).Text, "idempotency_conflict") {
		t.Fatalf("expected conflict: %v %v", conflict, err)
	}
	jobArgs := map[string]any{"jobId": jobID}
	denied, err := call(b, "get_infographic_job", jobArgs)
	if err != nil || !denied.IsError || !strings.Contains(denied.Content[0].(*sdk.TextContent).Text, "not_found") {
		t.Fatalf("expected account isolation: %v %v", denied, err)
	}

	data, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	if processed, err := worker.ProcessOne(ctx); err != nil || !processed {
		t.Fatalf("image worker did not finish the MCP job: processed=%v err=%v", processed, err)
	}
	finished, err := call(a, "get_infographic_job", jobArgs)
	if err != nil || finished.IsError || finished.StructuredContent.(map[string]any)["status"] != "succeeded" {
		t.Fatalf("expected successful result: %v %v", finished, err)
	}
	var asset, job pgtype.UUID
	assetID, _ := finished.StructuredContent.(map[string]any)["resultAssetId"].(string)
	if err := asset.Scan(assetID); err != nil || !asset.Valid {
		t.Fatalf("expected a valid result asset, got %q", assetID)
	}
	_ = job.Scan(jobID)
	q := dbgen.New(pool)
	versionID, _ := finished.StructuredContent.(map[string]any)["versionId"].(string)
	if versionID == "" {
		t.Fatal("successful MCP job must expose its stored image version")
	}
	if _, err := q.UpdateJobStatus(ctx, dbgen.UpdateJobStatusParams{ID: job, Status: "succeeded", ResultAssetID: asset}); err != nil {
		t.Fatal(err)
	}
	webPath := fmt.Sprintf("/api/v1/projects/%s/artifacts/%s/image-versions", project, artifactID)
	webReq, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+webPath, nil)
	if err != nil {
		t.Fatal(err)
	}
	webReq.Header.Set("Authorization", "Bearer test-a")
	webRes, err := http.DefaultClient.Do(webReq)
	if err != nil {
		t.Fatal(err)
	}
	defer webRes.Body.Close()
	var history struct {
		Items []images.ImageVersion `json:"items"`
	}
	if err := json.NewDecoder(webRes.Body).Decode(&history); err != nil || webRes.StatusCode != http.StatusOK ||
		len(history.Items) != 1 || history.Items[0].VersionID != versionID || history.Items[0].AssetID != asset.String() {
		t.Fatalf("web history must list the MCP version exactly once: status=%d history=%+v err=%v", webRes.StatusCode, history, err)
	}
	for _, tc := range []struct {
		token, origin string
		code          int
	}{
		{"test-a", "", 200}, {"test-b", "", 404}, {"expired", "", 401},
		{"bad", "", 401}, {"", "", 401}, {"test-a", "https://invalid.example", 403},
	} {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+infomcp.AssetPrefix+asset.String(), nil)
		if tc.token != "" {
			req.Header.Set("Authorization", "Bearer "+tc.token)
		}
		if tc.origin != "" {
			req.Header.Set("Origin", tc.origin)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(res.Body)
		res.Body.Close()
		if err != nil || res.StatusCode != tc.code || (tc.code == 200 && string(body) != string(data)) {
			t.Fatalf("download status=%d want=%d err=%v", res.StatusCode, tc.code, err)
		}
	}

	t.Run("editable design from chat", func(t *testing.T) {
		args := map[string]any{"title": "Nước sạch", "content": []string{"25% hộ dân", "12 lít/ngày"}, "layout": "columns", "idempotencyKey": "demo"}
		for range 2 {
			go func() {
				data, err := call(a, "create_infographic", args)
				responses <- response{data, err}
			}()
		}
		var design map[string]any
		for range 2 {
			reply := <-responses
			if reply.err != nil || reply.data.IsError {
				t.Fatalf("create: %v %+v", reply.err, reply.data)
			}
			current := reply.data.StructuredContent.(map[string]any)
			if design != nil && (design["jobId"] != current["jobId"] || design["editorUrl"] != current["editorUrl"]) {
				t.Fatal("retry allocated a second design")
			}
			design = current
		}
		want := fmt.Sprintf("http://localhost:3000/projects/%s/artifacts/%s?mode=layers", design["projectId"], design["artifactId"])
		if design["editorUrl"] != want || design["jobId"] == nil || design["planner"] != "gemini" || design["layout"] != "columns" {
			t.Fatalf("unexpected design: %v", design)
		}
		readDesign := func(token string, expectedStatus int) editing.Spec {
			t.Helper()
			path := fmt.Sprintf("/api/v1/projects/%s/artifacts/%s", design["projectId"], design["artifactId"])
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+path, nil)
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer "+token)
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			if res.StatusCode != expectedStatus {
				t.Fatalf("artifact GET returned %d, expected %d", res.StatusCode, expectedStatus)
			}
			if expectedStatus != http.StatusOK {
				return editing.Spec{}
			}
			var result artifacts.Result
			if err := json.NewDecoder(res.Body).Decode(&result); err != nil {
				t.Fatal(err)
			}
			spec, err := editing.Parse(result.Document)
			if err != nil || spec.DocumentID.String() != design["artifactId"] || spec.Revision != result.Artifact.Revision {
				t.Fatalf("editor document and metadata disagree: %v", err)
			}
			return spec
		}
		readDesign("test-b", http.StatusNotFound)
		draft := readDesign("test-a", http.StatusOK)
		if draft.Revision != 2 || len(draft.Elements) != 5 || draft.Elements[0]["assetId"] != nil ||
			draft.Elements[1]["text"] != args["title"] || draft.Elements[2]["text"] != "12 lít/ngày" || draft.Elements[3]["text"] != "25% hộ dân" {
			t.Fatalf("unexpected initial layers: %+v", draft.Elements)
		}
		args["title"] = "Thay đổi"
		if reply, err := call(a, "create_infographic", args); err != nil || !reply.IsError || !strings.Contains(reply.Content[0].(*sdk.TextContent).Text, "idempotency_conflict") {
			t.Fatalf("conflict: %v %v", reply, err)
		}
		for range 3 {
			processed, err := worker.ProcessOne(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if !processed {
				break
			}
		}
		args["title"] = "Nước sạch"
		reply, err := call(a, "create_infographic", args)
		if err != nil || reply.IsError {
			t.Fatalf("replay after completion: %v %v", reply, err)
		}
		completed := reply.StructuredContent.(map[string]any)
		if completed["jobId"] != design["jobId"] || completed["editorUrl"] != want || completed["status"] != "succeeded" ||
			completed["resultAssetId"] == nil || completed["versionId"] == nil {
			t.Fatalf("expected completed original design: %v", completed)
		}
		again, err := call(a, "create_infographic", args)
		if err != nil || again.IsError {
			t.Fatalf("second replay: %v %v", again, err)
		}
		repeated := again.StructuredContent.(map[string]any)
		if repeated["jobId"] != design["jobId"] || repeated["editorUrl"] != want || repeated["planner"] != "gemini" || plannerCalls.Load() != 1 {
			t.Fatalf("second replay changed the design: %v", repeated)
		}
		var planMatches bool
		err = pool.QueryRow(ctx, `SELECT r.design_plan->>'layout'='columns'
			AND r.design_plan->'order'='[1,0]'::jsonb
			AND r.design_plan->>'illustrationBrief'='Two blue water drops'
			AND j.request_payload->>'prompt' LIKE '%Two blue water drops'
			AND j.request_payload->>'size'='1280x544'
			AND j.request_payload->>'illustrationOnly'='true'
			FROM mcp_requests r JOIN jobs j ON j.document_id=r.artifact_id
			WHERE j.id=$1`, design["jobId"]).Scan(&planMatches)
		if err != nil || !planMatches {
			t.Fatalf("stored plan or job prompt mismatch: %v", err)
		}
		var projects, jobs int
		err = pool.QueryRow(ctx, `SELECT count(DISTINCT p.id), count(j.id)
			FROM projects p LEFT JOIN jobs j ON j.project_id=p.id
			WHERE p.owner_id=$1 AND p.id<>$2`, owner, project).Scan(&projects, &jobs)
		if err != nil || projects != 1 || jobs != 1 {
			t.Fatalf("expected a single new project and job, got %d and %d: %v", projects, jobs, err)
		}
		saved := readDesign("test-a", http.StatusOK)
		if saved.Revision != 3 || len(saved.Elements) != 5 || saved.Elements[0]["assetId"] != completed["resultAssetId"] ||
			saved.Elements[1]["text"] != args["title"] || saved.Elements[2]["text"] != "12 lít/ngày" || saved.Elements[3]["text"] != "25% hộ dân" {
			t.Fatalf("unexpected completed layers: %+v", saved.Elements)
		}

		t.Run("GPTi2 failure keeps text and never resubmits", func(t *testing.T) {
			var calls atomic.Int32
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				var payload struct{ Prompt, Size string }
				if err := json.NewDecoder(r.Body).Decode(&payload); err != nil ||
					r.URL.Path != "/images/jobs" || payload.Size != "1280x544" ||
					!strings.HasSuffix(payload.Prompt, "Two blue water drops") ||
					!strings.Contains(payload.Prompt, "No typography") || strings.Contains(payload.Prompt, "25%") {
					t.Errorf("unexpected illustration request: %v %+v", err, payload)
				}
				w.WriteHeader(http.StatusGatewayTimeout)
				_, _ = io.WriteString(w, `{"error":{"message":"cannot complete synchronously"}}`)
			}))
			defer upstream.Close()
			_, failureWorker := NewRouterWithWorker(pool, webAuth, cfg, Adapters{
				ImageAdapter: provider.NewGPTi2Adapter(provider.Config{BaseURL: upstream.URL, APIKey: "test"}),
				AssetStore:   store, StagingStore: images.NewFileStagingStore(t.TempDir()),
			})
			args["idempotencyKey"] = "illustration-timeout"
			create := func() map[string]any {
				t.Helper()
				response, err := call(a, "create_infographic", args)
				if err != nil || response.IsError {
					t.Fatalf("create: %v %v", response, err)
				}
				return response.StructuredContent.(map[string]any)
			}
			design = create()
			if processed, err := failureWorker.ProcessOne(ctx); err != nil || !processed {
				t.Fatalf("worker: %t %v", processed, err)
			}
			replay := create()
			if replay["status"] != "failed" || replay["editorUrl"] != design["editorUrl"] || replay["jobId"] != design["jobId"] || calls.Load() != 1 {
				t.Fatalf("unexpected replay: %v, upstream calls: %d", replay, calls.Load())
			}
			textOnly := readDesign("test-a", http.StatusOK)
			if textOnly.Revision != 2 || textOnly.Elements[0]["assetId"] != nil || textOnly.Elements[2]["text"] != "12 lít/ngày" {
				t.Fatalf("lost editable draft: %+v", textOnly.Elements)
			}
		})
	})

	t.Run("preserve edits during generation", func(t *testing.T) {
		args := map[string]any{"title": "Trước khi sửa", "content": []string{"12 lít/ngày"}, "idempotencyKey": "early-edit"}
		reply, err := call(a, "create_infographic", args)
		if err != nil || reply.IsError {
			t.Fatalf("create: %v %v", reply, err)
		}
		design := reply.StructuredContent.(map[string]any)
		if design["planner"] != "rules" || design["layout"] != "stacked" {
			t.Fatalf("expected fallback for incorrect point count: %v", design)
		}
		if _, err := pool.Exec(ctx, `UPDATE documents SET revision=revision+1,
			spec=jsonb_set(jsonb_set(spec, '{revision}', to_jsonb(revision+1)), '{elements,1,text}', '"Đã sửa"')
			WHERE id=$1`, design["artifactId"]); err != nil {
			t.Fatal(err)
		}
		if processed, err := worker.ProcessOne(ctx); err != nil || !processed {
			t.Fatalf("worker: processed=%t err=%v", processed, err)
		}
		var preserved bool
		err = pool.QueryRow(ctx, `SELECT d.revision=3 AND d.spec#>>'{elements,1,text}'='Đã sửa'
			AND d.spec#>>'{elements,0,assetId}' IS NULL AND j.status='succeeded'
			FROM documents d JOIN jobs j ON j.document_id=d.id
			JOIN image_versions v ON v.job_id=j.id WHERE j.id=$1`, design["jobId"]).Scan(&preserved)
		if err != nil || !preserved {
			t.Fatalf("expected user revision and image history: %v", err)
		}
	})

	t.Run("pending handoffs", func(t *testing.T) {
		var credential pgtype.UUID
		_ = credential.Scan("6c75aa42-5918-46d4-9431-e310d7bb5891")
		var mockedJob pgtype.UUID
		router, _ := NewRouterWithWorker(pool, nil, cfg, Adapters{
			AssetStore: store, StagingStore: images.NewFileStagingStore(t.TempDir()),
			MCPIntegrations: infomcp.Integrations{
				VerifyBearer: func(_ context.Context, token string) (pgtype.UUID, error) {
					if token == "mock-oauth" {
						return owner, nil
					}
					return pgtype.UUID{}, nil
				},
				GeneratePersonal: func(ctx context.Context, service *images.Service, params images.GenerateImageParams, billing infomcp.BillingSelection) (*images.Job, error) {
					if params.OwnerID != owner.String() || billing.Provider != "gemini" || billing.CredentialID != credential.String() {
						return nil, fmt.Errorf("unexpected mock billing request")
					}
					return service.GenerateImageAdvanced(ctx, params)
				},
			},
		})
		mockServer := httptest.NewServer(router)
		defer mockServer.Close()
		client := connect(mockServer.URL, "mock-oauth")
		input := map[string]any{"projectId": project.String(), "prompt": "Thử đầu nối BYOK", "idempotencyKey": "mock-personal",
			"imageBilling": map[string]string{"source": "user", "provider": "gemini", "credentialId": credential.String()}}
		created, err := call(client, "generate_infographic", input)
		if err != nil || created.IsError {
			t.Fatalf("mock personal generation: %v %v", created, err)
		}
		_ = mockedJob.Scan(created.StructuredContent.(map[string]any)["jobId"].(string))
		args := map[string]any{"jobId": mockedJob.String()}
		queued, err := call(client, "get_infographic_job", args)
		if err != nil || queued.IsError || queued.StructuredContent.(map[string]any)["versionId"] != nil {
			t.Fatalf("queued mock job must omit versionId: %v %v", queued, err)
		}
		if _, err := q.UpdateJobStatus(ctx, dbgen.UpdateJobStatusParams{ID: mockedJob, Status: "succeeded", ResultAssetID: asset}); err != nil {
			t.Fatal(err)
		}
		completed, err := call(client, "get_infographic_job", args)
		version, versionErr := q.GetImageVersionIDByJob(ctx, mockedJob)
		if err != nil || versionErr != nil || completed.IsError || completed.StructuredContent.(map[string]any)["versionId"] != version.String() {
			t.Fatalf("completed mock job must include versionId: %v %v", completed, err)
		}
		input["imageBilling"] = map[string]string{"source": "user", "provider": "openai", "credentialId": credential.String()}
		changed, err := call(client, "generate_infographic", input)
		if err != nil || !changed.IsError || !strings.Contains(changed.Content[0].(*sdk.TextContent).Text, "idempotency_conflict") {
			t.Fatalf("expected conflict when billing changes: %v %v", changed, err)
		}
	})

	t.Run("PNG uses Studio layout and provider artwork while Editor keeps text layers", func(t *testing.T) {
		const title = "Cô bé quàng khăn đỏ"
		points := []string{"Cô bé gặp sói trên đường", "Cô bé đến nhà bà"}
		type providerRequest struct {
			Prompt string
			Size   string
		}
		requests := make(chan providerRequest, 1)
		var editCalls atomic.Int32
		sourceImage, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		var jpegImage bytes.Buffer
		if err := jpeg.Encode(&jpegImage, sourceImage, nil); err != nil {
			t.Fatal(err)
		}
		upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/images/jobs/edits" {
				file, _, err := r.FormFile("image[]")
				if err != nil {
					t.Errorf("edit request missing the source image: %v", err)
					http.Error(w, "missing source", http.StatusBadRequest)
					return
				}
				defer r.MultipartForm.RemoveAll()
				defer file.Close()
				source, err := io.ReadAll(file)
				expectedSource := data
				if strings.HasPrefix(r.FormValue("prompt"), "Đổi màu từ file JPEG đã gửi") {
					expectedSource = jpegImage.Bytes()
				}
				if err != nil || !bytes.Equal(source, expectedSource) || !strings.HasPrefix(r.FormValue("prompt"), "Đổi màu") {
					t.Errorf("incorrect source image or edit prompt: %v", err)
				}
				editCalls.Add(1)
				w.Header().Set("Content-Type", "application/json")
				output := data
				if strings.Contains(r.FormValue("prompt"), "JPEG") {
					output = jpegImage.Bytes()
				}
				fmt.Fprintf(w, `{"data":[{"b64_json":%q}]}`, base64.StdEncoding.EncodeToString(output))
				return
			}
			if r.Method == http.MethodGet && r.URL.Path == "/images/jobs/job_png_1" {
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprintf(w, `{"id":"job_png_1","status":"succeeded","data":[{"b64_json":%q}]}`, base64.StdEncoding.EncodeToString(data))
				return
			}
			var payload providerRequest
			if r.URL.Path != "/images/jobs" || json.NewDecoder(r.Body).Decode(&payload) != nil {
				http.Error(w, "unexpected image provider request", http.StatusBadRequest)
				return
			}
			select {
			case requests <- payload:
			default:
				t.Error("the PNG was generated more than once")
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusAccepted)
			_, _ = io.WriteString(w, `{"id":"job_png_1","status":"queued"}`)
		}))
		defer upstream.Close()
		realConfig := cfg
		realConfig.ImageProviderMode = config.ProviderModeReal
		directIntegrations := integrations
		directIntegrations.PlanJSON = func(ctx context.Context, instruction, data string) (string, error) {
			if !strings.Contains(instruction, "Available layouts:") {
				return integrations.PlanJSON(ctx, instruction, data)
			}
			plannerCalls.Add(1)
			if !strings.Contains(instruction, "comic-strip") || !strings.Contains(data, title) {
				return "", fmt.Errorf("catalog or story source missing")
			}
			return `{"topic":"Cô bé quàng khăn đỏ","summary":"Kể lại theo các cảnh","kind":"scenes","language":"vi","sections":["Gặp sói","Nhà bà"],"recommendations":[
				{"layoutId":"comic-strip","reason":"Mỗi cảnh một khung"},
				{"layoutId":"story-mountain","reason":"Làm rõ cao trào"}]}`, nil
		}
		directRouter, directWorker := NewRouterWithWorker(pool, webAuth, realConfig, Adapters{
			MCPTokens: tokens, AssetStore: store, StagingStore: images.NewFileStagingStore(t.TempDir()),
			ImageAdapter:    provider.NewGPTi2Adapter(provider.Config{BaseURL: upstream.URL, APIKey: "test", Size: "1024x1536", Quality: "low"}),
			MCPIntegrations: directIntegrations,
		})
		directServer := httptest.NewServer(directRouter)
		defer directServer.Close()
		a, b := connect(directServer.URL, "test-a"), connect(directServer.URL, "test-b")

		beforePlanning := plannerCalls.Load()
		outputChoices, err := call(a, "suggest_infographic_layouts", map[string]any{"prompt": "tạo ảnh", "output": "png"})
		if err != nil || outputChoices.IsError {
			t.Fatalf("output choices: %v %v", outputChoices, err)
		}
		choices := outputChoices.StructuredContent.(map[string]any)
		if len(choices["outputs"].([]any)) != 2 || choices["question"] == nil || choices["recommendedLayout"] != nil || plannerCalls.Load() != beforePlanning {
			t.Fatalf("expected output selection before layout planning: %v", choices)
		}
		suggestion, err := call(a, "suggest_infographic_layouts", map[string]any{"title": title, "content": points, "output": "png", "userOutputChoice": "1"})
		if err != nil || suggestion.IsError {
			t.Fatalf("suggest: %v %v", suggestion, err)
		}
		picks := suggestion.StructuredContent.(map[string]any)
		if picks["recommendedLayout"] != "comic-strip" || picks["planner"] != "gemini" || picks["output"] != "png" ||
			len(picks["layouts"].([]any)) != 2 || len(picks["availableLayouts"].([]any)) <= 2 ||
			picks["layouts"].([]any)[1].(map[string]any)["id"] != "story-mountain" || len(picks["outputs"].([]any)) != 2 {
			t.Fatalf("expected Studio catalog recommendations and two output options: %v", picks)
		}
		var projects int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM projects WHERE owner_id=$1 AND name=$2", owner, title).Scan(&projects); err != nil || projects != 0 {
			t.Fatalf("suggestion allocated a project: count=%d err=%v", projects, err)
		}
		input := map[string]any{"title": title, "content": points, "output": "png", "idempotencyKey": "guided", "prompt": "Use a watercolor style."}
		unconfirmed, err := call(a, "create_infographic", input)
		if err != nil || !unconfirmed.IsError {
			t.Fatalf("PNG flow accepted an unselected layout: %v %v", unconfirmed, err)
		}
		input["layout"] = "comic-strip"
		unconfirmed, err = call(a, "create_infographic", input)
		if err != nil || !unconfirmed.IsError || !strings.Contains(unconfirmed.Content[0].(*sdk.TextContent).Text, "output_choice_required") {
			t.Fatalf("layout choice alone must not authorize a new PNG: %v %v", unconfirmed, err)
		}
		input["userOutputChoice"] = "1"
		created, err := call(a, "create_infographic", input)
		if err != nil || created.IsError {
			t.Fatalf("guided create: %v %v", created, err)
		}
		design := created.StructuredContent.(map[string]any)
		if design["layout"] != "comic-strip" || design["output"] != "png" || design["editorUrl"] != nil || plannerCalls.Load() != beforePlanning+1 {
			t.Fatalf("explicit layout and output were lost: %v", design)
		}
		delete(input, "userOutputChoice") // Old clients can still replay an accepted design.
		replay, err := call(a, "create_infographic", input)
		if err != nil || replay.IsError || replay.StructuredContent.(map[string]any)["jobId"] != design["jobId"] {
			t.Fatalf("PNG replay: %v %v", replay, err)
		}
		var imageOnly bool
		err = pool.QueryRow(ctx, `SELECT jsonb_array_length(d.spec->'elements')=1
			AND d.spec#>>'{elements,0,kind}'='image'
			AND COALESCE(j.request_payload->>'illustrationOnly', 'false')='false'
			AND j.request_payload->>'layoutId'='comic-strip' AND d.last_layout_id='comic-strip'
			FROM jobs j JOIN documents d ON d.id=j.document_id WHERE j.id=$1`, design["jobId"]).Scan(&imageOnly)
		if err != nil || !imageOnly {
			t.Fatalf("direct PNG must reserve a complete image without text layers: %v", err)
		}

		args := map[string]any{"jobId": design["jobId"]}
		waiting, err := call(a, "get_infographic_png", args)
		if err != nil || waiting.IsError || waiting.StructuredContent.(map[string]any)["status"] != "queued" ||
			waiting.StructuredContent.(map[string]any)["downloadPath"] != nil {
			t.Fatalf("queued PNG: %v %v", waiting, err)
		}
		if processed, err := directWorker.ProcessOne(ctx); err != nil || !processed {
			t.Fatalf("worker: processed=%t err=%v", processed, err)
		}
		select {
		case received := <-requests:
			for _, phrase := range []string{title, points[0], points[1], "[Layout: comic-strip]", "Multiple panels in sequence", "watercolor style"} {
				if !strings.Contains(received.Prompt, phrase) {
					t.Fatalf("provider request omitted %q: %s", phrase, received.Prompt)
				}
			}
			if strings.Contains(received.Prompt, "No typography") || received.Size != "1024x1536" {
				t.Fatalf("unexpected provider-only PNG request: %+v", received)
			}
		default:
			t.Fatal("the worker did not call the image provider")
		}
		pngReply, err := call(a, "get_infographic_png", args)
		if err != nil || pngReply.IsError {
			t.Fatalf("PNG export: %v %v", pngReply, err)
		}
		export := pngReply.StructuredContent.(map[string]any)
		var inline []byte
		for _, item := range pngReply.Content {
			if im, ok := item.(*sdk.ImageContent); ok && im.MIMEType == "image/png" {
				inline = im.Data
			}
		}
		if !bytes.Equal(inline, data) || export["status"] != "succeeded" {
			t.Fatalf("expected the provider's original PNG, got %d bytes: %v", len(inline), export)
		}
		denied, err := call(b, "get_infographic_png", args)
		if err != nil || !denied.IsError || !strings.Contains(denied.Content[0].(*sdk.TextContent).Text, "not_found") {
			t.Fatalf("expected isolation on PNG tool: %v %v", denied, err)
		}
		path := export["downloadPath"].(string)
		if path != infomcp.PNGPrefix+design["jobId"].(string)+".png" {
			t.Fatalf("unexpected download path: %s", path)
		}
		for _, tc := range []struct {
			bearer string
			status int
		}{{"test-a", http.StatusOK}, {"test-b", http.StatusNotFound}, {"expired", http.StatusUnauthorized}} {
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, directServer.URL+path, nil)
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer "+tc.bearer)
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(res.Body)
			res.Body.Close()
			if err != nil || res.StatusCode != tc.status || (tc.status == http.StatusOK && !bytes.Equal(body, inline)) {
				t.Fatalf("PNG download status=%d want=%d err=%v", res.StatusCode, tc.status, err)
			}
		}

		versionID, _ := export["versionId"].(string)
		if versionID == "" || export["projectId"] != design["projectId"] || export["artifactId"] != design["artifactId"] {
			t.Fatalf("PNG missing edit context: %v", export)
		}
		match := func(client *sdk.ClientSession, args map[string]any, status string) map[string]any {
			t.Helper()
			got, err := call(client, "match_infographic_version", args)
			if err != nil || got.IsError {
				t.Fatalf("match attachment: %v %v", got, err)
			}
			fields := got.StructuredContent.(map[string]any)
			if fields["status"] != status || ((status == "matched") != (fields["sourceVersionId"] != nil)) {
				t.Fatalf("wanted %s: %v", status, fields)
			}
			return fields
		}
		attachment := map[string]any{"projectId": design["projectId"], "artifactId": design["artifactId"], "imageBase64": base64.StdEncoding.EncodeToString(inline)}
		match(b, attachment, "no_match")
		found := match(a, attachment, "matched")
		if found["sourceVersionId"] != versionID {
			t.Fatalf("unexpected source for uploaded PNG: %v", found)
		}
		delete(attachment, "imageBase64")
		attachment["sha256"] = fmt.Sprintf("%x", sha256.Sum256([]byte("different file")))
		match(a, attachment, "no_match")
		attachment["sha256"] = fmt.Sprintf("%x", sha256.Sum256(inline))
		editArgs := map[string]any{
			"projectId": design["projectId"], "artifactId": design["artifactId"], "sourceVersionId": found["sourceVersionId"],
			"prompt": "Đổi màu nền sang xanh", "idempotencyKey": "guided-edit-blue",
		}
		if denied, err := call(b, "edit_infographic", editArgs); err != nil || !denied.IsError || !strings.Contains(denied.Content[0].(*sdk.TextContent).Text, "not_found") {
			t.Fatalf("expected account isolation on edit: %v %v", denied, err)
		}
		editResponse, err := call(a, "edit_infographic", editArgs)
		if err != nil || editResponse.IsError {
			t.Fatalf("edit: %v %v", editResponse, err)
		}
		editJob := editResponse.StructuredContent.(map[string]any)
		if editJob["projectId"] != design["projectId"] || editJob["artifactId"] != design["artifactId"] {
			t.Fatalf("edit changed project or artifact: %v", editJob)
		}
		retry, err := call(a, "edit_infographic", editArgs)
		if err != nil || retry.IsError || retry.StructuredContent.(map[string]any)["jobId"] != editJob["jobId"] {
			t.Fatalf("edit replay: %v %v", retry, err)
		}
		if processed, err := directWorker.ProcessOne(ctx); err != nil || !processed || editCalls.Load() != 1 {
			t.Fatalf("edit worker: processed=%t calls=%d err=%v", processed, editCalls.Load(), err)
		}
		editedPNG, err := call(a, "get_infographic_png", map[string]any{"jobId": editJob["jobId"]})
		if err != nil || editedPNG.IsError {
			t.Fatalf("edited PNG: %v %v", editedPNG, err)
		}
		edited := editedPNG.StructuredContent.(map[string]any)
		if edited["status"] != "succeeded" || edited["downloadPath"] == nil || edited["versionId"] == nil || edited["versionId"] == versionID {
			t.Fatalf("edited PNG missing new version: %v", edited)
		}
		editArgs["prompt"], editArgs["idempotencyKey"] = "Đổi màu nền sang tím từ bản đầu", "guided-edit-purple"
		// The fixture provider returned the same bytes for v1 and v2.
		ambiguous := match(a, attachment, "ambiguous")
		if len(ambiguous["versionNumbers"].([]any)) != 2 {
			t.Fatalf("expected both identical versions for user selection: %v", ambiguous)
		}
		branched, err := call(a, "edit_infographic", editArgs)
		if err != nil || branched.IsError {
			t.Fatalf("edit from v1 again: %v %v", branched, err)
		}
		if processed, err := directWorker.ProcessOne(ctx); err != nil || !processed || editCalls.Load() != 2 {
			t.Fatalf("branch worker: processed=%t calls=%d err=%v", processed, editCalls.Load(), err)
		}
		listArgs := map[string]any{"projectId": design["projectId"], "artifactId": design["artifactId"]}
		if denied, err := call(b, "list_infographic_versions", listArgs); err != nil || !denied.IsError {
			t.Fatalf("expected account isolation on version history: %v %v", denied, err)
		}
		history, err := call(a, "list_infographic_versions", listArgs)
		if err != nil || history.IsError {
			t.Fatalf("list versions: %v %v", history, err)
		}
		versions := history.StructuredContent.(map[string]any)["versions"].([]any)
		if len(versions) != 3 || versions[0].(map[string]any)["parentVersionId"] != versionID ||
			versions[1].(map[string]any)["versionId"] != edited["versionId"] || versions[1].(map[string]any)["parentVersionId"] != versionID ||
			versions[2].(map[string]any)["versionId"] != versionID {
			t.Fatalf("expected v2 and v3 to keep v1 as their parent: %v", versions)
		}
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM projects WHERE owner_id=$1 AND name=$2", owner, title).Scan(&projects); err != nil || projects != 1 {
			t.Fatalf("editing allocated another project: count=%d err=%v", projects, err)
		}
		// Both versions share a JPEG asset, but the user downloaded only the first as PNG.
		for i := range 2 {
			editArgs["prompt"], editArgs["idempotencyKey"] = "Đổi màu, xuất JPEG", fmt.Sprintf("jpeg-%d", i)
			if i == 1 {
				editArgs["prompt"] = "Đổi màu từ file JPEG đã gửi"
			}
			reply, err := call(a, "edit_infographic", editArgs)
			if err != nil || reply.IsError {
				t.Fatalf("JPEG edit: %v %v", reply, err)
			}
			if processed, err := directWorker.ProcessOne(ctx); err != nil || !processed {
				t.Fatalf("JPEG worker: processed=%t err=%v", processed, err)
			}
			if i == 0 {
				pngReply, err := call(a, "get_infographic_png", map[string]any{"jobId": reply.StructuredContent.(map[string]any)["jobId"]})
				if err != nil || pngReply.IsError {
					t.Fatalf("JPEG export: %v %v", pngReply, err)
				}
				for _, item := range pngReply.Content {
					if image, ok := item.(*sdk.ImageContent); ok {
						attachment["sha256"] = fmt.Sprintf("%x", sha256.Sum256(image.Data))
					}
				}
				// A fresh chat has only the attachment and its bearer, no design IDs.
				freshChat := map[string]any{"sha256": attachment["sha256"]}
				match(b, freshChat, "no_match")
				matched := match(a, freshChat, "matched")
				if matched["projectId"] != design["projectId"] || matched["artifactId"] != design["artifactId"] ||
					matched["sourceVersionId"] != pngReply.StructuredContent.(map[string]any)["versionId"] {
					t.Fatalf("fresh chat recovered wrong edit context: %v", matched)
				}
				editArgs["projectId"], editArgs["artifactId"], editArgs["sourceVersionId"] = matched["projectId"], matched["artifactId"], matched["sourceVersionId"]
			}
		}
		match(a, attachment, "ambiguous")

		delete(input, "prompt")
		input["layout"] = "columns"
		input["output"] = "editor"
		input["userOutputChoice"] = "2"
		conflict, err := call(a, "create_infographic", input)
		if err != nil || !conflict.IsError || !strings.Contains(conflict.Content[0].(*sdk.TextContent).Text, "idempotency_conflict") {
			t.Fatalf("switching generation mode must use a new key: %v %v", conflict, err)
		}
		input["idempotencyKey"] = "guided-editor"
		editorReply, err := call(a, "create_infographic", input)
		if err != nil || editorReply.IsError {
			t.Fatalf("editor create: %v %v", editorReply, err)
		}
		editor := editorReply.StructuredContent.(map[string]any)
		var editableLayers bool
		err = pool.QueryRow(ctx, `SELECT d.spec#>>'{elements,1,text}'=$2 AND d.spec#>>'{elements,2,text}'=$3
			AND d.spec#>>'{elements,3,text}'=$4 AND j.request_payload->>'illustrationOnly'='true'
			AND (d.spec#>>'{elements,2,frame,x}')::int < (d.spec#>>'{elements,3,frame,x}')::int
			AND d.spec#>>'{elements,2,frame,y}'=d.spec#>>'{elements,3,frame,y}'
			FROM jobs j JOIN documents d ON d.id=j.document_id WHERE j.id=$1`,
			editor["jobId"], title, points[0], points[1]).Scan(&editableLayers)
		if err != nil || !editableLayers || editor["jobId"] == design["jobId"] || editor["editorUrl"] == nil {
			t.Fatalf("Editor must create separate editable text layers and an illustration job: %v (%v)", editor, err)
		}
		if processed, err := worker.ProcessOne(ctx); err != nil || !processed {
			t.Fatalf("editor worker: processed=%t err=%v", processed, err)
		}
		editorPNG, err := call(a, "get_infographic_png", map[string]any{"jobId": editor["jobId"]})
		if err != nil || editorPNG.IsError {
			t.Fatalf("export editorial layers: %v %v", editorPNG, err)
		}
		var rendered []byte
		for _, item := range editorPNG.Content {
			if im, ok := item.(*sdk.ImageContent); ok {
				rendered = im.Data
			}
		}
		if len(rendered) == 0 || bytes.Equal(rendered, inline) {
			t.Fatal("expected rendered PNG including text layers")
		}
		attachment["sha256"] = fmt.Sprintf("%x", sha256.Sum256(rendered))
		match(a, attachment, "no_match")
		attachment["projectId"], attachment["artifactId"] = editor["projectId"], editor["artifactId"]
		if matched := match(a, attachment, "matched"); matched["sourceVersionId"] != editorPNG.StructuredContent.(map[string]any)["versionId"] {
			t.Fatalf("rendered PNG matched incorrect source: %v", matched)
		}
		global := match(a, map[string]any{"imageBase64": base64.StdEncoding.EncodeToString(inline)}, "ambiguous")
		projectsFound := map[any]bool{}
		for _, item := range global["candidates"].([]any) {
			candidate := item.(map[string]any)
			if candidate["projectName"] == "" || candidate["artifactName"] == "" || candidate["versionId"] == nil {
				t.Fatalf("choice is missing design or version details: %v", candidate)
			}
			projectsFound[candidate["projectId"]] = true
		}
		if !projectsFound[design["projectId"]] || !projectsFound[editor["projectId"]] {
			t.Fatalf("expected matching versions from both projects: %v", global)
		}
		match(a, map[string]any{"sha256": fmt.Sprintf("%x", sha256.Sum256([]byte("unseen image")))}, "no_match")
	})

	t.Run("concurrent create across replicas", func(t *testing.T) {
		const key = "concurrent-replicas"
		const title = "Tiết kiệm nước mỗi ngày"
		args := map[string]any{"title": title, "content": []string{"Khóa vòi", "Dùng lại nước"}, "idempotencyKey": key}
		started, release := make(chan struct{}, 2), make(chan struct{})
		makeReplica := func(plan string) *sdk.ClientSession {
			router, _ := NewRouterWithWorker(pool, webAuth, cfg, Adapters{
				MCPTokens: tokens, AssetStore: store, StagingStore: images.NewFileStagingStore(t.TempDir()),
				ImageAdapter: mock.NewMockAdapter(fixture),
				MCPIntegrations: infomcp.Integrations{
					PlanJSON: func(ctx context.Context, _, _ string) (string, error) {
						started <- struct{}{}
						select {
						case <-release:
							return plan, nil
						case <-ctx.Done():
							return "", ctx.Err()
						}
					},
				},
			})
			replica := httptest.NewServer(router)
			t.Cleanup(replica.Close)
			return connect(replica.URL, "test-a")
		}
		first := makeReplica(`{"layout":"stacked","order":[0,1],"illustrationBrief":"Two water drops"}`)
		second := makeReplica(`{"layout":"columns","order":[1,0],"illustrationBrief":"A flowing river"}`)
		replies := make(chan response, 2)
		create := func(client *sdk.ClientSession) {
			result, err := call(client, "create_infographic", args)
			replies <- response{result, err}
		}
		go create(first)
		select {
		case <-started:
		case <-ctx.Done():
			t.Fatal("first replica never reached the planner")
		}
		go create(second)
		// Let the calls overlap while either replica can enter planning. Also allow an
		// implementation that waits for the first replica and reuses the saved plan.
		select {
		case <-started:
			t.Log("both replicas entered the planner before either saved a design")
		case <-time.After(time.Second):
		}
		close(release)

		var design map[string]any
		for range 2 {
			reply := <-replies
			if reply.err != nil || reply.data.IsError {
				t.Fatalf("cross-replica create: %+v", reply)
			}
			result := reply.data.StructuredContent.(map[string]any)
			if design == nil {
				design = result
				continue
			}
			for _, field := range []string{"projectId", "artifactId", "jobId", "editorUrl", "layout", "planner"} {
				if result[field] != design[field] {
					t.Fatalf("%s differs across replicas: %v and %v", field, design[field], result[field])
				}
			}
		}
		var projects, requests, jobs int
		err := pool.QueryRow(ctx, `SELECT
			(SELECT count(*) FROM projects WHERE owner_id=$1 AND name=$2),
			(SELECT count(*) FROM mcp_requests WHERE owner_id=$1 AND idempotency_key=$3),
			(SELECT count(*) FROM jobs j JOIN projects p ON p.id=j.project_id WHERE p.owner_id=$1 AND p.name=$2)`,
			owner, title, " create:"+key).Scan(&projects, &requests, &jobs)
		if err != nil || projects != 1 || requests != 1 || jobs != 1 {
			t.Fatalf("expected one project, request, and job; got %d, %d, %d; err=%v", projects, requests, jobs, err)
		}
		var layout, brief, prompt string
		err = pool.QueryRow(ctx, `SELECT r.design_plan->>'layout', r.design_plan->>'illustrationBrief', j.request_payload->>'prompt'
			FROM mcp_requests r JOIN jobs j ON j.document_id=r.artifact_id WHERE j.id=$1`, design["jobId"]).Scan(&layout, &brief, &prompt)
		if err != nil || design["planner"] != "gemini" || design["layout"] != layout || brief == "" || !strings.HasSuffix(prompt, brief) {
			t.Fatalf("expected both clients and the job to use the saved plan: layout=%q brief=%q err=%v", layout, brief, err)
		}
	})
}
