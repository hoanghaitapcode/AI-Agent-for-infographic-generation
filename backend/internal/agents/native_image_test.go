package agents

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNativeImageModes(t *testing.T) {
	s := testService(t)
	bin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("CODEX_BIN", bin)
	t.Setenv("CODEX_TRANSPORT", "app-server")
	t.Setenv("MINI_CODEX_SANDBOX", "workspace-write")
	t.Setenv("MINI_IMAGE_API_KEY", "")
	t.Setenv("CODEX_HOME", t.TempDir())
	s.renderer = func(context.Context, []byte, bool) ([]byte, error) {
		t.Fatal("AI mode must not rasterize SVG")
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	d := ChatRequest{Agent: "codex", ChatID: "native", Skill: true, OutputMode: outputImagegen, Messages: []Message{{"user", "native-image-fixture"}}}
	var progressSeen bool
	got, err := s.runChat(ctx, "user", d, func(event M) {
		if event["name"] == "Image generation" && event["state"] == "completed" {
			progressSeen = true
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	files, ok := got["artifacts"].([]File)
	if !ok || len(files) != 1 || !strings.HasPrefix(files[0].Path, "artifacts/ai-image-") || !strings.HasSuffix(files[0].Path, ".png") || !progressSeen {
		t.Fatalf("native result missing: %+v", got)
	}
	w, err := s.workspace("user", d.ChatID)
	if err != nil {
		t.Fatal(err)
	}
	b, _, err := w.read(files[0].Path, maxFile)
	w.Close()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := pngSize(b); err != nil {
		t.Fatal(err)
	}
	// Change mode in the same chat without starting another native thread.
	d.OutputMode = outputVector
	d.Messages = append(d.Messages, Message{"assistant", str(got["answer"])}, Message{"user", "Continue"})
	var resumed bool
	_, err = s.runChat(ctx, "user", d, func(event M) {
		if event["label"] == "resumed" {
			resumed = true
		}
	})
	if err != nil || !resumed {
		t.Fatalf("mode change did not resume: %v", err)
	}
	// A model that ignores AI-only mode and writes SVG must not trigger the renderer.
	d = ChatRequest{Agent: "codex", ChatID: "native-no-fallback", Skill: true, OutputMode: outputImagegen, Messages: []Message{{"user", "create-artifact-fixture"}}}
	got, err = s.runChat(ctx, "user", d, func(M) {})
	if err != nil {
		t.Fatal(err)
	}
	if got["artifacts"] != nil || !strings.Contains(jsonString(got["warnings"]), "No native Codex AI image") {
		t.Fatalf("AI mode misreported a fallback: %+v", got)
	}
	// OAuth does not expose the native image tool, regardless of credentials.
	d.Agent = "openai-oauth"
	if err := d.validate(); err == nil {
		t.Fatal("OAuth accepted AI-only output mode")
	}
}

func TestImportNativeImageBoundaries(t *testing.T) {
	w, err := openWorkspace(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	home := t.TempDir()
	var data bytes.Buffer
	if err = png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 10, 20))); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(home, "generated_images", "other", "secret.png")
	if err = os.MkdirAll(filepath.Dir(other), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(other, data.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = importNativeImage(w, home, "thread", M{"savedPath": other}); err == nil {
		t.Fatal("other thread read accepted")
	}
	if _, err = importNativeImage(w, home, "thread", M{"result": base64.StdEncoding.EncodeToString([]byte("<svg/>"))}); err == nil {
		t.Fatal("fake raster accepted")
	}
	item := M{"image": M{"result": base64.StdEncoding.EncodeToString(data.Bytes())}}
	first, err := importNativeImage(w, home, "thread", item)
	if err != nil {
		t.Fatal(err)
	}
	second, err := importNativeImage(w, home, "thread", item)
	if err != nil || first.Path != second.Path || len(w.list()) != 1 {
		t.Fatalf("native image import not idempotent: %v", err)
	}
}

func TestOutputWorkflowFlags(t *testing.T) {
	if !contains(appArgs("workspace-write", false, outputImagegen, true), "features.image_generation=true") {
		t.Fatal("native feature absent")
	}
	if !contains(appArgs("workspace-write", false, outputVector, false), "features.image_generation=false") {
		t.Fatal("SVG mode did not disable imagegen")
	}
	if args := appArgs("workspace-write", true, outputAuto, false); !contains(args, "features.image_generation=false") || contains(args, "features.image_generation=true") {
		t.Fatal("OAuth native imagegen should be disabled")
	}
	if s := outputWorkflow(outputAuto, true, false); !strings.Contains(s, "native AI generation") || !strings.Contains(s, "vector design") {
		t.Fatal("Auto does not describe both modes")
	}
}
