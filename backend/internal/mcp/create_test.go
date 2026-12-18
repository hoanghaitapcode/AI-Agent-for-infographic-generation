package mcp

import (
	"strings"
	"testing"

	"infocraft.local/api/internal/platform/dbgen"
)

func TestLegacyDesignFingerprint(t *testing.T) {
	in := createInput{Title: "Nước sạch", Content: []string{"25%"}, Layout: "stacked", IdempotencyKey: "legacy"}
	request := dbgen.McpRequest{Fingerprint: designFingerprint(in)}
	in.Layout = "auto"
	if !matchesDesign(request, in, designFingerprint(in)) {
		t.Fatal("an omitted layout must replay pre-planner requests")
	}
	request.DesignPlan = []byte(`{"source":"rules"}`)
	if matchesDesign(request, in, designFingerprint(in)) {
		t.Fatal("new requests must distinguish explicit layouts from automatic ones")
	}
}

func TestCreateInput(t *testing.T) {
	valid := func() createInput {
		return createInput{Title: " Năng lượng ", Content: []string{" 25% điện mặt trời "}, IdempotencyKey: " demo "}
	}
	in := valid()
	if err := in.normalize(); err != nil || in.Layout != "auto" || in.Content[0] != "25% điện mặt trời" || in.Title != "Năng lượng" || in.IdempotencyKey != "demo" {
		t.Fatalf("normalize: %+v %v", in, err)
	}
	for name, change := range map[string]func(*createInput){
		"blank":     func(i *createInput) { i.Title = " " },
		"layout":    func(i *createInput) { i.Layout = "unknown" },
		"key":       func(i *createInput) { i.IdempotencyKey = "" },
		"empty":     func(i *createInput) { i.Content = nil },
		"too many":  func(i *createInput) { i.Content = []string{"1", "2", "3", "4", "5"} },
		"overflow":  func(i *createInput) { i.Content[0] = strings.Repeat("ế", 91) },
		"multiline": func(i *createInput) { i.Content[0] = "a\nb" },
	} {
		t.Run(name, func(t *testing.T) {
			input := valid()
			change(&input)
			if err := input.normalize(); err == nil {
				t.Fatal("expected invalid_request")
			}
		})
	}
}

func TestCatalogLayoutValidation(t *testing.T) {
	in := createInput{Title: "Các bước học", Content: []string{"Đọc đề", "Ôn lại"}, Output: "png", Layout: "linear-progression", VariantID: "process", IdempotencyKey: "catalog"}
	if err := in.normalize(); err != nil {
		t.Fatalf("PNG must accept Studio variants: %v", err)
	}
	badVariant := in
	badVariant.VariantID = "a-vs-b"
	if err := badVariant.normalize(); err == nil {
		t.Fatal("variant from another layout must be rejected")
	}
	in.Output, in.VariantID = "editor", ""
	if err := in.normalize(); err == nil {
		t.Fatal("Editor must reject catalog layouts that it cannot construct")
	}
}

func TestDesignLayers(t *testing.T) {
	for _, layout := range []string{"stacked", "columns"} {
		for count := 1; count <= 4; count++ {
			in := createInput{Title: "Thử nghiệm", Content: []string{"10%", "20%", "30%", "40%"}[:count], Layout: layout}
			layers := designLayers(in)
			rows := count
			if layout == "columns" {
				rows = (count + 1) / 2
			}
			if len(layers) != count+2+rows || layers[0]["kind"] != "image" || layers[1]["text"] != in.Title {
				t.Fatal("missing illustration or title")
			}
			for index, layer := range layers {
				if index >= 2 && index < count+2 && layer["text"] != in.Content[index-2] {
					t.Fatal("changed source text")
				}
				box := layer["frame"].(map[string]any)
				x, y := box["x"].(int), box["y"].(int)
				if index == 0 && (layer["fit"] != "contain" || box["width"].(int)*544 != box["height"].(int)*1280 || 2*x+box["width"].(int) != 1080) {
					t.Fatalf("expected centered GPTi2 frame without cropping: %v", layer)
				}
				if x < 0 || y < 0 || x+box["width"].(int) > 1080 || y+box["height"].(int) > 1440 {
					t.Fatalf("outside canvas: %v", box)
				}
				for _, previous := range layers[:index] {
					other := previous["frame"].(map[string]any)
					left, top := other["x"].(int), other["y"].(int)
					if x < left+other["width"].(int) && x+box["width"].(int) > left && y < top+other["height"].(int) && y+box["height"].(int) > top {
						t.Fatalf("%s: overlapping layers %v / %v", layout, box, other)
					}
				}
			}
		}
	}
}
