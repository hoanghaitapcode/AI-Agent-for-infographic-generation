package planning

import (
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"testing"
	"unicode/utf8"
)

func TestSuggestDirectionsHandoffFixture(t *testing.T) {
	data, err := os.ReadFile("../../../contracts/fixtures/planning-directions.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Source       source       `json:"source"`
		Brief        brief        `json:"brief"`
		Analysis     Analysis     `json:"analysis"`
		DirectionSet directionSet `json:"directionSet"`
		Workspace    workspace    `json:"workspace"`
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	for _, unit := range fixture.Analysis.Units {
		for _, evidence := range unit.Evidence {
			if !validAnalysisEvidence([]rune(fixture.Source.Text), fixture.Source.ID, evidence) {
				t.Fatalf("fixture has invalid evidence for %s", unit.ID)
			}
		}
	}
	if result := SuggestDirections(fixture.Analysis, fixture.Brief.Goal); !reflect.DeepEqual(result, fixture.DirectionSet.DirectionSuggestions) {
		t.Fatalf("handoff fixture differs from the catalog: %+v", result)
	}
	if fixture.DirectionSet.AnalysisID != fixture.Analysis.ID || fixture.DirectionSet.BriefID != fixture.Brief.ID ||
		fixture.Workspace.DirectionSetID.String() != fixture.DirectionSet.ID ||
		fixture.Workspace.DirectionID == nil || *fixture.Workspace.DirectionID != "process" {
		t.Fatal("handoff fixture has inconsistent references")
	}
}

func directionUnit(id, kind, quote string, start int, literals ...string) Unit {
	evidence := Evidence{SourceID: "11111111-1111-4111-8111-111111111111", Start: start, End: start + utf8.RuneCountInString(quote), Quote: quote}
	unit := Unit{ID: id, Text: quote, Kind: kind, Priority: "required", Evidence: []Evidence{evidence}, Facts: []Fact{}}
	for index, literal := range literals {
		unit.Facts = append(unit.Facts, Fact{ID: id + "-" + string(rune('a'+index)), Literal: literal, Evidence: evidence})
	}
	return unit
}

func directionOption(result DirectionSuggestions, format string) *Direction {
	for _, option := range result.Options {
		if option.Format == format {
			return &option
		}
	}
	return nil
}

func directionOptionFormats(result DirectionSuggestions) []string {
	formats := make([]string, 0, len(result.Options))
	for _, option := range result.Options {
		formats = append(formats, option.Format)
	}
	return formats
}

func TestSuggestDirectionsGuideUsesSourceOrder(t *testing.T) {
	analysis := Analysis{AnalysisContent: AnalysisContent{Units: []Unit{
		directionUnit("store", "instruction", "Bước 2. Lưu trữ riêng.", 50),
		directionUnit("sort", "instruction", "Bước 1. Phân loại tại nhà.", 0),
		directionUnit("dropoff", "instruction", "Bước 3. Đưa đến điểm thu gom.", 100),
	}}}
	result := SuggestDirections(analysis, "guide")
	if !reflect.DeepEqual(directionOptionFormats(result), []string{"process", "list"}) {
		t.Fatalf("unexpected guide ranking: %+v", result)
	}
	process := directionOption(result, "process")
	if !reflect.DeepEqual(process.SupportingUnitIDs, []string{"sort", "store", "dropoff"}) {
		t.Fatalf("process did not use source order: %+v", process)
	}
	for _, option := range result.Options {
		if option.Style != "friendly" || option.Palette != "green" || utf8.RuneCountInString(option.Reason) > 300 || option.Reason == "" {
			t.Fatalf("invalid preset or rationale: %+v", option)
		}
	}
	analysis.Ambiguities = []Ambiguity{{ID: "uncertain-order", UnitIDs: []string{"store"}}}
	if got := directionOptionFormats(SuggestDirections(analysis, "guide")); !reflect.DeepEqual(got, []string{"list"}) {
		t.Fatalf("ambiguous instruction allowed process: %v", got)
	}
}

func TestSuggestDirectionsSingleListFallback(t *testing.T) {
	analysis := Analysis{AnalysisContent: AnalysisContent{Units: []Unit{directionUnit("idea", "explanation", "Phân loại rác giúp tái chế.", 0)}}}
	for _, goal := range []string{"summarize", "communicate", "guide"} {
		result := SuggestDirections(analysis, goal)
		if !reflect.DeepEqual(directionOptionFormats(result), []string{"list"}) || len(result.Unavailable) != 4 {
			t.Fatalf("invented additional formats: %+v", result)
		}
	}
}

func TestSuggestDirectionsValidatesCalendarDates(t *testing.T) {
	for _, test := range []struct {
		name, date string
		eligible   bool
	}{
		{"leap day", "29/02/2024", true},
		{"ISO date", "2024-03-01", true},
		{"invalid leap day", "29/02/2023", false},
		{"invalid day", "31/04/2024", false},
		{"invalid month", "2024-13-01", false},
		{"partial date", "tháng 3/2024", false},
		{"relative date", "ngày mai", false},
		{"embedded identifier", "EVENT2024-03-01", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			analysis := Analysis{AnalysisContent: AnalysisContent{Units: []Unit{
				directionUnit("first", "event", "Bắt đầu ngày 28/02/2024.", 0),
				directionUnit("second", "event", "Kết thúc "+test.date+".", 100),
			}}}
			result := SuggestDirections(analysis, "summarize")
			if got := directionOption(result, "timeline") != nil; got != test.eligible {
				t.Fatalf("timeline eligibility %v, expected %v: %+v", got, test.eligible, result)
			}
			if test.eligible {
				analysis.Ambiguities = []Ambiguity{{ID: "date-warning", UnitIDs: []string{"second"}}}
				if directionOption(SuggestDirections(analysis, "summarize"), "timeline") != nil {
					t.Fatal("timeline retained an ambiguous supporting event")
				}
			}
		})
	}
}

func TestSuggestDirectionsNumericFactsNeedGroundedQuantityContext(t *testing.T) {
	for _, test := range []struct {
		name     string
		units    []Unit
		eligible bool
	}{
		{"quantity and percentage", []Unit{directionUnit("households", "fact", "Có 120 hộ tham gia.", 0, "120"), directionUnit("rate", "fact", "Tỷ lệ là 25%.", 100, "25%")}, true},
		{"steps", []Unit{directionUnit("first", "instruction", "Bước 1. Phân loại.", 0, "1"), directionUnit("second", "instruction", "Bước 2. Thu gom.", 100, "2")}, false},
		{"dates only", []Unit{directionUnit("first", "event", "Năm 2025 bắt đầu chương trình.", 0, "2025"), directionUnit("second", "event", "Bắt đầu ngày 29/02/2024.", 100, "29", "2024")}, false},
		{"named identifiers", []Unit{directionUnit("name", "fact", "COVID-19 ảnh hưởng đến chuyến bay A320.", 0, "COVID-19", "320")}, false},
		{"same grounded occurrence", []Unit{directionUnit("whole", "fact", "Có 120 hộ tham gia.", 0, "120"), directionUnit("excerpt", "fact", "120 hộ", 3, "120 hộ")}, false},
		{"separate grounded occurrences", []Unit{directionUnit("north", "fact", "Miền Bắc có 120 hộ.", 0, "120"), directionUnit("south", "fact", "Miền Nam có 120 hộ.", 100, "120")}, true},
		{"decimal and duration", []Unit{directionUnit("mass", "fact", "Thu gom 1.200,5 kg.", 0, "1.200,5"), directionUnit("duration", "fact", "Chương trình kéo dài 10 năm.", 100, "10")}, true},
		{"ungrounded literal", []Unit{directionUnit("mass", "fact", "Thu gom 120 kg.", 0, "999"), directionUnit("duration", "fact", "Kéo dài 10 năm.", 100, "10")}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			analysis := Analysis{AnalysisContent: AnalysisContent{Units: test.units}}
			result := SuggestDirections(analysis, "summarize")
			if got := directionOption(result, "statistics") != nil; got != test.eligible {
				t.Fatalf("statistics eligibility %v, expected %v: %+v", got, test.eligible, result)
			}
			if test.eligible {
				analysis.Ambiguities = []Ambiguity{{ID: "numeric-warning", UnitIDs: []string{test.units[0].ID}}}
				if directionOption(SuggestDirections(analysis, "summarize"), "statistics") != nil {
					t.Fatal("statistics retained ambiguous supporting data")
				}
			}
		})
	}
}

func TestSuggestDirectionsRankingIsDeterministic(t *testing.T) {
	analysis := Analysis{AnalysisContent: AnalysisContent{Units: []Unit{
		directionUnit("start", "event", "Bắt đầu 2024-02-29.", 0),
		directionUnit("end", "event", "Kết thúc 2024-03-01.", 100),
		directionUnit("compare", "comparison", "Nhóm A có 120 hộ, nhóm B có 200 hộ.", 200, "120", "200"),
		directionUnit("first", "instruction", "Bước 1. Phân loại.", 300),
		directionUnit("second", "instruction", "Bước 2. Thu gom.", 400),
	}}}
	before, _ := json.Marshal(analysis)
	for _, test := range []struct {
		goal, style string
		formats     []string
	}{
		{"summarize", "minimal", []string{"timeline", "comparison", "list"}},
		{"communicate", "editorial", []string{"timeline", "comparison", "list"}},
		{"guide", "friendly", []string{"process", "list", "timeline"}},
	} {
		first := SuggestDirections(analysis, test.goal)
		if !reflect.DeepEqual(directionOptionFormats(first), test.formats) || len(first.Unavailable) != 0 {
			t.Fatalf("eligible formats were confused with unavailable formats: %+v", first)
		}
		for range 10 {
			if result := SuggestDirections(analysis, test.goal); !reflect.DeepEqual(first, result) {
				t.Fatal("same snapshot and catalog produced different content")
			}
		}
		for _, option := range first.Options {
			if option.Style != test.style || option.ID != option.Format || len(option.SupportingUnitIDs) == 0 {
				t.Fatalf("invalid direction content: %+v", option)
			}
			for _, id := range option.SupportingUnitIDs {
				if !slices.Contains([]string{"start", "end", "compare", "first", "second"}, id) {
					t.Fatalf("invented supporting ID: %s", id)
				}
			}
		}
	}
	after, _ := json.Marshal(analysis)
	if string(before) != string(after) {
		t.Fatal("suggestions mutated the immutable analysis")
	}
}
