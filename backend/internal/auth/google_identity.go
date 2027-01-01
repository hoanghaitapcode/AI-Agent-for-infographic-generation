package auth

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/platform/dbgen"
)

const googleIssuer = "https://accounts.google.com"

// A non-bcrypt value marks accounts that accept only federated sign-in.
const googleOnlyPasswordHash = "!disabled:google-only"

var (
	ErrOAuthLinkRequired       = errors.New("account link required")
	ErrGoogleLinkEmailMismatch = errors.New("google link email does not match")
	ErrGoogleIdentityConflict  = errors.New("google identity already linked")
)

func (s *Service) LoginOrRegisterOAuth(ctx context.Context, info GoogleUserInfo) (*UserResponse, string, time.Time, error) {
	if s.pool == nil {
		return nil, "", time.Time{}, ErrDatabaseUnavailable
	}
	email := strings.ToLower(strings.TrimSpace(info.Email))
	if !info.EmailVerified || email == "" || strings.TrimSpace(info.Sub) == "" {
		return nil, "", time.Time{}, ErrInvalidInput
	}
	identity := dbgen.GetOAuthUserIDParams{Issuer: googleIssuer, Subject: info.Sub}
	id, err := s.queries.GetOAuthUserID(ctx, identity)
	if errors.Is(err, pgx.ErrNoRows) {
		id, err = s.createGoogleUser(ctx, identity, email, info.Name)
		if uniqueViolation(err) {
			// Only the same external identity may recover from concurrent creation.
			id, err = s.queries.GetOAuthUserID(ctx, identity)
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, "", time.Time{}, ErrOAuthLinkRequired
			}
		}
	}
	if err != nil {
		return nil, "", time.Time{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, "", time.Time{}, err
	}
	defer tx.Rollback(ctx)
	q := s.queries.WithTx(tx)
	user, err := q.LockUserForAuthentication(ctx, id)
	if err != nil {
		return nil, "", time.Time{}, err
	}
	if user.Status != userActive {
		return nil, "", time.Time{}, ErrAccountDisabled
	}
	return commitLoginSession(ctx, tx, q, user)
}

func (s *Service) createGoogleUser(ctx context.Context, identity dbgen.GetOAuthUserIDParams, email, name string) (pgtype.UUID, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		name, _, _ = strings.Cut(email, "@")
	}
	if chars := []rune(name); len(chars) > 100 {
		name = string(chars[:100])
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return pgtype.UUID{}, err
	}
	defer tx.Rollback(ctx)
	q := s.queries.WithTx(tx)
	user, err := q.CreateUser(ctx, dbgen.CreateUserParams{
		Email: email, PasswordHash: googleOnlyPasswordHash, DisplayName: name, Status: userActive,
	})
	if err != nil {
		return pgtype.UUID{}, err
	}
	if err := q.CreateOAuthIdentity(ctx, dbgen.CreateOAuthIdentityParams{
		Issuer: identity.Issuer, Subject: identity.Subject, UserID: user.ID,
	}); err != nil {
		return pgtype.UUID{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return pgtype.UUID{}, err
	}
	return user.ID, nil
}

func linkGoogleIdentity(ctx context.Context, q *dbgen.Queries, userID pgtype.UUID, subject string) error {
	created, err := q.CreateOAuthIdentityIfUnlinked(ctx, dbgen.CreateOAuthIdentityIfUnlinkedParams{
		Issuer: googleIssuer, Subject: subject, UserID: userID,
	})
	if err != nil || created != 0 {
		return err
	}
	linkedID, err := q.GetOAuthUserID(ctx, dbgen.GetOAuthUserIDParams{
		Issuer: googleIssuer, Subject: subject,
	})
	if errors.Is(err, pgx.ErrNoRows) || err == nil && linkedID != userID {
		return ErrGoogleIdentityConflict
	}
	return err
}

func uniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
