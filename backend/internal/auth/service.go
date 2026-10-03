package auth

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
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
	pool    *pgxpool.Pool
	queries *dbgen.Queries
}

func NewService(pool *pgxpool.Pool) *Service {
	var q *dbgen.Queries
	if pool != nil {
		q = dbgen.New(pool)
	}
	return &Service{pool: pool, queries: q}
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

	user, err := s.queries.CreateUser(ctx, dbgen.CreateUserParams{
		Email:        cleanEmail,
		PasswordHash: string(hash),
		DisplayName:  cleanDisplayName,
		Status:       "active",
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" { // unique_violation
			return nil, "", time.Time{}, ErrEmailExists
		}
		return nil, "", time.Time{}, fmt.Errorf("create user: %w", err)
	}

	rawToken, tokenHash, err := GenerateToken()
	if err != nil {
		return nil, "", time.Time{}, fmt.Errorf("generate token: %w", err)
	}

	expiresAt := time.Now().Add(SessionTTL)
	_, err = s.queries.CreateSession(ctx, dbgen.CreateSessionParams{
		UserID:    user.ID,
		TokenHash: tokenHash,
		ExpiresAt: pgtype.Timestamptz{Time: expiresAt, Valid: true},
	})
	if err != nil {
		return nil, "", time.Time{}, fmt.Errorf("create session: %w", err)
	}

	userIDVal, _ := user.ID.Value()
	idStr, _ := userIDVal.(string)

	return &UserResponse{
		ID:          idStr,
		Email:       user.Email,
		DisplayName: user.DisplayName,
	}, rawToken, expiresAt, nil
}

// Login authenticates credentials and issues a new session token.
func (s *Service) Login(ctx context.Context, email, password string) (*UserResponse, string, time.Time, error) {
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

	// Verify account status
	if user.Status != "active" {
		return nil, "", time.Time{}, ErrAccountDisabled
	}

	rawToken, tokenHash, err := GenerateToken()
	if err != nil {
		return nil, "", time.Time{}, fmt.Errorf("generate token: %w", err)
	}

	expiresAt := time.Now().Add(SessionTTL)
	_, err = s.queries.CreateSession(ctx, dbgen.CreateSessionParams{
		UserID:    user.ID,
		TokenHash: tokenHash,
		ExpiresAt: pgtype.Timestamptz{Time: expiresAt, Valid: true},
	})
	if err != nil {
		return nil, "", time.Time{}, fmt.Errorf("create session: %w", err)
	}

	// Update last login timestamp
	_ = s.queries.UpdateUserLastLogin(ctx, user.ID)

	userIDVal, _ := user.ID.Value()
	idStr, _ := userIDVal.(string)

	return &UserResponse{
		ID:          idStr,
		Email:       user.Email,
		DisplayName: user.DisplayName,
	}, rawToken, expiresAt, nil
}

// ValidateSession verifies the raw token from the cookie against PostgreSQL.
func (s *Service) ValidateSession(ctx context.Context, rawToken string) (*UserResponse, pgtype.UUID, error) {
	var emptyUUID pgtype.UUID
	if rawToken == "" || s.queries == nil {
		return nil, emptyUUID, ErrUnauthenticated
	}

	tokenHash := HashToken(rawToken)
	row, err := s.queries.GetSessionWithUserByTokenHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, emptyUUID, ErrUnauthenticated
		}
		return nil, emptyUUID, fmt.Errorf("query session: %w", err)
	}

	if row.UserStatus != "active" {
		return nil, emptyUUID, ErrAccountDisabled
	}

	idVal, _ := row.UserIDFromUser.Value()
	idStr, _ := idVal.(string)

	return &UserResponse{
		ID:          idStr,
		Email:       row.Email,
		DisplayName: row.DisplayName,
	}, row.UserIDFromUser, nil
}

// Logout revokes the session from the database.
func (s *Service) Logout(ctx context.Context, rawToken string) error {
	if rawToken == "" || s.queries == nil {
		return nil
	}
	tokenHash := HashToken(rawToken)
	return s.queries.DeleteSessionByTokenHash(ctx, tokenHash)
}
