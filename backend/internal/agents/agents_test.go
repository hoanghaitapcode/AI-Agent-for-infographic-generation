package agents

import (
	"bufio"
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5/pgtype"
	"image"
	"image/color"
	"image/png"
	"infocraft.local/api/internal/platform/identity"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	// Fake a local CLI at the actual subprocess boundary; no account/network.
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "--version":
			fmt.Println("codex-cli 0.120.0")
			os.Exit(0)
		case "login":
			fmt.Println("Logged in")
			os.Exit(0)
		case "debug":
			fmt.Println("{\"models\":[{\"slug\":\"live-model\",\"display_name\":\"Live Model\",\"visibility\":\"list\",\"supported_reasoning_levels\":[{\"effort\":\"high\"}],\"additional_speed_tiers\":[\"fast\"]}]}")
			os.Exit(0)
		case "app-server":
			fixtureApp()
			os.Exit(0)
		case "exec":
			fmt.Println("{\"type\":\"thread.started\",\"thread_id\":\"fixture\"}\n{\"type\":\"turn.started\"}\n{\"type\":\"item.completed\",\"item\":{\"type\":\"agent_message\",\"id\":\"1\",\"text\":\"OK\"}}\n{\"type\":\"turn.completed\",\"usage\":{\"input_tokens\":10,\"output_tokens\":1}}")
			os.Exit(0)
		}
	}
	os.Exit(m.Run())
}
func fixtureApp() {
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 4096), 4<<20)
	emit := func(m M) { fmt.Println(jsonString(m)) }
	thread := "thread-new"
	cwd := ""
	for scanner.Scan() {
		f := parse(scanner.Bytes())
		p := obj(f["params"])
		id := f["id"]
		switch f["method"] {
		case "initialize":
			emit(M{"id": id, "result": M{}})
		case "thread/list":
			root := str(p["cwd"])
			cwd = root
			data := []M{{"id": "recovered-native", "cwd": root, "modelProvider": "openai"}, {"id": "unrelated", "cwd": root + "-other", "modelProvider": "openai"}}
			if strings.Contains(root, "connection-handoff") {
				data = []M{{"id": "unrelated", "cwd": root + "-other", "modelProvider": "openai"}}
			}
			if strings.Contains(root, "ambiguous") || strings.Contains(root, "duplicates") {
				data = append(data, M{"id": "other-native", "cwd": root, "modelProvider": "openai"})
			}
			emit(M{"id": id, "result": M{"data": data}})
		case "thread/read":
			idValue := str(p["threadId"])
			turns := []M{}
			if strings.Contains(cwd, "duplicates") && idValue == "recovered-native" {
				turns = []M{{"status": "completed", "items": []M{{"type": "userMessage", "content": []M{{"type": "text", "text": "old"}}}, {"type": "agentMessage", "text": "old answer"}}}}
			}
			emit(M{"id": id, "result": M{"thread": M{"id": idValue, "cwd": cwd, "turns": turns}}})
		case "thread/start", "thread/resume":
			cwd = str(p["cwd"])
			if f["method"] == "thread/start" && strings.Contains(cwd, "connection-handoff") && p["modelProvider"] == "openai_chatgpt_plan" {
				thread = "oauth-" + digest(os.Getenv("CODEX_HOME"))[:12]
			}
			if f["method"] == "thread/resume" {
				thread = str(p["threadId"])
				if thread == "stale" {
					emit(M{"id": id, "error": M{"message": "no rollout found for thread id"}})
					continue
				}
				if thread == "retry" {
					emit(M{"id": id, "error": M{"message": "thread/resume failed"}})
					continue
				}
			}
			emit(M{"id": id, "result": M{"thread": M{"id": thread}}})
		case "turn/start":
			inputs := arr(p["input"])
			if len(inputs) > 0 {
				prompt := str(obj(inputs[0])["text"])
				if strings.Contains(prompt, "native-image-fixture") {
					if !contains(os.Args, "features.image_generation=true") || !strings.Contains(prompt, "Output mode: AI Image Generation") {
						emit(M{"id": id, "error": M{"message": "native image mode not configured"}})
						continue
					}
					var data bytes.Buffer
					_ = png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 80, 100)))
					root := filepath.Join(os.Getenv("CODEX_HOME"), "generated_images", thread)
					_ = os.MkdirAll(root, 0700)
					path := filepath.Join(root, "generated.png")
					_ = os.WriteFile(path, data.Bytes(), 0600)
					item := M{"type": "imageGeneration", "id": "native-image", "status": "completed", "savedPath": path}
					emit(M{"id": id, "result": M{"turn": M{"id": "turn-1"}}})
					emit(M{"method": "item/started", "params": M{"threadId": thread, "turnId": "turn-1", "item": M{"type": "imageGeneration", "id": "native-image", "status": "in_progress"}}})
					emit(M{"method": "item/completed", "params": M{"threadId": thread, "turnId": "turn-1", "item": item}})
					emit(M{"method": "turn/completed", "params": M{"threadId": thread, "turn": M{"id": "turn-1", "status": "completed", "items": []M{item}}}})
					continue
				}
				if strings.Contains(prompt, "generic-topic-fixture") && (!strings.Contains(prompt, "infographic-first") || !strings.Contains(prompt, "standalone topic") || !strings.Contains(prompt, "generic request to create an image")) {
					emit(M{"id": id, "error": M{"message": "InfoCraft default intent is missing"}})
					continue
				}
				if strings.Contains(prompt, "create-artifact-fixture") && strings.Contains(prompt, "INFOCRAFT LOCAL DESIGN CONTEXT") && strings.Contains(prompt, "comparison-matrix") {
					_ = os.MkdirAll(filepath.Join(cwd, "artifacts"), 0700)
					_ = os.WriteFile(filepath.Join(cwd, "artifacts", "fixture.svg"), []byte("<svg xmlns='http://www.w3.org/2000/svg' width='80' height='100'><rect width='80' height='100'/></svg>"), 0600)
				}
				if strings.HasPrefix(prompt, "continue-artifact-fixture") && thread == "thread-new" {
					if _, e := os.Stat(filepath.Join(cwd, "artifacts", "fixture.svg")); e != nil {
						emit(M{"id": id, "error": M{"message": "Unable to find prior artifact"}})
						continue
					}
				}
			}
			if len(inputs) > 0 {
				prompt := str(obj(inputs[0])["text"])
				if strings.Contains(prompt, "verify-oauth-home") && os.Getenv("CODEX_HOME") != filepath.Join(cwd, "isolated") {
					emit(M{"id": id, "error": M{"message": "wrong OAuth home"}})
					continue
				}
				if strings.Contains(prompt, "provider-error-fixture") {
					emit(M{"id": id, "result": M{"turn": M{"id": "turn-1"}}})
					emit(M{"method": "error", "params": M{"threadId": thread, "turnId": "turn-1", "willRetry": false, "error": M{"message": "Model provider unavailable"}}})
					continue // Deliberately no turn/completed frame.
				}
				if strings.Contains(prompt, "provider-overload-fixture") {
					emit(M{"id": id, "result": M{"turn": M{"id": "turn-1"}}})
					emit(M{"method": "error", "params": M{"threadId": thread, "turnId": "turn-1", "willRetry": true, "error": M{"message": "Reconnecting... 1/5", "codexErrorInfo": "serverOverloaded"}}})
					continue // Native retry would sleep for minutes.
				}
				if strings.Contains(prompt, "retry-stall-fixture") {
					emit(M{"id": id, "result": M{"turn": M{"id": "turn-1"}}})
					emit(M{"method": "error", "params": M{"threadId": thread, "turnId": "turn-1", "willRetry": true, "error": M{"message": "Reconnecting... 1/5"}}})
					for i := 0; i < 100; i++ {
						// Counters and unrelated notifications are not recovery.
						emit(M{"method": "thread/tokenUsage/updated", "params": M{"threadId": thread, "turnId": "turn-1", "tokenUsage": M{"total": M{"inputTokens": i}}}})
						emit(M{"method": "item/agentMessage/delta", "params": M{"threadId": "unrelated", "turnId": "turn-1", "itemId": "other", "delta": "not this turn"}})
						time.Sleep(20 * time.Millisecond)
					}
					continue
				}
				if strings.Contains(prompt, "retry-limit-fixture") || strings.Contains(prompt, "retry-recovers-fixture") {
					emit(M{"id": id, "result": M{"turn": M{"id": "turn-1"}}})
					recovered := strings.Contains(prompt, "retry-recovers-fixture")
					for i := 0; i < 4; i++ {
						emit(M{"method": "error", "params": M{"threadId": thread, "turnId": "turn-1", "willRetry": true, "error": M{"message": "Reconnecting..."}}})
						if recovered {
							emit(M{"method": "item/agentMessage/delta", "params": M{"threadId": thread, "turnId": "turn-1", "itemId": "response", "delta": "OK"}})
						}
					}
					if recovered {
						emit(M{"method": "turn/completed", "params": M{"threadId": thread, "turn": M{"id": "turn-1", "status": "completed"}}})
					}
					continue
				}
				if strings.Contains(prompt, "raster-loop-fixture") {
					_ = os.MkdirAll(filepath.Join(cwd, "artifacts"), 0700)
					_ = os.WriteFile(filepath.Join(cwd, "artifacts", "loop.svg"), []byte("<svg xmlns='http://www.w3.org/2000/svg' width='80' height='100'>"+strings.Repeat("<rect width='80' height='100' fill='blue'/><text x='5' y='10'>Fixture design</text>", 8)+"</svg>"), 0600)
					emit(M{"id": id, "result": M{"turn": M{"id": "turn-1"}}})
					for i := 0; i < 3; i++ {
						emit(M{"method": "item/completed", "params": M{"threadId": thread, "turnId": "turn-1", "item": M{"id": fmt.Sprint(i), "type": "mcpToolCall", "tool": "exec", "arguments": M{"command": "chrome.exe --screenshot"}, "status": "failed"}}})
					}
					continue // No terminal frame: host must hand off the source.
				}
			}
			if thread == "submitted-failure" {
				emit(M{"id": id, "error": M{"message": "network unavailable"}})
				continue
			}
			emit(M{"id": id, "result": M{"turn": M{"id": "turn-1"}}})
			emit(M{"method": "turn/started", "params": M{"threadId": thread, "turn": M{"id": "turn-1"}}})
			emit(M{"method": "item/agentMessage/delta", "params": M{"threadId": thread, "turnId": "turn-1", "itemId": "msg", "delta": "Xin "}})
			emit(M{"method": "item/completed", "params": M{"threadId": thread, "turnId": "turn-1", "item": M{"id": "msg", "type": "agentMessage", "text": "Xin chào"}}})
			emit(M{"method": "turn/completed", "params": M{"threadId": thread, "turn": M{"id": "turn-1", "status": "completed"}}})
		}
	}
}
func fixtureTurn(t *testing.T) Turn {
	t.Helper()
	bin, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	return Turn{Bin: bin, Cwd: t.TempDir(), Sandbox: "workspace-write", Transport: "app-server", Prompt: "next", Progress: func(M) {}}
}
func TestAppServerResume(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	for _, tc := range []struct{ resume, want string }{{"", "thread-new"}, {"native", "native"}, {"stale", ""}, {"retry", ""}} {
		t.Run(tc.resume, func(t *testing.T) {
			tr := fixtureTurn(t)
			tr.Resume = tc.resume
			var delta string
			tr.Progress = func(m M) {
				if m["type"] == "delta" {
					delta += str(m["text"])
				}
			}
			r, e := continueCodex(ctx, tr, "full history")
			if tc.want == "" {
				var failure *Failure
				if !errors.As(e, &failure) || failure.kind != "resume_required" || r.Thread != "" {
					t.Fatalf("resume should not silently start new thread: %+v %v", r, e)
				}
				return
			}
			if e != nil || r.Thread != tc.want || r.Answer != "Xin chào" || delta != "Xin chào" {
				t.Fatalf("result=%+v delta=%q err=%v", r, delta, e)
			}
		})
	}
	tr := fixtureTurn(t)
	tr.Resume = "submitted-failure"
	var reseed bool
	tr.Progress = func(m M) {
		if m["label"] == "reseeding" {
			reseed = true
		}
	}
	_, e := continueCodex(ctx, tr, "full history")
	if e == nil || reseed {
		t.Fatalf("submitted turn was replayed: %v", e)
	}
}
func TestOAuthHomeAndTerminalProviderError(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	tr := fixtureTurn(t)
	tr.Token = "fake-plan-token"
	tr.Home = filepath.Join(tr.Cwd, "isolated")
	tr.Prompt = "verify-oauth-home"
	if e := os.MkdirAll(tr.Home, 0700); e != nil {
		t.Fatal(e)
	}
	t.Setenv("CODEX_HOME", filepath.Join(tr.Cwd, "desktop"))
	r, e := runCodex(ctx, tr)
	if e != nil || r.Answer != "Xin chào" {
		t.Fatalf("isolated home: %+v %v", r, e)
	}
	if os.Getenv("CODEX_HOME") != filepath.Join(tr.Cwd, "desktop") {
		t.Fatal("parent home changed")
	}
	tr.Prompt = "provider-error-fixture"
	_, e = runCodex(ctx, tr)
	var f *Failure
	if !errors.As(e, &f) || !(f.kind == "model_unavailable" || f.kind == "provider_unavailable") {
		t.Fatalf("expected terminal provider error: %v", e)
	}
}
func TestReconnectIsBoundedAndAllowsRealRecovery(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	for _, tc := range []struct{ prompt, kind string }{
		{"provider-overload-fixture", "provider_overloaded"},
		{"retry-stall-fixture", "reconnect_timeout"},
		{"retry-limit-fixture", "reconnect_exhausted"},
		{"retry-recovers-fixture", ""},
	} {
		t.Run(tc.prompt, func(t *testing.T) {
			tr := fixtureTurn(t)
			tr.Resume = "native"
			tr.Prompt = tc.prompt
			tr.reconnectTimeout = 150 * time.Millisecond
			ready := 0
			tr.ThreadReady = func(id string) error {
				if id != "native" {
					t.Fatalf("unexpected thread %s", id)
				}
				ready++
				return nil
			}
			retries := 0
			tr.Progress = func(p M) {
				if p["label"] == "reconnecting" {
					retries++
				}
			}
			result, e := continueCodex(ctx, tr, "do not start a new thread")
			if ready != 1 {
				t.Fatalf("thread was resubmitted: %d", ready)
			}
			if tc.kind == "" {
				if e != nil || result.Thread != "native" || result.Answer != "OKOKOKOK" || retries != 4 {
					t.Fatalf("real recovery failed: %+v %v retries=%d", result, e, retries)
				}
				return
			}
			var failure *Failure
			if !errors.As(e, &failure) || failure.kind != tc.kind {
				t.Fatalf("wanted %s, got %+v %v", tc.kind, result, e)
			}
		})
	}
}

func TestOverloadPreservesSavedThreadAndArtifacts(t *testing.T) {
	s := testService(t)
	bin, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	t.Setenv("CODEX_BIN", bin)
	t.Setenv("CODEX_TRANSPORT", "app-server")
	t.Setenv("MINI_CODEX_SANDBOX", "workspace-write")
	t.Setenv("MINI_IMAGE_API_KEY", "")
	w, e := s.workspace("user", "overload")
	if e != nil {
		t.Fatal(e)
	}
	_, e = w.write("artifacts/existing.png", []byte("fixture"), maxFile)
	w.Close()
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	req := ChatRequest{Agent: "codex", ChatID: "overload", Skill: true, Messages: []Message{{"user", "provider-overload-fixture"}}}
	_, e = s.runChat(ctx, "user", req, func(M) {})
	var failure *Failure
	if !errors.As(e, &failure) || failure.kind != "provider_overloaded" {
		t.Fatalf("expected overload, got %v", e)
	}
	saved, e := s.getSession("user:overload:codex")
	if e != nil || saved.Thread != "thread-new" || !saved.Pending {
		t.Fatalf("saved thread lost: %+v %v", saved, e)
	}
	req.Messages = []Message{{"user", "retry the design"}}
	resumed := false
	_, e = s.runChat(ctx, "user", req, func(m M) {
		if m["label"] == "resumed" {
			resumed = true
		}
	})
	if e != nil || !resumed {
		t.Fatalf("retry did not reuse the native thread: %v", e)
	}
	w, e = s.workspace("user", "overload")
	if e != nil {
		t.Fatal(e)
	}
	defer w.Close()
	if b, _, e := w.read("artifacts/existing.png", maxFile); e != nil || string(b) != "fixture" {
		t.Fatalf("existing artifact lost: %v", e)
	}
}
func TestRendererProbeIsNotDesign(t *testing.T) {
	if credibleDesignSVG([]byte("<svg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 1920 1080'><text>render test</text></svg>")) {
		t.Fatal("renderer probe counted as finished design")
	}
}
func TestRasterLoopHandsOffSourceAndKeepsNativeResume(t *testing.T) {
	s := testService(t)
	bin, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	t.Setenv("CODEX_BIN", bin)
	t.Setenv("CODEX_TRANSPORT", "app-server")
	t.Setenv("MINI_CODEX_SANDBOX", "workspace-write")
	t.Setenv("MINI_IMAGE_API_KEY", "")
	s.renderer = func(context.Context, []byte, bool) ([]byte, error) {
		t.Error("browser SVG must not launch backend renderer")
		return nil, errors.New("unexpected renderer")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	d := ChatRequest{Agent: "codex", ChatID: "fixture", Skill: true, BrowserSVG: true, Messages: []Message{{"user", "raster-loop-fixture"}}}
	handoff := false
	r, e := s.runChat(ctx, "user", d, func(event M) {
		if event["label"] == "artifact_handoff" {
			handoff = true
		}
	})
	if e != nil || !handoff {
		t.Fatalf("handoff failed: %+v %v", r, e)
	}
	files, ok := r["artifacts"].([]File)
	if !ok || len(files) != 1 || files[0].Path != "artifacts/loop.svg" {
		t.Fatalf("source missing: %+v", r)
	}
	if saved, e := s.getSession("user:fixture:codex"); e != nil || saved.Thread != "thread-new" || !saved.Pending {
		t.Fatalf("interrupted native thread should be retained for resume: %+v %v", saved, e)
	}
	w, e := s.workspace("user", "fixture")
	if e != nil {
		t.Fatal(e)
	}
	defer w.Close()
	var pngData bytes.Buffer
	png.Encode(&pngData, image.NewRGBA(image.Rect(0, 0, 80, 100)))
	src := files[0]
	if _, e = saveBrowserPNG(w, src.Path, src.ModifiedAt+1, src.Size, pngData.Bytes()); e == nil {
		t.Fatal("stale source accepted")
	}
	if _, e = saveBrowserPNG(w, src.Path, src.ModifiedAt, src.Size, []byte("not png")); e == nil {
		t.Fatal("invalid PNG accepted")
	}
	file, e := saveBrowserPNG(w, src.Path, src.ModifiedAt, src.Size, pngData.Bytes())
	if e != nil || file.Path != "artifacts/loop.png" || file.SourcePath != src.Path {
		t.Fatalf("browser export: %+v %v", file, e)
	}
}
func TestExecJSON(t *testing.T) {
	tr := fixtureTurn(t)
	tr.Transport = "exec-json"
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	r, e := runCodex(ctx, tr)
	if e != nil || r.Answer != "OK" || r.Thread != "fixture" {
		t.Fatalf("%+v %v", r, e)
	}
}
func testService(t *testing.T) *Service {
	t.Helper()
	root := t.TempDir()
	s := New("127.0.0.1:18080", []string{"http://localhost:3000"}, false)
	s.root = root
	s.probe = filepath.Join(root, "probe")
	s.legacy = filepath.Join(root, "legacy")
	s.oauth = newOAuth(root)
	t.Cleanup(func() {
		s.historyMu.Lock()
		defer s.historyMu.Unlock()
		if s.historyDB != nil {
			_ = s.historyDB.Close()
		}
	})
	os.MkdirAll(s.probe, 0700)
	return s
}
func TestCLIEnvironmentSeparatesBackendCredentials(t *testing.T) {
	old := startupProviderEnv
	defer func() { startupProviderEnv = old }()
	t.Setenv("OPENAI_API_KEY", "shell-provider-fixture")
	CaptureCLIEnvironment()
	t.Setenv("OPENAI_API_KEY", "backend-provider-fixture")
	t.Setenv("INFOCRAFT_MCP_TOKEN", "not-forwarded")
	env := strings.Join(cliEnv("codex", "codex", ""), "\n")
	if !strings.Contains(env, "OPENAI_API_KEY=shell-provider-fixture") || strings.Contains(env, "backend-provider-fixture") || strings.Contains(env, "not-forwarded") {
		t.Fatal("backend credential isolation failed")
	}
	planEnv := strings.Join(cliEnv("codex", "codex", "plan-fixture"), "\n")
	if !strings.Contains(planEnv, "ACCESS_TOKEN=plan-fixture") || strings.Contains(planEnv, "shell-provider-fixture") {
		t.Fatal("OAuth credential isolation failed")
	}
}
func TestWorkspaceAndLegacy(t *testing.T) {
	s := testService(t)
	w, e := s.workspace("user1", "chat")
	if e != nil {
		t.Fatal(e)
	}
	defer w.Close()
	if _, e = w.write("artifacts/design.svg", []byte("<svg/>"), maxFile); e != nil {
		t.Fatal(e)
	}
	for _, p := range []string{"../secret", "a\\b", "C:/secret", ".hidden", "a/../b", "artifacts/CON.png"} {
		if _, _, e = w.read(p, maxFile); e == nil {
			t.Fatalf("unsafe path accepted: %s", p)
		}
	}
	if _, e = w.write("artifacts/design.svg", []byte("overwrite"), maxFile); e == nil {
		t.Fatal("file overwritten")
	}
	other, e := s.workspace("user2", "chat")
	if e != nil {
		t.Fatal(e)
	}
	defer other.Close()
	if len(other.list()) != 0 {
		t.Fatal("account workspace leaked")
	}
	old := filepath.Join(s.legacy, "codex", "workspaces", "old")
	os.MkdirAll(old, 0700)
	os.WriteFile(filepath.Join(old, "artifact.png"), []byte("legacy"), 0600)
	legacy, e := s.workspace("user1", "old")
	if e != nil || len(legacy.list()) != 1 {
		t.Fatalf("legacy: %v", e)
	}
	legacy.Close()
	foreign, e := s.workspace("user2", "old")
	if e != nil || len(foreign.list()) != 0 {
		t.Fatalf("legacy owner not isolated: %v", e)
	}
	foreign.Close()
}
func TestWorkspaceHidesTechnicalFilesBeforeLimit(t *testing.T) {
	s := testService(t)
	w, e := s.workspace("user", "chat")
	if e != nil {
		t.Fatal(e)
	}
	defer w.Close()
	for i := 0; i < 520; i++ {
		if _, e := w.write(fmt.Sprintf("preview/profile/Default/cache/%03d", i), []byte("junk"), maxFile); e != nil {
			t.Fatal(e)
		}
	}
	for _, path := range []string{"artifacts/design.svg", "artifacts/design.png", "uploads/input.txt", "artifacts/preview/profile/LOG", "preview/attempt.png", "old.png"} {
		if _, e := w.write(path, []byte("fixture"), maxFile); e != nil {
			t.Fatal(e)
		}
	}
	got := w.list()
	if len(got) != 4 || got[0].Path != "artifacts/design.png" || got[3].Path != "uploads/input.txt" {
		t.Fatalf("unexpected workspace files: %+v", got)
	}
	if visibleWorkspaceFile("preview/profile/Default/LOG") {
		t.Fatal("preview profile exposed via API")
	}
}
func TestArtifacts(t *testing.T) {
	s := testService(t)
	w, e := s.workspace("user", "chat")
	if e != nil {
		t.Fatal(e)
	}
	defer w.Close()
	before := snapshot(w)
	s.renderer = func(ctx context.Context, b []byte, svg bool) ([]byte, error) {
		if !svg {
			return nil, errors.New("expected SVG")
		}
		var out bytes.Buffer
		im := image.NewRGBA(image.Rect(0, 0, 80, 100))
		im.Set(10, 10, color.Black)
		png.Encode(&out, im)
		return out.Bytes(), nil
	}
	w.write("artifacts/design.svg", []byte("<svg/>"), maxFile)
	files, warnings := s.collect(context.Background(), w, before, func(M) {})
	if len(warnings) != 0 || len(files) != 2 || files[1].Path != "artifacts/design.png" {
		t.Fatalf("%+v %+v", files, warnings)
	}
	// Explicit regeneration never overwrites an existing raster.
	f, e := s.render(context.Background(), w, "artifacts/design.svg")
	if e != nil || !strings.Contains(f.Path, "preview-") {
		t.Fatalf("%+v %v", f, e)
	}
}
func TestServiceChatWithArtifactsAndNativeResume(t *testing.T) {
	s := testService(t)
	bin, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	t.Setenv("CODEX_BIN", bin)
	t.Setenv("CODEX_TRANSPORT", "app-server")
	t.Setenv("MINI_CODEX_SANDBOX", "workspace-write")
	t.Setenv("MINI_IMAGE_API_KEY", "")
	s.renderer = func(context.Context, []byte, bool) ([]byte, error) {
		var b bytes.Buffer
		png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 80, 100)))
		return b.Bytes(), nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	req := ChatRequest{Agent: "codex", ChatID: "chat", Skill: true, SkillID: "infographic", Messages: []Message{{"user", "create-artifact-fixture"}}}
	result, e := s.runChat(ctx, "user", req, func(M) {})
	if e != nil {
		t.Fatal(e)
	}
	files, ok := result["artifacts"].([]File)
	if !ok || len(files) != 2 || files[1].Path != "artifacts/fixture.png" {
		t.Fatalf("expected source and converted PNG: %+v", result)
	}
	req.Messages = append(req.Messages, Message{"assistant", str(result["answer"])}, Message{"user", "continue-artifact-fixture"})
	// Recreate the Go service, as when the backend is restarted.
	restarted := testService(t)
	restarted.root = s.root
	restarted.legacy = s.legacy
	restarted.renderer = s.renderer
	s = restarted
	req.Model = "live-model"
	resumed := false
	result, e = s.runChat(ctx, "user", req, func(event M) {
		if event["label"] == "resumed" {
			resumed = true
		}
	})
	if e != nil || !resumed || result["answer"] != "Xin chào" {
		t.Fatalf("native resume failed: %+v %v resumed=%v", result, e, resumed)
	}
}

func TestLegacyThreadRecoveryAndExplicitRestart(t *testing.T) {
	s := testService(t)
	bin, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	t.Setenv("CODEX_BIN", bin)
	t.Setenv("CODEX_TRANSPORT", "app-server")
	t.Setenv("MINI_CODEX_SANDBOX", "workspace-write")
	t.Setenv("MINI_IMAGE_API_KEY", "")
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	req := ChatRequest{Agent: "codex", ChatID: "old-chat", Skill: true, Messages: []Message{{"user", "old"}, {"assistant", "old answer"}, {"user", "generic-topic-fixture: tạo ảnh chó"}}}
	resumed := false
	_, e = s.runChat(ctx, "user", req, func(event M) {
		if event["label"] == "resumed" {
			resumed = true
		}
	})
	if e != nil || !resumed {
		t.Fatalf("failed to recover original thread: %v", e)
	}
	saved, e := s.getSession("user:old-chat:codex")
	if e != nil || saved.Thread != "recovered-native" {
		t.Fatalf("wrong recovered thread: %+v %v", saved, e)
	}
	req.ChatID = "duplicates"
	_, e = s.runChat(ctx, "user", req, func(M) {})
	saved, getErr := s.getSession("user:duplicates:codex")
	if e != nil || getErr != nil || saved.Thread != "recovered-native" {
		t.Fatalf("could not match duplicate threads against history: %+v %v %v", saved, getErr, e)
	}
	req.ChatID = "ambiguous"
	req.ContinueAcrossConnection = true // no other known connection: still must not create a duplicate.
	_, e = s.runChat(ctx, "user", req, func(M) {})
	var failure *Failure
	if !errors.As(e, &failure) || failure.kind != "resume_required" {
		t.Fatalf("ambiguous recovery started an unsolicited thread: %v", e)
	}
	if saved, e := s.getSession("user:ambiguous:codex"); e != nil || saved.Thread != "" {
		t.Fatalf("unexpected session: %+v %v", saved, e)
	}
	req.RestartThread = true
	_, e = s.runChat(ctx, "user", req, func(M) {})
	if e != nil {
		t.Fatalf("explicit new thread: %v", e)
	}
}

func TestLocalContextAndCLIModels(t *testing.T) {
	s := testService(t)
	skill, _, e := s.skill("infographic")
	if e != nil {
		t.Fatal(e)
	}
	p := contextPrompt(skill)
	for _, v := range []string{"comparison-matrix", "templates", "styles", "suggest", "PNG"} {
		if !strings.Contains(p, v) {
			t.Fatalf("missing %s", v)
		}
	}
	if len(p) > 150000 {
		t.Fatal("context exceeds limit")
	}
	m := parseModels("{\"models\":[{\"slug\":\"a\",\"visibility\":\"list\",\"additional_speed_tiers\":[\"fast\"]},{\"slug\":\"hidden\",\"visibility\":\"hidden\"}]}")
	if len(m) != 2 || m[1]["serviceTierOptions"] == nil {
		t.Fatalf("%+v", m)
	}
}
func TestHTTPWorkspaceAndAuth(t *testing.T) {
	s := testService(t)
	id := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}
	call := func(method, path, body string, auth bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://127.0.0.1:18080/api/agents"+path, strings.NewReader(body))
		r.RemoteAddr = "127.0.0.1:1234"
		r.Header.Set("Content-Type", "application/json")
		if auth {
			r = r.WithContext(identity.WithUserID(r.Context(), id))
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	if w := call("GET", "/workspace?chatId=chat", "", false); w.Code != 401 {
		t.Fatal(w.Code)
	}
	if w := call("POST", "/workspace/upload", jsonString(M{"chatId": "chat", "name": "hello.txt", "base64": base64.StdEncoding.EncodeToString([]byte("hello"))}), true); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := call("GET", "/workspace/file?chatId=chat&path=uploads%2Fhello.txt&preview=1", "", true); w.Code != 200 || w.Body.String() != "hello" || !strings.Contains(w.Header().Get("Content-Disposition"), "attachment") {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := call("GET", "/workspace/file?chatId=chat&path=..%2Fsecret", "", true); w.Code != 404 {
		t.Fatal(w.Code)
	}
}

type roundTripper func(*http.Request) (*http.Response, error)

func (f roundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestOAuthPKCEAndVerifiedIdentity(t *testing.T) {
	o := newOAuth(t.TempDir())
	private, e := rsa.GenerateKey(rand.Reader, 2048)
	if e != nil {
		t.Fatal(e)
	}
	var nonce, verifier string
	encode := func(v any) string { b, _ := json.Marshal(v); return base64.RawURLEncoding.EncodeToString(b) }
	clientID := "oaiapp_fixture"
	o.http.Transport = roundTripper(func(r *http.Request) (*http.Response, error) {
		var response M
		switch r.URL.Path {
		case "/api/accounts/oauth/token":
			r.ParseForm()
			if r.Form.Get("code_verifier") != verifier || r.Form.Get("client_id") != clientID {
				t.Errorf("PKCE/client mismatch")
			}
			part := encode(M{"alg": "RS256", "kid": "fixture"}) + "." + encode(M{"iss": issuer, "aud": clientID, "nonce": nonce, "sub": "account", "email": "fixture@example.com", "exp": time.Now().Add(time.Hour).Unix()})
			hash := sha256.Sum256([]byte(part))
			sig, _ := rsa.SignPKCS1v15(rand.Reader, private, crypto.SHA256, hash[:])
			response = M{"access_token": "secret", "refresh_token": "refresh", "expires_in": 3600, "token_type": "Bearer", "scope": scopes, "id_token": part + "." + base64.RawURLEncoding.EncodeToString(sig)}
		case "/.well-known/openid-configuration":
			response = M{"issuer": issuer, "jwks_uri": issuer + "/jwks"}
		case "/jwks":
			response = M{"keys": []M{{"kid": "fixture", "kty": "RSA", "n": base64.RawURLEncoding.EncodeToString(private.N.Bytes()), "e": base64.RawURLEncoding.EncodeToString([]byte{1, 0, 1})}}}
		case "/v1/models":
			if r.Header.Get("Authorization") != "Bearer secret" {
				t.Error("missing bearer")
			}
			response = M{"models": []M{{"slug": "model", "visibility": "list", "display_name": "Model"}}}
		default:
			t.Errorf("unexpected route %s", r.URL.Path)
			response = M{}
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(jsonString(response))), Header: http.Header{}}, nil
	})
	redirect := "http://127.0.0.1:18080/api/agents/auth/openai/callback"
	start, e := o.authorize("user", redirect, false)
	if e != nil {
		t.Fatal(e)
	}
	u, _ := url.Parse(start)
	state := u.Query().Get("state")
	verifier = o.pending[state].Verifier
	nonce = u.Query().Get("nonce")
	hash := sha256.Sum256([]byte(verifier))
	if u.Query().Get("code_challenge") != base64.RawURLEncoding.EncodeToString(hash[:]) {
		t.Fatal("invalid PKCE")
	}
	if e = o.callback(context.Background(), url.Values{"state": {"bad"}, "code": {"code"}, "client_id": {clientID}}); e == nil {
		t.Fatal("accepted invalid state")
	}
	q := url.Values{"state": {state}, "code": {"code"}, "client_id": {clientID}}
	if e = o.callback(context.Background(), q); e != nil {
		t.Fatal(e)
	}
	if o.status("user")["planEnabled"] != true || o.status("other")["connected"] != false {
		t.Fatal("account not isolated")
	}
	if strings.Contains(jsonString(o.status("user")), "secret") {
		t.Fatal("token leaked")
	}
	if _, e = o.forModel(context.Background(), "user", "model"); e != nil {
		t.Fatal(e)
	}
	oldConnection := o.status("user")["connectionId"]
	o.disconnect(context.Background(), "user")
	if o.status("user")["connected"] != false {
		t.Fatal("disconnect retained credential")
	}
	loginAgain, e := o.authorize("user", redirect, false)
	if e != nil {
		t.Fatal(e)
	}
	loginURL, _ := url.Parse(loginAgain)
	if loginURL.Query().Get("client_id") != clientID {
		t.Fatal("disconnect discarded registered client")
	}
	loginState := loginURL.Query().Get("state")
	verifier, nonce = o.pending[loginState].Verifier, o.pending[loginState].Nonce
	if e = o.callback(context.Background(), url.Values{"state": {loginState}, "code": {"new-code"}, "client_id": {clientID}}); e != nil {
		t.Fatal(e)
	}
	if o.status("user")["connectionId"] != oldConnection {
		t.Fatal("reauthorization changed account connection identity")
	}
	restarted := newOAuth(o.root)
	if restarted.status("user")["connected"] != false {
		t.Fatal("OAuth tokens must not be persisted")
	}
	reconnect, e := restarted.authorize("user", redirect, false)
	if e != nil {
		t.Fatal(e)
	}
	reconnectURL, _ := url.Parse(reconnect)
	if reconnectURL.Query().Get("client_id") != clientID ||
		restarted.pending[reconnectURL.Query().Get("state")].Subject != "account" {
		t.Fatal("OAuth registration or verified subject was lost on restart")
	}
	if e = o.callback(context.Background(), q); e == nil {
		t.Fatal("accepted reused state")
	}
}
func TestBrowserPNG(t *testing.T) {
	if os.Getenv("INFOCRAFT_TEST_BROWSER") != "1" {
		t.Skip("Set INFOCRAFT_TEST_BROWSER=1 for real Chrome/Edge rendering.")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	profileRoot, e := filepath.Abs(filepath.Join("..", "..", "..", ".local", "agent-test-render"))
	if e != nil {
		t.Fatal(e)
	}
	b, e := renderBrowser(ctx, []byte("<svg xmlns=\"http://www.w3.org/2000/svg\" width=\"240\" height=\"320\"><rect width=\"240\" height=\"320\" fill=\"red\"/><text x=\"10\" y=\"30\">InfoCraft</text></svg>"), true, profileRoot)
	if e != nil {
		t.Fatal(e)
	}
	w, h, e := pngSize(b)
	if e != nil || w != 240 || h != 320 {
		t.Fatalf("PNG %dx%d: %v", w, h, e)
	}
}
