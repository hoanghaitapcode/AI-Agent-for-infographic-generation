package agents

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	outputAuto     = "auto"
	outputVector   = "vector"
	outputImagegen = "imagegen"
)

func outputMode(mode string) string { return first(mode, outputAuto) }

func nativeImageItem(item M) bool {
	return contains([]string{"imageGeneration", "image_generation"}, str(item["type"]))
}

// Only accept files from this exact native thread's generated_images folder or
// from its already-isolated workspace. Never follow image paths in model text.
func readNativeImage(w *Workspace, home, thread, path string) ([]byte, error) {
	if !filepath.IsAbs(path) || !idPattern.MatchString(thread) {
		return nil, fmt.Errorf("Invalid native image path.")
	}
	if rel, err := filepath.Rel(w.Path, path); err == nil {
		rel = filepath.ToSlash(rel)
		if strings.HasPrefix(rel, "artifacts/") && visibleWorkspaceFile(rel) {
			b, _, err := w.read(rel, maxFile)
			return b, err
		}
	}
	if !filepath.IsAbs(home) {
		return nil, fmt.Errorf("Native image directory unavailable.")
	}
	rootPath := filepath.Join(home, "generated_images", thread)
	rel, err := filepath.Rel(rootPath, path)
	if err != nil || !validPath(filepath.ToSlash(rel)) || filepath.Dir(rel) != "." {
		return nil, fmt.Errorf("Native image is outside this thread's output folder.")
	}
	root, err := os.OpenRoot(home)
	if err != nil {
		return nil, fmt.Errorf("Native image directory unavailable.")
	}
	defer root.Close()
	for _, dir := range []string{"generated_images", filepath.Join("generated_images", thread)} {
		fi, err := root.Lstat(dir)
		if err != nil || !fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("Unsafe native image directory.")
		}
	}
	file := filepath.Join("generated_images", thread, rel)
	fi, err := root.Lstat(file)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > maxFile {
		return nil, fmt.Errorf("Native image is missing or too large.")
	}
	f, err := root.Open(file)
	if err != nil {
		return nil, fmt.Errorf("Unable to open native image.")
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxFile+1))
	if err != nil || len(b) > maxFile {
		return nil, fmt.Errorf("Native image is missing or too large.")
	}
	return b, nil
}

// Codex app-server uses savedPath and/or inline result; newer versions may
// supply a durable fileId instead. The local savedPath is preferred. We do
// not fetch remote attachment IDs or use the user's credentials ourselves.
func importNativeImage(w *Workspace, home, thread string, item M) (File, error) {
	var b []byte
	if path := first(str(item["savedPath"]), str(item["saved_path"])); path != "" {
		b, _ = readNativeImage(w, home, thread, path)
	}
	if len(b) == 0 {
		encoded := first(str(item["result"]), str(obj(item["image"])["result"]))
		if encoded == "" || len(encoded) > base64.StdEncoding.EncodedLen(maxFile) {
			return File{}, fmt.Errorf("Codex did not return a readable native image for this thread.")
		}
		var err error
		b, err = base64.StdEncoding.DecodeString(encoded)
		if err != nil || len(b) > maxFile {
			return File{}, fmt.Errorf("Invalid native image data.")
		}
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 8192 || cfg.Height > 8192 || int64(cfg.Width)*int64(cfg.Height) > 32_000_000 {
		return File{}, fmt.Errorf("Codex returned an invalid or oversized raster image.")
	}
	ext := map[string]string{"png": ".png", "jpeg": ".jpg"}[format]
	if ext == "" {
		return File{}, fmt.Errorf("Unsupported native image format.")
	}
	hash := sha256.Sum256(b)
	path := fmt.Sprintf("artifacts/ai-image-%x%s", hash[:8], ext)
	if old, file, err := w.read(path, maxFile); err == nil && bytes.Equal(old, b) {
		return file, nil
	}
	return w.write(path, b, maxFile)
}

func outputWorkflow(mode string, native, legacy bool) string {
	vector := "For a vector infographic, write a complete self-contained SVG (preferred, explicit width and height) or static HTML under artifacts/. InfoCraft exports PNG after the turn. Do not run or troubleshoot browser, screenshot, or rasterization commands or create preview profiles. Verify the source exists, report its relative path, and finish; do not claim PNG already exists. Rasterization is not AI image generation."
	if mode == outputVector {
		return "Output mode: SVG/HTML. Do not call an AI image generation tool. " + vector
	}
	if native {
		image := "Use only Codex's native imagegen (image_gen/imagegen) tool to generate or edit AI images; invoke the native tool directly (use the $imagegen skill if available). Request PNG output where supported. No external API, API key, MCP, shell drawing, or SVG/HTML rasterization is a substitute. InfoCraft imports the native imageGeneration result into artifacts automatically. Report success only when the tool produced a real image; if unavailable or failed, explain the limitation."
		if mode == outputImagegen {
			return "Output mode: AI Image Generation. For visual creation or editing requests you MUST use the native image tool, including for complete infographics. Do not create SVG, HTML, or programmatically drawn replacement images. For ordinary questions/greetings or necessary clarification answer normally. " + image
		}
		return "Output mode: Auto. Choose a vector design for precise layouts, labels, text, charts or statistics; choose native AI generation for creative imagery, photo-style illustrations, or explicit AI image requests. For native images, " + image + " For vector designs, " + vector
	}
	if legacy {
		return "Output mode: Auto. " + vector + " For explicit AI image requests, the independently authorized image API tools are available."
	}
	return "Output mode: Auto (vector available). " + vector + " If the user explicitly requests real AI imagery, explain that native generation is unavailable for this connection; never present a rendered vector as AI-generated imagery."
}
