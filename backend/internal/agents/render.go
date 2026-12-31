package agents

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"image/png"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const maxPixels = 24000000

func visualSource(p string) bool {
	return contains([]string{".svg", ".html", ".htm"}, strings.ToLower(filepath.Ext(p)))
}
func pngSize(b []byte) (int, int, error) {
	cfg, e := png.DecodeConfig(bytes.NewReader(b))
	if e != nil || cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > maxPixels {
		return 0, 0, errors.New("Renderer did not produce a valid PNG within size limits.")
	}
	return cfg.Width, cfg.Height, nil
}
func (s *Service) render(ctx context.Context, w *Workspace, path string) (File, error) {
	if !visualSource(path) {
		return File{}, errors.New("PNG export supports self-contained SVG and HTML artifacts.")
	}
	b, _, e := w.read(path, 8<<20)
	if e != nil {
		return File{}, e
	}
	stem := strings.TrimSuffix(path, filepath.Ext(path))
	if !strings.HasPrefix(stem, "artifacts/") {
		stem = "artifacts/" + filepath.Base(stem)
	}
	cached := stem + "-preview-" + digest(b)[:12] + ".png"
	output := stem + ".png"
	for _, f := range w.list() {
		if f.Path == cached {
			f.SourcePath = path
			return f, nil
		}
		if f.Path == output {
			output = cached
		}
	}
	png, e := s.renderer(ctx, b, strings.EqualFold(filepath.Ext(path), ".svg"))
	if e != nil {
		return File{}, e
	}
	if _, _, e = pngSize(png); e != nil {
		return File{}, e
	}
	f, e := w.write(output, png, maxFile)
	f.SourcePath = path
	return f, e
}
func (s *Service) collect(ctx context.Context, w *Workspace, before map[string]string, p progress, browserSVG ...bool) ([]File, []string) {
	changed := []File{}
	for _, f := range w.list() {
		if strings.HasPrefix(f.Path, "artifacts/") && before[f.Path] != stamp(f) {
			changed = append(changed, f)
		}
	}
	artifacts := append([]File{}, changed...)
	warnings := []string{}
	seen := map[string]bool{}
	// Prefer SVG to HTML when both are sources for the same deliverable.
	for _, svg := range []bool{true, false} {
		for _, f := range changed {
			if ctx.Err() != nil {
				return artifacts, warnings
			}
			if !visualSource(f.Path) || strings.EqualFold(filepath.Ext(f.Path), ".svg") != svg {
				continue
			}
			// The authenticated browser can rasterize SVG using an image/canvas
			// without starting Chromium again. HTML still uses the Go renderer.
			stem := strings.TrimSuffix(f.Path, filepath.Ext(f.Path))
			if svg && len(browserSVG) > 0 && browserSVG[0] {
				// Avoid also rendering a matching HTML source in Go.
				seen[stem] = true
				continue
			}
			if seen[stem] {
				continue
			}
			hasRaster := false
			for _, a := range changed {
				if a.Kind == "image" && !visualSource(a.Path) && strings.TrimSuffix(a.Path, filepath.Ext(a.Path)) == stem {
					hasRaster = true
					break
				}
			}
			if hasRaster {
				continue
			}
			if len(seen) >= 4 {
				return artifacts, append(warnings, "More design sources are available; use Export PNG from their preview.")
			}
			seen[stem] = true
			p(M{"type": "status", "label": "exporting_png"})
			file, e := s.render(ctx, w, f.Path)
			if e != nil {
				warnings = append(warnings, "PNG export unavailable for "+f.Path+": "+e.Error())
				continue
			}
			artifacts = append(artifacts, file)
		}
	}
	return artifacts, warnings
}
func browsers() []string {
	paths := []string{os.Getenv("INFOCRAFT_CHROMIUM_BIN")}
	for _, n := range []string{"chrome", "chromium", "chromium-browser", "msedge", "google-chrome"} {
		if p, e := exec.LookPath(n); e == nil {
			paths = append(paths, p)
		}
	}
	if runtime.GOOS == "windows" {
		for _, root := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("LOCALAPPDATA")} {
			if root != "" {
				paths = append(paths, filepath.Join(root, "Google", "Chrome", "Application", "chrome.exe"), filepath.Join(root, "Microsoft", "Edge", "Application", "msedge.exe"))
			}
		}
	}
	if runtime.GOOS == "darwin" {
		paths = append(paths, "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", "/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge")
	}
	return paths
}
func svgDimensions(b []byte) (int, int, error) {
	if regexp.MustCompile("(?i)<!DOCTYPE|<!ENTITY").Match(b) {
		return 0, 0, errors.New("SVG contains unsupported XML entities.")
	}
	d := xml.NewDecoder(bytes.NewReader(b))
	for {
		t, e := d.Token()
		if e != nil {
			return 0, 0, errors.New("Invalid SVG document.")
		}
		if el, ok := t.(xml.StartElement); ok {
			if el.Name.Local != "svg" {
				return 0, 0, errors.New("Invalid SVG document.")
			}
			var w, h, vw, vh float64
			for _, a := range el.Attr {
				switch a.Name.Local {
				case "width", "height":
					v := strings.TrimSpace(a.Value)
					v = strings.TrimSuffix(v, "px")
					n, _ := strconv.ParseFloat(v, 64)
					if a.Name.Local == "width" {
						w = n
					} else {
						h = n
					}
				case "viewBox":
					parts := strings.Fields(strings.ReplaceAll(a.Value, ",", " "))
					if len(parts) == 4 {
						vw, _ = strconv.ParseFloat(parts[2], 64)
						vh, _ = strconv.ParseFloat(parts[3], 64)
					}
				}
			}
			if w <= 0 {
				w = vw
			}
			if h <= 0 {
				h = vh
			}
			if w <= 0 {
				w = 1080
			}
			if h <= 0 {
				h = 1200
			}
			if math.IsNaN(w) || math.IsNaN(h) || w > 8192 || h > 8192 || w*h > maxPixels {
				return 0, 0, errors.New("SVG dimensions exceed PNG limit.")
			}
			return int(math.Ceil(w)), int(math.Ceil(h)), nil
		}
	}
}

// The browser is an ephemeral renderer only, not a service or Node process.
// CDP runs on private inherited OS pipes: no TCP listener or debugging port,
// no existing browser profile, cookies or network access.
func renderBrowser(ctx context.Context, b []byte, svg bool, profileRoot string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	width, height := 1080, 1200
	var e error
	if svg {
		width, height, e = svgDimensions(b)
		if e != nil {
			return nil, e
		}
	}
	if err := os.MkdirAll(profileRoot, 0700); err != nil {
		return nil, errors.New("Unable to create local renderer profile directory.")
	}
	var last error
	seen := map[string]bool{}
	for _, bin := range browsers() {
		if !executable(bin) || seen[strings.ToLower(bin)] {
			continue
		}
		seen[strings.ToLower(bin)] = true
		result, e := renderWithBrowser(ctx, bin, b, svg, width, height, profileRoot)
		if e == nil {
			return result, nil
		}
		last = e
		if os.Getenv("INFOCRAFT_TEST_BROWSER") == "1" {
			fmt.Fprintf(os.Stderr, "renderer probe %s: %v\n", filepath.Base(bin), e)
		}
		if ctx.Err() != nil {
			break
		}
	}
	if last != nil {
		// The message is limited to known internal stage errors (no raw
		// filesystem paths, provider payloads or child stderr).
		if last.Error() == "Browser startup failed." || last.Error() == "Browser render command failed." || last.Error() == "Browser pipe initialization failed." {
			return nil, fmt.Errorf("%s Local Chromium rendering failed; the source remains available.", last.Error())
		}
	}
	return nil, errors.New("Local Chromium rendering failed. Install Chrome/Edge or configure INFOCRAFT_CHROMIUM_BIN; the source remains available.")

}
func renderWithBrowser(ctx context.Context, bin string, b []byte, svg bool, width, height int, profileRoot string) ([]byte, error) {
	dir, e := os.MkdirTemp(profileRoot, "infocraft-render-")
	if e != nil {
		return nil, e
	}
	defer os.RemoveAll(dir)
	// CDP browser-level transport uses nul-terminated JSON on two private
	// inherited OS pipes. No remote-debugging TCP port is needed.
	childRead, parentWrite, e := os.Pipe()
	if e != nil {
		return nil, e
	}
	parentRead, childWrite, e := os.Pipe()
	if e != nil {
		childRead.Close()
		parentWrite.Close()
		return nil, e
	}
	defer childRead.Close()
	defer childWrite.Close()
	defer parentRead.Close()
	defer parentWrite.Close()
	c, e := platformCommand(ctx, bin, []string{"--headless=new", "--disable-gpu", "--no-first-run", "--no-default-browser-check", "--disable-background-networking", "--disable-sync", "--disable-extensions", "--disable-component-update", "--remote-debugging-pipe", "--user-data-dir=" + dir})
	if e != nil {
		return nil, e
	}
	if e = attachRenderPipes(c, childRead, childWrite); e != nil {
		return nil, e
	}
	c.Args = append(c.Args, "about:blank")
	c.Env = cliEnv(bin, "renderer", "")
	c.Stdout = io.Discard
	c.Stderr = io.Discard
	if e = c.Start(); e != nil {
		return nil, e
	}
	childRead.Close()
	childWrite.Close()
	defer func() { parentWrite.Close(); parentRead.Close(); _ = c.Cancel(); _ = c.Wait() }()
	conn := &pipeCDP{writer: parentWrite, reader: bufio.NewReader(parentRead)}
	targets, e := conn.call("Target.getTargets", M{})
	if e != nil {
		return nil, errors.New("Browser pipe initialization failed.")
	}
	targetID := ""
	for _, raw := range arr(targets["targetInfos"]) {
		t := obj(raw)
		if t["type"] == "page" {
			targetID = str(t["targetId"])
			break
		}
	}
	if targetID == "" {
		target, e := conn.call("Target.createTarget", M{"url": "about:blank"})
		if e != nil {
			return nil, e
		}
		targetID = str(target["targetId"])
	}
	attached, e := conn.call("Target.attachToTarget", M{"targetId": targetID, "flatten": true})
	if e != nil {
		return nil, e
	}
	conn.session = str(attached["sessionId"])
	if conn.session == "" {
		return nil, errors.New("Browser target unavailable.")
	}
	call := conn.call
	if _, e = call("Page.enable", M{}); e != nil {
		return nil, e
	}
	if _, e = call("Network.enable", M{}); e != nil {
		return nil, e
	}
	if _, e = call("Network.emulateNetworkConditions", M{"offline": true, "latency": 0, "downloadThroughput": 0, "uploadThroughput": 0}); e != nil {
		return nil, e
	}
	// The renderer must never load a local file or make a network
	// navigation, even if the source contains a meta refresh directive.
	if _, e = call("Network.setBlockedURLs", M{"urls": []string{"file://*", "http://*", "https://*", "ftp://*", "ws://*", "wss://*", "chrome://*", "chrome-extension://*"}}); e != nil {
		return nil, e
	}
	if _, e = call("Emulation.setScriptExecutionDisabled", M{"value": true}); e != nil {
		return nil, e
	}
	if _, e = call("Emulation.setDeviceMetricsOverride", M{"width": width, "height": height, "deviceScaleFactor": 1, "mobile": false}); e != nil {
		return nil, e
	}
	frame, e := call("Page.getFrameTree", M{})
	if e != nil {
		return nil, e
	}
	id := str(obj(obj(frame["frameTree"])["frame"])["id"])
	if id == "" {
		return nil, errors.New("Browser frame unavailable.")
	}
	csp := "<meta http-equiv=\"Content-Security-Policy\" content=\"default-src 'none'; style-src 'unsafe-inline'; img-src data:; font-src data:; form-action 'none'; base-uri 'none'; connect-src 'none'; frame-src 'none'; object-src 'none'\">"
	html := "<!doctype html>" + csp + string(b)
	if svg {
		html = fmt.Sprintf("<!doctype html><html><head>%s<style>html,body{margin:0;background:transparent}img{display:block;width:%dpx;height:%dpx}</style></head><body><img src=\"data:image/svg+xml;base64,%s\"></body></html>", csp, width, height, base64.StdEncoding.EncodeToString(b))
	}
	if _, e = call("Page.setDocumentContent", M{"frameId": id, "html": html}); e != nil {
		return nil, e
	}
	// Give data images/fonts time to decode without enabling page JavaScript.
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(350 * time.Millisecond):
	}
	if !svg {
		m, e := call("Page.getLayoutMetrics", M{})
		if e != nil {
			return nil, e
		}
		size := obj(m["cssContentSize"])
		if size == nil {
			size = obj(m["contentSize"])
		}
		if n, ok := size["width"].(float64); ok && n > float64(width) {
			width = int(math.Ceil(n))
		}
		if n, ok := size["height"].(float64); ok && n > float64(height) {
			height = int(math.Ceil(n))
		}
	}
	if width > 8192 || height > 8192 || int64(width)*int64(height) > maxPixels {
		return nil, errors.New("Design is too large for PNG export.")
	}
	// SVG preserves transparent background; HTML renders its normal background.
	if svg {
		_, _ = call("Emulation.setDefaultBackgroundColorOverride", M{"color": M{"r": 0, "g": 0, "b": 0, "a": 0}})
	}
	m, e := call("Page.captureScreenshot", M{"format": "png", "captureBeyondViewport": true, "fromSurface": true, "clip": M{"x": 0, "y": 0, "width": width, "height": height, "scale": 1}})
	if e != nil {
		return nil, e
	}
	png, e := base64.StdEncoding.DecodeString(str(m["data"]))
	if e != nil {
		return nil, e
	}
	if _, _, e = pngSize(png); e != nil {
		return nil, e
	}
	return png, nil
}

// Minimal bounded CDP pipe projection. Chromium's pipe framing uses a
// zero byte delimiter; page commands use the attached target session.
type pipeCDP struct {
	writer  io.Writer
	reader  *bufio.Reader
	id      int
	session string
}

func (c *pipeCDP) call(method string, params M) (M, error) {
	c.id++
	request := M{"id": c.id, "method": method, "params": params}
	if c.session != "" {
		request["sessionId"] = c.session
	}
	b, e := json.Marshal(request)
	if e != nil {
		return nil, e
	}
	if _, e = c.writer.Write(append(b, 0)); e != nil {
		return nil, e
	}
	for {
		var frame []byte
		for {
			p, e := c.reader.ReadSlice(0)
			if len(frame)+len(p) > 50<<20 {
				return nil, errors.New("Browser response exceeds limit.")
			}
			frame = append(frame, p...)
			if e == nil {
				break
			}
			if e != bufio.ErrBufferFull {
				if os.Getenv("INFOCRAFT_TEST_BROWSER") == "1" {
					fmt.Fprintf(os.Stderr, "CDP %s transport: %v\n", method, e)
				}
				return nil, e
			}
		}
		m := parse(frame[:len(frame)-1])
		if m["id"] != float64(c.id) {
			continue
		}
		if m["error"] != nil {
			if os.Getenv("INFOCRAFT_TEST_BROWSER") == "1" {
				fmt.Fprintf(os.Stderr, "CDP %s: %s\n", method, errorText(m["error"]))
			}
			return nil, errors.New("Browser render command failed.")
		}
		return obj(m["result"]), nil
	}
}

func completeSVG(b []byte) bool {
	d := xml.NewDecoder(bytes.NewReader(b))
	depth, roots := 0, 0
	for {
		tok, e := d.Token()
		if e == io.EOF {
			return depth == 0 && roots == 1
		}
		if e != nil {
			return false
		}
		switch v := tok.(type) {
		case xml.StartElement:
			if depth == 0 {
				if v.Name.Local != "svg" {
					return false
				}
				roots++
			}
			depth++
		case xml.EndElement:
			depth--
		}
	}
}

// Browser PNG export is outside the AI turn. It accepts only an existing,
// unchanged SVG in the authenticated workspace and creates a validated PNG;
// it never overwrites another file or trusts an output path from the client.
func saveBrowserPNG(w *Workspace, path string, revision int64, sourceSize int64, data []byte) (File, error) {
	if !strings.EqualFold(filepath.Ext(path), ".svg") {
		return File{}, errors.New("Browser export requires an SVG source.")
	}
	b, source, e := w.read(path, 8<<20)
	if e != nil {
		return File{}, e
	}
	if source.ModifiedAt != revision || source.Size != sourceSize {
		return File{}, errors.New("SVG source changed. Refresh the artifact and try again.")
	}
	if !completeSVG(b) {
		return File{}, errors.New("SVG source is incomplete or invalid.")
	}
	sw, sh, e := svgDimensions(b)
	if e != nil {
		return File{}, e
	}
	pw, ph, e := pngSize(data)
	if e != nil {
		return File{}, e
	}
	if sw != pw || sh != ph {
		return File{}, errors.New("PNG dimensions do not match the SVG source.")
	}
	if _, e = png.Decode(bytes.NewReader(data)); e != nil {
		return File{}, errors.New("PNG data is invalid.")
	}
	stem := strings.TrimSuffix(path, filepath.Ext(path))
	if !strings.HasPrefix(stem, "artifacts/") {
		stem = "artifacts/" + filepath.Base(stem)
	}
	cached := stem + "-preview-" + digest(b)[:12] + ".png"
	output := stem + ".png"
	for _, f := range w.list() {
		if f.Path == cached {
			f.SourcePath = path
			return f, nil
		}
		if f.Path == output {
			output = cached
		}
	}
	f, e := w.write(output, data, 10<<20)
	f.SourcePath = path
	return f, e
}

// A syntactically valid SVG can be only a renderer smoke-test (one text
// label or rectangle). Require some substantive drawn content before using
// the partial-delivery handoff. This is a conservative heuristic, not a
// visual quality score or a restriction on normal manual SVG export.
func credibleDesignSVG(b []byte) bool {
	if len(b) < 512 || !completeSVG(b) {
		return false
	}
	d := xml.NewDecoder(bytes.NewReader(b))
	visible := 0
	for {
		tok, e := d.Token()
		if e == io.EOF {
			return visible >= 3
		}
		if e != nil {
			return false
		}
		if start, ok := tok.(xml.StartElement); ok {
			switch start.Name.Local {
			case "text", "rect", "circle", "ellipse", "line", "path", "polygon", "polyline", "use", "image", "foreignObject":
				visible++
			}
		}
	}
}
