package agents

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

func imageConfigured() bool { return strings.TrimSpace(os.Getenv("MINI_IMAGE_API_KEY")) != "" }
func dynamicImageTools() []M {
	props := M{"prompt": M{"type": "string", "description": "Describe the requested AI image."}, "size": M{"type": "string", "enum": []string{"1024x1024", "1536x1024", "1024x1536", "auto"}}, "quality": M{"type": "string", "enum": []string{"low", "medium", "high", "auto"}}, "output": M{"type": "string", "description": "New PNG under artifacts/."}}
	edit := M{}
	for k, v := range props {
		edit[k] = v
	}
	edit["input"] = M{"type": "string", "description": "Existing workspace PNG, JPEG or WebP."}
	return []M{{"name": "generate_image", "description": "Generate an AI image using independently configured OpenAI Images API and save PNG in workspace.", "inputSchema": M{"type": "object", "properties": props, "required": []string{"prompt"}, "additionalProperties": false}}, {"name": "edit_image", "description": "Edit a workspace image using the independently configured Images API and save a new PNG.", "inputSchema": M{"type": "object", "properties": edit, "required": []string{"prompt", "input"}, "additionalProperties": false}}}
}
func (s *Service) generateImage(ctx context.Context, w *Workspace, args M) (File, error) {
	key := strings.TrimSpace(os.Getenv("MINI_IMAGE_API_KEY"))
	if key == "" {
		return File{}, errors.New("Independent image API key is not configured.")
	}
	prompt := str(args["prompt"])
	if strings.TrimSpace(prompt) == "" || len(prompt) > 24000 {
		return File{}, errors.New("Invalid image prompt.")
	}
	size := first(str(args["size"]), "1024x1024")
	quality := first(str(args["quality"]), "medium")
	if !contains([]string{"1024x1024", "1536x1024", "1024x1536", "auto"}, size) || !contains([]string{"low", "medium", "high", "auto"}, quality) {
		return File{}, errors.New("Invalid image size or quality.")
	}
	output := first(str(args["output"]), "artifacts/image-"+randomString()[:16]+".png")
	if !strings.HasPrefix(output, "artifacts/") || !strings.EqualFold(filepath.Ext(output), ".png") {
		return File{}, errors.New("Choose a new PNG under artifacts/.")
	}
	if e := w.check(output, true); e != nil {
		return File{}, e
	}
	if _, e := w.root.Lstat(output); !os.IsNotExist(e) {
		return File{}, errors.New("Output already exists.")
	}
	model := first(os.Getenv("MINI_IMAGE_MODEL"), "gpt-image-1.5")
	if !regexp.MustCompile("(?i)^gpt-image-[a-z0-9.-]+$").MatchString(model) {
		return File{}, errors.New("Invalid image model configuration.")
	}
	fields := map[string]string{"model": model, "prompt": prompt, "size": size, "quality": quality, "n": "1", "output_format": "png"}
	var body io.Reader
	contentType := "application/json"
	endpoint := "generations"
	if input := str(args["input"]); input != "" {
		b, f, e := w.read(input, 20<<20)
		if e != nil {
			return File{}, e
		}
		mime := imageMime(f.Path)
		if !contains([]string{"image/png", "image/jpeg", "image/webp"}, mime) {
			return File{}, errors.New("Edit requires a PNG, JPEG or WebP.")
		}
		var buf bytes.Buffer
		form := multipart.NewWriter(&buf)
		for k, v := range fields {
			_ = form.WriteField(k, v)
		}
		head := textproto.MIMEHeader{}
		head.Set("Content-Disposition", fmt.Sprintf("form-data; name=\"image\"; filename=\"input%s\"", filepath.Ext(f.Path)))
		head.Set("Content-Type", mime)
		part, e := form.CreatePart(head)
		if e != nil {
			return File{}, e
		}
		if _, e = part.Write(b); e != nil {
			return File{}, e
		}
		form.Close()
		body = &buf
		contentType = form.FormDataContentType()
		endpoint = "edits"
	} else {
		payload := M{}
		for k, v := range fields {
			payload[k] = v
		}
		payload["n"] = 1
		b, _ := json.Marshal(payload)
		body = bytes.NewReader(b)
	}
	ctx, cancel := context.WithTimeout(ctx, 180*time.Second)
	defer cancel()
	req, e := http.NewRequestWithContext(ctx, "POST", resource+"/images/"+endpoint, body)
	if e != nil {
		return File{}, errors.New("Invalid image request.")
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Authorization", "Bearer "+key)
	client := &http.Client{Timeout: 180 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, e := client.Do(req)
	if e != nil {
		return File{}, errors.New("Unable to reach image provider.")
	}
	defer r.Body.Close()
	if r.StatusCode < 200 || r.StatusCode >= 300 {
		return File{}, fmt.Errorf("Image provider returned HTTP %d. Check API key, billing and quota.", r.StatusCode)
	}
	raw, e := io.ReadAll(io.LimitReader(r.Body, 48<<20))
	if e != nil {
		return File{}, errors.New("Invalid image response.")
	}
	data := arr(parse(raw)["data"])
	if len(data) == 0 {
		return File{}, errors.New("No image returned.")
	}
	encoded := str(obj(data[0])["b64_json"])
	if len(encoded) > 32<<20 {
		return File{}, errors.New("Image response too large.")
	}
	b, e := base64.StdEncoding.DecodeString(encoded)
	if e != nil {
		return File{}, errors.New("Invalid image response.")
	}
	if _, _, e = pngSize(b); e != nil {
		return File{}, e
	}
	return w.write(output, b, 24<<20)
}
