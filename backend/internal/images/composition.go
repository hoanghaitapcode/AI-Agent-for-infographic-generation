package images

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

const maxReferenceImages = 7

// RegionNumbers pairs each asset with a one-based region. Older jobs use positional order.
type Composition struct {
	Mode          string   `json:"mode"`
	AssetIDs      []string `json:"assetIds"`
	RegionNumbers []int    `json:"regionNumbers,omitempty"`
}

func (c *Composition) regionNumber(i int) int {
	if c.RegionNumbers == nil {
		return i + 1
	}
	return c.RegionNumbers[i]
}

func (r *EditRegion) validComposition() bool {
	c := r.Composition
	if c == nil {
		return true
	}
	count := 1 + len(r.Additional)
	if c.Mode != "references" || len(c.AssetIDs) == 0 || len(c.AssetIDs) > maxReferenceImages ||
		(c.RegionNumbers == nil && len(c.AssetIDs) != count) ||
		(c.RegionNumbers != nil && len(c.RegionNumbers) != len(c.AssetIDs)) {
		return false
	}
	seen := make(map[int]bool)
	for i, id := range c.AssetIDs {
		n := c.regionNumber(i)
		if n < 1 || n > count || seen[n] {
			return false
		}
		seen[n] = true
		var u pgtype.UUID
		if u.Scan(id) != nil || !u.Valid {
			return false
		}
	}
	return true
}

func (w *JobWorker) loadReferences(ctx context.Context, project string, ids []string) ([][]byte, error) {
	refs := make([][]byte, 0, len(ids))
	for _, id := range ids {
		asset, data, err := w.loadEditAsset(ctx, id)
		if err != nil || asset.ProjectID != project {
			return nil, safeBYOKFailure("source_image_unavailable")
		}
		if len(data) > maxEditSourceBytes {
			return nil, safeBYOKFailure("invalid_source_image")
		}
		if _, err = w.validator.ValidateImage(ctx, data); err != nil {
			return nil, safeBYOKFailure("invalid_source_image")
		}
		refs = append(refs, data)
	}
	return refs, nil
}

// Newly uploaded CDN assets may take a moment to become readable. Only retry
// reads here, before any provider request or billing can occur.
func (w *JobWorker) loadEditAsset(ctx context.Context, id string) (*Asset, []byte, error) {
	for attempt := 0; ; attempt++ {
		asset, data, err := w.service.GetAssetData(ctx, "", id)
		if err == nil || attempt == 2 {
			return asset, data, err
		}
		select {
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		case <-time.After(time.Duration(attempt+1) * 500 * time.Millisecond):
		}
	}
}
