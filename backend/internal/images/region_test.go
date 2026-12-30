package images

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"infocraft.local/api/internal/images/imagebilling"
)

func TestRegionalEdit(t *testing.T) {
	encode := func(img image.Image) []byte {
		var b bytes.Buffer
		if err := png.Encode(&b, img); err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}
	decode := func(data []byte) image.Image {
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		return img
	}
	original := image.NewNRGBA(image.Rect(0, 0, 300, 400))
	for y := 0; y < 400; y++ {
		for x := 0; x < 300; x++ {
			original.SetNRGBA(x, y, color.NRGBA{uint8(x), uint8(y), 123, 255})
		}
	}
	worker := JobWorker{validator: NewImageValidator(DefaultLimits())}
	source := &ValidatedImage{Bytes: encode(original)}
	// Simulate a provider repainting even the context with a different resolution.
	replacement := encode(image.NewNRGBA(image.Rect(0, 0, 80, 80)))
	for _, shape := range []string{"", "circle", "ellipse", "square", "freehand"} {
		for _, provider := range []imagebilling.Provider{"", imagebilling.GPTi2, imagebilling.Gemini, imagebilling.OpenAI} {
			t.Run(shape+"-provider-"+string(provider), func(t *testing.T) {
				job := &Job{editPayload: editPayload{Region: &EditRegion{Left: 5000, Top: 7500, Right: 10000, Bottom: 10000}}}
				job.billing.Provider = provider
				job.Region.Shape = shape
				if shape == "freehand" {
					job.Region.Points = []RegionPoint{{5000, 7500}, {10000, 7500}, {10000, 10000}, {7500, 10000}, {7500, 8750}, {5000, 8750}}
				}
				calls := 0
				result, err := worker.editRegion(context.Background(), job, GenerateRequest{Prompt: "Erase"}, source, func(req GenerateRequest, data []byte, mime string) (ImageResult, error) {
					calls++
					if mime != "image/png" || decode(data).Bounds() != image.Rect(0, 0, 256, 256) || !strings.Contains(req.Prompt, "Erase") {
						t.Fatal("bad crop or instruction")
					}
					if provider == imagebilling.OpenAI {
						mask := decode(req.EditMask)
						_, _, _, inside := mask.At(180, 190).RGBA()
						_, _, _, corner := mask.At(106, 156).RGBA()
						if (corner != 0) != (shape == "circle" || shape == "ellipse") {
							t.Fatal("wrong corner mask")
						}
						_, _, _, outside := mask.At(105, 156).RGBA()
						if inside != 0 || outside != 65535 || mask.Bounds() != decode(data).Bounds() {
							t.Fatal("incorrect alpha mask")
						}
					} else if len(req.EditMask) != 0 {
						t.Fatal("unexpected native mask")
					}
					return ImageResult{ImageBytes: replacement}, nil
				})
				if err != nil || calls != 1 {
					t.Fatalf("calls=%d err=%v", calls, err)
				}
				got := decode(result.ImageBytes)
				if got.Bounds() != original.Bounds() {
					t.Fatal("resized result")
				}
				for y := 0; y < 400; y++ {
					for x := 0; x < 300; x++ {
						want := original.NRGBAAt(x, y)
						inside := x >= 150 && y >= 300
						if shape == "ellipse" || shape == "circle" {
							dx, dy := (float64(x)+0.5-225)/75, (float64(y)+0.5-350)/50
							inside = dx*dx+dy*dy < 1
						}
						if shape == "freehand" && x < 225 && y >= 350 {
							inside = false
						}
						if inside {
							want = color.NRGBA{}
						}
						if color.NRGBAModel.Convert(got.At(x, y)) != want {
							t.Fatalf("unexpected pixel at %d %d", x, y)
						}
					}
				}
			})
		}
	}

}
func TestInvalidRegionPaths(t *testing.T) {
	for _, r := range []EditRegion{
		{Right: 5, Bottom: 5, Shape: "other"},
		{Right: 5, Bottom: 5, Shape: "freehand", Points: []RegionPoint{{0, 0}, {5, 0}, {6, 5}}},
		{Right: 5, Bottom: 5, Shape: "freehand", Points: make([]RegionPoint, 513)},
		{Right: 5, Bottom: 5, Shape: "freehand"},
		{Right: 5, Bottom: 5, Shape: "ellipse", Points: []RegionPoint{{0, 0}}},
	} {
		if r.valid() {
			t.Fatal("invalid shape accepted")
		}
	}
}

func TestOneRequestForMultipleRegions(t *testing.T) {
	r := &EditRegion{Right: 2500, Bottom: 2500, Additional: []EditRegion{
		{Left: 1250, Top: 1250, Right: 3750, Bottom: 3750},
		{Shape: "circle", Left: 7500, Top: 7500, Right: 10000, Bottom: 10000},
	}}
	if !r.valid() {
		t.Fatal("valid regions rejected")
	}
	worker := JobWorker{validator: NewImageValidator(DefaultLimits())}
	job := &Job{editPayload: editPayload{Region: r}}
	job.billing.Provider = imagebilling.OpenAI
	img := image.NewNRGBA(image.Rect(0, 0, 256, 256))
	var input, output bytes.Buffer
	png.Encode(&input, img)
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	png.Encode(&output, img)
	calls := 0
	var mask image.Image
	result, err := worker.editRegion(context.Background(), job, GenerateRequest{Prompt: "Change all"}, &ValidatedImage{Bytes: input.Bytes()}, func(req GenerateRequest, data []byte, mime string) (ImageResult, error) {
		calls++
		if !strings.Contains(req.Prompt, "Region 3") {
			t.Fatal("missing region instructions")
		}
		var e error
		mask, e = png.Decode(bytes.NewReader(req.EditMask))
		return ImageResult{ImageBytes: output.Bytes()}, e
	})
	if err != nil || calls != 1 {
		t.Fatalf("calls=%d err=%v", calls, err)
	}
	got, err := png.Decode(bytes.NewReader(result.ImageBytes))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []struct {
		x, y     int
		selected bool
	}{{10, 10, true}, {40, 40, true}, {80, 80, true}, {128, 128, false}, {193, 193, false}, {224, 224, true}} {
		_, _, _, a := got.At(p.x, p.y).RGBA()
		_, _, _, m := mask.At(p.x, p.y).RGBA()
		if (a != 0) != p.selected || (m == 0) != p.selected {
			t.Fatalf("unexpected coverage at %+v", p)
		}
	}
	r.Additional = make([]EditRegion, 8)
	if r.valid() {
		t.Fatal("too many regions accepted")
	}
}
