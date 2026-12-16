package layouts

import "strings"

// Style identifiers are immutable recipes. Publish changed recipes under new IDs.
type Style struct {
	ID          string `json:"id"`
	VI          string `json:"vi"`
	EN          string `json:"en"`
	Group       int    `json:"group"`
	Recommended string `json:"recommendedLayout"`
	guidance    string
}

var styles = []Style{
	{"craft-handmade", "Cắt giấy", "craft handmade", 1, "circular-flow", "Từng lớp giấy, tông xanh ngọc"},
	{"technical-schematic", "Bản vẽ kỹ thuật", "technical schematic", 4, "dense-modules", "Lưới xanh, đường nét chính xác"},
	{"storybook-watercolor", "Màu nước", "storybook watercolor", 1, "circular-flow", "Chuyển màu nhẹ, nền giấy"},
	{"chalkboard", "Bảng phấn", "chalkboard", 2, "linear-progression", "Nét phấn sáng trên nền tối"},
	{"bold-graphic", "Pop art", "bold graphic", 5, "bento-grid", "Viền đậm, chấm màu tương phản"},
	{"claymation", "Đất sét 3D", "claymation", 3, "circular-flow", "Khối bo tròn, đổ bóng mềm"},
	{"hand-drawn-edu", "Vẽ tay giáo dục", "hand drawn edu", 2, "linear-progression", "Nét bút trên giấy kẻ ô"},
	{"aged-academia", "Học thuật cổ", "aged academia", 2, "timeline", "Mực nâu trên giấy cũ"},
	{"origami", "Gấp giấy", "origami", 1, "linear-progression", "Mảng hình học, cạnh gấp rõ"},
	{"morandi-journal", "Nhật ký Morandi", "morandi journal", 1, "bento-grid", "Sắc trầm, độ bão hòa thấp"},
	{"kawaii", "Dễ thương", "kawaii", 3, "circular-flow", "Pastel, nhân vật vui nhộn"},
	{"lego-brick", "Khối lắp ghép", "lego brick", 3, "bento-grid", "Khối màu cơ bản, nút tròn"},
	{"ui-wireframe", "Khung giao diện", "ui wireframe", 4, "dense-modules", "Sắc xám, đường khung mảnh"},
	{"pop-laboratory", "Phòng thí nghiệm", "pop laboratory", 4, "dense-modules", "Vạch đo và điểm nhấn cam"},
	{"subway-map", "Bản đồ tuyến", "subway map", 4, "linear-progression", "Tuyến nhiều màu, trạm tròn"},
	{"ikea-manual", "Sổ hướng dẫn", "ikea manual", 4, "linear-progression", "Hình nét đơn sắc, ít chi tiết"},
	{"knolling", "Sắp đặt vật thể", "knolling", 4, "bento-grid", "Vật thể tách rời, bóng nhẹ"},
	{"corporate-memphis", "Doanh nghiệp", "corporate memphis", 5, "bento-grid", "Mảng phẳng, sắc xanh hiện đại"},
	{"cyberpunk-neon", "Neon", "cyberpunk neon", 5, "dense-modules", "Nền đêm, viền phát sáng"},
	{"pixel-art", "Điểm ảnh", "pixel art", 5, "bento-grid", "Cạnh bậc thang, sắc độ rõ"},
	{"retro-pop-grid", "Retro hình học", "retro pop grid", 5, "bento-grid", "Lưới in, vàng nghệ và cam"},
	{"retro-popup-pop", "Retro cắt dán", "retro popup pop", 5, "bento-grid", "Viền cửa sổ, màu kẹo ngọt"},
}

func Styles() []Style { return append([]Style(nil), styles...) }
func ValidStyle(id string) bool {
	if id == "" {
		return true
	}
	for _, s := range styles {
		if s.ID == id {
			return true
		}
	}
	return false
}

// Use the compact catalog instruction so a full batch page still fits the provider budget.
func (s Selection) styledPrompt(prompt string) string {
	for _, style := range styles {
		if style.ID != s.StyleID {
			continue
		}
		var layout string
		for _, opt := range Options() {
			if opt.ID == s.LayoutID {
				layout = "\n[Layout: " + opt.ID + "] " + opt.Instruction
				if v, ok := FindVariant(opt.ID, s.VariantID); ok {
					layout += " [Variant: " + v.ID + "] " + v.Instruction
				}
				break
			}
		}
		return strings.TrimSpace(prompt) + layout + "\n[Visual style: " + style.EN + "] " + style.guidance + ". Create an infographic. Keep specified colors, layout, language, accents, names and facts. Use high contrast legible type. Do not print design instructions."
	}
	return prompt
}
