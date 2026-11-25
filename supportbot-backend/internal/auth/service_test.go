package auth

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	generated "github.com/nimbalkar/supportbot/internal/store/db"
)

type mockUserStore struct {
	user    generated.User
	err     error
	revoked bool
}

func (m mockUserStore) GetUserByUsername(context.Context, string) (generated.User, error) {
	if m.err != nil {
		return generated.User{}, m.err
	}
	return m.user, nil
}

func (m mockUserStore) GetUserByID(context.Context, pgtype.UUID) (generated.User, error) {
	return m.user, nil
}

func (m mockUserStore) RevokeToken(context.Context, generated.RevokeTokenParams) error { return nil }
func (m mockUserStore) IsTokenRevoked(context.Context, string) (bool, error)           { return m.revoked, nil }

func testAuthUser(t *testing.T, status string) generated.User {
	t.Helper()
	hash, err := HashPassword("correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	userID := uuid.MustParse("00000000-0000-4000-8000-000000000001")
	tenantID := uuid.MustParse("00000000-0000-4000-8000-000000000002")
	return generated.User{
		ID:           pgtype.UUID{Bytes: [16]byte(userID), Valid: true},
		TenantID:     pgtype.UUID{Bytes: [16]byte(tenantID), Valid: true},
		Username:     "admin",
		PasswordHash: hash,
		Status:       status,
	}
}

func TestLoginSuccessful(t *testing.T) {
	verifier, err := NewPasetoVerifier([]byte("0123456789abcdef0123456789abcdef"), "supportbot-admin")
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(mockUserStore{user: testAuthUser(t, "active")}, verifier, "supportbot-admin", 3600000000000)
	result, err := service.Login(context.Background(), " ADMIN ", "correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if result.Token == "" || result.Username != "admin" {
		t.Fatalf("unexpected login result: %+v", result)
	}
}

func TestLoginIncorrectPassword(t *testing.T) {
	verifier, _ := NewPasetoVerifier([]byte("0123456789abcdef0123456789abcdef"), "supportbot-admin")
	service := NewService(mockUserStore{user: testAuthUser(t, "active")}, verifier, "supportbot-admin", 3600000000000)
	if _, err := service.Login(context.Background(), "admin", "wrong password"); err != ErrInvalidCredentials {
		t.Fatalf("error = %v", err)
	}
}

func TestLoginUnknownUsername(t *testing.T) {
	verifier, _ := NewPasetoVerifier([]byte("0123456789abcdef0123456789abcdef"), "supportbot-admin")
	service := NewService(mockUserStore{err: pgx.ErrNoRows}, verifier, "supportbot-admin", 3600000000000)
	if _, err := service.Login(context.Background(), "missing", "correct horse battery"); err != ErrInvalidCredentials {
		t.Fatalf("error = %v", err)
	}
}

func TestLoginDisabledUser(t *testing.T) {
	verifier, _ := NewPasetoVerifier([]byte("0123456789abcdef0123456789abcdef"), "supportbot-admin")
	service := NewService(mockUserStore{user: testAuthUser(t, "disabled")}, verifier, "supportbot-admin", 3600000000000)
	if _, err := service.Login(context.Background(), "admin", "correct horse battery"); err != ErrAccountDisabled {
		t.Fatalf("error = %v", err)
	}
}
