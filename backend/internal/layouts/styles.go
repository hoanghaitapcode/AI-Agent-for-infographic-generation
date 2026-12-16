package layouts

import (
	"embed"
	"strings"
)

// Baoyu infographic references, MIT. See styles/LICENSE and docs/implementation/styles-release.md.
//
//go:embed styles/*.md
var styleFiles embed.FS

// Style identifiers are immutable recipes. Publish changed recipes under new IDs.
type Style struct {
	ID          string `json:"id"`
	VI          string `json:"vi"`
	EN          string `json:"en"`
	Group       int    `json:"group"`
	Recommended string `json:"recommendedLayout"`
}

var styles = []Style{
	{"craft-handmade", "Cắt giấy", "craft handmade", 1, "circular-flow"},
	{"technical-schematic", "Bản vẽ kỹ thuật", "technical schematic", 4, "dense-modules"},
	{"storybook-watercolor", "Màu nước", "storybook watercolor", 1, "circular-flow"},
	{"chalkboard", "Bảng phấn", "chalkboard", 2, "linear-progression"},
	{"bold-graphic", "Pop art", "bold graphic", 5, "bento-grid"},
	{"claymation", "Đất sét 3D", "claymation", 3, "circular-flow"},
	{"hand-drawn-edu", "Vẽ tay giáo dục", "hand drawn edu", 2, "linear-progression"},
	{"aged-academia", "Học thuật cổ", "aged academia", 2, "timeline"},
	{"origami", "Gấp giấy", "origami", 1, "linear-progression"},
	{"morandi-journal", "Nhật ký Morandi", "morandi journal", 1, "bento-grid"},
	{"kawaii", "Dễ thương", "kawaii", 3, "circular-flow"},
	{"lego-brick", "Khối lắp ghép", "lego brick", 3, "bento-grid"},
	{"ui-wireframe", "Khung giao diện", "ui wireframe", 4, "dense-modules"},
	{"pop-laboratory", "Phòng thí nghiệm", "pop laboratory", 4, "dense-modules"},
	{"subway-map", "Bản đồ tuyến", "subway map", 4, "linear-progression"},
	{"ikea-manual", "Sổ hướng dẫn", "ikea manual", 4, "linear-progression"},
	{"knolling", "Sắp đặt vật thể", "knolling", 4, "bento-grid"},
	{"corporate-memphis", "Doanh nghiệp", "corporate memphis", 5, "bento-grid"},
	{"cyberpunk-neon", "Neon", "cyberpunk neon", 5, "dense-modules"},
	{"pixel-art", "Điểm ảnh", "pixel art", 5, "bento-grid"},
	{"retro-pop-grid", "Retro hình học", "retro pop grid", 5, "bento-grid"},
	{"retro-popup-pop", "Retro cắt dán", "retro popup pop", 5, "bento-grid"},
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

func styleGuidance(id string) string {
	if id == "" {
		return ""
	}
	for _, style := range styles {
		if style.ID == id {
			source, err := styleFiles.ReadFile("styles/" + id + ".md")
			if err != nil {
				panic(err)
			}
			markdown := strings.TrimSpace(strings.ReplaceAll(string(source), "\r\n", "\n"))
			return "\n[Visual style: " + style.EN + "]\n" + markdown +
				"\nApply this reference to the artwork and lettering only. Preserve the requested layout, Text Placement, explicit colors, facts, language, accents and proper nouns. Render legible titles, labels and captions as directed unless explicitly asked for no text. Do not print design instructions or examples."
		}
	}
	return ""
}
