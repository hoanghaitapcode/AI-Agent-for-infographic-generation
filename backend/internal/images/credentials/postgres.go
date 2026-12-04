package credentials

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgresStore persists encrypted credentials. All keyed reads and mutations
// are scoped by owner in SQL. List deliberately never fetches ciphertext.
type PostgresStore struct{ pool *pgxpool.Pool }

func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

var _ Store = (*PostgresStore)(nil)

func (s *PostgresStore) Create(ctx context.Context, r Record) error {
	if s == nil || s.pool == nil {
		return ErrUnavailable
	}
	id, owner, ok := postgresIDs(r.Metadata.OwnerID, r.Metadata.ID)
	if !ok {
		return ErrInput
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO public.image_credentials
			(id, owner_id, provider, label, ciphertext, key_version, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`, id, owner, string(r.Metadata.Provider), r.Metadata.Label, r.Ciphertext, r.KeyVersion, r.Metadata.CreatedAt)
	if err != nil {
		return ErrUnavailable
	}
	return nil
}

func (s *PostgresStore) Get(ctx context.Context, ownerID, credentialID string) (Record, error) {
	if s == nil || s.pool == nil {
		return Record{}, ErrUnavailable
	}
	id, owner, ok := postgresIDs(ownerID, credentialID)
	if !ok {
		return Record{}, ErrNotFound
	}

	var r Record
	var provider string
	var revoked pgtype.Timestamptz
	err := s.pool.QueryRow(ctx, `
		SELECT provider, label, created_at, revoked_at, ciphertext, key_version
		  FROM public.image_credentials
		 WHERE owner_id = $1 AND id = $2
	`, owner, id).Scan(&provider, &r.Metadata.Label, &r.Metadata.CreatedAt, &revoked, &r.Ciphertext, &r.KeyVersion)
	if errors.Is(err, pgx.ErrNoRows) {
		return Record{}, ErrNotFound
	}
	if err != nil {
		return Record{}, ErrUnavailable
	}
	r.Metadata.ID, r.Metadata.OwnerID, r.Metadata.Provider = id.String(), owner.String(), Provider(provider)
	normalizeTimes(&r.Metadata, revoked)
	return r, nil
}

func (s *PostgresStore) List(ctx context.Context, ownerID string) ([]Metadata, error) {
	if s == nil || s.pool == nil {
		return nil, ErrUnavailable
	}
	owner, ok := postgresID(ownerID)
	if !ok {
		return nil, ErrInput
	}

	rows, err := s.pool.Query(ctx, `
		SELECT id, provider, label, created_at, revoked_at
		  FROM public.image_credentials
		 WHERE owner_id = $1
		 ORDER BY created_at DESC, id DESC
	`, owner)
	if err != nil {
		return nil, ErrUnavailable
	}
	defer rows.Close()

	out := make([]Metadata, 0)
	for rows.Next() {
		var m Metadata
		var id pgtype.UUID
		var provider string
		var revoked pgtype.Timestamptz
		if err := rows.Scan(&id, &provider, &m.Label, &m.CreatedAt, &revoked); err != nil {
			return nil, ErrUnavailable
		}
		m.ID, m.OwnerID, m.Provider = id.String(), owner.String(), Provider(provider)
		normalizeTimes(&m, revoked)
		out = append(out, m)
	}
	if rows.Err() != nil {
		return nil, ErrUnavailable
	}
	return out, nil
}

func (s *PostgresStore) Revoke(ctx context.Context, ownerID, credentialID string, at time.Time) error {
	if s == nil || s.pool == nil {
		return ErrUnavailable
	}
	id, owner, ok := postgresIDs(ownerID, credentialID)
	if !ok {
		return ErrNotFound
	}

	tag, err := s.pool.Exec(ctx, `
		UPDATE public.image_credentials
		   SET revoked_at = coalesce(revoked_at, $3)
		 WHERE owner_id = $1 AND id = $2
	`, owner, id, at)
	if err != nil {
		return ErrUnavailable
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func postgresIDs(ownerID, id string) (pgtype.UUID, pgtype.UUID, bool) {
	credential, credOK := postgresID(id)
	owner, ownerOK := postgresID(ownerID)
	return credential, owner, credOK && ownerOK
}

func postgresID(value string) (pgtype.UUID, bool) {
	var id pgtype.UUID
	// Canonical inputs are required because the IDs are also authenticated
	// during decryption and PostgreSQL normalizes their display form.
	ok := len(value) == 36 && id.Scan(value) == nil && id.Valid && id.Bytes != [16]byte{} && id.String() == value
	return id, ok
}

func normalizeTimes(m *Metadata, revoked pgtype.Timestamptz) {
	m.CreatedAt = m.CreatedAt.UTC()
	if revoked.Valid {
		at := revoked.Time.UTC()
		m.RevokedAt = &at
	}
}
