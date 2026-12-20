package planning

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	OutlinePromptVersion = "s4-outline-v1"
	OutlineSchemaVersion = "s4-outline-v1"
	maxOutlineOutput     = 256 << 10
	outlineContextLimit  = 256 << 10
	outlineOutputTokens  = 8192
	outlineCallTimeout   = 60 * time.Second
	outlineJobTimeout    = 130 * time.Second
	MaxCopyPerPage       = 1200
	MaxSectionsTotal     = 30
)

type Outline struct {
	StructuredMetadata
	ID                 string           `json:"id"`
	ParentOutlineID    string           `json:"parentOutlineId,omitempty"`
	ProjectID          string           `json:"projectId"`
	ArtifactID         string           `json:"artifactId"`
	CreatedAt          time.Time        `json:"createdAt"`
	Status             string           `json:"status"`
	ContentHashVersion string           `json:"contentHashVersion,omitempty"`
	ContentHash        string           `json:"contentHash"`
	SourceID           string           `json:"sourceId"`
	BriefID            string           `json:"briefId"`
	AnalysisID         string           `json:"analysisId"`
	DirectionSetID     string           `json:"directionSetId,omitempty"`
	DirectionID        string           `json:"directionId,omitempty"`
	Style              string           `json:"style,omitempty"`
	Palette            string           `json:"palette,omitempty"`
	Pages              []OutlinePage    `json:"pages"`
	RequiredUnitIDs    []string         `json:"requiredUnitIds"`
	OmittedUnits       []OmittedUnit    `json:"omittedUnits"`
	Repetitions        []RepetitionUnit `json:"repetitions"`
	Acknowledgments    []string         `json:"acknowledgments"`
}

type OmittedUnit struct {
	UnitID string `json:"unitId"`
	Reason string `json:"reason"`
}

type RepetitionUnit struct {
	UnitID string `json:"unitId"`
	Reason string `json:"reason"`
}

type Issue struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Severity  string `json:"severity"` // "warning" or "error"
	PageID    string `json:"pageId,omitempty"`
	SectionID string `json:"sectionId,omitempty"`
	UnitID    string `json:"unitId,omitempty"`
}

type OutlineCandidate struct {
	Pages           []OutlinePage    `json:"pages"`
	OmittedUnits    []OmittedUnit    `json:"omittedUnits"`
	Repetitions     []RepetitionUnit `json:"repetitions"`
	Acknowledgments []string         `json:"acknowledgments"`
}

type OutlineInput struct {
	SourceID         string
	SourceText       string
	SourceTitle      string
	BriefID          string
	Brief            briefContent
	AnalysisID       string
	Analysis         Analysis
	DirectionSetID   string
	Direction        Direction
	DesiredPageCount json.RawMessage
}

type OutlineRequest struct {
	Input         OutlineInput
	Stage         string
	SchemaVersion string
	PromptVersion string
	Deadline      time.Time
	RepairIssues  []string
	TargetPages   int
	IsAuto        bool
	data          string
}

type OutlineResponse struct {
	Raw          []byte
	Model        string
	InputTokens  *int
	OutputTokens *int
}

type OutlineProvider interface {
	Mode() string
	Complete(context.Context, OutlineRequest) (OutlineResponse, error)
}

type OutlineError struct {
	Code      string
	Message   string
	Retryable bool
}

func (e *OutlineError) Error() string { return e.Code }

var errOversizedOutlineOutput = errors.New("outline output exceeds 256 KiB")
var localIDPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

// RecommendPageCount calculates the recommended page count (1–5) and determines
// if the request is in auto mode.
func RecommendPageCount(analysis Analysis, desiredRaw json.RawMessage) (target int, isAuto bool) {
	if len(desiredRaw) > 0 {
		var num int
		if err := json.Unmarshal(desiredRaw, &num); err == nil && num >= 1 && num <= 5 {
			return num, false
		}
		var str string
		if err := json.Unmarshal(desiredRaw, &str); err == nil {
			str = strings.TrimSpace(strings.ToLower(str))
			switch str {
			case "1":
				return 1, false
			case "2":
				return 2, false
			case "3":
				return 3, false
			case "4":
				return 4, false
			case "5":
				return 5, false
			}
		}
	}
	// Auto mode: total code points of required units divided by 1,000, rounded up, bounded 1–5.
	totalRequiredCodePoints := 0
	for _, u := range analysis.Units {
		if u.Priority == "required" {
			totalRequiredCodePoints += utf8.RuneCountInString(u.Text)
		}
	}
	recommended := int(math.Ceil(float64(totalRequiredCodePoints) / 1000.0))
	if recommended < 1 {
		recommended = 1
	}
	if recommended > 5 {
		recommended = 5
	}
	return recommended, true
}

func requiredUnitsTotalCodePoints(analysis Analysis) int {
	total := 0
	for _, u := range analysis.Units {
		if u.Priority == "required" {
			total += utf8.RuneCountInString(u.Text)
		}
	}
	return total
}

const contentHashV2 = "v2"

func (o *Outline) setDraftHash(contentFirst bool) {
	if contentFirst {
		o.ContentHashVersion = contentHashV2
	}
	o.ContentHash = o.draftHash()
}

func (c Outline) draftHash() string {
	if c.ContentHashVersion == contentHashV2 {
		data, _ := json.Marshal(struct {
			Version string
			StructuredMetadata
			Pages []OutlinePage
		}{contentHashV2, c.StructuredMetadata, c.Pages})
		sum := sha256.Sum256(data)
		return hex.EncodeToString(sum[:])
	}
	// Preserve the original hash contract for existing structured drafts.
	if c.SchemaVersion != structuredVersion {
		return computeOutlineContentHash(c.Pages)
	}
	data, _ := json.Marshal(struct {
		Brief *briefContent
		Pages []OutlinePage
	}{c.Brief, c.Pages})
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func computeOutlineContentHash(pages []OutlinePage) string {
	data, _ := json.Marshal(pages)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// GenerateOutline coordinates calls to the OutlineProvider with validation and repair.
func GenerateOutline(ctx context.Context, provider OutlineProvider, input OutlineInput, beforeCall func(context.Context, int) error) (OutlineContent, ProviderMetadata, []Issue, error) {
	structured := input.DirectionSetID == "" && input.Analysis.Evaluation != nil
	if structured {
		e := input.Analysis.Evaluation
		if e.Decision == "clarify" || len(input.Analysis.UnmetMustKeepNotes) > 0 {
			return OutlineContent{}, ProviderMetadata{}, nil, &OutlineError{Code: "clarification_required", Message: e.Reason}
		}
		if e.Decision != "enrich" || e.SourceOnly || input.Analysis.ContentInput != nil && restricted(input.Analysis.ContentInput) {
			c, issues := assembleStructured(input, nil)
			return c, ProviderMetadata{}, issues, nil
		}
	}
	if provider == nil {
		return OutlineContent{}, ProviderMetadata{}, nil, &OutlineError{Code: "provider_unavailable", Message: "The outline provider is unavailable.", Retryable: true}
	}
	ctx, stop := context.WithTimeout(ctx, outlineJobTimeout)
	defer stop()

	targetPages, isAuto := RecommendPageCount(input.Analysis, input.DesiredPageCount)

	// Pre-dispatch budget & constraint checks
	reqCopy := requiredUnitsTotalCodePoints(input.Analysis)
	if !structured && !isAuto {
		// S4-05-T03: User asked for specific pages, but required copy exceeds the total page budget.
		if reqCopy > targetPages*MaxCopyPerPage {
			return OutlineContent{}, ProviderMetadata{}, nil, &OutlineError{
				Code:      "constraint_unsatisfied",
				Message:   fmt.Sprintf("Nội dung bắt buộc (%d ký tự) vượt quá giới hạn dung lượng của %d trang (%d ký tự). Hãy tăng số ảnh hoặc bỏ bớt ý bắt buộc.", reqCopy, targetPages, targetPages*MaxCopyPerPage),
				Retryable: false,
			}
		}
		// S4-05-T04: User asked for 5 pages, but source has too little content (e.g. 1-2 units, or total content < 200 code points).
		if targetPages == 5 && (len(input.Analysis.Units) < 3 || (len(input.Analysis.Units) < 5 && reqCopy < 200)) {
			return OutlineContent{}, ProviderMetadata{}, nil, &OutlineError{
				Code:      "constraint_unsatisfied",
				Message:   "Nội dung bài viết quá ít để chia thành 5 ảnh mà không bị lặp lại hoặc phân mảnh. Hãy giảm số trang mong muốn.",
				Retryable: false,
			}
		}
	}

	payloadData, err := json.Marshal(struct {
		SourceID       string       `json:"sourceId"`
		SourceTitle    string       `json:"sourceTitle"`
		SourceText     string       `json:"sourceText"`
		Brief          briefContent `json:"brief"`
		Analysis       Analysis     `json:"analysis"`
		DirectionSetID string       `json:"directionSetId,omitempty"`
		Direction      Direction    `json:"direction,omitzero"`
		TargetPages    int          `json:"targetPages"`
		IsAuto         bool         `json:"isAuto"`
	}{
		SourceID: input.SourceID, SourceTitle: input.SourceTitle, SourceText: input.SourceText,
		Brief: input.Brief, Analysis: input.Analysis, DirectionSetID: input.DirectionSetID,
		Direction: input.Direction, TargetPages: targetPages, IsAuto: isAuto,
	})
	if err != nil {
		return OutlineContent{}, ProviderMetadata{}, nil, errors.New("saved outline input is invalid")
	}

	request := OutlineRequest{
		Input: input, Stage: "outline", SchemaVersion: OutlineSchemaVersion,
		PromptVersion: OutlinePromptVersion, TargetPages: targetPages, IsAuto: isAuto,
		data: string(payloadData),
	}
	if structured {
		request.Stage = "enrich"
		request.SchemaVersion = structuredVersion
		request.PromptVersion = structuredVersion
	}
	metadata := ProviderMetadata{Mode: provider.Mode(), PromptVersion: request.PromptVersion}
	contextLimit := outlineContextLimit
	if provider, ok := provider.(interface{ contextLimit() int }); ok {
		contextLimit = provider.contextLimit()
	}

	for attempt := 1; attempt <= 2; attempt++ {
		if len(request.data)+len(request.instruction())+outlineOutputTokens+128 > contextLimit {
			return OutlineContent{}, metadata, nil, &OutlineError{Code: "context_limit_exceeded", Message: "Context limit exceeded."}
		}
		if err := ctx.Err(); err != nil {
			return OutlineContent{}, metadata, nil, err
		}
		if beforeCall != nil {
			if err := beforeCall(ctx, attempt); err != nil {
				return OutlineContent{}, metadata, nil, err
			}
		}
		callCtx, cancel := context.WithTimeout(ctx, outlineCallTimeout)
		request.Deadline, _ = callCtx.Deadline()
		result, err := provider.Complete(callCtx, request)
		callErr := callCtx.Err()
		cancel()
		if err := ctx.Err(); err != nil {
			return OutlineContent{}, metadata, nil, err
		}
		if callErr != nil {
			return OutlineContent{}, metadata, nil, &OutlineError{Code: "provider_outcome_unknown", Message: "The outline provider timed out."}
		}
		metadata.Calls = attempt
		metadata.Model = result.Model
		metadata.InputTokens = addUsage(attempt, metadata.InputTokens, result.InputTokens)
		metadata.OutputTokens = addUsage(attempt, metadata.OutputTokens, result.OutputTokens)

		switch {
		case errors.Is(err, errOversizedOutlineOutput):
			request.RepairIssues = []string{"Output exceeds 256 KiB. Generate concise text within limits."}
		case err != nil:
			var failure *OutlineError
			if errors.As(err, &failure) {
				return OutlineContent{}, metadata, nil, failure
			}
			return OutlineContent{}, metadata, nil, &OutlineError{Code: "provider_outcome_unknown", Message: "Provider call failed."}
		default:
			if structured {
				items, failure := readEnrichment(input, result.Raw)
				if failure != "" {
					request.RepairIssues = []string{failure}
					continue
				}
				c, issues := assembleStructured(input, items)
				return c, metadata, issues, nil
			}
			candidate, validationIssues := validateOutlineOutput(input, targetPages, isAuto, result.Raw)
			if len(validationIssues) == 0 {
				content, issues := finalizeOutlineContent(input, candidate)
				return content, metadata, issues, nil
			}
			request.RepairIssues = validationIssues
		}
	}
	return OutlineContent{}, metadata, nil, &OutlineError{
		Code:    "invalid_model_output",
		Message: "The outline candidate failed structural or coverage validation after repair: " + strings.Join(request.RepairIssues, "; "),
	}
}

const outlineInstruction = `
You are the editorial outline planner for InfoCraft infographic generation.
Given %s, generate an outline structure of 1 to 5 pages.
Each page represents one raster infographic image.

Rules:
1. Every unit marked priority="required" in the analysis MUST be covered in at least one section's unitIds.
2. Optional units may be omitted, but EVERY omitted unit must be listed in omittedUnits with a reason.
3. If a unit is repeated across sections, it must be listed in repetitions with a reason.
4. Preserved facts: Whenever a unit with facts is included, the fact literal MUST appear verbatim in the section heading or text. Do not modify numbers, units, or temporal conditions.
5. Max copy per page: Total code points (title + section headings + section text) MUST be <= 1200 code points.
6. Max sections total: The outline must have at most 30 sections total across all pages.
7. Local IDs: Page IDs and Section IDs must match [a-zA-Z0-9_-]{1,64} and be unique across the entire outline.
8. Section origin: Use "source" if the section has source unitIds or preservedFactIds. Use "user" for generated transitions or calls-to-action (CTAs) that lack source units.
9. If targetPages is specified and not auto, produce EXACTLY that number of pages. In auto mode, produce between 1 and 5 pages.
10. Do not create duplicate pages or repeat content unnecessarily.

Return exactly one JSON object with:
- pages: array of page objects (id, title, sections: [{id, heading, text, unitIds, preservedFactIds, origin}])
- omittedUnits: array of {unitId, reason}
- repetitions: array of {unitId, reason}
- acknowledgments: array of strings noting any ambiguities or unmet notes
`

func (request OutlineRequest) instruction() string {
	inputs := "the source, brief, and analysis"
	if request.Input.DirectionSetID != "" {
		inputs = "the analysis, brief, and chosen direction"
	}
	instruction := fmt.Sprintf(outlineInstruction, inputs)
	if request.Stage == "enrich" {
		instruction = enrichInstruction
	}
	if len(request.RepairIssues) == 0 {
		return instruction
	}
	return instruction + "\nThe previous candidate failed validation. Correct these issues and return the complete JSON object:\n- " +
		strings.Join(request.RepairIssues, "\n- ")
}

func validateOutlineOutput(input OutlineInput, targetPages int, isAuto bool, raw []byte) (OutlineCandidate, []string) {
	if len(raw) > maxOutlineOutput {
		return OutlineCandidate{}, []string{"Output exceeds 256 KiB limit."}
	}
	var candidate OutlineCandidate
	if err := jsonv2.Unmarshal(raw, &candidate); err != nil {
		return OutlineCandidate{}, []string{"Invalid JSON: " + err.Error()}
	}

	var issues []string

	// 1. Page count
	numPages := len(candidate.Pages)
	if numPages < 1 || numPages > 5 {
		issues = append(issues, fmt.Sprintf("Page count must be 1–5, got %d", numPages))
	} else if !isAuto && numPages != targetPages {
		issues = append(issues, fmt.Sprintf("Exact page count of %d required, got %d", targetPages, numPages))
	}

	// Source units lookup
	allUnits := make(map[string]Unit)
	requiredUnits := make(map[string]bool)
	optionalUnits := make(map[string]bool)
	allFacts := make(map[string]Fact)

	for _, u := range input.Analysis.Units {
		allUnits[u.ID] = u
		if u.Priority == "required" {
			requiredUnits[u.ID] = true
		} else {
			optionalUnits[u.ID] = true
		}
		for _, f := range u.Facts {
			allFacts[f.ID] = f
		}
	}

	// 2. Sections, limits, and IDs
	pageIDs := make(map[string]bool)
	sectionIDs := make(map[string]bool)
	unitOccurrences := make(map[string]int)
	totalSections := 0

	// Check for duplicate pages
	pageSignatures := make(map[string]bool)

	for pageIdx, page := range candidate.Pages {
		pID := strings.TrimSpace(page.ID)
		if pID == "" || !localIDPattern.MatchString(pID) {
			issues = append(issues, fmt.Sprintf("Page %d has invalid ID %q", pageIdx+1, page.ID))
		}
		if pageIDs[pID] {
			issues = append(issues, fmt.Sprintf("Duplicate page ID %q", pID))
		}
		pageIDs[pID] = true

		title := strings.TrimSpace(page.Title)
		if title == "" {
			issues = append(issues, fmt.Sprintf("Page %s has an empty title", pID))
		}
		if utf8.RuneCountInString(title) > 300 {
			issues = append(issues, fmt.Sprintf("Page %s title exceeds 300 code points", pID))
		}

		if len(page.Sections) == 0 {
			issues = append(issues, fmt.Sprintf("Page %s has no sections", pID))
		}

		pageCopy := utf8.RuneCountInString(title)
		var pageContentBuilder strings.Builder

		for secIdx, sec := range page.Sections {
			totalSections++
			sID := strings.TrimSpace(sec.ID)
			if sID == "" || !localIDPattern.MatchString(sID) {
				issues = append(issues, fmt.Sprintf("Section %d on page %s has invalid ID %q", secIdx+1, pID, sec.ID))
			}
			if sectionIDs[sID] {
				issues = append(issues, fmt.Sprintf("Duplicate section ID %q", sID))
			}
			sectionIDs[sID] = true

			heading := strings.TrimSpace(sec.Heading)
			text := strings.TrimSpace(sec.Text)
			if heading == "" && text == "" {
				issues = append(issues, fmt.Sprintf("Section %s has neither heading nor text", sID))
			}
			if utf8.RuneCountInString(heading) > 300 {
				issues = append(issues, fmt.Sprintf("Section %s heading exceeds 300 code points", sID))
			}
			if utf8.RuneCountInString(text) > 1000 {
				issues = append(issues, fmt.Sprintf("Section %s text exceeds 1000 code points", sID))
			}
			pageCopy += utf8.RuneCountInString(heading) + utf8.RuneCountInString(text)
			pageContentBuilder.WriteString(heading)
			pageContentBuilder.WriteString(" ")
			pageContentBuilder.WriteString(text)
			pageContentBuilder.WriteString(" ")

			// Origin check
			if len(sec.UnitIDs) == 0 && len(sec.PreservedFactIDs) == 0 {
				if sec.Origin != "user" {
					issues = append(issues, fmt.Sprintf("Section %s has no source units/facts; origin must be 'user'", sID))
				}
			} else {
				if sec.Origin != "source" && sec.Origin != "user" {
					issues = append(issues, fmt.Sprintf("Section %s has invalid origin %q", sID, sec.Origin))
				}
			}

			// Unit references
			combinedSecText := heading + " " + text
			for _, uID := range sec.UnitIDs {
				if _, exists := allUnits[uID]; !exists {
					issues = append(issues, fmt.Sprintf("Section %s references unknown unit %q", sID, uID))
				} else {
					unitOccurrences[uID]++
				}
			}

			// Preserved facts and literal verification (S4-05-T06)
			for _, fID := range sec.PreservedFactIDs {
				fact, exists := allFacts[fID]
				if !exists {
					issues = append(issues, fmt.Sprintf("Section %s references unknown fact %q", sID, fID))
				} else {
					if !strings.Contains(combinedSecText, fact.Literal) {
						issues = append(issues, fmt.Sprintf("Section %s references fact %q but does not contain literal %q verbatim", sID, fID, fact.Literal))
					}
				}
			}
		}

		if pageCopy > MaxCopyPerPage {
			issues = append(issues, fmt.Sprintf("Page %s copy (%d code points) exceeds maximum of %d", pID, pageCopy, MaxCopyPerPage))
		}

		sig := pageContentBuilder.String()
		if len(sig) > 0 {
			if pageSignatures[sig] {
				issues = append(issues, fmt.Sprintf("Page %s is a duplicate of another page", pID))
			}
			pageSignatures[sig] = true
		}
	}

	if totalSections > MaxSectionsTotal {
		issues = append(issues, fmt.Sprintf("Total sections (%d) exceeds limit of %d", totalSections, MaxSectionsTotal))
	}

	// 3. Required units coverage (S4-05-T05)
	for reqID := range requiredUnits {
		if unitOccurrences[reqID] == 0 {
			issues = append(issues, fmt.Sprintf("Required unit %q is not covered in any section", reqID))
		}
	}

	// 4. Omitted units validation
	omittedMap := make(map[string]string)
	for _, omitted := range candidate.OmittedUnits {
		if requiredUnits[omitted.UnitID] {
			issues = append(issues, fmt.Sprintf("Required unit %q cannot be omitted", omitted.UnitID))
		}
		if _, exists := allUnits[omitted.UnitID]; !exists {
			issues = append(issues, fmt.Sprintf("Omitted unit %q does not exist in analysis", omitted.UnitID))
		}
		if strings.TrimSpace(omitted.Reason) == "" {
			issues = append(issues, fmt.Sprintf("Omitted unit %q is missing a reason", omitted.UnitID))
		}
		omittedMap[omitted.UnitID] = omitted.Reason
	}

	// Any optional unit not covered MUST be in omittedUnits
	for optID := range optionalUnits {
		if unitOccurrences[optID] == 0 {
			if _, inOmitted := omittedMap[optID]; !inOmitted {
				issues = append(issues, fmt.Sprintf("Optional unit %q is omitted from sections but not declared in omittedUnits", optID))
			}
		}
	}

	// 5. Repetitions validation (S4-05-T05)
	repMap := make(map[string]string)
	for _, rep := range candidate.Repetitions {
		if strings.TrimSpace(rep.Reason) == "" {
			issues = append(issues, fmt.Sprintf("Repeated unit %q is missing a reason in repetitions", rep.UnitID))
		}
		repMap[rep.UnitID] = rep.Reason
	}
	for uID, count := range unitOccurrences {
		if count > 1 {
			if _, inRep := repMap[uID]; !inRep {
				issues = append(issues, fmt.Sprintf("Unit %q appears %d times but is not declared in repetitions with a reason", uID, count))
			}
		}
	}

	return candidate, issues
}

func finalizeOutlineContent(input OutlineInput, candidate OutlineCandidate) (OutlineContent, []Issue) {
	requiredIDs := make([]string, 0)
	for _, u := range input.Analysis.Units {
		if u.Priority == "required" {
			requiredIDs = append(requiredIDs, u.ID)
		}
	}

	content := OutlineContent{
		Pages:           candidate.Pages,
		RequiredUnitIDs: requiredIDs,
		OmittedUnits:    candidate.OmittedUnits,
		Repetitions:     candidate.Repetitions,
		Acknowledgments: candidate.Acknowledgments,
	}
	if content.OmittedUnits == nil {
		content.OmittedUnits = []OmittedUnit{}
	}
	if content.Repetitions == nil {
		content.Repetitions = []RepetitionUnit{}
	}
	if content.Acknowledgments == nil {
		content.Acknowledgments = []string{}
	}

	var issues []Issue

	// Derive issues/warnings for UI
	// 1. Ambiguities warnings
	for _, amb := range input.Analysis.Ambiguities {
		issues = append(issues, Issue{
			Code:     "ambiguity_present",
			Message:  amb.Message,
			Severity: "warning",
			UnitID:   strings.Join(amb.UnitIDs, ","),
		})
	}

	// 2. Unmet notes warnings
	for _, noteIdx := range input.Analysis.UnmetMustKeepNotes {
		if noteIdx >= 0 && noteIdx < len(input.Brief.MustKeepNotes) {
			issues = append(issues, Issue{
				Code:     "unmet_note",
				Message:  fmt.Sprintf("Yêu cầu cần giữ %q không tìm thấy trong bài viết gốc", input.Brief.MustKeepNotes[noteIdx]),
				Severity: "warning",
			})
		}
	}

	// 3. User origin sections requiring review
	for _, p := range candidate.Pages {
		for _, s := range p.Sections {
			if s.Origin == "user" {
				issues = append(issues, Issue{
					Code:      "user_origin_review",
					Message:   fmt.Sprintf("Mục %q chứa nội dung do AI đề xuất không có trong nguồn gốc (origin=user)", s.ID),
					Severity:  "warning",
					PageID:    p.ID,
					SectionID: s.ID,
				})
			}
		}
	}

	// 4. Omitted optional units notes
	for _, o := range content.OmittedUnits {
		issues = append(issues, Issue{
			Code:     "optional_unit_omitted",
			Message:  fmt.Sprintf("Ý %s được bỏ qua: %s", o.UnitID, o.Reason),
			Severity: "warning",
			UnitID:   o.UnitID,
		})
	}

	return content, issues
}

type OutlineContent struct {
	Supplement *Supplement `json:"supplement,omitempty"`
	StructuredMetadata
	Pages           []OutlinePage    `json:"pages"`
	RequiredUnitIDs []string         `json:"requiredUnitIds"`
	OmittedUnits    []OmittedUnit    `json:"omittedUnits"`
	Repetitions     []RepetitionUnit `json:"repetitions"`
	Acknowledgments []string         `json:"acknowledgments"`
}
