package auth

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/puddle/v2"
	"infocraft.local/api/internal/platform/dbgen"
)

var (
	ErrSessionNotFound       = errors.New("session not found")
	ErrDependencyUnavailable = errors.New("dependency unavailable")
)

// UnexpectedError wraps an internal unexpected error with private cause.
type UnexpectedError struct {
	cause error
}

func (e *UnexpectedError) Error() string {
	return "unexpected authentication error"
}

func (e *UnexpectedError) Unwrap() error {
	return e.cause
}

// SessionUser contains user and session data retrieved from storage.
type SessionUser struct {
	SessionID   string
	UserID      pgtype.UUID
	UserIDStr   string
	Email       string
	DisplayName string
	UserStatus  string
}

// SessionRepository is the seam for session lookup and revocation.
type SessionRepository interface {
	Lookup(ctx context.Context, tokenHash string) (*SessionUser, error)
	Revoke(ctx context.Context, tokenHash string) error
}

// ClassifyDBError classifies database errors into domain errors in a structured manner.
// It avoids brittle message string matching and inspects error types/codes.
func ClassifyDBError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrSessionNotFound
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return ErrDependencyUnavailable
	}
	if errors.Is(err, ErrDatabaseUnavailable) || errors.Is(err, ErrDependencyUnavailable) {
		return ErrDependencyUnavailable
	}
	if errors.Is(err, pgconn.ErrConnClosed) || errors.Is(err, puddle.ErrClosedPool) || errors.Is(err, puddle.ErrNotAvailable) {
		return ErrDependencyUnavailable
	}

	var netErr net.Error
	if errors.As(err, &netErr) {
		return ErrDependencyUnavailable
	}

	var connErr *pgconn.ConnectError
	if errors.As(err, &connErr) {
		return ErrDependencyUnavailable
	}

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		// Class 08: Connection Exception
		// Class 57: Operator Intervention (57P01 admin shutdown, 57P02 crash, 57P03 cannot connect now)
		// Class 53: Insufficient Resources (53300 too many connections)
		if strings.HasPrefix(pgErr.Code, "08") || strings.HasPrefix(pgErr.Code, "57") || strings.HasPrefix(pgErr.Code, "53") {
			return ErrDependencyUnavailable
		}
	}

	return &UnexpectedError{cause: err}
}

// PGXSessionRepository implements SessionRepository using pgx / pgxpool.
type PGXSessionRepository struct {
	pool    *pgxpool.Pool
	queries *dbgen.Queries
}

func NewPGXSessionRepository(pool *pgxpool.Pool) *PGXSessionRepository {
	var q *dbgen.Queries
	if pool != nil {
		q = dbgen.New(pool)
	}
	return &PGXSessionRepository{
		pool:    pool,
		queries: q,
	}
}

func (r *PGXSessionRepository) Lookup(ctx context.Context, tokenHash string) (*SessionUser, error) {
	if r.queries == nil {
		return nil, ErrDependencyUnavailable
	}

	row, err := r.queries.GetSessionWithUserByTokenHash(ctx, tokenHash)
	if err != nil {
		return nil, ClassifyDBError(err)
	}

	idVal, _ := row.UserIDFromUser.Value()
	idStr, _ := idVal.(string)

	return &SessionUser{
		SessionID:   uuidToString(row.SessionID),
		UserID:      row.UserIDFromUser,
		UserIDStr:   idStr,
		Email:       row.Email,
		DisplayName: row.DisplayName,
		UserStatus:  row.UserStatus,
	}, nil
}

func (r *PGXSessionRepository) Revoke(ctx context.Context, tokenHash string) error {
	if r.queries == nil {
		return ErrDependencyUnavailable
	}

	err := r.queries.DeleteSessionByTokenHash(ctx, tokenHash)
	if err != nil {
		return ClassifyDBError(err)
	}
	return nil
}

func uuidToString(u pgtype.UUID) string {
	if !u.Valid {
		return ""
	}
	src := u.Bytes
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		src[0:4], src[4:6], src[6:8], src[8:10], src[10:16])
}
