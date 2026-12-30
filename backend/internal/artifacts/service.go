// Package artifacts exposes documents as individually named project artifacts.
package artifacts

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
	"infocraft.local/api/internal/layouts"
	"infocraft.local/api/internal/platform/dbgen"
)

type DB interface {
	dbgen.DBTX
	Begin(context.Context) (pgx.Tx, error)
}

type Service struct {
	db      DB
	billing *billing.Service
}

func NewService(db DB) *Service { return &Service{db: db} }

func (s *Service) SetBilling(wallet *billing.Service) { s.billing = wallet }

type Metadata struct {
	layouts.Selection
	ID             pgtype.UUID  `json:"id"`
	ProjectID      pgtype.UUID  `json:"projectId"`
	Name           string       `json:"name"`
	Prompt         string       `json:"prompt"`
	Revision       int32        `json:"revision"`
	CreatedAt      time.Time    `json:"createdAt"`
	UpdatedAt      time.Time    `json:"updatedAt"`
	PreviewAssetID *pgtype.UUID `json:"previewAssetId,omitempty"`
}

type Result struct {
	Artifact Metadata        `json:"artifact"`
	Document json.RawMessage `json:"document"`
}

// Input fields are optional on create; PATCH requires at least one field.
// Prompt is a draft and never changes the document revision or version history.
type Input struct {
	DraftStyle *string `json:"styleId,omitempty"`
	layouts.Selection
	Name   *string `json:"name,omitempty"`
	Prompt *string `json:"prompt,omitempty"`
}

var (
	ErrInvalidName   = errors.New("artifact name must contain 1-120 characters")
	ErrInvalidPrompt = errors.New("artifact prompt must contain at most 10000 characters")
	ErrEmptyPatch    = errors.New("provide name or prompt")
)

func validate(input Input) (Input, error) {
	if input.DraftStyle != nil {
		input.StyleID = *input.DraftStyle
	}
	if input.Prompt == nil && input.Selection != (layouts.Selection{}) {
		return input, ErrInvalidPrompt
	}
	if input.Name != nil {
		name := strings.TrimSpace(*input.Name)
		if !utf8.ValidString(name) || strings.ContainsRune(name, 0) || utf8.RuneCountInString(name) < 1 || utf8.RuneCountInString(name) > 120 {
			return input, ErrInvalidName
		}
		input.Name = &name
	}
	if input.Prompt != nil && (!utf8.ValidString(*input.Prompt) || strings.ContainsRune(*input.Prompt, 0) || !input.Accepts(*input.Prompt)) {
		return input, ErrInvalidPrompt
	}
	return input, nil
}

// Explicit projections keep this package independent of generated document models.
const columns = `d.id, d.project_id, d.name, d.last_prompt, d.last_layout_id, d.last_variant_id, d.last_style_id, d.revision, d.created_at, d.updated_at, d.spec`

func scan(row interface{ Scan(...any) error }) (Result, error) {
	var result Result
	m := &result.Artifact
	err := row.Scan(&m.ID, &m.ProjectID, &m.Name, &m.Prompt, &m.LayoutID, &m.VariantID, &m.StyleID, &m.Revision, &m.CreatedAt, &m.UpdatedAt, &result.Document)
	if err != nil {
		return Result{}, err
	}
	m.CreatedAt, m.UpdatedAt = m.CreatedAt.UTC(), m.UpdatedAt.UTC()
	var spec struct {
		Elements []struct {
			Kind    string `json:"kind"`
			AssetID string `json:"assetId"`
		} `json:"elements"`
	}
	if json.Unmarshal(result.Document, &spec) == nil {
		for _, element := range spec.Elements {
			var id pgtype.UUID
			if element.Kind == "image" && len(element.AssetID) == 36 && id.Scan(element.AssetID) == nil && id.Bytes != [16]byte{} {
				m.PreviewAssetID = &id
				break
			}
		}
	}
	return result, nil
}

func (s *Service) List(ctx context.Context, owner, project pgtype.UUID) ([]Metadata, error) {
	// Check the project separately so an empty project is distinguishable from a
	// missing or unauthorized one. The query also checks ownership on every row.
	var id pgtype.UUID
	if err := s.db.QueryRow(ctx, `SELECT id FROM public.projects WHERE id=$1 AND owner_id=$2`, project, owner).Scan(&id); err != nil {
		return nil, err
	}
	rows, err := s.db.Query(ctx, `SELECT `+columns+` FROM public.documents d JOIN public.projects p ON p.id=d.project_id WHERE p.id=$1 AND p.owner_id=$2 ORDER BY d.updated_at DESC, d.id`, project, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]Metadata, 0)
	for rows.Next() {
		result, err := scan(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, result.Artifact)
	}
	return items, rows.Err()
}

func (s *Service) Get(ctx context.Context, owner, project, artifact pgtype.UUID) (Result, error) {
	return scan(s.db.QueryRow(ctx, `SELECT `+columns+` FROM public.documents d JOIN public.projects p ON p.id=d.project_id WHERE p.id=$1 AND p.owner_id=$2 AND d.id=$3`, project, owner, artifact))
}

// Every write locks the owning project before touching a document, matching
// other project-scoped writers and serializing with project deletion.
func (s *Service) lock(ctx context.Context, owner, project pgtype.UUID) (pgx.Tx, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	var id pgtype.UUID
	if err := tx.QueryRow(ctx, `SELECT id FROM public.projects WHERE id=$1 AND owner_id=$2 FOR UPDATE`, project, owner).Scan(&id); err != nil {
		_ = tx.Rollback(context.Background())
		return nil, err
	}
	return tx, nil
}

func (s *Service) Create(ctx context.Context, owner, project pgtype.UUID, input Input) (Result, error) {
	// Invalid input is reported before the project lookup, as it always has been.
	if _, err := validate(input); err != nil {
		return Result{}, err
	}
	tx, err := s.lock(ctx, owner, project)
	if err != nil {
		return Result{}, err
	}
	defer tx.Rollback(context.Background())
	result, err := CreateTx(ctx, tx, project, input)
	if err != nil {
		return Result{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Result{}, err
	}
	return result, nil
}

// CreateTx inserts an artifact and its first version inside the caller's
// transaction, so several artifacts can be allocated atomically with other
// records. The caller must already hold the owning project's row lock.
func CreateTx(ctx context.Context, tx pgx.Tx, project pgtype.UUID, input Input) (Result, error) {
	input, err := validate(input)
	if err != nil {
		return Result{}, err
	}
	name, prompt := "Artifact", ""
	if input.Name != nil {
		name = *input.Name
	}
	if input.Prompt != nil {
		prompt = *input.Prompt
	}
	id := pgtype.UUID{Valid: true}
	if _, err := rand.Read(id.Bytes[:]); err != nil {
		return Result{}, err
	}
	id.Bytes[6], id.Bytes[8] = (id.Bytes[6]&0x0f)|0x40, (id.Bytes[8]&0x3f)|0x80
	spec, err := json.Marshal(map[string]any{
		"schemaVersion": 1, "documentId": id, "revision": 1,
		"canvas": map[string]any{"width": 1080, "height": 1440, "backgroundColor": "#FFFFFF"},
		"theme":  map[string]any{"fontFamily": "Noto Sans", "primaryColor": "#126B5E"}, "elements": []any{},
	})
	if err != nil {
		return Result{}, err
	}
	result, err := scan(tx.QueryRow(ctx, `INSERT INTO public.documents AS d (id,project_id,name,last_prompt,spec,last_layout_id,last_variant_id,last_style_id) VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING `+columns, id, project, name, prompt, spec, input.LayoutID, input.VariantID, input.StyleID))
	if err != nil {
		return Result{}, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO public.document_versions (document_id,revision,spec) VALUES ($1,1,$2)`, id, spec); err != nil {
		return Result{}, err
	}
	return result, nil
}

func (s *Service) Update(ctx context.Context, owner, project, artifact pgtype.UUID, input Input) (Metadata, error) {
	if input.Name == nil && input.Prompt == nil {
		return Metadata{}, ErrEmptyPatch
	}
	input, err := validate(input)
	if err != nil {
		return Metadata{}, err
	}
	tx, err := s.lock(ctx, owner, project)
	if err != nil {
		return Metadata{}, err
	}
	defer tx.Rollback(context.Background())
	result, err := scan(tx.QueryRow(ctx, `UPDATE public.documents AS d SET name=COALESCE($3,name), last_prompt=COALESCE($4,last_prompt), last_layout_id=CASE WHEN $4::text IS NULL THEN last_layout_id ELSE $5 END, last_variant_id=CASE WHEN $4::text IS NULL THEN last_variant_id ELSE $6 END, last_style_id=COALESCE($7,last_style_id), updated_at=clock_timestamp() WHERE project_id=$1 AND id=$2 RETURNING `+columns, project, artifact, input.Name, input.Prompt, input.LayoutID, input.VariantID, input.DraftStyle))
	if err != nil {
		return Metadata{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Metadata{}, err
	}
	return result.Artifact, nil
}

func (s *Service) Delete(ctx context.Context, owner, project, artifact pgtype.UUID) error {
	tx, err := s.lock(ctx, owner, project)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.Background())
	if err := s.billing.CheckDelete(ctx, tx, project, artifact); err != nil {
		return err
	}
	var id pgtype.UUID
	if err := tx.QueryRow(ctx, `DELETE FROM public.documents WHERE project_id=$1 AND id=$2 RETURNING id`, project, artifact).Scan(&id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
