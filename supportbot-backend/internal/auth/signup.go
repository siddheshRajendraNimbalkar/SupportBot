package auth

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"
	generated "github.com/nimbalkar/supportbot/internal/store/db"
)

type SignupUserStore interface {
	UserStore
	CreateTenantWithInitialUser(ctx context.Context, tenantName, username, passwordHash string) (generated.Tenant, generated.User, error)
}

func (s *Service) Signup(ctx context.Context, tenantName, username, password string) (LoginResult, error) {
	store, ok := s.users.(SignupUserStore)
	if !ok {
		return LoginResult{}, fmt.Errorf("signup is not configured")
	}
	normalized, err := NormalizeUsername(username)
	if err != nil {
		return LoginResult{}, err
	}
	passwordHash, err := HashPassword(password)
	if err != nil {
		return LoginResult{}, err
	}
	tenantName = normalizeTenantName(tenantName)
	if tenantName == "" {
		return LoginResult{}, fmt.Errorf("tenant name is required")
	}
	_, _, err = store.CreateTenantWithInitialUser(ctx, tenantName, normalized, passwordHash)
	if err != nil {
		return LoginResult{}, fmt.Errorf("create tenant account")
	}
	return s.Login(ctx, normalized, password)
}

func normalizeTenantName(name string) string {
	name = trimSpaces(name)
	if len(name) > 120 {
		return name[:120]
	}
	return name
}

func trimSpaces(value string) string {
	for len(value) > 0 && (value[0] == ' ' || value[0] == '\t' || value[0] == '\r' || value[0] == '\n') {
		value = value[1:]
	}
	for len(value) > 0 && (value[len(value)-1] == ' ' || value[len(value)-1] == '\t' || value[len(value)-1] == '\r' || value[len(value)-1] == '\n') {
		value = value[:len(value)-1]
	}
	return value
}

var _ pgtype.UUID
