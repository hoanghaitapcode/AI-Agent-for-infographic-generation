// Package versions reads immutable snapshots. Writes belong to editing.Service.
package versions

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/platform/dbgen"
)

type Repository struct {
	queries  *dbgen.Queries
	db       dbgen.DBTX
	document pgtype.UUID
	scoped   bool
}

func NewRepository(db dbgen.DBTX) *Repository { return &Repository{queries: dbgen.New(db), db: db} }

func (r *Repository) ForDocument(id pgtype.UUID) *Repository {
	scoped := *r
	scoped.document = id
	scoped.scoped = true
	return &scoped
}

type Summary struct {
	Revision  int32     `json:"revision"`
	CreatedAt time.Time `json:"createdAt"`
}

func (r *Repository) List(ctx context.Context, owner, project pgtype.UUID, limit, offset int32) ([]Summary, error) {
	if r.scoped {
		// Check membership even when the selected document has no snapshots.
		var id pgtype.UUID
		if err := r.db.QueryRow(ctx, `SELECT d.id FROM documents d JOIN projects p ON p.id=d.project_id
			WHERE d.id=$1 AND d.project_id=$2 AND p.owner_id=$3`, r.document, project, owner).Scan(&id); err != nil {
			return nil, err
		}
		rows, err := r.db.Query(ctx, `SELECT v.revision,v.created_at FROM document_versions v
			JOIN documents d ON d.id=v.document_id JOIN projects p ON p.id=d.project_id
			WHERE d.id=$1 AND d.project_id=$2 AND p.owner_id=$3 ORDER BY v.revision DESC LIMIT $4 OFFSET $5`,
			r.document, project, owner, limit, offset)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		items := make([]Summary, 0)
		for rows.Next() {
			var item Summary
			if err := rows.Scan(&item.Revision, &item.CreatedAt); err != nil {
				return nil, err
			}
			item.CreatedAt = item.CreatedAt.UTC()
			items = append(items, item)
		}
		return items, rows.Err()
	}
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
	if r.scoped {
		var spec json.RawMessage
		err := r.db.QueryRow(ctx, `SELECT v.spec FROM document_versions v JOIN documents d ON d.id=v.document_id
			JOIN projects p ON p.id=d.project_id WHERE d.id=$1 AND d.project_id=$2 AND p.owner_id=$3 AND v.revision=$4`,
			r.document, project, owner, revision).Scan(&spec)
		return spec, err
	}
	row, err := r.queries.GetDocumentVersionByProjectOwnerAndRevision(ctx, dbgen.GetDocumentVersionByProjectOwnerAndRevisionParams{ProjectID: project, OwnerID: owner, Revision: revision})
	return row.Spec, err
}
