package planning

import (
	"bytes"
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"unicode"
)

// MockAnalysisProvider returns deterministic, literal excerpts for local
// development. It does not use the network or infer semantic support.
type MockAnalysisProvider struct{}

func (MockAnalysisProvider) Mode() string { return "mock" }

var numericLiteral = regexp.MustCompile(`\p{Nd}+(?:[.,]\p{Nd}+)*`)

func (MockAnalysisProvider) Complete(ctx context.Context, request AnalysisRequest) (AnalysisResponse, error) {
	if err := ctx.Err(); err != nil {
		return AnalysisResponse{}, err
	}
	input := request.Input
	source := []rune(input.SourceText)
	content := AnalysisContent{
		Topic: strings.TrimSpace(input.SourceTitle), Units: []Unit{},
		Ambiguities: []Ambiguity{}, UnmetMustKeepNotes: []int{},
	}
	text := strings.ToLower(input.SourceText)
	notes := make([]string, 0, len(input.MustKeepNotes))
	for i, note := range input.MustKeepNotes {
		note = strings.ToLower(strings.TrimSpace(note))
		if note == "" || !strings.Contains(text, note) {
			content.UnmetMustKeepNotes = append(content.UnmetMustKeepNotes, i)
			continue
		}
		notes = append(notes, note)
	}
	start := 0
	for end, char := range source {
		next := end + 1
		sentenceEnd := (char == '.' || char == '!' || char == '?') && (next == len(source) || unicode.IsSpace(source[next]))
		if next != len(source) && next-start < 400 && char != '\n' && !sentenceEnd {
			continue
		}
		from, to := start, next
		start = next
		for from < to && unicode.IsSpace(source[from]) {
			from++
		}
		for from < to && unicode.IsSpace(source[to-1]) {
			to--
		}
		if from == to {
			continue
		}
		quote := string(source[from:to])
		evidence := Evidence{SourceID: input.SourceID, Start: from, End: to, Quote: quote}
		index := len(content.Units) + 1
		unit := Unit{
			ID: fmt.Sprintf("unit-%d", index), Text: quote, Kind: "explanation", Priority: "optional",
			Evidence: []Evidence{evidence}, Facts: []Fact{},
		}
		if index == 1 {
			unit.Priority = "required"
			content.MainMessage = quote
		}
		lowerQuote := strings.ToLower(quote)
		for _, note := range notes {
			if strings.Contains(lowerQuote, note) {
				unit.Priority = "required"
				break
			}
		}
		for i, literal := range numericLiteral.FindAllString(quote, 10) {
			unit.Facts = append(unit.Facts, Fact{ID: fmt.Sprintf("fact-%d-%d", index, i+1), Literal: literal, Evidence: evidence})
		}
		if len(unit.Facts) > 0 {
			unit.Kind = "fact"
		}
		content.Units = append(content.Units, unit)
		if index == MaxSectionsTotal || index == 3 && input.Content == nil {
			break
		}
	}
	if content.Topic == "" {
		topic := []rune(content.MainMessage)
		content.Topic = strings.TrimSpace(string(topic[:min(len(topic), 200)]))
	}
	if input.Content != nil {
		content.UnmetMustKeepNotes = []int{}
		for index, note := range input.MustKeepNotes {
			found := false
			for i, unit := range content.Units {
				if strings.Contains(strings.ToLower(unit.Text), strings.ToLower(strings.TrimSpace(note))) {
					content.Units[i].MustKeepIndexes = append(unit.MustKeepIndexes, index)
					found = true
					break
				}
			}
			if !found {
				content.UnmetMustKeepNotes = append(content.UnmetMustKeepNotes, index)
			}
		}
		content.Evaluation = mockEvaluation(input, &content)
	}
	raw, err := json.Marshal(content)
	return AnalysisResponse{Raw: raw, Model: "literal-mock"}, err
}

// The response model may be a release-specific version of the configured
// Gemini alias. Only opt known provider implementations into cross-key reuse.
func analysisCacheModel(provider AnalysisProvider) string {
	switch p := provider.(type) {
	case MockAnalysisProvider, *MockAnalysisProvider:
		return "literal-mock"
	case *geminiAnalysisProvider:
		return p.model
	default:
		return ""
	}
}

var analysisModelID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

type geminiAnalysisProvider struct {
	apiKey, model, baseURL string
	budget                 int
	client                 *http.Client
}

// NewGeminiAnalysisProvider uses a server-configured model and a fixed Google
// endpoint. The default budget estimates input token cost from encoded bytes.
func NewGeminiAnalysisProvider(apiKey, model string, contextLimit int) (AnalysisProvider, error) {
	apiKey, model = strings.TrimSpace(apiKey), strings.TrimSpace(model)
	if apiKey == "" || !analysisModelID.MatchString(model) {
		return nil, errors.New("planning Gemini requires an API key and a valid model ID")
	}
	if contextLimit <= 0 {
		contextLimit = analysisContextLimit
	}
	return &geminiAnalysisProvider{
		apiKey: apiKey, model: model, budget: contextLimit,
		baseURL: "https://generativelanguage.googleapis.com/v1beta/models/",
		client:  &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}, nil
}

func (*geminiAnalysisProvider) Mode() string        { return "real" }
func (p *geminiAnalysisProvider) contextLimit() int { return p.budget }

type analysisGeminiPart struct {
	Text    string `json:"text"`
	Thought bool   `json:"thought,omitempty"`
}

type analysisGeminiContent struct {
	Parts []analysisGeminiPart `json:"parts"`
}

type analysisGeminiConfig struct {
	ResponseMIMEType string `json:"responseMimeType"`
	MaxOutputTokens  int    `json:"maxOutputTokens"`
}

type analysisGeminiResponse struct {
	Candidates []struct {
		Content      analysisGeminiContent `json:"content"`
		FinishReason string                `json:"finishReason"`
	} `json:"candidates"`
	PromptFeedback struct {
		BlockReason string `json:"blockReason"`
	} `json:"promptFeedback"`
	UsageMetadata struct {
		PromptTokenCount     *int `json:"promptTokenCount"`
		CandidatesTokenCount *int `json:"candidatesTokenCount"`
	} `json:"usageMetadata"`
	ModelVersion string `json:"modelVersion"`
}

func (p *geminiAnalysisProvider) Complete(ctx context.Context, request AnalysisRequest) (AnalysisResponse, error) {
	result := AnalysisResponse{Model: p.model}
	body, err := json.Marshal(struct {
		SystemInstruction analysisGeminiContent   `json:"systemInstruction"`
		Contents          []analysisGeminiContent `json:"contents"`
		GenerationConfig  analysisGeminiConfig    `json:"generationConfig"`
	}{
		SystemInstruction: analysisGeminiContent{Parts: []analysisGeminiPart{{Text: request.instruction()}}},
		Contents:          []analysisGeminiContent{{Parts: []analysisGeminiPart{{Text: request.data}}}},
		GenerationConfig:  analysisGeminiConfig{ResponseMIMEType: "application/json", MaxOutputTokens: analysisOutputTokens},
	})
	if err != nil {
		return result, &AnalysisError{Code: "provider_unavailable", Retryable: true}
	}
	call, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+p.model+":generateContent", bytes.NewReader(body))
	if err != nil {
		return result, &AnalysisError{Code: "provider_unavailable", Retryable: true}
	}
	call.Header.Set("Content-Type", "application/json")
	call.Header.Set("X-Goog-Api-Key", p.apiKey)
	response, err := p.client.Do(call)
	if err != nil {
		return result, &AnalysisError{Code: "provider_outcome_unknown"}
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		switch response.StatusCode {
		case http.StatusRequestTimeout, http.StatusInternalServerError, http.StatusBadGateway, http.StatusGatewayTimeout:
			return result, &AnalysisError{Code: "provider_outcome_unknown"}
		default:
			return result, &AnalysisError{Code: "provider_unavailable", Retryable: true}
		}
	}
	// The wire JSON may encode any model-output byte as a six-byte Unicode
	// escape. Bound that envelope independently from the decoded output limit.
	const wireLimit = 6*maxAnalysisOutput + (32 << 10)
	raw, err := io.ReadAll(io.LimitReader(response.Body, wireLimit+1))
	if err != nil {
		return result, &AnalysisError{Code: "provider_outcome_unknown"}
	}
	if len(raw) > wireLimit {
		return result, errOversizedAnalysisOutput
	}
	var payload analysisGeminiResponse
	if err := jsonv2.Unmarshal(raw, &payload); err != nil {
		return result, nil // The validator will reject the missing output.
	}
	if payload.ModelVersion != "" {
		result.Model = payload.ModelVersion
	}
	result.InputTokens = payload.UsageMetadata.PromptTokenCount
	result.OutputTokens = payload.UsageMetadata.CandidatesTokenCount
	if payload.PromptFeedback.BlockReason != "" {
		return result, &AnalysisError{Code: "invalid_model_output"}
	}
	if len(payload.Candidates) != 1 {
		return result, nil
	}
	candidate := payload.Candidates[0]
	switch candidate.FinishReason {
	case "STOP", "MAX_TOKENS", "":
	default:
		return result, &AnalysisError{Code: "invalid_model_output"}
	}
	var output bytes.Buffer
	for _, part := range candidate.Content.Parts {
		if part.Thought {
			continue
		}
		if len(part.Text) > maxAnalysisOutput-output.Len() {
			return result, errOversizedAnalysisOutput
		}
		output.WriteString(part.Text)
	}
	result.Raw = output.Bytes()
	return result, nil
}
