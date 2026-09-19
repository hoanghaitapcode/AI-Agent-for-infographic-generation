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
	"infocraft.local/api/internal/platform/dbgen"
)

type DB interface {
	dbgen.DBTX
	Begin(context.Context) (pgx.Tx, error)
}

type Service struct {
	db      DB
	queries *dbgen.Queries
}

func NewService(db DB) *Service { return &Service{db: db, queries: dbgen.New(db)} }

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

func (s *Service) Delete(ctx context.Context, owner, id pgtype.UUID) error {
	_, err := s.queries.DeleteProjectByIDAndOwner(ctx, dbgen.DeleteProjectByIDAndOwnerParams{ID: id, OwnerID: owner})
	return err
}

func (s *Service) Document(ctx context.Context, owner, id pgtype.UUID) (json.RawMessage, error) {
	row, err := s.queries.GetDocumentByProjectAndOwner(ctx, dbgen.GetDocumentByProjectAndOwnerParams{ProjectID: id, OwnerID: owner})
	return row.Spec, err
}
