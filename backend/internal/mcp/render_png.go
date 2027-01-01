package mcp

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/hex"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"strings"
	"sync"
	"unicode"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
	"golang.org/x/text/unicode/norm"

	"infocraft.local/api/internal/editing"
)

var (
	pngBodyFont    = sync.OnceValues(func() (*opentype.Font, error) { return opentype.Parse(bodyFontTTF) })
	pngHeadingFont = sync.OnceValues(func() (*opentype.Font, error) { return opentype.Parse(headingFontTTF) })
	errPNGText     = errors.New("unsupported_text: The PNG font cannot render some characters. Choose editor or revise the text.")
)

//go:embed fonts/NotoSans-Regular.ttf
var bodyFontTTF []byte

//go:embed fonts/NotoSans-Bold.ttf
var headingFontTTF []byte

func canPrintText(face *opentype.Font, text string) bool {
	var buffer sfnt.Buffer
	for _, char := range norm.NFC.String(text) {
		index, err := face.GlyphIndex(&buffer, char)
		if err != nil || index == 0 {
			return false
		}
	}
	return true
}

// renderDesignPNG renders the immutable, server-created MCP draft, with the
// completed illustration supplied separately. User edits in the web Editor
// are exported through the Editor's existing version and PNG tools.
func renderDesignPNG(ctx context.Context, spec editing.Spec, illustration []byte) ([]byte, error) {
	width, height := int(spec.Canvas[keyWidth].(float64)), int(spec.Canvas[keyHeight].(float64))
	if width != 1080 || height != 1440 {
		return nil, errors.New("unsupported MCP canvas dimensions")
	}
	background, err := pngColor(spec.Canvas["backgroundColor"].(string))
	if err != nil {
		return nil, err
	}
	srcSize, _, err := image.DecodeConfig(bytes.NewReader(illustration))
	const pixelLimit = 32_000_000
	if err != nil || srcSize.Width < 1 || srcSize.Height < 1 || srcSize.Width > pixelLimit/srcSize.Height {
		return nil, errors.New("illustration could not be decoded within the PNG size limit")
	}
	src, _, err := image.Decode(bytes.NewReader(illustration))
	if err != nil {
		return nil, err
	}
	canvas := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Draw(canvas, canvas.Bounds(), image.NewUniform(background), image.Point{}, draw.Src)
	for _, layer := range spec.Elements {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		frame := layer[layerFrame].(map[string]any)
		x, y := int(frame["x"].(float64)), int(frame["y"].(float64))
		box := image.Rect(x, y, x+int(frame[keyWidth].(float64)), y+int(frame[keyHeight].(float64)))
		if box.Empty() || !box.In(canvas.Bounds()) {
			return nil, errors.New("MCP layer is outside the PNG canvas")
		}
		switch layer[layerKind] {
		case kindImage:
			if layer["id"] != illustrationID {
				return nil, errors.New("unexpected MCP illustration layer")
			}
			xdraw.ApproxBiLinear.Scale(canvas, containIn(box, src.Bounds()), src, src.Bounds(), draw.Over, nil)
		case "shape":
			style, _ := layer["style"].(map[string]any)
			fill, _ := style["fill"].(string)
			c, err := pngColor(fill)
			if layer["shapeType"] != "rectangle" || err != nil {
				return nil, errors.New("unexpected MCP divider style")
			}
			draw.Draw(canvas, box, image.NewUniform(c), image.Point{}, draw.Over)
		case kindText:
			if err := drawPNGText(canvas, box, layer); err != nil {
				return nil, err
			}
		default:
			return nil, errors.New("unexpected MCP layer")
		}
	}
	var result bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := encoder.Encode(&result, canvas); err != nil {
		return nil, err
	}
	return result.Bytes(), nil
}

func containIn(box, source image.Rectangle) image.Rectangle {
	width, height := box.Dx(), box.Dy()
	if width*source.Dy() > height*source.Dx() {
		width = max(1, height*source.Dx()/source.Dy())
	} else {
		height = max(1, width*source.Dy()/source.Dx())
	}
	x, y := box.Min.X+(box.Dx()-width)/2, box.Min.Y+(box.Dy()-height)/2
	return image.Rect(x, y, x+width, y+height)
}

func pngColor(value string) (color.RGBA, error) {
	rgb, err := hex.DecodeString(strings.TrimPrefix(value, "#"))
	if err != nil || len(rgb) != 3 {
		return color.RGBA{}, errors.New("unsupported MCP color")
	}
	return color.RGBA{R: rgb[0], G: rgb[1], B: rgb[2], A: 255}, nil
}

func drawPNGText(canvas *image.RGBA, box image.Rectangle, layer map[string]any) error {
	load := pngBodyFont
	if layer["role"] == "heading" {
		load = pngHeadingFont
	}
	typeface, err := load()
	if err != nil {
		return err
	}
	text := norm.NFC.String(layer["text"].(string))
	if !canPrintText(typeface, text) {
		return errPNGText
	}
	style := layer["style"].(map[string]any)
	ink, err := pngColor(style["color"].(string))
	if err != nil {
		return err
	}
	for size := int(style["fontSize"].(float64)); size >= 12; size-- {
		face, err := opentype.NewFace(typeface, &opentype.FaceOptions{Size: float64(size), DPI: 72, Hinting: font.HintingFull})
		if err != nil {
			return err
		}
		lines := wrapPNGText(face, text, box.Dx())
		metrics := face.Metrics()
		step := max(metrics.Height.Ceil(), (size*5+3)/4)
		if metrics.Ascent.Ceil()+metrics.Descent.Ceil()+(len(lines)-1)*step > box.Dy() {
			face.Close()
			continue
		}
		d := font.Drawer{Dst: canvas.SubImage(box).(draw.Image), Src: image.NewUniform(ink), Face: face}
		for i, line := range lines {
			x := box.Min.X
			if style["textAlign"] == "center" {
				x += (box.Dx() - d.MeasureString(line).Ceil()) / 2
			}
			d.Dot = fixed.P(x, box.Min.Y+metrics.Ascent.Ceil()+i*step)
			d.DrawString(line)
		}
		return face.Close()
	}
	return errors.New("MCP text does not fit in the PNG layer")
}

func wrapPNGText(face font.Face, text string, width int) []string {
	var lines []string
	remaining := []rune(text)
	for len(remaining) != 0 {
		fit, space := 0, -1
		for fit < len(remaining) && font.MeasureString(face, string(remaining[:fit+1])).Ceil() <= width {
			if unicode.IsSpace(remaining[fit]) {
				space = fit
			}
			fit++
		}
		if fit < len(remaining) && space > 0 {
			fit = space
		}
		fit = max(fit, 1)
		lines = append(lines, strings.TrimRightFunc(string(remaining[:fit]), unicode.IsSpace))
		remaining = remaining[fit:]
		for len(remaining) > 0 && unicode.IsSpace(remaining[0]) {
			remaining = remaining[1:]
		}
	}
	return lines
}
