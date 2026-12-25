package images

import (
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/platform/dbgen"
	"infocraft.local/api/internal/platform/httpapi"
	"infocraft.local/api/internal/platform/identity"
)

type previousDesign struct {
	ID          string `json:"id"`
	AssetURL    string `json:"assetUrl"`
	ProjectName string `json:"projectName"`
	LayoutID    string `json:"layoutId"`
	VariantID   string `json:"variantId"`
	StyleID     string `json:"styleId"`
}

// ListPreviousDesigns returns references to the signed-in user's generated images,
// with their original design selections from the completed jobs.
func (h *Handler) ListPreviousDesigns(w http.ResponseWriter, r *http.Request) {
	owner, ok := identity.UserID(r.Context())
	if !ok {
		httpapi.Error(w, http.StatusUnauthorized, "unauthorized", "Authentication required.")
		return
	}
	repo, ok := h.service.repo.(*DBRepository)
	if !ok {
		httpapi.ServiceError(w, r, pgx.ErrNoRows)
		return
	}

	const pageSize = 12
	params := dbgen.ListPreviousDesignsParams{OwnerID: owner, PageSize: pageSize + 1}
	if r.URL.Query().Has("before") {
		cursor := r.URL.Query().Get("before")
		stamp, id, found := strings.Cut(cursor, ",")
		at, err := time.Parse(time.RFC3339Nano, stamp)
		if !found || err != nil || params.BeforeID.Scan(id) != nil || !params.BeforeID.Valid {
			httpapi.Error(w, http.StatusBadRequest, "invalid_request", "Invalid previous design cursor.")
			return
		}
		params.BeforeAt = pgtype.Timestamptz{Time: at, Valid: true}
	}
	rows, err := repo.queries.ListPreviousDesigns(r.Context(), params)
	if err != nil {
		httpapi.ServiceError(w, r, err)
		return
	}

	var nextBefore *string
	if len(rows) > pageSize {
		rows = rows[:pageSize]
		last := rows[pageSize-1]
		cursor := last.CreatedAt.Time.UTC().Format(time.RFC3339Nano) + "," + last.ID.String()
		nextBefore = &cursor
	}
	items := make([]previousDesign, 0, len(rows))
	for _, row := range rows {
		items = append(items, previousDesign{
			ID: row.ID.String(), AssetURL: "/api/v1/assets/" + row.AssetID.String(),
			ProjectName: row.ProjectName, LayoutID: row.LayoutID, VariantID: row.VariantID, StyleID: row.StyleID,
		})
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"items": items, "nextBefore": nextBefore})
}
