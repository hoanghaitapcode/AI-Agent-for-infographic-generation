package images

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"math"
	"sort"
	"strings"

	"golang.org/x/image/draw"
	"infocraft.local/api/internal/images/imagebilling"
)

const (
	regionRectangle = "rectangle"
	regionFreehand  = "freehand"
)

const (
	regionCoordinateScale = 10_000
	minFreehandPoints     = 3
	maxFreehandPoints     = 512
	maxAdditionalRegions  = 7
)

// Coordinates are ten-thousandths of the displayed source, independent of zoom.
type RegionPoint struct {
	X int `json:"x"`
	Y int `json:"y"`
}

type EditRegion struct {
	Composition *Composition  `json:"composition,omitempty"`
	Additional  []EditRegion  `json:"additional,omitempty"`
	Left        int           `json:"left"`
	Top         int           `json:"top"`
	Right       int           `json:"right"`
	Bottom      int           `json:"bottom"`
	Shape       string        `json:"shape,omitempty"`
	Points      []RegionPoint `json:"points,omitempty"`
}

func (r *EditRegion) valid() bool {
	if r == nil {
		return true
	}
	if !(0 <= r.Left && r.Left < r.Right && r.Right <= regionCoordinateScale &&
		0 <= r.Top && r.Top < r.Bottom && r.Bottom <= regionCoordinateScale) {
		return false
	}
	if !r.validComposition() || len(r.Additional) > maxAdditionalRegions {
		return false
	}
	for _, part := range r.Additional {
		if part.Composition != nil || len(part.Additional) > 0 || !part.valid() {
			return false
		}
	}
	switch r.Shape {
	case "", regionRectangle, "square", "circle", "ellipse":
		return len(r.Points) == 0
	case regionFreehand:
		if len(r.Points) < minFreehandPoints || len(r.Points) > maxFreehandPoints {
			return false
		}
		left, top, right, bottom := regionCoordinateScale, regionCoordinateScale, 0, 0
		for _, p := range r.Points {
			if p.X < r.Left || p.X > r.Right || p.Y < r.Top || p.Y > r.Bottom {
				return false
			}
			left, top, right, bottom = min(left, p.X), min(top, p.Y), max(right, p.X), max(bottom, p.Y)
		}
		return left == r.Left && top == r.Top && right == r.Right && bottom == r.Bottom
	}
	return false
}

func (r EditRegion) pixels(w, h int) image.Rectangle {
	const roundUp = regionCoordinateScale - 1
	return image.Rect(
		r.Left*w/regionCoordinateScale, r.Top*h/regionCoordinateScale,
		(r.Right*w+roundUp)/regionCoordinateScale, (r.Bottom*h+roundUp)/regionCoordinateScale,
	)
}

// Rasterize at source resolution. The even-odd rule also handles a lasso
// crossing itself, matching the SVG overlay. Only pixel centers inside count.
func (r EditRegion) stencil(bounds, target image.Rectangle) (*image.Alpha, bool) {
	if r.Shape == "" || r.Shape == regionRectangle || r.Shape == "square" {
		return nil, true
	}
	mask := image.NewAlpha(target)
	anyPixel := false
	crossings := make([]float64, 0, len(r.Points))
	w, h := float64(bounds.Dx())/regionCoordinateScale, float64(bounds.Dy())/regionCoordinateScale
	cx, cy := float64(r.Left+r.Right)*w/2, float64(r.Top+r.Bottom)*h/2
	rx, ry := float64(r.Right-r.Left)*w/2, float64(r.Bottom-r.Top)*h/2
	for y := target.Min.Y; y < target.Max.Y; y++ {
		py := float64(y) + 0.5
		crossings = crossings[:0]
		if r.Shape == regionFreehand {
			a := r.Points[len(r.Points)-1]
			for _, b := range r.Points {
				ay, by := float64(a.Y)*h, float64(b.Y)*h
				if (ay > py) != (by > py) {
					x := (float64(a.X) + (py-ay)*float64(b.X-a.X)/(by-ay)) * w
					crossings = append(crossings, x)
				}
				a = b
			}
			sort.Float64s(crossings)
		} else {
			dy := (py - cy) / ry
			if math.Abs(dy) >= 1 {
				continue
			}
			dx := rx * math.Sqrt(1-dy*dy)
			crossings = append(crossings, cx-dx, cx+dx)
		}
		for i := 1; i < len(crossings); i += 2 {
			start := max(target.Min.X, int(math.Ceil(crossings[i-1]-0.5)))
			end := min(target.Max.X, int(math.Ceil(crossings[i]-0.5)))
			for x := start; x < end; x++ {
				mask.Pix[mask.PixOffset(x, y)] = 255
				anyPixel = true
			}
		}
	}
	return mask, anyPixel
}

// Overlaps belong to the union, so they are edited exactly once.
func combinedStencil(regions []EditRegion, bounds, target image.Rectangle) (*image.Alpha, bool) {
	if len(regions) == 1 {
		return regions[0].stencil(bounds, target)
	}
	union := image.NewAlpha(target)
	for _, r := range regions {
		rect := r.pixels(bounds.Dx(), bounds.Dy())
		part, ok := r.stencil(bounds, rect)
		if !ok {
			return nil, false
		}
		if part == nil {
			draw.Draw(union, rect, image.Opaque, image.Point{}, draw.Src)
		} else {
			draw.Draw(union, rect, part, rect.Min, draw.Over)
		}
	}
	return union, true
}

// Keep context for matching typography and backgrounds. Pad narrow sources
// instead of stretching the artwork to fit the provider's square output.
func editWindow(bounds, target image.Rectangle) image.Rectangle {
	span := max(target.Dx(), target.Dy())
	side := min(max(bounds.Dx(), bounds.Dy()), max(256, span+span/2))
	start := func(center, limit int) int {
		if side >= limit {
			return (limit - side) / 2
		}
		return min(limit-side, max(0, center-side/2))
	}
	x, y := start((target.Min.X+target.Max.X)/2, bounds.Dx()), start((target.Min.Y+target.Max.Y)/2, bounds.Dy())
	return image.Rect(x, y, x+side, y+side)
}

// Pricing and dispatch must use identical crop geometry, output size and instructions.
type regionPlan struct {
	regions               []EditRegion
	target, window, frame image.Rectangle
	size                  string
}

func (r *EditRegion) plan(bounds image.Rectangle) regionPlan {
	regions := append([]EditRegion{*r}, r.Additional...)
	target := image.Rectangle{}
	for _, r := range regions {
		target = target.Union(r.pixels(bounds.Dx(), bounds.Dy()))
	}
	if r.Composition != nil {
		return regionPlan{regions, target, bounds, bounds, referenceSize(bounds.Dx(), bounds.Dy())}
	}
	window := editWindow(bounds, target)
	side := min(window.Dx(), 1024)
	return regionPlan{regions, target, window, image.Rect(0, 0, side, side), "1024x1024"}
}

func (p regionPlan) project(rect image.Rectangle) image.Rectangle {
	window, frame := p.window, p.frame
	r := rect.Sub(window.Min)
	w, h := window.Dx(), window.Dy()
	return image.Rect(r.Min.X*frame.Dx()/w, r.Min.Y*frame.Dy()/h, (r.Max.X*frame.Dx()+w-1)/w, (r.Max.Y*frame.Dy()+h-1)/h)
}

func (p regionPlan) prompt(bounds image.Rectangle, prompt string) string {
	window, frame, regions := p.window, p.frame, p.regions
	var instructions strings.Builder
	inputByRegion := make(map[int]int)
	if regions[0].Composition != nil {
		for i := range regions[0].Composition.AssetIDs {
			n := regions[0].Composition.regionNumber(i)
			inputByRegion[n] = i + 2
		}
		instructions.WriteString("Image 1 is the only canvas to edit. The remaining images are separate visual references, not a collage. Use each only for its assigned region. Match the original style and perspective. ")
	}
	for index, region := range regions {
		box := p.project(region.pixels(bounds.Dx(), bounds.Dy()))
		shape := region.Shape
		if shape == "" {
			shape = regionRectangle
		}
		if shape == regionFreehand {
			var outline strings.Builder
			outline.WriteString("freehand area with approximate outline")
			for i, p := range region.Points {
				if i%((len(region.Points)+31)/32) != 0 {
					continue
				}
				x := p.X*bounds.Dx()/regionCoordinateScale - window.Min.X
				y := p.Y*bounds.Dy()/regionCoordinateScale - window.Min.Y
				fmt.Fprintf(&outline, " (%d,%d)", x*frame.Dx()/window.Dx(), y*frame.Dy()/window.Dy())
			}
			shape = outline.String()
		}
		fmt.Fprintf(&instructions, "Region %d (vùng %d): %s bounded by (%d,%d) to (%d,%d). ", index+1, index+1, shape, box.Min.X, box.Min.Y, box.Max.X, box.Max.Y)
		if inputNumber, ok := inputByRegion[index+1]; ok {
			fmt.Fprintf(&instructions, "Use input image %d only for region %d. ", inputNumber, index+1)
		} else if regions[0].Composition != nil {
			instructions.WriteString("No reference here. Use text instructions only, otherwise leave unchanged. ")
		}
	}
	return fmt.Sprintf("Edit only these areas on this %d x %d image, coordinates in pixels from top left. %sApply shared instructions to all selected areas unless specified individually. Return the entire first image at identical framing. Preserve surrounding text, style and alignment. Never draw labels, numbers for regions or outlines. Instruction: %s", frame.Dx(), frame.Dy(), instructions.String(), prompt)
}

func (w *JobWorker) editRegion(ctx context.Context, job *Job, req GenerateRequest, source *ValidatedImage,
	send func(GenerateRequest, []byte, string) (ImageResult, error)) (ImageResult, error) {
	invalid := safeBYOKFailure(CodeInvalidSourceImage)
	if !job.Region.valid() {
		return ImageResult{}, invalid
	}
	original, _, err := image.Decode(bytes.NewReader(source.Bytes))
	if err != nil {
		return ImageResult{}, invalid
	}
	bounds := original.Bounds()
	edit := job.planEdit(bounds, req)
	plan := edit.geometry
	target, window, frame := plan.target, plan.window, plan.frame
	stencil, ok := combinedStencil(plan.regions, bounds, target)
	if !ok {
		return ImageResult{}, invalid
	}
	if job.paid != nil && req.Size != edit.size {
		return ImageResult{}, &ClassifiedError{Code: "quote_mismatch", Message: "Edit dimensions changed."}
	}
	req.Size, req.Prompt = edit.size, edit.prompt
	input, mime := source.Bytes, source.MIME
	if c := job.Region.Composition; c != nil && req.ResumeEditID == "" {
		req.EditReferences, err = w.loadReferences(ctx, job.ProjectID, c.AssetIDs)
		if err != nil {
			return ImageResult{}, err
		}
	}
	if job.Region.Composition == nil {
		crop := image.NewNRGBA(frame)
		draw.Draw(crop, frame, image.White, image.Point{}, draw.Src)
		visible := window.Intersect(bounds)
		draw.CatmullRom.Scale(crop, plan.project(visible), original, visible, draw.Src, nil)
		var buf bytes.Buffer
		if png.Encode(&buf, crop) != nil {
			return ImageResult{}, invalid
		}
		input, mime = buf.Bytes(), mimePNG
	}
	local := plan.project(target)
	if job.billing.Provider == imagebilling.OpenAI {
		mask := image.NewNRGBA(frame)
		draw.Draw(mask, frame, image.White, image.Point{}, draw.Src)
		if stencil == nil {
			draw.Draw(mask, local, image.Transparent, image.Point{}, draw.Src)
		} else {
			projected := image.NewAlpha(local)
			draw.NearestNeighbor.Scale(projected, local, stencil, target, draw.Src, nil)
			for i, alpha := range projected.Pix {
				projected.Pix[i] = 255 - alpha
			}
			draw.DrawMask(mask, local, image.White, image.Point{}, projected, local.Min, draw.Src)
		}
		var buf bytes.Buffer
		if png.Encode(&buf, mask) != nil {
			return ImageResult{}, invalid
		}
		req.EditMask = buf.Bytes()
	}
	result, err := send(req, input, mime)
	if err != nil {
		return result, err
	}
	badOutput := safeBYOKFailure(CodeInvalidImageData)
	if _, err = w.validator.ValidateImage(ctx, result.ImageBytes); err != nil {
		return result, badOutput
	}
	edited, _, err := image.Decode(bytes.NewReader(result.ImageBytes))
	if err != nil {
		return result, badOutput
	}
	// Even native masks are guidance. Clip writes to the exact source region.
	out := image.NewNRGBA(bounds)
	draw.Draw(out, bounds, original, bounds.Min, draw.Src)
	draw.CatmullRom.Scale(out.SubImage(target).(*image.NRGBA), window, edited, edited.Bounds(), draw.Src, nil)
	if stencil != nil {
		restoreUnselectedPixels(out, original, target, stencil)
	}
	var merged bytes.Buffer
	if png.Encode(&merged, out) != nil {
		return result, badOutput
	}
	result.ImageBytes, result.MIMEType = merged.Bytes(), mimePNG
	return result, nil
}

func restoreUnselectedPixels(out *image.NRGBA, original image.Image, target image.Rectangle, stencil *image.Alpha) {
	// Restore unselected runs exactly, including any source transparency.
	for y := target.Min.Y; y < target.Max.Y; y++ {
		for x := target.Min.X; x < target.Max.X; {
			if stencil.AlphaAt(x, y).A != 0 {
				x++
				continue
			}
			start := x
			for x < target.Max.X && stencil.AlphaAt(x, y).A == 0 {
				x++
			}
			draw.Draw(out, image.Rect(start, y, x, y+1), original, image.Pt(start, y), draw.Src)
		}
	}
}

func referenceSize(width, height int) string {
	ratio := float64(width) / float64(height)
	switch {
	case ratio >= 1.65:
		return "1280x720"
	case ratio >= 1.42:
		return "1536x1024"
	case ratio >= 1.15:
		return "1024x768"
	case ratio <= 0.61:
		return "720x1280"
	case ratio <= 0.71:
		return "1024x1536"
	case ratio <= 0.87:
		return "768x1024"
	default:
		return "1024x1024"
	}
}
