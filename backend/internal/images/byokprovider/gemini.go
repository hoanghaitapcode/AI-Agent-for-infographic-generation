package byokprovider

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
)

const geminiImage = "image"

type Gemini struct{ transport }

var _ Adapter = (*Gemini)(nil)
var geminiRatio = regexp.MustCompile(`^[1-9][0-9]?:[1-9][0-9]?$`)

const geminiRevision = "2026-05-20"

// NewGemini expects an image-capable model configured for Gemini Interactions.
// The optional deployment-only base URL includes the /v1beta prefix.
func NewGemini(model, baseURL string, client *http.Client) (*Gemini, error) {
	t, err := newTransport(model, baseURL, "https://generativelanguage.googleapis.com/v1beta", client)
	if err != nil {
		return nil, err
	}
	return &Gemini{t}, nil
}

type geminiBlock struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
	MIME string `json:"mime_type,omitempty"`
	Data []byte `json:"data,omitempty"`
}

func (g *Gemini) Generate(ctx context.Context, key string, opts Options) (Result, error) {
	return g.request(ctx, key, opts, nil)
}

func (g *Gemini) Edit(ctx context.Context, key string, opts Options, source Image) (Result, error) {
	return g.request(ctx, key, opts, &source)
}

func (g *Gemini) request(ctx context.Context, key string, opts Options, source *Image) (Result, error) {
	if err := validateCall(ctx, key, opts); err != nil {
		return Result{}, err
	}
	if opts.Size != "" || opts.Quality != "" || (opts.AspectRatio != "" && !geminiRatio.MatchString(opts.AspectRatio)) {
		return Result{}, failure(InvalidRequest)
	}
	switch opts.ImageSize {
	case "", "512", "1K", "2K", "4K":
	default:
		return Result{}, failure(InvalidRequest)
	}
	input := []geminiBlock{{Type: "text", Text: opts.Prompt}}
	if source != nil {
		if !validSource(*source) {
			return Result{}, failure(InvalidImage)
		}
		input = append(input, geminiBlock{Type: geminiImage, MIME: imageMIME(source.Bytes), Data: source.Bytes})
		for _, ref := range opts.EditReferences {
			mime := imageMIME(ref)
			if mime == "" {
				return Result{}, failure(InvalidImage)
			}
			input = append(input, geminiBlock{Type: geminiImage, MIME: mime, Data: ref})
		}
	}
	payload := struct {
		Model  string        `json:"model"`
		Input  []geminiBlock `json:"input"`
		Store  bool          `json:"store"`
		Format struct {
			Type        string `json:"type"`
			AspectRatio string `json:"aspect_ratio,omitempty"`
			ImageSize   string `json:"image_size,omitempty"`
		} `json:"response_format"`
	}{Model: g.model, Input: input}
	payload.Format.Type = geminiImage
	payload.Format.AspectRatio = opts.AspectRatio
	payload.Format.ImageSize = opts.ImageSize
	body, err := json.Marshal(payload)
	if err != nil {
		return Result{}, failure(InvalidRequest)
	}
	raw, err := g.post(ctx, "/interactions", "x-goog-api-key", key, "application/json", geminiRevision, body)
	if err != nil {
		return Result{}, err
	}
	var reply struct {
		Status string `json:"status"`
		Steps  []struct {
			Type    string `json:"type"`
			Content []struct {
				Type string `json:"type"`
				MIME string `json:"mime_type"`
				Data string `json:"data"`
			} `json:"content"`
		} `json:"steps"`
	}
	if json.Unmarshal(raw, &reply) != nil {
		return Result{}, failure(OutcomeUnknown)
	}
	if reply.Status != "completed" {
		return Result{}, failure(OutcomeUnknown)
	}
	for _, step := range reply.Steps {
		if step.Type != "model_output" {
			continue
		}
		for _, block := range step.Content {
			if block.Type == geminiImage && block.Data != "" {
				return imageResult(block.Data, block.MIME)
			}
		}
	}
	return Result{}, failure(NoImage)
}
