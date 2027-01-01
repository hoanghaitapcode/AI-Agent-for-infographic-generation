package byokprovider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"regexp"
)

const (
	mimeJPEG  = "image/jpeg"
	formatPNG = "png"
)

type OpenAI struct{ transport }

var _ Adapter = (*OpenAI)(nil)
var openAISize = regexp.MustCompile(`^[1-9][0-9]{0,4}x[1-9][0-9]{0,4}$`)

// NewOpenAI expects a configured GPT Image model supporting both Image API
// operations. The optional deployment-only base URL includes the /v1 prefix.
func NewOpenAI(model, baseURL string, client *http.Client) (*OpenAI, error) {
	t, err := newTransport(model, baseURL, "https://api.openai.com/v1", client)
	if err != nil {
		return nil, err
	}
	return &OpenAI{t}, nil
}

func validateOpenAI(o Options) error {
	if o.AspectRatio != "" || o.ImageSize != "" || (o.Size != "" && o.Size != "auto" && !openAISize.MatchString(o.Size)) {
		return failure(InvalidRequest)
	}
	switch o.Quality {
	case "", "auto", "low", "medium", "high":
		return nil
	default:
		return failure(InvalidRequest)
	}
}

func (a *OpenAI) Generate(ctx context.Context, key string, opts Options) (Result, error) {
	if err := validateCall(ctx, key, opts); err != nil {
		return Result{}, err
	}
	if err := validateOpenAI(opts); err != nil {
		return Result{}, err
	}
	payload := struct {
		Model   string `json:"model"`
		Prompt  string `json:"prompt"`
		Size    string `json:"size,omitempty"`
		Quality string `json:"quality,omitempty"`
		Format  string `json:"output_format"`
		N       int    `json:"n"`
	}{a.model, opts.Prompt, opts.Size, opts.Quality, formatPNG, 1}
	body, err := json.Marshal(payload)
	if err != nil {
		return Result{}, failure(InvalidRequest)
	}
	return a.send(ctx, "/images/generations", key, "application/json", body)
}

func (a *OpenAI) Edit(ctx context.Context, key string, opts Options, source Image) (Result, error) {
	if err := validateCall(ctx, key, opts); err != nil {
		return Result{}, err
	}
	if err := validateOpenAI(opts); err != nil {
		return Result{}, err
	}
	if !validSource(source) {
		return Result{}, failure(InvalidImage)
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for _, field := range [][2]string{
		{"model", a.model}, {"prompt", opts.Prompt}, {"size", opts.Size},
		{"quality", opts.Quality}, {"output_format", formatPNG}, {"n", "1"},
	} {
		if field[1] != "" {
			if err := writer.WriteField(field[0], field[1]); err != nil {
				return Result{}, failure(InvalidRequest)
			}
		}
	}
	mime := imageMIME(source.Bytes)
	filename := "source.png"
	if mime == mimeJPEG {
		filename = "source.jpg"
	}
	header := make(textproto.MIMEHeader)
	header.Set("Content-Disposition", `form-data; name="image[]"; filename="`+filename+`"`)
	header.Set("Content-Type", mime)
	part, err := writer.CreatePart(header)
	if err != nil {
		return Result{}, failure(InvalidRequest)
	}
	if _, err := part.Write(source.Bytes); err != nil {
		return Result{}, failure(InvalidRequest)
	}
	for i, ref := range opts.EditReferences {
		mime := imageMIME(ref)
		if mime == "" {
			return Result{}, failure(InvalidImage)
		}
		ext := formatPNG
		if mime == mimeJPEG {
			ext = "jpg"
		}
		header.Set("Content-Disposition", fmt.Sprintf(`form-data; name="image[]"; filename="reference-%d.%s"`, i+1, ext))
		header.Set("Content-Type", mime)
		item, err := writer.CreatePart(header)
		if err != nil {
			return Result{}, failure(InvalidRequest)
		}
		if _, err = item.Write(ref); err != nil {
			return Result{}, failure(InvalidRequest)
		}
	}
	if len(opts.EditMask) > 0 {
		header.Set("Content-Disposition", `form-data; name="mask"; filename="mask.png"`)
		header.Set("Content-Type", "image/png")
		mask, err := writer.CreatePart(header)
		if err != nil {
			return Result{}, failure(InvalidRequest)
		}
		if _, err = mask.Write(opts.EditMask); err != nil {
			return Result{}, failure(InvalidRequest)
		}
	}
	if err := writer.Close(); err != nil {
		return Result{}, failure(InvalidRequest)
	}
	return a.send(ctx, "/images/edits", key, writer.FormDataContentType(), body.Bytes())
}

func (a *OpenAI) send(ctx context.Context, endpoint, key, mime string, body []byte) (Result, error) {
	raw, err := a.post(ctx, endpoint, "Authorization", "Bearer "+key, mime, "", body)
	if err != nil {
		return Result{}, err
	}
	var reply struct {
		Data []struct {
			Image string `json:"b64_json"`
		} `json:"data"`
	}
	if json.Unmarshal(raw, &reply) != nil {
		return Result{}, failure(OutcomeUnknown)
	}
	for _, item := range reply.Data {
		if item.Image != "" {
			return imageResult(item.Image, "")
		}
	}
	// Never fetch provider-returned URLs. GPT Image delivers bytes inline.
	return Result{}, failure(NoImage)
}
