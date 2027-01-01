package editing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/platform/dbgen"
)

type DB interface {
	dbgen.DBTX
	Begin(context.Context) (pgx.Tx, error)
}

type Service struct {
	db       DB
	queries  *dbgen.Queries
	document pgtype.UUID
	scoped   bool
}

func NewService(db DB) *Service { return &Service{db: db, queries: dbgen.New(db)} }

// ForDocument returns an independent scope; the shared service is never mutated.
func (s *Service) ForDocument(id pgtype.UUID) *Service {
	scoped := *s
	scoped.document = id
	scoped.scoped = true
	return &scoped
}

func (s *Service) Get(ctx context.Context, owner, project pgtype.UUID) (json.RawMessage, error) {
	if s.scoped {
		var spec json.RawMessage
		err := s.db.QueryRow(ctx, `SELECT d.spec FROM documents d JOIN projects p ON p.id=d.project_id
			WHERE d.id=$1 AND d.project_id=$2 AND p.owner_id=$3`, s.document, project, owner).Scan(&spec)
		return spec, err
	}
	doc, err := s.queries.GetDocumentByProjectAndOwner(ctx, dbgen.GetDocumentByProjectAndOwnerParams{ProjectID: project, OwnerID: owner})
	return doc.Spec, err
}

func (s *Service) Save(ctx context.Context, owner, project pgtype.UUID, baseRevision int32, raw json.RawMessage) (json.RawMessage, error) {
	next, err := Parse(raw)
	if err != nil {
		return nil, err
	}
	if baseRevision < 1 || next.Revision != baseRevision {
		return nil, &InvalidDocument{"spec.revision must equal baseRevision (at least 1)."}
	}
	return s.commit(ctx, owner, project, baseRevision, func(Spec) (Spec, error) { return next, nil })
}

// commit is the single transaction boundary for full saves and scoped edits.
// build runs against the locked current document, without external I/O.
func (s *Service) commit(ctx context.Context, owner, project pgtype.UUID, baseRevision int32, build func(Spec) (Spec, error)) (json.RawMessage, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(context.Background())
	spec, err := s.CommitTx(ctx, tx, owner, project, baseRevision, build)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return spec, nil
}

// CommitTx is the document write path for callers that must commit a document
// revision atomically with their own records. It applies the same locking,
// validation, lock rules and version history as every other document write;
// the caller owns the transaction and commits it.
func (s *Service) CommitTx(ctx context.Context, tx pgx.Tx, owner, project pgtype.UUID, baseRevision int32, build func(Spec) (Spec, error)) (json.RawMessage, error) {
	q := s.queries.WithTx(tx)
	var err error
	// All document writers take locks in this order, including future restores.
	if _, err := q.LockProjectByIDAndOwner(ctx, dbgen.LockProjectByIDAndOwnerParams{ID: project, OwnerID: owner}); err != nil {
		return nil, err
	}
	var doc dbgen.Document
	if s.scoped {
		err = tx.QueryRow(ctx, `SELECT id, project_id, revision, spec, created_at, updated_at
			FROM documents WHERE id=$1 AND project_id=$2 FOR UPDATE`, s.document, project).
			Scan(&doc.ID, &doc.ProjectID, &doc.Revision, &doc.Spec, &doc.CreatedAt, &doc.UpdatedAt)
	} else {
		var row dbgen.LockDocumentByProjectRow
		row, err = q.LockDocumentByProject(ctx, project)
		if err == nil {
			doc = dbgen.Document{
				ID:        row.ID,
				ProjectID: row.ProjectID,
				Revision:  row.Revision,
				Spec:      row.Spec,
				CreatedAt: row.CreatedAt,
				UpdatedAt: row.UpdatedAt,
			}
		}
	}
	if err != nil {
		return nil, err
	}
	if doc.Revision != baseRevision {
		return nil, &Conflict{doc.Revision}
	}
	if doc.Revision == math.MaxInt32 {
		return nil, &InvalidDocument{"Document has reached the maximum revision."}
	}
	previous, err := Parse(doc.Spec)
	if err != nil {
		return nil, fmt.Errorf("stored document is invalid: %v", err)
	}
	if previous.DocumentID != doc.ID || previous.Revision != doc.Revision {
		return nil, fmt.Errorf("stored document identity/revision differs from its row")
	}
	next, err := build(previous)
	if err != nil {
		return nil, err
	}
	candidate, err := json.Marshal(next)
	if err != nil {
		return nil, err
	}
	next, err = Parse(candidate)
	if err != nil {
		return nil, err
	}
	if doc.ID != next.DocumentID || next.Revision != baseRevision {
		return nil, &InvalidDocument{"Document identity/revision must match the current document."}
	}
	if err := ValidateLocks(previous, next); err != nil {
		return nil, err
	}
	if err := validateDocumentAssets(ctx, q, owner, project, doc.ID, next); err != nil {
		return nil, err
	}
	next.Revision = doc.Revision + 1
	encoded, err := json.Marshal(next)
	if err != nil {
		return nil, err
	}
	// Bind the write to the exact locked row, even on the legacy project route.
	var saved dbgen.Document
	err = tx.QueryRow(ctx, `UPDATE documents d SET revision=d.revision+1, spec=$1, updated_at=statement_timestamp()
		FROM projects p WHERE d.id=$2 AND d.project_id=$3 AND p.id=d.project_id AND p.owner_id=$4 AND d.revision=$5
		RETURNING d.id,d.project_id,d.revision,d.spec,d.created_at,d.updated_at`, encoded, doc.ID, project, owner, baseRevision).
		Scan(&saved.ID, &saved.ProjectID, &saved.Revision, &saved.Spec, &saved.CreatedAt, &saved.UpdatedAt)
	if err != nil {
		return nil, err
	}
	if _, err := q.CreateDocumentVersion(ctx, dbgen.CreateDocumentVersionParams{DocumentID: saved.ID, Revision: saved.Revision, Spec: saved.Spec}); err != nil {
		return nil, err
	}
	if err := q.TouchProject(ctx, project); err != nil {
		return nil, err
	}
	return saved.Spec, nil
}

func validateDocumentAssets(ctx context.Context, q *dbgen.Queries, owner, project, document pgtype.UUID, next Spec) error {
	assets := make([]pgtype.UUID, 0)
	seenAssets := make(map[pgtype.UUID]bool)
	for _, element := range next.Elements {
		if element["kind"] != "image" {
			continue
		}
		if rawVersion, ok := element["imageVersionId"].(string); ok {
			var versionID pgtype.UUID
			if err := versionID.Scan(rawVersion); err != nil {
				return &InvalidDocument{"Invalid image version ID."}
			}
			version, err := q.GetImageVersion(ctx, dbgen.GetImageVersionParams{
				OwnerID: owner, ProjectID: project, DocumentID: document, VersionID: versionID,
			})
			if errors.Is(err, pgx.ErrNoRows) || (err == nil && element["assetId"] != version.AssetID.String()) {
				return &InvalidDocument{"Image version must belong to this document and match the image asset."}
			}
			if err != nil {
				return err
			}
		}
		if element["assetId"] == nil {
			continue
		}
		var asset pgtype.UUID
		if err := asset.Scan(element["assetId"].(string)); err != nil {
			return &InvalidDocument{"Invalid image asset ID."}
		}
		if !seenAssets[asset] {
			seenAssets[asset] = true
			assets = append(assets, asset)
		}
	}
	if len(assets) > 0 {
		owned, err := q.GetAssetsForDocument(ctx, dbgen.GetAssetsForDocumentParams{AssetIds: assets, ProjectID: project})
		if err != nil {
			return err
		}
		if len(owned) != len(assets) {
			return &InvalidDocument{"Image assets must exist and belong to this project."}
		}
	}
	return nil
}
