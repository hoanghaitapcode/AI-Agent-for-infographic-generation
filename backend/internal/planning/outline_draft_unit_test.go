package planning

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestOutlineJobRejectsInconsistentDesignMode(t *testing.T) {
	router := chi.NewRouter()
	NewService(nil, true, MockAnalysisProvider{}).Routes(router)
	sc := scope{newID(), newID(), newID()}
	for name, fields := range map[string]map[string]any{
		"missing legacy direction":        {},
		"partial legacy direction":        {"directionSetId": newID()},
		"malformed legacy direction":      {"directionSetId": newID(), "directionId": " "},
		"unknown mode":                    {"mode": "other"},
		"empty mode":                      {"mode": "", "directionSetId": newID(), "directionId": "process"},
		"partial content-first direction": {"mode": "content-first", "directionId": "process"},
		"mixed modes":                     {"mode": "content-first", "directionSetId": newID(), "directionId": "process"},
		"explicit nulls":                  {"mode": "content-first", "directionSetId": nil, "directionId": nil},
	} {
		t.Run(name, func(t *testing.T) {
			fields["analysisId"], fields["briefId"] = newID(), newID()
			fields["baseWorkspaceVersion"], fields["idempotencyKey"] = 2, newID()
			resp := planningTestRequest(t, t.Context(), router, sc, http.MethodPost, "/outline-jobs", fields)
			assertPlanningError(t, resp, http.StatusBadRequest, "invalid_request")
		})
	}
}

func sampleAnalysisForDraft() Analysis {
	return Analysis{
		Units: []Unit{
			{
				ID:       "req-1",
				Text:     "Phân loại rác tại nguồn",
				Priority: "required",
				Facts: []Fact{
					{ID: "fact-1", Literal: "120 hộ"},
				},
			},
			{
				ID:       "req-2",
				Text:     "Mở điểm thu gom",
				Priority: "required",
			},
			{
				ID:       "opt-1",
				Text:     "Phát túi đựng rác",
				Priority: "optional",
			},
		},
		Ambiguities: []Ambiguity{
			{ID: "amb-1", Message: "Chưa rõ thời gian thu gom", UnitIDs: []string{"req-2"}},
		},
		UnmetMustKeepNotes: []int{0},
	}
}

func TestUnit_ValidateOutlineDraftStructure_Limits(t *testing.T) {
	analysis := sampleAnalysisForDraft()

	// 1. Page count 0
	err := validateOutlineDraftStructure(analysis, OutlineContent{Pages: []OutlinePage{}})
	var reqErr *requestError
	if err == nil || !errors.As(err, &reqErr) || reqErr.Code != "invalid_request" || !strings.Contains(reqErr.Message, "Page count must be 1 to 5") {
		t.Fatalf("expected page count error, got: %v", err)
	}

	// 2. Page count > 5
	pages6 := make([]OutlinePage, 6)
	for i := range pages6 {
		pages6[i] = OutlinePage{
			ID:    "p" + string(rune('1'+i)),
			Title: "Title",
			Sections: []OutlineSection{
				{ID: "s" + string(rune('1'+i)), Heading: "H", Text: "T"},
			},
		}
	}
	err = validateOutlineDraftStructure(analysis, OutlineContent{Pages: pages6})
	if err == nil || !errors.As(err, &reqErr) || reqErr.Code != "invalid_request" || !strings.Contains(reqErr.Message, "Page count must be 1 to 5") {
		t.Fatalf("expected page count error for 6 pages, got: %v", err)
	}

	// 3. Duplicate page ID
	dupPages := []OutlinePage{
		{ID: "page-1", Title: "T1", Sections: []OutlineSection{{ID: "s1", Heading: "H", Text: "T"}}},
		{ID: "page-1", Title: "T2", Sections: []OutlineSection{{ID: "s2", Heading: "H", Text: "T"}}},
	}
	err = validateOutlineDraftStructure(analysis, OutlineContent{Pages: dupPages})
	if err == nil || !errors.As(err, &reqErr) || reqErr.Code != "invalid_request" || !strings.Contains(reqErr.Message, "Duplicate page ID") {
		t.Fatalf("expected duplicate page ID error, got: %v", err)
	}

	// 4. Duplicate section ID across pages
	dupSecPages := []OutlinePage{
		{ID: "page-1", Title: "T1", Sections: []OutlineSection{{ID: "s1", Heading: "H", Text: "T"}}},
		{ID: "page-2", Title: "T2", Sections: []OutlineSection{{ID: "s1", Heading: "H", Text: "T"}}},
	}
	err = validateOutlineDraftStructure(analysis, OutlineContent{Pages: dupSecPages})
	if err == nil || !errors.As(err, &reqErr) || reqErr.Code != "invalid_request" || !strings.Contains(reqErr.Message, "Duplicate section ID") {
		t.Fatalf("expected duplicate section ID error, got: %v", err)
	}

	// 5. Total sections > 30
	pageWith31Secs := OutlinePage{ID: "page-1", Title: "T1"}
	for i := 0; i < 31; i++ {
		pageWith31Secs.Sections = append(pageWith31Secs.Sections, OutlineSection{
			ID: "s" + strings.Repeat("a", i+1), Heading: "H", Text: "T",
		})
	}
	err = validateOutlineDraftStructure(analysis, OutlineContent{Pages: []OutlinePage{pageWith31Secs}})
	if err == nil || !errors.As(err, &reqErr) || reqErr.Code != "invalid_request" || !strings.Contains(reqErr.Message, "Total sections (31) exceeds limit of 30") {
		t.Fatalf("expected total sections limit error, got: %v", err)
	}

	// 6. Page copy > 1200
	heavyPage := OutlinePage{
		ID:    "page-1",
		Title: "Tiêu đề",
		Sections: []OutlineSection{
			{ID: "s1", Heading: strings.Repeat("A", 290), Text: strings.Repeat("B", 950)},
		},
	}
	err = validateOutlineDraftStructure(analysis, OutlineContent{Pages: []OutlinePage{heavyPage}})
	if err == nil || !errors.As(err, &reqErr) || reqErr.Code != "copy_limit_exceeded" {
		t.Fatalf("expected copy_limit_exceeded, got: %v", err)
	}

	// 7. Unknown unit ID reference
	badUnitPage := OutlinePage{
		ID:    "page-1",
		Title: "T1",
		Sections: []OutlineSection{
			{ID: "s1", Heading: "H", Text: "T", UnitIDs: []string{"unknown-unit"}},
		},
	}
	err = validateOutlineDraftStructure(analysis, OutlineContent{Pages: []OutlinePage{badUnitPage}})
	if err == nil || !errors.As(err, &reqErr) || reqErr.Code != "invalid_references" {
		t.Fatalf("expected invalid_references error for unknown unit, got: %v", err)
	}

	// 8. Fake evidence: claims fact ID without containing literal
	fakeEvidencePage := OutlinePage{
		ID:    "page-1",
		Title: "T1",
		Sections: []OutlineSection{
			{ID: "s1", Heading: "H", Text: "Text without number", UnitIDs: []string{"req-1"}, PreservedFactIDs: []string{"fact-1"}},
		},
	}
	err = validateOutlineDraftStructure(analysis, OutlineContent{Pages: []OutlinePage{fakeEvidencePage}})
	if err == nil || !errors.As(err, &reqErr) || reqErr.Code != "fake_evidence" {
		t.Fatalf("expected fake_evidence error, got: %v", err)
	}

	// 9. Valid page with fact literal verbatim
	validPage := OutlinePage{
		ID:    "page-1",
		Title: "T1",
		Sections: []OutlineSection{
			{ID: "s1", Heading: "H", Text: "Có 120 hộ tham gia", UnitIDs: []string{"req-1"}, PreservedFactIDs: []string{"fact-1"}},
		},
	}
	err = validateOutlineDraftStructure(analysis, OutlineContent{Pages: []OutlinePage{validPage}})
	if err != nil {
		t.Fatalf("expected valid page to succeed, got: %v", err)
	}
}

func TestUnit_DeriveDraftIssues(t *testing.T) {
	analysis := sampleAnalysisForDraft()

	// Content covers req-1 but misses req-2, omits opt-1, has user origin section, has repetition
	content := OutlineContent{
		Pages: []OutlinePage{
			{
				ID:    "page-1",
				Title: "Dàn ý",
				Sections: []OutlineSection{
					{
						ID:               "s1",
						Heading:          "Mục 1",
						Text:             "Có 120 hộ tham gia",
						UnitIDs:          []string{"req-1"},
						PreservedFactIDs: []string{"fact-1"},
						Origin:           "source",
					},
					{
						ID:      "s2",
						Heading: "Mục 2 tự thêm",
						Text:    "Nội dung do người dùng tự soạn",
						Origin:  "user",
					},
					{
						ID:      "s3",
						Heading: "Mục 3 nhắc lại",
						Text:    "Nhắc lại 120 hộ",
						UnitIDs: []string{"req-1"},
						Origin:  "source",
					},
				},
			},
		},
		OmittedUnits: []OmittedUnit{
			{UnitID: "opt-1", Reason: "Không đủ chỗ trên 1 trang"},
		},
	}

	issues := deriveDraftIssues(analysis, content)

	issueCodes := make(map[string]bool)
	for _, iss := range issues {
		issueCodes[iss.Code] = true
	}

	if !issueCodes["required_unit_missing"] {
		t.Errorf("expected required_unit_missing issue for req-2")
	}
	if !issueCodes["optional_unit_omitted"] {
		t.Errorf("expected optional_unit_omitted issue for opt-1")
	}
	if !issueCodes["user_origin_review"] {
		t.Errorf("expected user_origin_review issue for s2")
	}
	if !issueCodes["repetition_undeclared"] {
		t.Errorf("expected repetition_undeclared issue for req-1")
	}
	if !issueCodes["ambiguity_present"] {
		t.Errorf("expected ambiguity_present issue")
	}
	if !issueCodes["unmet_note"] {
		t.Errorf("expected unmet_note issue")
	}
}
