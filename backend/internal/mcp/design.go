package mcp

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"infocraft.local/api/internal/editing"
	"infocraft.local/api/internal/platform/dbgen"
)

const illustrationID = "mcp-illustration"

// Geometry is in the editor's 1080 × 1440 canvas coordinates.
func designLayers(in createInput) []map[string]any {
	frame := func(x, y, w, h int) map[string]any {
		return map[string]any{"x": x, "y": y, "width": w, "height": h}
	}
	unlocked := func() map[string]any {
		return map[string]any{"position": false, "size": false, "content": false}
	}
	text := func(id, role, value string, box map[string]any, size int, weight, color string) map[string]any {
		return map[string]any{"id": id, "kind": "text", "role": role, "text": value, "frame": box, "locks": unlocked(),
			"style": map[string]any{"fontSize": size, "fontWeight": weight, "color": color, "textAlign": "left"}}
	}
	layers := []map[string]any{
		{"id": illustrationID, "kind": "image", "assetId": nil, "fit": "contain", "altText": in.Title,
			"frame": frame(100, 300, 880, 374), "locks": unlocked()},
		text("title", "heading", in.Title, frame(64, 48, 952, 240), 48, "700", "#10574D"),
	}
	columns := 1
	if in.Layout == "columns" && len(in.Content) > 1 {
		columns = 2
	}
	rows := (len(in.Content) + columns - 1) / columns
	width := (952 - (columns-1)*40) / columns
	step := 680 / rows
	for i, point := range in.Content {
		box := frame(64+(i%columns)*(width+40), 704+(i/columns)*step, width, step-12)
		layers = append(layers, text(fmt.Sprintf("point-%d", i+1), "body", point, box, 32, "500", "#18312F"))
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
				if layer["id"] == illustrationID && layer["kind"] == "image" && layer["assetId"] == nil {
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
