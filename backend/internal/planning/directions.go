package planning

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"infocraft.local/api/internal/layouts"
)

const DirectionCatalogVersion = "s4-r2"

type Direction struct {
	LayoutID          string   `json:"layoutId,omitempty"`
	ID                string   `json:"id"`
	Format            string   `json:"format"`
	Style             string   `json:"style"`
	Palette           string   `json:"palette"`
	Reason            string   `json:"reason"`
	SupportingUnitIDs []string `json:"supportingUnitIds"`
}

type UnavailableDirection struct {
	Format string `json:"format"`
	Reason string `json:"reason"`
}

type DirectionSuggestions struct {
	CatalogVersion string                 `json:"catalogVersion"`
	Options        []Direction            `json:"options"`
	Unavailable    []UnavailableDirection `json:"unavailable"`
}

type directionSet struct {
	snapshotIdentity
	AnalysisID string `json:"analysisId"`
	BriefID    string `json:"briefId"`
	DirectionSuggestions
}

var directionFormats = []string{"list", "process", "timeline", "comparison", "statistics"}

// SuggestDirections applies the versioned catalog to validated analysis data.
// Its content depends only on the supplied snapshot and goal.
func SuggestDirections(analysis Analysis, goal string) DirectionSuggestions {
	result := DirectionSuggestions{
		CatalogVersion: DirectionCatalogVersion,
		Options:        []Direction{}, Unavailable: []UnavailableDirection{},
	}
	if len(analysis.Units) == 0 {
		return result
	}
	all := make([]string, 0, len(analysis.Units))
	instructions, events, comparisons := []string{}, []string{}, []string{}
	statistics := []string{}
	numericFacts := make(map[string]bool)
	for _, unit := range analysis.Units {
		all = append(all, unit.ID)
		if len(unit.Evidence) > 0 {
			switch unit.Kind {
			case "instruction":
				instructions = append(instructions, unit.ID)
			case "event":
				if hasEventDate(unit) {
					events = append(events, unit.ID)
				}
			case "comparison":
				comparisons = append(comparisons, unit.ID)
			}
		}
		for _, fact := range unit.Facts {
			if key := numericFactKey(fact); key != "" && !numericFacts[key] {
				numericFacts[key] = true
				if !slices.Contains(statistics, unit.ID) {
					statistics = append(statistics, unit.ID)
				}
			}
		}
	}
	orderInstructions(instructions, analysis.Units)
	support := map[string][]string{
		"list": all, "process": instructions, "timeline": events, "comparison": comparisons, "statistics": statistics,
	}
	eligible := map[string]bool{
		"list": true, "process": len(instructions) >= 2, "timeline": len(events) >= 2,
		"comparison": len(comparisons) > 0, "statistics": len(numericFacts) >= 2,
	}
	missingReasons := map[string]string{
		"process":    "Cần ít nhất hai ý hướng dẫn có thứ tự trong nguồn.",
		"timeline":   "Cần ít nhất hai sự kiện có ngày đầy đủ và hợp lệ.",
		"comparison": "Bài chưa có ý đối chiếu kèm dẫn chứng.",
		"statistics": "Cần ít nhất hai dữ kiện số có ngữ cảnh số lượng, tỷ lệ hoặc phép đo.",
	}
	for _, format := range directionFormats[1:] {
		if hasDirectionAmbiguity(analysis.Ambiguities, support[format]) {
			eligible[format] = false
			missingReasons[format] = "Các ý làm căn cứ còn điểm chưa rõ. Hãy xem cảnh báo trong bản phân tích."
		}
		if !eligible[format] {
			result.Unavailable = append(result.Unavailable, UnavailableDirection{Format: format, Reason: missingReasons[format]})
		}
	}
	ranking := []string{"timeline", "comparison", "statistics", "process", "list"}
	style := "minimal"
	switch goal {
	case "guide":
		// The secondary guide order follows the catalog enum after process/list.
		ranking = []string{"process", "list", "timeline", "comparison", "statistics"}
		style = "friendly"
	case "communicate":
		style = "editorial"
	}
	selected := map[string]bool{"list": true}
	for _, format := range ranking {
		if format != "list" && eligible[format] && len(selected) < 3 {
			selected[format] = true
		}
	}
	reasons := map[string]string{
		"list":       fmt.Sprintf("Có thể gom %d ý chính thành danh sách để người đọc dễ tra cứu.", len(all)),
		"process":    fmt.Sprintf("Có %d ý hướng dẫn. Thứ tự đề xuất theo vị trí dẫn chứng trong nguồn để người dùng duyệt.", len(instructions)),
		"timeline":   fmt.Sprintf("Có %d sự kiện với ngày đầy đủ và hợp lệ để trình bày theo mốc thời gian.", len(events)),
		"comparison": fmt.Sprintf("Có %d ý đối chiếu kèm dẫn chứng. Giữ các đối tượng và tiêu chí đã có trong bài.", len(comparisons)),
		"statistics": fmt.Sprintf("Có %d dữ kiện số kèm ngữ cảnh để làm điểm nhấn. Giữ nguyên chủ thể và đơn vị trong nguồn.", len(numericFacts)),
	}
	for _, format := range ranking {
		if selected[format] {
			result.Options = append(result.Options, Direction{
				LayoutID: layouts.ForFormat(format).ID,
				ID:       format, Format: format, Style: style, Palette: "green",
				Reason: reasons[format], SupportingUnitIDs: support[format],
			})
		}
	}
	return result
}

func hasDirectionAmbiguity(ambiguities []Ambiguity, supporting []string) bool {
	for _, ambiguity := range ambiguities {
		for _, id := range ambiguity.UnitIDs {
			if slices.Contains(supporting, id) {
				return true
			}
		}
	}
	return false
}

func orderInstructions(ids []string, units []Unit) {
	positions := make(map[string]int, len(ids))
	for _, unit := range units {
		if unit.Kind != "instruction" || len(unit.Evidence) == 0 {
			continue
		}
		position := unit.Evidence[0].Start
		for _, evidence := range unit.Evidence[1:] {
			position = min(position, evidence.Start)
		}
		positions[unit.ID] = position
	}
	sort.Slice(ids, func(i, j int) bool {
		if positions[ids[i]] == positions[ids[j]] {
			return ids[i] < ids[j]
		}
		return positions[ids[i]] < positions[ids[j]]
	})
}

var fullDirectionDate = regexp.MustCompile(`\b(?:[0-9]{2}/[0-9]{2}/[0-9]{4}|[0-9]{4}-[0-9]{2}-[0-9]{2})\b`)

func hasEventDate(unit Unit) bool {
	for _, evidence := range unit.Evidence {
		for _, literal := range fullDirectionDate.FindAllString(evidence.Quote, -1) {
			layout := "02/01/2006"
			if strings.Contains(literal, "-") {
				layout = "2006-01-02"
			}
			if date, err := time.Parse(layout, literal); err == nil && date.Year() > 0 {
				return true
			}
		}
	}
	return false
}

var (
	directionNumber     = regexp.MustCompile(`[+-]?[0-9]+(?:[.,][0-9]+)*`)
	ordinalOrDatePrefix = regexp.MustCompile(`(?i)(?:bước|step|mục|phần|chương|thứ|ngày|tháng|năm)\s*$`)
	quantityPrefix      = regexp.MustCompile(`(?i)(?:tổng số|số lượng|tỷ lệ|giá trị|sản lượng|doanh thu|khối lượng|diện tích|nhiệt độ)\s*$`)
	quantitySuffix      = regexp.MustCompile(`(?i)^\s*(?:%|‰|°c|kg|mg|g|tấn|km|cm|mm|m²|m2|m³|m3|m|ha|lít|ml|l|kwh|kcal|giờ|phút|giây|ngày|tháng|năm|hộ|người|triệu|tỷ|đồng|usd|vnd|lần|điểm|ca|sản phẩm|trẻ|học sinh|sinh viên|bệnh nhân|đơn vị|doanh nghiệp|cây|mẫu|gb|mb|bài|ảnh)(?:$|[^\p{L}\p{N}_])`)
)

// A fact contributes once, using its grounded numeric occurrence. The source
// position also deduplicates overlapping excerpts that quote the same number.
func numericFactKey(fact Fact) string {
	literalStart := strings.Index(fact.Evidence.Quote, fact.Literal)
	if fact.Literal == "" || literalStart < 0 {
		return ""
	}
	for _, number := range directionNumber.FindAllStringIndex(fact.Literal, -1) {
		start, end := literalStart+number[0], literalStart+number[1]
		quote := fact.Evidence.Quote
		if start > 0 {
			previous, _ := utf8.DecodeLastRuneInString(quote[:start])
			if unicode.IsLetter(previous) || unicode.IsDigit(previous) || previous == '_' {
				continue
			}
		}
		insideDate := false
		for _, date := range fullDirectionDate.FindAllStringIndex(quote, -1) {
			if start >= date[0] && start < date[1] {
				insideDate = true
				break
			}
		}
		if insideDate || ordinalOrDatePrefix.MatchString(quote[:start]) {
			continue
		}
		if quantitySuffix.MatchString(quote[end:]) || quantityPrefix.MatchString(quote[:start]) {
			position := fact.Evidence.Start + utf8.RuneCountInString(quote[:start])
			return fmt.Sprintf("%s/%d/%d", fact.Evidence.SourceID, position, utf8.RuneCountInString(quote[start:end]))
		}
	}
	return ""
}
