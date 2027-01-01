package images

import (
	"bytes"
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

const maxOutputTokensKey = "maxOutputTokens"

const editorialTimeout = 40 * time.Second

var (
	ErrGeminiKeyMissing = errors.New("GEMINI_API_KEY chưa được cấu hình")
)

// PromptEnhancer định nghĩa contract cho việc tối ưu hóa prompt tạo ảnh.
type PromptEnhancer interface {
	Enhance(ctx context.Context, rawPrompt string) (string, error)
}

// GeminiConfig chứa cấu hình kết nối tới Google Gemini API.
type GeminiConfig struct {
	APIKey     string
	Model      string
	HTTPClient *http.Client
}

// GeminiEnhancer triển khai PromptEnhancer sử dụng Google Gemini REST API.
type GeminiEnhancer struct {
	cfg             GeminiConfig
	editorialClient *http.Client
}

// NewGeminiEnhancer khởi tạo một instance của GeminiEnhancer.
func NewGeminiEnhancer(cfg GeminiConfig) *GeminiEnhancer {
	if cfg.Model == "" {
		cfg.Model = "gemini-3.1-flash-lite"
	}
	defaultClient := cfg.HTTPClient == nil
	if defaultClient {
		cfg.HTTPClient = &http.Client{
			Timeout: 30 * time.Second,
			Transport: &http.Transport{
				DialContext:         (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
				TLSHandshakeTimeout: 10 * time.Second,
				ForceAttemptHTTP2:   true,
			},
		}
	}
	client := *cfg.HTTPClient
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	cfg.HTTPClient = &client
	editorial := client
	if defaultClient {
		// One request, leaving five seconds before the Studio deadline.
		editorial.Timeout = editorialTimeout
	}
	return &GeminiEnhancer{cfg: cfg, editorialClient: &editorial}
}

type geminiPart struct {
	Text       string            `json:"text,omitempty"`
	Thought    bool              `json:"thought,omitempty"`
	InlineData *geminiInlineData `json:"inlineData,omitempty"`
}

type geminiInlineData struct {
	MIMEType string `json:"mimeType"`
	Data     string `json:"data"`
}

type geminiContent struct {
	Parts []geminiPart `json:"parts"`
}

type geminiRequest struct {
	System   *geminiContent  `json:"systemInstruction,omitempty"`
	Config   map[string]any  `json:"generationConfig,omitempty"`
	Contents []geminiContent `json:"contents"`
}

type geminiResponse struct {
	PromptFeedback struct {
		BlockReason string `json:"blockReason"`
	} `json:"promptFeedback"`
	Candidates []struct {
		FinishReason string `json:"finishReason"`
		Content      struct {
			Parts []geminiPart `json:"parts"`
		} `json:"content"`
	} `json:"candidates"`
}

// GenerateJSON sends source data separately from instructions. The caller
// validates the returned JSON against its own domain contract.
func (g *GeminiEnhancer) GenerateJSON(ctx context.Context, instruction, data string) (string, error) {
	if strings.TrimSpace(g.cfg.APIKey) == "" {
		return "", ErrGeminiKeyMissing
	}
	result, err := g.request(ctx, geminiRequest{
		System:   &geminiContent{Parts: []geminiPart{{Text: instruction}}},
		Contents: []geminiContent{{Parts: []geminiPart{{Text: data}}}},
		Config:   map[string]any{"responseMimeType": mimeJSON, maxOutputTokensKey: 2048},
	})
	if err != nil {
		return "", err
	}
	if result.PromptFeedback.BlockReason != "" || len(result.Candidates) != 1 || (result.Candidates[0].FinishReason != "" && result.Candidates[0].FinishReason != "STOP") {
		return "", errors.New("incomplete Gemini JSON response")
	}
	return result.visibleText()
}

// Enhance gửi prompt thô sang Google Gemini để viết lại thành prompt infographic chuyên nghiệp.
func (g *GeminiEnhancer) Enhance(ctx context.Context, rawPrompt string) (string, error) {
	if strings.TrimSpace(g.cfg.APIKey) == "" {
		return "", ErrGeminiKeyMissing
	}
	trimmed := strings.TrimSpace(rawPrompt)
	if trimmed == "" {
		return "", errors.New("prompt không được để trống")
	}

	instruction := fmt.Sprintf(
		"You are an expert at writing image generation prompts for infographics.\n\n"+
			"IMPORTANT: Detect the language of the user's input below, then rewrite and enhance it "+
			"into a clear, detailed, and professional image generation prompt suitable for an infographic illustration.\n"+
			"Rules:\n"+
			"1. ALWAYS respond in the SAME language as the user's input. "+
			"If the input is Vietnamese, respond in Vietnamese. "+
			"If French, respond in French. If English, respond in English. And so on.\n"+
			"2. PRESERVE proper nouns, place names, brand names, and personal names exactly as originally written without translating or changing them.\n"+
			"3. For all other content, ensure that any text, titles, headings, and labels specified for the infographic are in the same language as the user's input.\n"+
			"4. Keep the core idea and visual intent of the original request.\n"+
			"5. Explicitly steer the prompt to create an infographic: describe structured visual sections, the user's requested visual style, clear diagrams or charts, and an informative visual hierarchy.\n"+
			"6. Make it visually descriptive and specific (colors, composition, clean infographic elements).\n"+
			"7. Stay within 10000 characters. Output ONLY the improved prompt. No greetings, no explanation, no markdown, no quotes.\n\n"+
			"User input:\n%s", trimmed,
	)

	reqPayload := geminiRequest{
		Contents: []geminiContent{
			{
				Parts: []geminiPart{
					{Text: instruction},
				},
			},
		},
	}

	return g.generate(ctx, reqPayload)
}

// GenerateDesignJSON uses one call to the configured text model. Unlike
// Enhance, a partial reply or model fallback must never become a design.
func (g *GeminiEnhancer) GenerateDesignJSON(ctx context.Context, system, input string) (string, error) {
	return g.structuredJSON(ctx, system, input, map[string]any{"responseMimeType": mimeJSON, maxOutputTokensKey: 8192})
}

func (g *GeminiEnhancer) structuredJSON(ctx context.Context, system, input string, config map[string]any) (string, error) {
	if g == nil || strings.TrimSpace(g.cfg.APIKey) == "" {
		return "", ErrGeminiKeyMissing
	}
	result, err := g.request(ctx, geminiRequest{
		System:   &geminiContent{Parts: []geminiPart{{Text: system}}},
		Contents: []geminiContent{{Parts: []geminiPart{{Text: input}}}},
		Config:   config,
	})
	if err != nil {
		return "", err
	}
	if result.PromptFeedback.BlockReason != "" || len(result.Candidates) != 1 || result.Candidates[0].FinishReason != "STOP" {
		return "", errors.New("incomplete Gemini design response")
	}
	return result.visibleText()
}

func (result *geminiResponse) visibleText() (string, error) {
	var out strings.Builder
	for _, part := range result.Candidates[0].Content.Parts {
		if !part.Thought {
			out.WriteString(part.Text)
		}
	}
	if strings.TrimSpace(out.String()) == "" {
		return "", errors.New("empty Gemini response")
	}
	return out.String(), nil
}

func (g *GeminiEnhancer) generate(ctx context.Context, reqPayload geminiRequest) (string, error) {
	result, err := g.request(ctx, reqPayload)
	if err != nil {
		return "", err
	}
	enhanced, err := result.visibleText()
	if err != nil {
		return "", err
	}
	return strings.Trim(strings.TrimSpace(enhanced), "\"'`"), nil
}

func (g *GeminiEnhancer) request(ctx context.Context, reqPayload geminiRequest) (*geminiResponse, error) {
	bodyBytes, err := json.Marshal(reqPayload)
	if err != nil {
		return nil, fmt.Errorf("marshal gemini request: %w", err)
	}

	modelsToTry := []string{g.cfg.Model}
	if reqPayload.System == nil && g.cfg.Model != "gemini-3.1-flash-lite" {
		modelsToTry = append(modelsToTry, "gemini-3.1-flash-lite")
	}

	var lastErr error
	for _, model := range modelsToTry {
		endpoint := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent", model)
		httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
		if err != nil {
			return nil, fmt.Errorf("create gemini request: %w", err)
		}
		httpReq.Header.Set("Content-Type", mimeJSON)
		httpReq.Header.Set("x-goog-api-key", g.cfg.APIKey)

		resp, err := g.cfg.HTTPClient.Do(httpReq)
		if err != nil {
			lastErr = fmt.Errorf("call gemini api: %w", err)
			continue
		}

		const responseLimit = 1 << 20
		respBytes, err := io.ReadAll(io.LimitReader(resp.Body, responseLimit+1))
		_ = resp.Body.Close()
		if err != nil {
			lastErr = fmt.Errorf("read gemini response: %w", err)
			continue
		}

		if resp.StatusCode != http.StatusOK {
			lastErr = fmt.Errorf("Gemini API returned HTTP %d", resp.StatusCode)

			// Nếu model chính bị 404 (not found) hoặc 503 (quá tải), tiếp tục thử model fallback
			if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusServiceUnavailable {
				continue
			}
			return nil, lastErr
		}

		if len(respBytes) > responseLimit {
			return nil, errors.New("Gemini response too large")
		}
		var gResp geminiResponse
		if len(respBytes) > responseLimit || jsonv2.Unmarshal(respBytes, &gResp) != nil {
			return nil, errors.New("invalid Gemini response")
		}

		if len(gResp.Candidates) == 0 || len(gResp.Candidates[0].Content.Parts) == 0 {
			return nil, errors.New("Gemini không trả về kết quả")
		}

		return &gResp, nil
	}

	return nil, lastErr
}

// Đảm bảo GeminiEnhancer thỏa mãn PromptEnhancer interface
var _ PromptEnhancer = (*GeminiEnhancer)(nil)
