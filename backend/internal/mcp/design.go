package mcp

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"infocraft.local/api/internal/editing"
	"infocraft.local/api/internal/platform/dbgen"
)

const (
	layerFrame  = "frame"
	layerKind   = "kind"
	lockContent = "content"
	kindImage   = "image"
	kindText    = "text"
)

const illustrationID = "mcp-illustration"

func designImageLayer(title string, x, y, width, height int) map[string]any {
	return map[string]any{"id": illustrationID, layerKind: kindImage, "assetId": nil, "fit": "contain", "altText": title,
		layerFrame: map[string]any{"x": x, "y": y, "width": width, "height": height},
		"locks":    map[string]any{"position": false, "size": false, lockContent: false}}
}

// Geometry is in the editor's 1080 × 1440 canvas coordinates.
func designLayers(in createInput) []map[string]any {
	frame := func(x, y, w, h int) map[string]any {
		return map[string]any{"x": x, "y": y, "width": w, "height": h}
	}
	unlocked := func() map[string]any {
		return map[string]any{"position": false, "size": false, lockContent: false}
	}
	text := func(id, role, value string, box map[string]any, size int, weight, color string) map[string]any {
		return map[string]any{"id": id, layerKind: kindText, "role": role, "text": value, layerFrame: box, "locks": unlocked(),
			"style": map[string]any{"fontSize": size, "fontWeight": weight, "color": color, "textAlign": "left"}}
	}
	// Allow a second or third line for long headings. Keep the illustration
	// at the same coordinates for every layout and center short titles.
	titleSize, top := 84, 96
	switch n := utf8.RuneCountInString(in.Title); {
	case n > 54:
		titleSize, top = 42, 40
	case n > 30:
		titleSize, top = 54, 48
	case n > 16:
		titleSize, top = 68, 56
	}
	heading := text("title", "heading", in.Title, frame(64, top, 952, 280-top), titleSize, "700", "#10574D")
	heading["style"].(map[string]any)["textAlign"] = "center"
	layers := []map[string]any{
		designImageLayer(in.Title, 100, 300, 880, 374),
		heading,
	}
	columns := 1
	if in.Layout == layoutColumns && len(in.Content) > 1 {
		columns = 2
	}
	rows := (len(in.Content) + columns - 1) / columns
	width := (880 - (columns-1)*48) / columns
	longest := 0
	for _, point := range in.Content {
		longest = max(longest, utf8.RuneCountInString(point))
	}
	// One type scale per design. Reserve space for wrapping before closing
	// up the gaps between short rows.
	size := 56
	if columns == 2 {
		size = 42
	}
	maxStep := 660 / rows
	height := func(size int) int {
		chars := max(1, width*10/(size*7))
		return ((longest+chars-1)/chars*size*5+3)/4 + 12
	}
	for size > 24 && height(size)+40 > maxStep {
		size -= 2
	}
	step := min(maxStep, max(172, height(size)+64))
	start := 724 + (660-rows*step)/3
	for i, point := range in.Content {
		box := frame(100+(i%columns)*(width+48), start+(i/columns)*step+24, width, step-32)
		layers = append(layers, text(fmt.Sprintf("point-%d", i+1), "body", point, box, size, "600", "#18312F"))
	}
	for row := range rows {
		layers = append(layers, map[string]any{
			"id": fmt.Sprintf("divider-%d", row+1), layerKind: "shape", "shapeType": "rectangle",
			layerFrame: frame(100, start+row*step, 880, 5), "locks": unlocked(),
			"style": map[string]any{"fill": "#70B6A5", "stroke": "#70B6A5", "strokeWidth": 0},
		})
	}
	return layers
}

// AttachIllustration runs in the worker transaction. An edited document keeps
// its current revision and the new image remains available in version history.
func AttachIllustration(ctx context.Context, tx pgx.Tx, job dbgen.Job) error {
	rawID, isMCP := strings.CutPrefix(job.IdempotencyKey, "mcp:")
	var requestID pgtype.UUID
	if job.TargetID.String != illustrationID || !isMCP || requestID.Scan(rawID) != nil || requestID.String() != rawID {
		return nil
	}
	owner, err := dbgen.New(tx).GetMCPIllustrationOwner(ctx, dbgen.GetMCPIllustrationOwnerParams{
		ID: requestID, ProjectID: job.ProjectID, ArtifactID: job.DocumentID,
		TargetID: illustrationID, BaseRevision: job.BaseRevision.Int32, KeyPrefix: designKeyPrefix,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = editing.NewService(tx).ForDocument(job.DocumentID).CommitTx(ctx, tx, owner, job.ProjectID, job.BaseRevision.Int32,
		func(spec editing.Spec) (editing.Spec, error) {
			for _, layer := range spec.Elements {
				if layer["id"] == illustrationID && layer[layerKind] == kindImage && layer["assetId"] == nil {
					layer["assetId"] = job.ResultAssetID.String()
					break
				}
			}
			return spec, nil
		})
	var conflict *editing.Conflict
	if errors.As(err, &conflict) || errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	return err
}
