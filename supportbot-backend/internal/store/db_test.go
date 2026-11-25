package store

import (
	"strings"
	"testing"
)

func TestDatabaseConfigFromEnv(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://supportbot:test@localhost:5432/supportbot?sslmode=disable")
	t.Setenv("DB_MAX_CONNS", "25")
	t.Setenv("DB_MIN_CONNS", "2")

	cfg, err := DatabaseConfigFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MaxConns != 25 || cfg.MinConns != 2 {
		t.Fatalf("unexpected pool limits: %+v", cfg)
	}
}

func TestDatabaseConfigRequiresURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	_, err := DatabaseConfigFromEnv()
	if err == nil || !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Fatalf("expected DATABASE_URL error, got %v", err)
	}
}

func TestDatabaseConfigRejectsInvalidLimits(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://localhost/test")
	t.Setenv("DB_MAX_CONNS", "no")
	t.Setenv("DB_MIN_CONNS", "0")

	_, err := DatabaseConfigFromEnv()
	if err == nil {
		t.Fatal("expected invalid DB_MAX_CONNS error")
	}
}
