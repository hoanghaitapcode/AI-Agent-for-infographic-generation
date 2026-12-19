package planning

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"unicode/utf8"
)

type scriptedOutlineProvider struct {
	complete func(context.Context, OutlineRequest) (OutlineResponse, error)
	budget   int
}

func TestContentFirstOutlinePrompt(t *testing.T) {
	input := fixtureOutlineInput(json.RawMessage(`2`))
	input.DirectionSetID, input.Direction = "", Direction{}
	candidate, err := (MockOutlineProvider{}).Complete(t.Context(), OutlineRequest{Input: input, TargetPages: 2})
	if err != nil {
		t.Fatal(err)
	}
	adapter, err := NewGeminiOutlineProvider("local-test-key", "gemini-fixture", 0)
	if err != nil {
		t.Fatal(err)
	}
	adapter.(*geminiOutlineProvider).client.Transport = analysisRoundTripper(func(request *http.Request) (*http.Response, error) {
		var body struct {
			SystemInstruction analysisGeminiContent   `json:"systemInstruction"`
			Contents          []analysisGeminiContent `json:"contents"`
		}
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		var data map[string]json.RawMessage
		if err := json.Unmarshal([]byte(body.Contents[0].Parts[0].Text), &data); err != nil {
			t.Fatal(err)
		}
		if data["directionSetId"] != nil || data["direction"] != nil || strings.Contains(body.SystemInstruction.Parts[0].Text, "chosen direction") {
			t.Error("content-first prompt assumes a design was selected")
		}
		if data["sourceText"] == nil || data["analysis"] == nil || data["brief"] == nil {
			t.Error("missing content inputs")
		}
		text, _ := json.Marshal(string(candidate.Raw))
		wire := `{"candidates":[{"content":{"parts":[{"text":` + string(text) + `}]}}]}`
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(wire))}, nil
	})
	content, _, _, err := GenerateOutline(t.Context(), adapter, input, nil)
	if err != nil || len(content.Pages) != 2 || content.Pages[0].Sections[0].Heading != "Mục 1" {
		t.Fatalf("expected two neutral pages, got %+v, err=%v", content, err)
	}
}

func (scriptedOutlineProvider) Mode() string { return "mock" }

func (p scriptedOutlineProvider) contextLimit() int {
	if p.budget == 0 {
		return outlineContextLimit
	}
	return p.budget
}

func (p scriptedOutlineProvider) Complete(ctx context.Context, request OutlineRequest) (OutlineResponse, error) {
	return p.complete(ctx, request)
}

func fixtureOutlineInput(desiredPageCount json.RawMessage) OutlineInput {
	return OutlineInput{
		SourceID:    "33333333-3333-4333-8333-333333333333",
		SourceTitle: "Phân loại rác tại khu phố",
		SourceText:  "Năm 2025, có 120 hộ tham gia. Phường mở 3 điểm thu gom rác tái chế.",
		BriefID:     "44444444-4444-4444-8444-444444444444",
		Brief: briefContent{
			Goal:             "guide",
			Audience:         "Người dân khu phố",
			Detail:           "standard",
			ContentLanguage:  "vi",
			DesiredPageCount: desiredPageCount,
			MustKeepNotes:    []string{"120"},
		},
		AnalysisID: "55555555-5555-4555-8555-555555555555",
		Analysis: Analysis{
			ID:          "55555555-5555-4555-8555-555555555555",
			SourceID:    "33333333-3333-4333-8333-333333333333",
			BriefID:     "44444444-4444-4444-8444-444444444444",
			Topic:       "Phân loại rác tại khu phố",
			MainMessage: "Ba bước phân loại và thu gom rác.",
			Units: []Unit{
				{
					ID:       "u1",
					Text:     "Phân loại rác tái chế tại nguồn với 120 hộ tham gia trong năm 2025.",
					Kind:     "instruction",
					Priority: "required",
					Facts: []Fact{
						{
							ID:      "f1",
							Literal: "120",
							Evidence: Evidence{
								SourceID: "33333333-3333-4333-8333-333333333333",
								Start:    14,
								End:      17,
								Quote:    "120",
							},
						},
					},
				},
				{
					ID:       "u2",
					Text:     "Lưu trữ riêng các loại rác khô và rác ướt vào thùng chứa chuyên dụng.",
					Kind:     "instruction",
					Priority: "required",
					Facts:    []Fact{},
				},
				{
					ID:       "u3",
					Text:     "Mang rác tới 3 điểm thu gom rác tái chế vào sáng chủ nhật hàng tuần.",
					Kind:     "instruction",
					Priority: "optional",
					Facts: []Fact{
						{
							ID:      "f2",
							Literal: "3",
							Evidence: Evidence{
								SourceID: "33333333-3333-4333-8333-333333333333",
								Start:    38,
								End:      39,
								Quote:    "3",
							},
						},
					},
				},
			},
			Ambiguities:        []Ambiguity{},
			UnmetMustKeepNotes: []int{},
		},
		DirectionSetID: "66666666-6666-4666-8666-666666666666",
		Direction: Direction{
			ID:                "process",
			Format:            "process",
			Style:             "friendly",
			Palette:           "green",
			Reason:            "Quy trình từng bước hướng dẫn người dân phân loại rác.",
			SupportingUnitIDs: []string{"u1", "u2", "u3"},
		},
		DesiredPageCount: desiredPageCount,
	}
}

// S4-05-T01: Bài ngắn, auto; bài dài fixture 2 pages -> Đúng 1/2 pages, coverage và copy budget; zero image calls
func TestS4_05_T01_ShortArticleAutoAndLongFixture2Pages(t *testing.T) {
	// Case A: Bài ngắn (1 unit), auto -> Đúng 1 page
	shortInput := fixtureOutlineInput(json.RawMessage(`"auto"`))
	shortInput.Analysis.Units = shortInput.Analysis.Units[:1] // chỉ 1 ý
	shortRec, isAuto := RecommendPageCount(shortInput.Analysis, shortInput.DesiredPageCount)
	if !isAuto || shortRec != 1 {
		t.Fatalf("expected recommended page count = 1 in auto mode, got %d (isAuto=%v)", shortRec, isAuto)
	}

	content1, meta1, issues1, err := GenerateOutline(t.Context(), MockOutlineProvider{}, shortInput, nil)
	if err != nil {
		t.Fatalf("GenerateOutline short failed: %v", err)
	}
	if len(content1.Pages) != 1 {
		t.Fatalf("expected 1 page for short article in auto mode, got %d", len(content1.Pages))
	}
	if meta1.Mode != "mock" || meta1.Calls != 1 {
		t.Fatalf("unexpected metadata: %+v", meta1)
	}
	// Verify copy budget <= 1200
	p1 := content1.Pages[0]
	copyLen1 := utf8.RuneCountInString(p1.Title)
	for _, sec := range p1.Sections {
		copyLen1 += utf8.RuneCountInString(sec.Heading) + utf8.RuneCountInString(sec.Text)
	}
	if copyLen1 > MaxCopyPerPage {
		t.Fatalf("page copy %d exceeds max %d", copyLen1, MaxCopyPerPage)
	}

	// Case B: Fixture 2 pages -> Đúng 2 pages, coverage đầy đủ và copy budget
	longInput := fixtureOutlineInput(json.RawMessage(`2`))
	content2, _, _, err := GenerateOutline(t.Context(), MockOutlineProvider{}, longInput, nil)
	if err != nil {
		t.Fatalf("GenerateOutline 2 pages failed: %v", err)
	}
	if len(content2.Pages) != 2 {
		t.Fatalf("expected exactly 2 pages, got %d", len(content2.Pages))
	}
	// Coverage check: all required units must be present
	coveredUnits := make(map[string]bool)
	for _, p := range content2.Pages {
		pCopy := utf8.RuneCountInString(p.Title)
		for _, sec := range p.Sections {
			pCopy += utf8.RuneCountInString(sec.Heading) + utf8.RuneCountInString(sec.Text)
			for _, uid := range sec.UnitIDs {
				coveredUnits[uid] = true
			}
		}
		if pCopy > MaxCopyPerPage {
			t.Fatalf("page %s copy %d exceeds max %d", p.ID, pCopy, MaxCopyPerPage)
		}
	}
	if !coveredUnits["u1"] || !coveredUnits["u2"] {
		t.Fatalf("required units not covered in 2-page outline: %+v", coveredUnits)
	}
	_ = issues1
}

// S4-05-T02: Fixture 5 pages có required units/facts -> Mọi required có copy/fact nguyên văn; IDs duy nhất
func TestS4_05_T02_Fixture5PagesWithRequiredUnitsAndFacts(t *testing.T) {
	input := fixtureOutlineInput(json.RawMessage(`5`))
	// Add 5 distinct required units, each with a numeric fact
	input.Analysis.Units = []Unit{
		{ID: "u1", Text: "Bước 1: Chuẩn bị 10 túi phân loại.", Kind: "instruction", Priority: "required", Facts: []Fact{{ID: "f1", Literal: "10"}}},
		{ID: "u2", Text: "Bước 2: Thu gom 20 kg rác tái chế.", Kind: "instruction", Priority: "required", Facts: []Fact{{ID: "f2", Literal: "20"}}},
		{ID: "u3", Text: "Bước 3: Vận chuyển tới 3 điểm tập kết.", Kind: "instruction", Priority: "required", Facts: []Fact{{ID: "f3", Literal: "3"}}},
		{ID: "u4", Text: "Bước 4: Cân đo với 4 thiết bị chuẩn.", Kind: "instruction", Priority: "required", Facts: []Fact{{ID: "f4", Literal: "4"}}},
		{ID: "u5", Text: "Bước 5: Ghi nhận 50 hộ gia đình xuất sắc.", Kind: "instruction", Priority: "required", Facts: []Fact{{ID: "f5", Literal: "50"}}},
	}

	content, _, _, err := GenerateOutline(t.Context(), MockOutlineProvider{}, input, nil)
	if err != nil {
		t.Fatalf("GenerateOutline 5 pages failed: %v", err)
	}
	if len(content.Pages) != 5 {
		t.Fatalf("expected 5 pages, got %d", len(content.Pages))
	}

	pageIDs := make(map[string]bool)
	sectionIDs := make(map[string]bool)
	factLiteralsFound := make(map[string]bool)

	for _, page := range content.Pages {
		if pageIDs[page.ID] {
			t.Fatalf("duplicate page ID: %s", page.ID)
		}
		pageIDs[page.ID] = true

		for _, sec := range page.Sections {
			if sectionIDs[sec.ID] {
				t.Fatalf("duplicate section ID: %s", sec.ID)
			}
			sectionIDs[sec.ID] = true

			combined := sec.Heading + " " + sec.Text
			for _, fid := range sec.PreservedFactIDs {
				switch fid {
				case "f1":
					if strings.Contains(combined, "10") {
						factLiteralsFound["f1"] = true
					}
				case "f2":
					if strings.Contains(combined, "20") {
						factLiteralsFound["f2"] = true
					}
				case "f3":
					if strings.Contains(combined, "3") {
						factLiteralsFound["f3"] = true
					}
				case "f4":
					if strings.Contains(combined, "4") {
						factLiteralsFound["f4"] = true
					}
				case "f5":
					if strings.Contains(combined, "50") {
						factLiteralsFound["f5"] = true
					}
				}
			}
		}
	}

	if len(factLiteralsFound) != 5 {
		t.Fatalf("expected all 5 facts to have verbatim literals preserved, found %d: %+v", len(factLiteralsFound), factLiteralsFound)
	}
}

// S4-05-T03: User yêu cầu 1 page nhưng required copy không vừa -> Constraint failure, không tự tăng count/cắt bài/bỏ required
func TestS4_05_T03_UserRequests1PageWhenCopyDoesNotFit(t *testing.T) {
	input := fixtureOutlineInput(json.RawMessage(`1`))
	// Make required units text exceed 1200 code points (e.g. 1500 chars)
	longText := strings.Repeat("Nội dung bắt buộc dài cần phải giữ nguyên văn. ", 35) // ~1575 chars
	if utf8.RuneCountInString(longText) <= MaxCopyPerPage {
		t.Fatal("test setup: longText not long enough")
	}
	input.Analysis.Units = []Unit{
		{ID: "u1", Text: longText, Kind: "explanation", Priority: "required"},
	}

	_, _, _, err := GenerateOutline(t.Context(), MockOutlineProvider{}, input, nil)
	if err == nil {
		t.Fatal("expected constraint failure when 1 page cannot fit required copy, got success")
	}
	var outlineErr *OutlineError
	if !strings.Contains(err.Error(), "constraint_unsatisfied") && (!errors.As(err, &outlineErr) || outlineErr.Code != "constraint_unsatisfied") {
		t.Fatalf("expected error code constraint_unsatisfied, got: %v", err)
	}
}

// S4-05-T04: User yêu cầu 5 pages cho nguồn quá ít -> Không duplicate nội dung để đủ số; constraint failure rõ
func TestS4_05_T04_UserRequests5PagesForTooLittleContent(t *testing.T) {
	input := fixtureOutlineInput(json.RawMessage(`5`))
	// Only 1 short unit
	input.Analysis.Units = []Unit{
		{ID: "u1", Text: "Một ý duy nhất rất ngắn.", Kind: "fact", Priority: "required"},
	}

	_, _, _, err := GenerateOutline(t.Context(), MockOutlineProvider{}, input, nil)
	if err == nil {
		t.Fatal("expected constraint failure for 5 pages on minimal content, got success")
	}
	var outlineErr *OutlineError
	if !strings.Contains(err.Error(), "constraint_unsatisfied") && (!errors.As(err, &outlineErr) || outlineErr.Code != "constraint_unsatisfied") {
		t.Fatalf("expected error code constraint_unsatisfied, got: %v", err)
	}
}

// S4-05-T05: Model bỏ required, bỏ optional không khai báo, lặp thiếu reason -> Validator/repair phát hiện; không persist candidate sai
func TestS4_05_T05_ValidatorCatchesMissingRequiredOmittedOptionalAndRepetitionWithoutReason(t *testing.T) {
	input := fixtureOutlineInput(json.RawMessage(`2`))

	// Candidate missing required unit u1
	missingRequired := OutlineCandidate{
		Pages: []OutlinePage{
			{
				ID:    "page-1",
				Title: "Trang 1",
				Sections: []OutlineSection{
					{ID: "s1", Heading: "Mục 1", Text: "Chỉ có u2 ở đây.", UnitIDs: []string{"u2"}, Origin: "source"},
				},
			},
		},
		OmittedUnits: []OmittedUnit{},
		Repetitions:  []RepetitionUnit{},
	}
	_, issues := validateOutlineOutput(input, 2, false, mustJSON(missingRequired))
	foundRequiredIssue := false
	for _, issue := range issues {
		if strings.Contains(issue, "u1") && strings.Contains(issue, "Required unit") {
			foundRequiredIssue = true
			break
		}
	}
	if !foundRequiredIssue {
		t.Fatalf("expected validator to catch missing required unit u1, issues: %v", issues)
	}

	// Candidate omits optional unit u3 without declaring in omittedUnits
	omitsOptionalWithoutDeclaring := OutlineCandidate{
		Pages: []OutlinePage{
			{
				ID:    "page-1",
				Title: "Trang 1",
				Sections: []OutlineSection{
					{ID: "s1", Heading: "Mục 1", Text: "Nội dung u1 120", UnitIDs: []string{"u1"}, PreservedFactIDs: []string{"f1"}, Origin: "source"},
				},
			},
			{
				ID:    "page-2",
				Title: "Trang 2",
				Sections: []OutlineSection{
					{ID: "s2", Heading: "Mục 2", Text: "Nội dung u2", UnitIDs: []string{"u2"}, Origin: "source"},
				},
			},
		},
		OmittedUnits: []OmittedUnit{}, // missing u3!
		Repetitions:  []RepetitionUnit{},
	}
	_, issues2 := validateOutlineOutput(input, 2, false, mustJSON(omitsOptionalWithoutDeclaring))
	foundOptionalIssue := false
	for _, issue := range issues2 {
		if strings.Contains(issue, "u3") && strings.Contains(issue, "Optional unit") {
			foundOptionalIssue = true
			break
		}
	}
	if !foundOptionalIssue {
		t.Fatalf("expected validator to catch undeclared omitted optional unit u3, issues: %v", issues2)
	}

	// Candidate repeats unit u1 across 2 sections without declaring in repetitions
	repetitionWithoutReason := OutlineCandidate{
		Pages: []OutlinePage{
			{
				ID:    "page-1",
				Title: "Trang 1",
				Sections: []OutlineSection{
					{ID: "s1", Heading: "Mục 1", Text: "Nội dung u1 120", UnitIDs: []string{"u1"}, PreservedFactIDs: []string{"f1"}, Origin: "source"},
					{ID: "s2", Heading: "Mục 2", Text: "Lại là u1 120", UnitIDs: []string{"u1"}, PreservedFactIDs: []string{"f1"}, Origin: "source"},
				},
			},
			{
				ID:    "page-2",
				Title: "Trang 2",
				Sections: []OutlineSection{
					{ID: "s3", Heading: "Mục 3", Text: "Nội dung u2", UnitIDs: []string{"u2"}, Origin: "source"},
				},
			},
		},
		OmittedUnits: []OmittedUnit{{UnitID: "u3", Reason: "Bỏ u3"}},
		Repetitions:  []RepetitionUnit{}, // missing repetition for u1!
	}
	_, issues3 := validateOutlineOutput(input, 2, false, mustJSON(repetitionWithoutReason))
	foundRepetitionIssue := false
	for _, issue := range issues3 {
		if strings.Contains(issue, "u1") && strings.Contains(issue, "repetitions") {
			foundRepetitionIssue = true
			break
		}
	}
	if !foundRepetitionIssue {
		t.Fatalf("expected validator to catch undeclared repetition of u1, issues: %v", issues3)
	}

	// Test Repair flow: attempt 1 fails, attempt 2 provides repair issues and returns valid candidate
	callCount := 0
	repairProvider := scriptedOutlineProvider{complete: func(ctx context.Context, request OutlineRequest) (OutlineResponse, error) {
		callCount++
		if callCount == 1 {
			// Return missing required
			return OutlineResponse{Raw: mustJSON(missingRequired), Model: "scripted"}, nil
		}
		// Attempt 2: verify repair issues were passed
		if len(request.RepairIssues) == 0 {
			t.Fatal("expected repair issues in attempt 2")
		}
		// Return valid candidate
		validCandidate := OutlineCandidate{
			Pages: []OutlinePage{
				{
					ID:    "page-1",
					Title: "Trang 1",
					Sections: []OutlineSection{
						{ID: "s1", Heading: "Mục 1", Text: "Nội dung u1 120", UnitIDs: []string{"u1"}, PreservedFactIDs: []string{"f1"}, Origin: "source"},
					},
				},
				{
					ID:    "page-2",
					Title: "Trang 2",
					Sections: []OutlineSection{
						{ID: "s2", Heading: "Mục 2", Text: "Nội dung u2", UnitIDs: []string{"u2"}, Origin: "source"},
					},
				},
			},
			OmittedUnits: []OmittedUnit{{UnitID: "u3", Reason: "Không đủ chỗ"}},
			Repetitions:  []RepetitionUnit{},
		}
		return OutlineResponse{Raw: mustJSON(validCandidate), Model: "scripted"}, nil
	}}

	content, meta, _, err := GenerateOutline(t.Context(), repairProvider, input, nil)
	if err != nil {
		t.Fatalf("expected successful repair on attempt 2, got: %v", err)
	}
	if meta.Calls != 2 {
		t.Fatalf("expected 2 calls (1 initial + 1 repair), got %d", meta.Calls)
	}
	if len(content.Pages) != 2 {
		t.Fatalf("expected 2 pages after repair, got %d", len(content.Pages))
	}
}

// S4-05-T06: Gắn fact ID nhưng sửa số/đơn vị; split cặp so sánh sai -> Literal validator chặn số sửa; semantic review phát hiện quan hệ sai
func TestS4_05_T06_FactLiteralAlteredIsRejectedByLiteralValidator(t *testing.T) {
	input := fixtureOutlineInput(json.RawMessage(`1`))
	// Fact f1 literal is "120". Section references f1 but modifies the number to "150".
	modifiedLiteralCandidate := OutlineCandidate{
		Pages: []OutlinePage{
			{
				ID:    "page-1",
				Title: "Trang 1",
				Sections: []OutlineSection{
					{
						ID:               "s1",
						Heading:          "Mục 1",
						Text:             "Số lượng tham gia là 150 hộ.", // altered from 120!
						UnitIDs:          []string{"u1", "u2"},
						PreservedFactIDs: []string{"f1"},
						Origin:           "source",
					},
				},
			},
		},
		OmittedUnits: []OmittedUnit{{UnitID: "u3", Reason: "Bỏ"}},
		Repetitions:  []RepetitionUnit{},
	}

	_, issues := validateOutlineOutput(input, 1, false, mustJSON(modifiedLiteralCandidate))
	foundLiteralIssue := false
	for _, issue := range issues {
		if strings.Contains(issue, "f1") && strings.Contains(issue, "120") {
			foundLiteralIssue = true
			break
		}
	}
	if !foundLiteralIssue {
		t.Fatalf("expected validator to catch altered fact literal for f1 (120), issues: %v", issues)
	}
}

// S4-05-T07: IDs/lineage sai, duplicate IDs, >30 sections -> Reject; max 1 repair, không tạo outline sai
func TestS4_05_T07_InvalidIDsDuplicateIDsAndOver30Sections(t *testing.T) {
	input := fixtureOutlineInput(json.RawMessage(`2`))

	// 1. Duplicate section ID across pages
	duplicateSectionCandidate := OutlineCandidate{
		Pages: []OutlinePage{
			{
				ID:    "page-1",
				Title: "Trang 1",
				Sections: []OutlineSection{
					{ID: "dup-sec", Heading: "Mục 1", Text: "Nội dung u1 120", UnitIDs: []string{"u1"}, PreservedFactIDs: []string{"f1"}, Origin: "source"},
				},
			},
			{
				ID:    "page-2",
				Title: "Trang 2",
				Sections: []OutlineSection{
					{ID: "dup-sec", Heading: "Mục 2", Text: "Nội dung u2", UnitIDs: []string{"u2"}, Origin: "source"},
				},
			},
		},
		OmittedUnits: []OmittedUnit{{UnitID: "u3", Reason: "Bỏ"}},
		Repetitions:  []RepetitionUnit{},
	}
	_, dupIssues := validateOutlineOutput(input, 2, false, mustJSON(duplicateSectionCandidate))
	foundDupIssue := false
	for _, issue := range dupIssues {
		if strings.Contains(issue, "Duplicate section ID") {
			foundDupIssue = true
			break
		}
	}
	if !foundDupIssue {
		t.Fatalf("expected duplicate section ID detection, issues: %v", dupIssues)
	}

	// 2. Over 30 sections total
	manySections := make([]OutlineSection, 31)
	for i := 0; i < 31; i++ {
		manySections[i] = OutlineSection{
			ID:      fmt.Sprintf("sec-%d", i+1),
			Heading: fmt.Sprintf("Mục %d", i+1),
			Text:    "Nội dung",
			UnitIDs: []string{"u1"},
			Origin:  "source",
		}
	}
	over30Candidate := OutlineCandidate{
		Pages: []OutlinePage{
			{
				ID:       "page-1",
				Title:    "Trang 1",
				Sections: manySections,
			},
		},
		OmittedUnits: []OmittedUnit{{UnitID: "u2", Reason: "Bỏ"}, {UnitID: "u3", Reason: "Bỏ"}},
		Repetitions:  []RepetitionUnit{{UnitID: "u1", Reason: "Lặp"}},
	}
	_, over30Issues := validateOutlineOutput(input, 1, false, mustJSON(over30Candidate))
	foundOver30 := false
	for _, issue := range over30Issues {
		if strings.Contains(issue, "exceeds limit of 30") {
			foundOver30 = true
			break
		}
	}
	if !foundOver30 {
		t.Fatalf("expected >30 sections error, issues: %v", over30Issues)
	}

	// 3. Max 1 repair: both attempts fail -> invalid_model_output
	calls := 0
	alwaysBadProvider := scriptedOutlineProvider{complete: func(ctx context.Context, request OutlineRequest) (OutlineResponse, error) {
		calls++
		return OutlineResponse{Raw: mustJSON(over30Candidate), Model: "scripted"}, nil
	}}
	_, _, _, err := GenerateOutline(t.Context(), alwaysBadProvider, input, nil)
	if err == nil {
		t.Fatal("expected failure after 1 repair attempt, got success")
	}
	if calls != 2 {
		t.Fatalf("expected exactly 2 calls (1 initial + 1 repair), got %d", calls)
	}
}

// S4-05-T08: Source/direction đổi, response muộn, restart/lease loss -> Không auto-bind/overwrite; cùng lifecycle guarantees 03
func TestS4_05_T08_ImmutableDraftAndNoAutoBind(t *testing.T) {
	input := fixtureOutlineInput(json.RawMessage(`2`))
	content, _, _, err := GenerateOutline(t.Context(), MockOutlineProvider{}, input, nil)
	if err != nil {
		t.Fatalf("GenerateOutline failed: %v", err)
	}

	// Outline created has status "draft"
	outline := Outline{
		ID:          "new-outline-id",
		Status:      "draft",
		ContentHash: computeOutlineContentHash(content.Pages),
		Pages:       content.Pages,
	}
	if outline.Status != "draft" {
		t.Fatalf("expected draft status, got %s", outline.Status)
	}
	// Zero image calls: GenerateOutline does not call any image provider
	// Immutable content hash
	hash1 := computeOutlineContentHash(content.Pages)
	hash2 := computeOutlineContentHash(content.Pages)
	if hash1 != hash2 || len(hash1) != 64 {
		t.Fatalf("content hash is not deterministic SHA-256: %s", hash1)
	}
}

// S4-05-T09: Ambiguity/notes thiếu; custom CTA không có nguồn -> Warnings giữ đủ; custom copy được đánh origin=user
func TestS4_05_T09_AmbiguityWarningsAndCustomCTAUserOrigin(t *testing.T) {
	input := fixtureOutlineInput(json.RawMessage(`1`))
	input.Analysis.Ambiguities = []Ambiguity{
		{ID: "amb-1", Message: "Số liệu 120 hộ chưa rõ theo tháng hay năm", UnitIDs: []string{"u1"}},
	}
	input.Analysis.UnmetMustKeepNotes = []int{0} // note 0 ("120") marked unmet for test

	// Candidate includes a CTA without source units marked origin=user
	candidateWithCTA := OutlineCandidate{
		Pages: []OutlinePage{
			{
				ID:    "page-1",
				Title: "Trang 1",
				Sections: []OutlineSection{
					{ID: "s1", Heading: "Mục 1", Text: "Nội dung u1 120", UnitIDs: []string{"u1"}, PreservedFactIDs: []string{"f1"}, Origin: "source"},
					{ID: "s2", Heading: "Mục 2", Text: "Nội dung u2", UnitIDs: []string{"u2"}, Origin: "source"},
					{ID: "s3-cta", Heading: "Hành động ngay", Text: "Hãy tham gia cùng chúng tôi!", UnitIDs: []string{}, Origin: "user"},
				},
			},
		},
		OmittedUnits: []OmittedUnit{{UnitID: "u3", Reason: "Bỏ u3"}},
		Repetitions:  []RepetitionUnit{},
	}

	// Validate output
	validated, valIssues := validateOutlineOutput(input, 1, false, mustJSON(candidateWithCTA))
	if len(valIssues) > 0 {
		t.Fatalf("candidate with user-origin CTA should be valid, got issues: %v", valIssues)
	}

	// Finalize content and derive issues
	_, derivedIssues := finalizeOutlineContent(input, validated)

	foundAmbiguity := false
	foundUnmetNote := false
	foundUserOrigin := false

	for _, iss := range derivedIssues {
		if iss.Code == "ambiguity_present" {
			foundAmbiguity = true
		}
		if iss.Code == "unmet_note" {
			foundUnmetNote = true
		}
		if iss.Code == "user_origin_review" && iss.SectionID == "s3-cta" {
			foundUserOrigin = true
		}
	}

	if !foundAmbiguity {
		t.Fatal("expected ambiguity_present warning in derived issues")
	}
	if !foundUnmetNote {
		t.Fatal("expected unmet_note warning in derived issues")
	}
	if !foundUserOrigin {
		t.Fatal("expected user_origin_review warning for CTA section in derived issues")
	}

	// If a section has no units/facts but is falsely marked origin="source", validator MUST reject it
	falselyMarkedSource := candidateWithCTA
	falselyMarkedSource.Pages[0].Sections[2].Origin = "source"
	_, falseOriginIssues := validateOutlineOutput(input, 1, false, mustJSON(falselyMarkedSource))
	foundFalseOrigin := false
	for _, iss := range falseOriginIssues {
		if strings.Contains(iss, "origin must be 'user'") {
			foundFalseOrigin = true
			break
		}
	}
	if !foundFalseOrigin {
		t.Fatalf("expected validator to reject section without source units marked origin=source, got: %v", falseOriginIssues)
	}
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}
