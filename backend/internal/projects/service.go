package projects

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/billing"
	"infocraft.local/api/internal/platform/dbgen"
)

type DB interface {
	dbgen.DBTX
	Begin(context.Context) (pgx.Tx, error)
}

type Service struct {
	db      DB
	queries *dbgen.Queries
	billing *billing.Service
}

func NewService(db DB) *Service { return &Service{db: db, queries: dbgen.New(db)} }

func (s *Service) SetBilling(wallet *billing.Service) { s.billing = wallet }

type Project struct {
	ID        pgtype.UUID `json:"id"`
	Name      string      `json:"name"`
	CreatedAt time.Time   `json:"createdAt"`
	UpdatedAt time.Time   `json:"updatedAt"`
}

type Created struct {
	Project  Project         `json:"project"`
	Document json.RawMessage `json:"document"`
}

var ErrInvalidName = errors.New("project name must contain 1–120 characters")

func dto(row dbgen.Project) Project {
	return Project{row.ID, row.Name, row.CreatedAt.Time.UTC(), row.UpdatedAt.Time.UTC()}
}

func (s *Service) Create(ctx context.Context, owner pgtype.UUID, name string) (Created, error) {
	name = strings.TrimSpace(name)
	if !utf8.ValidString(name) || utf8.RuneCountInString(name) < 1 || utf8.RuneCountInString(name) > 120 || strings.ContainsRune(name, 0) {
		return Created{}, ErrInvalidName
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return Created{}, err
	}
	defer tx.Rollback(context.Background())
	q := s.queries.WithTx(tx)
	project, err := q.CreateProject(ctx, dbgen.CreateProjectParams{OwnerID: owner, Name: name})
	if err != nil {
		return Created{}, err
	}
	id := pgtype.UUID{Valid: true}
	if _, err := rand.Read(id.Bytes[:]); err != nil {
		return Created{}, err
	}
	id.Bytes[6] = (id.Bytes[6] & 0x0f) | 0x40
	id.Bytes[8] = (id.Bytes[8] & 0x3f) | 0x80
	spec, err := json.Marshal(map[string]any{
		"schemaVersion": 1, "documentId": id, "revision": 1,
		"canvas":   map[string]any{"width": 1080, "height": 1440, "backgroundColor": "#FFFFFF"},
		"theme":    map[string]any{"fontFamily": "Noto Sans", "primaryColor": "#126B5E"},
		"elements": []any{},
	})
	if err != nil {
		return Created{}, err
	}
	document, err := q.CreateDocument(ctx, dbgen.CreateDocumentParams{ID: id, ProjectID: project.ID, Spec: spec})
	if err != nil {
		return Created{}, err
	}
	if _, err := q.CreateDocumentVersion(ctx, dbgen.CreateDocumentVersionParams{
		DocumentID: document.ID, Revision: document.Revision, Spec: document.Spec,
	}); err != nil {
		return Created{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Created{}, err
	}
	return Created{dto(project), document.Spec}, nil
}

func (s *Service) List(ctx context.Context, owner pgtype.UUID, limit, offset int32) ([]Project, error) {
	rows, err := s.queries.ListProjectsByOwner(ctx, dbgen.ListProjectsByOwnerParams{OwnerID: owner, PageLimit: limit, PageOffset: offset})
	if err != nil {
		return nil, err
	}
	items := make([]Project, 0, len(rows))
	for _, row := range rows {
		items = append(items, dto(row))
	}
	return items, nil
}

func (s *Service) Get(ctx context.Context, owner, id pgtype.UUID) (Project, error) {
	row, err := s.queries.GetProjectByIDAndOwner(ctx, dbgen.GetProjectByIDAndOwnerParams{ID: id, OwnerID: owner})
	return dto(row), err
}

func (s *Service) Preview(ctx context.Context, owner, id pgtype.UUID) (json.RawMessage, error) {
	return s.queries.GetProjectPreview(ctx, dbgen.GetProjectPreviewParams{ProjectID: id, OwnerID: owner})
}

func (s *Service) Delete(ctx context.Context, owner, id pgtype.UUID) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.Background())
	q := s.queries.WithTx(tx)
	// Lock the project as image reservation and batch admission do. Nothing
	// may open a new hold between the guard and the cascading deletion.
	if _, err := q.LockProjectByIDAndOwner(ctx, dbgen.LockProjectByIDAndOwnerParams{ID: id, OwnerID: owner}); err != nil {
		return err
	}
	if err := s.billing.CheckDelete(ctx, tx, id, pgtype.UUID{}); err != nil {
		return err
	}
	if _, err := q.DeleteProjectByIDAndOwner(ctx, dbgen.DeleteProjectByIDAndOwnerParams{ID: id, OwnerID: owner}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
