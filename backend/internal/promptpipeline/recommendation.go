package promptpipeline

import (
	"strings"
	"unicode"

	"infocraft.local/api/internal/layouts"
)

func validRecommendations(recs []Recommendation) bool {
	if len(recs) != 3 {
		return false
	}
	seen := make(map[layouts.Selection]bool)
	for _, r := range recs {
		choice := layouts.Selection{LayoutID: r.LayoutID, VariantID: r.VariantID, StyleID: r.StyleID}
		if choice.LayoutID == "" || choice.StyleID == "" || !choice.Valid() || seen[choice] || !cleanText(r.Reason, 400) {
			return false
		}
		seen[choice] = true
	}
	return true
}

// ValidateDesign is also the read barrier for cached designs: stale catalog
// IDs, changed input policy and content defects are never silently accepted.
func ValidateDesign(in Input, d Design) error {
	if err := ValidateInput(in); err != nil {
		return err
	}
	if !validRecommendations(d.Recommendations) {
		return ErrInvalidDesign
	}
	return validateContent(in, d)
}

// The local fallback can recommend a visual treatment. It must never be
// mistaken for a successful content analysis and cannot authorize generation.
func FallbackRecommendations(in Input) []Recommendation {
	if ValidateInput(in) != nil {
		return nil
	}
	return recommend(in.Locale, in.Prompt)
}

func recommend(locale, kind string) []Recommendation {
	words := strings.FieldsFunc(strings.ToLower(kind), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsMark(r) })
	termsInInput := " " + strings.Join(words, " ") + " "
	has := func(terms ...string) bool {
		for _, term := range terms {
			if strings.Contains(termsInInput, " "+term+" ") {
				return true
			}
		}
		return false
	}
	var recs []Recommendation
	add := func(layout, variant, style, vi, en string) {
		reason := en
		if locale == "vi" {
			reason = vi
		}
		recs = append(recs, Recommendation{LayoutID: layout, VariantID: variant, StyleID: style, Reason: reason})
	}
	switch {
	case has("cycle", "circular", "vòng đời", "tuần hoàn", "chu kỳ"):
		add("circular-flow", "", "hand-drawn-edu", "Mũi tên khép kín cho thấy quá trình lặp lại.", "A closed sequence of arrows makes the repeating process clear.")
		add("circular-flow", "", "craft-handmade", "Nét vẽ tay giúp phân biệt từng giai đoạn của chu kỳ.", "Handmade illustrations distinguish stages around the cycle.")
	case has("comparison", "contrast", "matrix", "compare", "so sánh", "vs"):
		add("binary-comparison", "a-vs-b", "corporate-memphis", "Hai cột cạnh nhau giúp đối chiếu từng điểm.", "Two aligned columns make differences easy to spot.")
		add("comparison-matrix", "", "technical-schematic", "Lưới so sánh giữ các tiêu chí thẳng hàng.", "A technical grid aligns the same criteria across alternatives.")
	case has("story", "narrative", "scenes", "câu chuyện", "truyện"):
		add("comic-strip", "", "hand-drawn-edu", "Mỗi khung minh họa một cảnh theo thứ tự kể.", "Sequential panels keep the story in reading order.")
		add("comic-strip", "", "storybook-watercolor", "Màu nước làm các cảnh liền mạch như trang truyện.", "Watercolor panels give successive scenes a storybook feel.")
	case has("statistics", "metrics", "revenue", "report", "thống kê", "số liệu", "doanh thu") || strings.Contains(kind, "%"):
		add("dashboard", "", "corporate-memphis", "Các chỉ số nổi bật giúp đọc nhanh số liệu.", "A dashboard highlights metrics for quick comparison.")
		add("dashboard", "", "technical-schematic", "Lưới kỹ thuật căn thẳng số liệu và đơn vị.", "A precise grid aligns values with their units.")
	case has("timeline", "history", "chronology", "lịch sử", "lộ trình", "mốc thời gian"):
		add("linear-progression", "timeline", "aged-academia", "Trục thời gian giúp đọc đúng thứ tự các sự kiện.", "A timeline clearly orders dated events.")
		add("winding-roadmap", "", "subway-map", "Các điểm dừng đánh dấu từng cột mốc.", "Route stops mark each milestone along the journey.")
	case has("process", "sequence", "steps", "tutorial", "quy trình", "hướng dẫn", "các bước"):
		add("linear-progression", "process", "ikea-manual", "Nét đơn giản tách rõ thao tác ở từng bước.", "Simple line drawings clarify each action in order.")
		add("linear-progression", "process", "hand-drawn-edu", "Các bước đánh số giúp người mới dễ làm theo.", "Numbered illustrations help beginners follow each step.")
	case has("hierarchy", "taxonomy", "phân cấp", "phân loại"):
		add("hierarchical-layers", "pyramid", "corporate-memphis", "Các tầng màu biểu thị thứ bậc.", "Colored tiers distinguish levels of importance.")
		add("tree-branching", "", "technical-schematic", "Các nhánh làm rõ quan hệ giữa nhóm và nhóm con.", "Branches make parent and subgroup relationships explicit.")
	default:
		add("hub-spoke", "", "chalkboard", "Ý chính ở giữa, các ý liên quan đặt xung quanh.", "A central idea anchors related topics around it.")
		add("bento-grid", "", "corporate-memphis", "Các mảng màu giúp phân biệt từng nhóm ý.", "Color blocks distinguish independent groups of ideas.")
	}
	add("bento-grid", "", "craft-handmade", "Các thẻ minh họa gom từng nhóm nội dung để đọc lướt.", "Illustrated cards group individual points for easy scanning.")
	if !validRecommendations(recs) {
		return nil
	}
	return recs
}
