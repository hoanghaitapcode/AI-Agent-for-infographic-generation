// Package versions reads immutable snapshots. Writes belong to editing.Service.
package versions

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/platform/dbgen"
)

type Repository struct{ queries *dbgen.Queries }

func NewRepository(db dbgen.DBTX) *Repository { return &Repository{dbgen.New(db)} }

type Summary struct {
	Revision  int32     `json:"revision"`
	CreatedAt time.Time `json:"createdAt"`
}

func (r *Repository) List(ctx context.Context, owner, project pgtype.UUID, limit, offset int32) ([]Summary, error) {
	// An absent/foreign project must return 404, not an ambiguous empty list.
	if _, err := r.queries.GetProjectByIDAndOwner(ctx, dbgen.GetProjectByIDAndOwnerParams{ID: project, OwnerID: owner}); err != nil {
		return nil, err
	}
	rows, err := r.queries.ListDocumentVersionsByProjectAndOwner(ctx, dbgen.ListDocumentVersionsByProjectAndOwnerParams{ProjectID: project, OwnerID: owner, PageLimit: limit, PageOffset: offset})
	if err != nil {
		return nil, err
	}
	items := make([]Summary, 0, len(rows))
	for _, row := range rows {
		items = append(items, Summary{row.Revision, row.CreatedAt.Time.UTC()})
	}
	return items, nil
}

func (r *Repository) Get(ctx context.Context, owner, project pgtype.UUID, revision int32) (json.RawMessage, error) {
	row, err := r.queries.GetDocumentVersionByProjectOwnerAndRevision(ctx, dbgen.GetDocumentVersionByProjectOwnerAndRevisionParams{ProjectID: project, OwnerID: owner, Revision: revision})
	return row.Spec, err
}
