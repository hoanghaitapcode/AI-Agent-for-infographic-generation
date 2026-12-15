package auth

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
	"infocraft.local/api/internal/platform/dbgen"
)

var (
	ErrInvalidCredentials  = errors.New("invalid email or password")
	ErrAccountDisabled     = errors.New("account is disabled")
	ErrEmailExists         = errors.New("email already registered")
	ErrInvalidInput        = errors.New("invalid input")
	ErrUnauthenticated     = errors.New("unauthenticated")
	ErrDatabaseUnavailable = errors.New("database unavailable")
)

type UserResponse struct {
	ID          string `json:"id"`
	Email       string `json:"email"`
	DisplayName string `json:"displayName"`
}

type Service struct {
	pool        *pgxpool.Pool
	queries     *dbgen.Queries
	sessionRepo SessionRepository
}

func NewService(pool *pgxpool.Pool) *Service {
	var q *dbgen.Queries
	var repo SessionRepository
	if pool != nil {
		q = dbgen.New(pool)
		repo = NewPGXSessionRepository(pool)
	}
	return &Service{pool: pool, queries: q, sessionRepo: repo}
}

func NewServiceWithSessionRepo(pool *pgxpool.Pool, repo SessionRepository) *Service {
	var q *dbgen.Queries
	if pool != nil {
		q = dbgen.New(pool)
	}
	return &Service{pool: pool, queries: q, sessionRepo: repo}
}

func (s *Service) SetSessionRepository(repo SessionRepository) {
	s.sessionRepo = repo
}

// ValidateRegisterInput validates the user registration inputs.
func ValidateRegisterInput(email, password, displayName string) (cleanEmail, cleanDisplayName string, err error) {
	cleanEmail = strings.ToLower(strings.TrimSpace(email))
	cleanDisplayName = strings.TrimSpace(displayName)

	if len(cleanEmail) < 3 || len(cleanEmail) > 320 {
		return "", "", fmt.Errorf("%w: email length must be between 3 and 320 characters", ErrInvalidInput)
	}
	if _, err := mail.ParseAddress(cleanEmail); err != nil {
		return "", "", fmt.Errorf("%w: invalid email address format", ErrInvalidInput)
	}
	if len(password) < 8 || len(password) > 72 {
		return "", "", fmt.Errorf("%w: password length must be between 8 and 72 characters", ErrInvalidInput)
	}
	if len(cleanDisplayName) < 1 || len(cleanDisplayName) > 100 {
		return "", "", fmt.Errorf("%w: display name length must be between 1 and 100 characters", ErrInvalidInput)
	}
	return cleanEmail, cleanDisplayName, nil
}

// Register creates a new user, hashes password via bcrypt, and provisions a session.
func (s *Service) Register(ctx context.Context, email, password, displayName string) (*UserResponse, string, time.Time, error) {
	if s.queries == nil {
		return nil, "", time.Time{}, ErrDatabaseUnavailable
	}

	cleanEmail, cleanDisplayName, err := ValidateRegisterInput(email, password, displayName)
	if err != nil {
		return nil, "", time.Time{}, err
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, "", time.Time{}, fmt.Errorf("hash password: %w", err)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, "", time.Time{}, err
	}
	defer tx.Rollback(ctx)
	q := s.queries.WithTx(tx)
	user, err := q.CreateUser(ctx, dbgen.CreateUserParams{
		Email:        cleanEmail,
		PasswordHash: string(hash),
		DisplayName:  cleanDisplayName,
		Status:       "active",
	})
	if err != nil {
		if uniqueViolation(err) {
			return nil, "", time.Time{}, ErrEmailExists
		}
		return nil, "", time.Time{}, fmt.Errorf("create user: %w", err)
	}

	return commitLoginSession(ctx, tx, q, user)
}

// Login authenticates credentials and issues a new session token.
func (s *Service) Login(ctx context.Context, email, password string) (*UserResponse, string, time.Time, error) {
	return s.login(ctx, email, password, nil)
}

func (s *Service) login(ctx context.Context, email, password string, link *googleLinkProof) (*UserResponse, string, time.Time, error) {
	if s.queries == nil {
		return nil, "", time.Time{}, ErrDatabaseUnavailable
	}

	cleanEmail := strings.ToLower(strings.TrimSpace(email))
	if cleanEmail == "" || password == "" {
		return nil, "", time.Time{}, ErrInvalidCredentials
	}

	user, err := s.queries.GetUserByEmail(ctx, cleanEmail)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, "", time.Time{}, ErrInvalidCredentials
		}
		return nil, "", time.Time{}, fmt.Errorf("query user: %w", err)
	}

	// Compare password hash
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return nil, "", time.Time{}, ErrInvalidCredentials
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, "", time.Time{}, err
	}
	defer tx.Rollback(ctx)
	q := s.queries.WithTx(tx)
	// A recovery that replaced the verified hash must win over an in-flight login.
	current, err := q.LockUserForAuthentication(ctx, user.ID)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && (current.Email != user.Email || current.PasswordHash != user.PasswordHash) {
		return nil, "", time.Time{}, ErrInvalidCredentials
	}
	if err != nil {
		return nil, "", time.Time{}, err
	}
	if current.Status != "active" {
		return nil, "", time.Time{}, ErrAccountDisabled
	}

	if link != nil {
		if cleanEmail != link.Email {
			return nil, "", time.Time{}, ErrGoogleLinkEmailMismatch
		}
		if err := linkGoogleIdentity(ctx, q, current.ID, link.Subject); err != nil {
			return nil, "", time.Time{}, err
		}
	}
	return commitLoginSession(ctx, tx, q, current)
}

func commitLoginSession(ctx context.Context, tx pgx.Tx, q *dbgen.Queries, user dbgen.User) (*UserResponse, string, time.Time, error) {
	rawToken, tokenHash, err := GenerateToken()
	if err != nil {
		return nil, "", time.Time{}, fmt.Errorf("generate token: %w", err)
	}

	expiresAt := time.Now().Add(SessionTTL)
	_, err = q.CreateSession(ctx, dbgen.CreateSessionParams{
		UserID:    user.ID,
		TokenHash: tokenHash,
		ExpiresAt: pgtype.Timestamptz{Time: expiresAt, Valid: true},
	})
	if err != nil {
		return nil, "", time.Time{}, fmt.Errorf("create session: %w", err)
	}

	if err := q.UpdateUserLastLogin(ctx, user.ID); err != nil {
		return nil, "", time.Time{}, fmt.Errorf("update last login: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, "", time.Time{}, fmt.Errorf("commit login: %w", err)
	}
	return &UserResponse{
		ID:          user.ID.String(),
		Email:       user.Email,
		DisplayName: user.DisplayName,
	}, rawToken, expiresAt, nil
}

// ValidateSession verifies the raw token from the cookie against the session repository.
func (s *Service) ValidateSession(ctx context.Context, rawToken string) (*UserResponse, pgtype.UUID, error) {
	var emptyUUID pgtype.UUID
	if rawToken == "" {
		return nil, emptyUUID, ErrUnauthenticated
	}
	if s.sessionRepo == nil {
		return nil, emptyUUID, ErrDependencyUnavailable
	}

	tokenHash := HashToken(rawToken)
	session, err := s.sessionRepo.Lookup(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, ErrSessionNotFound) {
			return nil, emptyUUID, ErrUnauthenticated
		}
		if errors.Is(err, ErrDependencyUnavailable) {
			return nil, emptyUUID, ErrDependencyUnavailable
		}
		return nil, emptyUUID, err
	}

	if session.UserStatus != "active" {
		return nil, emptyUUID, ErrAccountDisabled
	}

	return &UserResponse{
		ID:          session.UserIDStr,
		Email:       session.Email,
		DisplayName: session.DisplayName,
	}, session.UserID, nil
}

// Logout revokes the session from the database.
func (s *Service) Logout(ctx context.Context, rawToken string) error {
	if rawToken == "" {
		return nil
	}
	if s.sessionRepo == nil {
		return ErrDependencyUnavailable
	}
	tokenHash := HashToken(rawToken)
	err := s.sessionRepo.Revoke(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, ErrSessionNotFound) {
			return nil // idempotent deletion
		}
		if errors.Is(err, ErrDependencyUnavailable) {
			return ErrDependencyUnavailable
		}
		return err
	}
	return nil
}
