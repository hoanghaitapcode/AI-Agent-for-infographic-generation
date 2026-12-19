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
	"strings"
	"unicode/utf8"
)

func mockAdditions(source, language, aspect string) []byte {
	text := "Khám phá nét đặc trưng của chủ đề"
	if language == "en" {
		text = "Explore defining characteristics"
	}
	if strings.Contains(strings.ToLower(source), "real madrid") {
		text = "Sắc trắng gắn liền với hình ảnh đội bóng"
		if language == "en" {
			text = "White is closely associated with the team"
		}
	}
	data, _ := json.Marshal([]addition{{Aspect: aspect, Text: text}})

	return data
}

type MockOutlineProvider struct{}

func (MockOutlineProvider) Mode() string { return "mock" }

func (MockOutlineProvider) Complete(ctx context.Context, request OutlineRequest) (OutlineResponse, error) {
	if request.Stage == "enrich" {
		gaps := request.Input.Analysis.Evaluation.MissingAspects
		if len(gaps) == 0 {
			return OutlineResponse{}, nil
		}
		data := mockAdditions(request.Input.SourceText, request.Input.Brief.ContentLanguage, gaps[0])
		return OutlineResponse{Raw: data, Model: "mock"}, nil
	}
	if err := ctx.Err(); err != nil {
		return OutlineResponse{}, err
	}
	input := request.Input
	targetPages := request.TargetPages
	if targetPages < 1 {
		targetPages = 1
	}
	if targetPages > 5 {
		targetPages = 5
	}

	analysis := input.Analysis
	units := analysis.Units
	if len(units) == 0 {
		return OutlineResponse{}, &OutlineError{Code: "constraint_unsatisfied", Message: "Không có ý nào để lập dàn ý."}
	}

	// Separate required and optional units
	var requiredUnits []Unit
	var optionalUnits []Unit
	for _, u := range units {
		if u.Priority == "required" {
			requiredUnits = append(requiredUnits, u)
		} else {
			optionalUnits = append(optionalUnits, u)
		}
	}

	// In auto mode, if only 1 unit or very short, use 1 page
	if request.IsAuto && len(units) <= 1 {
		targetPages = 1
	}

	// If user explicitly asked for 5 pages but total units < 3, reject (handled in GenerateOutline or here)
	if !request.IsAuto && targetPages == 5 && (len(units) < 3 || (len(units) < 5 && requiredUnitsTotalCodePoints(analysis) < 200)) {
		return OutlineResponse{}, &OutlineError{
			Code:    "constraint_unsatisfied",
			Message: "Nội dung bài viết quá ít để chia thành 5 ảnh mà không bị lặp lại hoặc phân mảnh. Hãy giảm số trang mong muốn.",
		}
	}

	// Check if required copy fits in targetPages * 1200
	reqCopy := requiredUnitsTotalCodePoints(analysis)
	if !request.IsAuto && reqCopy > targetPages*MaxCopyPerPage {
		return OutlineResponse{}, &OutlineError{
			Code:    "constraint_unsatisfied",
			Message: fmt.Sprintf("Nội dung bắt buộc (%d ký tự) vượt quá giới hạn dung lượng của %d trang (%d ký tự). Hãy tăng số ảnh hoặc bỏ bớt ý bắt buộc.", reqCopy, targetPages, targetPages*MaxCopyPerPage),
		}
	}

	// Divide units across targetPages
	// All required units MUST be included.
	// Optional units are included if they fit, otherwise omitted.
	pages := make([]OutlinePage, targetPages)
	assignedUnits := make(map[string]bool)

	// Determine format prefix
	format := input.Direction.Format
	stepPrefix := "Mục"
	switch format {
	case "process":
		stepPrefix = "Bước"
	case "timeline":
		stepPrefix = "Mốc"
	case "statistics":
		stepPrefix = "Số liệu"
	case "comparison":
		stepPrefix = "Điểm so sánh"
	default:
		stepPrefix = "Mục"
	}

	// Distribute required units across pages
	pageUnits := make([][]Unit, targetPages)
	for i, u := range requiredUnits {
		pIdx := i % targetPages
		pageUnits[pIdx] = append(pageUnits[pIdx], u)
		assignedUnits[u.ID] = true
	}

	// Distribute optional units if copy budget allows
	var omittedUnits []OmittedUnit
	for i, u := range optionalUnits {
		pIdx := (len(requiredUnits) + i) % targetPages
		// Check copy budget for this page
		currentCopy := 0
		for _, existing := range pageUnits[pIdx] {
			currentCopy += utf8.RuneCountInString(existing.Text) + 30
		}
		if currentCopy+utf8.RuneCountInString(u.Text)+50 <= MaxCopyPerPage {
			pageUnits[pIdx] = append(pageUnits[pIdx], u)
			assignedUnits[u.ID] = true
		} else {
			omittedUnits = append(omittedUnits, OmittedUnit{
				UnitID: u.ID,
				Reason: "Không đủ ngân sách chữ cho trang đã chọn.",
			})
		}
	}

	// Ensure every page has at least one section. If a page is empty (e.g. fewer units than pages),
	// and we have units on other pages with >1 unit, redistribute!
	for pIdx := 0; pIdx < targetPages; pIdx++ {
		if len(pageUnits[pIdx]) == 0 {
			// Find a page with > 1 unit to steal from
			for other := 0; other < targetPages; other++ {
				if len(pageUnits[other]) > 1 {
					stolen := pageUnits[other][len(pageUnits[other])-1]
					pageUnits[other] = pageUnits[other][:len(pageUnits[other])-1]
					pageUnits[pIdx] = append(pageUnits[pIdx], stolen)
					break
				}
			}
		}
	}

	secCounter := 1
	for pIdx := 0; pIdx < targetPages; pIdx++ {
		pageID := fmt.Sprintf("page-%d", pIdx+1)
		title := fmt.Sprintf("Trang %d: %s", pIdx+1, input.Analysis.Topic)
		if targetPages == 1 {
			title = input.Analysis.Topic
			if title == "" {
				title = "Tổng quan"
			}
		}

		var sections []OutlineSection
		for _, u := range pageUnits[pIdx] {
			sID := fmt.Sprintf("s%d", secCounter)
			heading := fmt.Sprintf("%s %d", stepPrefix, secCounter)
			secCounter++

			factIDs := make([]string, 0, len(u.Facts))
			for _, f := range u.Facts {
				factIDs = append(factIDs, f.ID)
			}

			sections = append(sections, OutlineSection{
				ID:               sID,
				Heading:          heading,
				Text:             u.Text,
				UnitIDs:          []string{u.ID},
				PreservedFactIDs: factIDs,
				Origin:           "source",
			})
		}

		pages[pIdx] = OutlinePage{
			ID:       pageID,
			Title:    title,
			Sections: sections,
		}
	}

	// Check acknowledgments
	var acks []string
	for _, amb := range input.Analysis.Ambiguities {
		acks = append(acks, amb.Message)
	}
	for _, noteIdx := range input.Analysis.UnmetMustKeepNotes {
		if noteIdx >= 0 && noteIdx < len(input.Brief.MustKeepNotes) {
			acks = append(acks, fmt.Sprintf("Unmet note: %s", input.Brief.MustKeepNotes[noteIdx]))
		}
	}

	candidate := OutlineCandidate{
		Pages:           pages,
		OmittedUnits:    omittedUnits,
		Repetitions:     []RepetitionUnit{},
		Acknowledgments: acks,
	}

	raw, err := json.Marshal(candidate)
	return OutlineResponse{Raw: raw, Model: "literal-mock"}, err
}

type geminiOutlineProvider struct {
	apiKey, model, baseURL string
	budget                 int
	client                 *http.Client
}

func NewGeminiOutlineProvider(apiKey, model string, contextLimit int) (OutlineProvider, error) {
	apiKey, model = strings.TrimSpace(apiKey), strings.TrimSpace(model)
	if apiKey == "" || !analysisModelID.MatchString(model) {
		return nil, errors.New("planning Gemini outline requires an API key and a valid model ID")
	}
	if contextLimit <= 0 {
		contextLimit = outlineContextLimit
	}
	return &geminiOutlineProvider{
		apiKey: apiKey, model: model, budget: contextLimit,
		baseURL: "https://generativelanguage.googleapis.com/v1beta/models/",
		client:  &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}, nil
}

func (*geminiOutlineProvider) Mode() string        { return "real" }
func (p *geminiOutlineProvider) contextLimit() int { return p.budget }

func (p *geminiOutlineProvider) Complete(ctx context.Context, request OutlineRequest) (OutlineResponse, error) {
	result := OutlineResponse{Model: p.model}
	body, err := json.Marshal(struct {
		SystemInstruction analysisGeminiContent   `json:"systemInstruction"`
		Contents          []analysisGeminiContent `json:"contents"`
		GenerationConfig  analysisGeminiConfig    `json:"generationConfig"`
	}{
		SystemInstruction: analysisGeminiContent{Parts: []analysisGeminiPart{{Text: request.instruction()}}},
		Contents:          []analysisGeminiContent{{Parts: []analysisGeminiPart{{Text: request.data}}}},
		GenerationConfig:  analysisGeminiConfig{ResponseMIMEType: "application/json", MaxOutputTokens: outlineOutputTokens},
	})
	if err != nil {
		return result, &OutlineError{Code: "provider_unavailable", Message: "Failed to serialize provider request.", Retryable: true}
	}
	call, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+p.model+":generateContent", bytes.NewReader(body))
	if err != nil {
		return result, &OutlineError{Code: "provider_unavailable", Message: "Failed to create HTTP request.", Retryable: true}
	}
	call.Header.Set("Content-Type", "application/json")
	call.Header.Set("X-Goog-Api-Key", p.apiKey)
	response, err := p.client.Do(call)
	if err != nil {
		return result, &OutlineError{Code: "provider_outcome_unknown", Message: "Network request failed."}
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		switch response.StatusCode {
		case http.StatusRequestTimeout, http.StatusInternalServerError, http.StatusBadGateway, http.StatusGatewayTimeout:
			return result, &OutlineError{Code: "provider_outcome_unknown", Message: "Server error from provider."}
		default:
			return result, &OutlineError{Code: "provider_unavailable", Message: "Provider returned non-OK status.", Retryable: true}
		}
	}
	const wireLimit = 6*maxOutlineOutput + (32 << 10)
	raw, err := io.ReadAll(io.LimitReader(response.Body, wireLimit+1))
	if err != nil {
		return result, &OutlineError{Code: "provider_outcome_unknown", Message: "Failed reading response body."}
	}
	if len(raw) > wireLimit {
		return result, errOversizedOutlineOutput
	}
	var payload analysisGeminiResponse
	if err := jsonv2.Unmarshal(raw, &payload); err != nil {
		return result, nil
	}
	if payload.ModelVersion != "" {
		result.Model = payload.ModelVersion
	}
	result.InputTokens = payload.UsageMetadata.PromptTokenCount
	result.OutputTokens = payload.UsageMetadata.CandidatesTokenCount
	if payload.PromptFeedback.BlockReason != "" {
		return result, &OutlineError{Code: "invalid_model_output", Message: "Blocked by provider safety filter."}
	}
	if len(payload.Candidates) != 1 {
		return result, nil
	}
	candidate := payload.Candidates[0]
	switch candidate.FinishReason {
	case "STOP", "MAX_TOKENS", "":
	default:
		return result, &OutlineError{Code: "invalid_model_output", Message: "Model did not finish cleanly."}
	}
	var output bytes.Buffer
	for _, part := range candidate.Content.Parts {
		if part.Thought {
			continue
		}
		if len(part.Text) > maxOutlineOutput-output.Len() {
			return result, errOversizedOutlineOutput
		}
		output.WriteString(part.Text)
	}
	result.Raw = output.Bytes()
	return result, nil
}
