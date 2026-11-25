package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	generated "github.com/nimbalkar/supportbot/internal/store/db"
)

var ErrInvalidCredentials = errors.New("invalid credentials")
var ErrAccountDisabled = errors.New("account disabled")

type UserStore interface {
	GetUserByUsername(ctx context.Context, username string) (generated.User, error)
	GetUserByID(ctx context.Context, id pgtype.UUID) (generated.User, error)
	RevokeToken(ctx context.Context, arg generated.RevokeTokenParams) error
	IsTokenRevoked(ctx context.Context, jti string) (bool, error)
}

type LoginResult struct {
	Token     string
	Claims    AdminClaims
	UserID    string
	Username  string
	TenantID  string
	ExpiresAt time.Time
}

type Service struct {
	users    UserStore
	verifier *PasetoVerifier
	issuer   string
	lifetime time.Duration
}

func NewService(users UserStore, verifier *PasetoVerifier, issuer string, lifetime time.Duration) *Service {
	return &Service{users: users, verifier: verifier, issuer: issuer, lifetime: lifetime}
}

func (s *Service) Login(ctx context.Context, username, password string) (LoginResult, error) {
	normalized, err := NormalizeUsername(username)
	if err != nil {
		return LoginResult{}, ErrInvalidCredentials
	}
	user, err := s.users.GetUserByUsername(ctx, normalized)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return LoginResult{}, ErrInvalidCredentials
		}
		return LoginResult{}, fmt.Errorf("lookup user")
	}
	if user.Status != "active" {
		return LoginResult{}, ErrAccountDisabled
	}
	if !VerifyPassword(password, user.PasswordHash) {
		return LoginResult{}, ErrInvalidCredentials
	}
	tenantID := uuid.UUID(user.TenantID.Bytes).String()
	token, claims, err := s.verifier.Issue(uuid.UUID(user.ID.Bytes).String(), tenantID, s.issuer, s.lifetime)
	if err != nil {
		return LoginResult{}, fmt.Errorf("issue session")
	}
	return LoginResult{
		Token:     token,
		Claims:    claims,
		UserID:    uuid.UUID(user.ID.Bytes).String(),
		Username:  user.Username,
		TenantID:  tenantID,
		ExpiresAt: time.Unix(claims.Expires, 0).UTC(),
	}, nil
}

func (s *Service) Me(ctx context.Context, claims AdminClaims) (LoginResult, error) {
	userID, err := uuid.Parse(claims.Subject)
	if err != nil {
		return LoginResult{}, ErrInvalidCredentials
	}
	user, err := s.users.GetUserByID(ctx, pgtype.UUID{Bytes: [16]byte(userID), Valid: true})
	if err != nil {
		return LoginResult{}, ErrInvalidCredentials
	}
	if user.Status != "active" {
		return LoginResult{}, ErrAccountDisabled
	}
	tenantID := uuid.UUID(user.TenantID.Bytes).String()
	if tenantID != claims.TenantID {
		return LoginResult{}, ErrInvalidCredentials
	}
	revoked, err := s.users.IsTokenRevoked(ctx, claims.JTI)
	if err != nil {
		return LoginResult{}, fmt.Errorf("check session")
	}
	if revoked {
		return LoginResult{}, ErrInvalidCredentials
	}
	return LoginResult{
		UserID:    userID.String(),
		Username:  user.Username,
		TenantID:  tenantID,
		ExpiresAt: time.Unix(claims.Expires, 0).UTC(),
	}, nil
}

func (s *Service) Logout(ctx context.Context, claims AdminClaims) error {
	userID, err := uuid.Parse(claims.Subject)
	if err != nil {
		return ErrInvalidCredentials
	}
	expiresAt := pgtype.Timestamptz{Time: time.Unix(claims.Expires, 0).UTC(), Valid: true}
	return s.users.RevokeToken(ctx, generated.RevokeTokenParams{
		Jti:       claims.JTI,
		UserID:    pgtype.UUID{Bytes: [16]byte(userID), Valid: true},
		ExpiresAt: expiresAt,
	})
}
