package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/nimbalkar/supportbot/internal/auth"
	"github.com/nimbalkar/supportbot/internal/config"
	"github.com/nimbalkar/supportbot/internal/store"
	generated "github.com/nimbalkar/supportbot/internal/store/db"
)

func main() {
	username := flag.String("username", "", "normalized username")
	tenantIDText := flag.String("tenant-id", "", "tenant UUID")
	flag.Parse()

	normalized, err := auth.NormalizeUsername(*username)
	if err != nil {
		fmt.Fprintf(os.Stderr, "invalid username: %v\n", err)
		os.Exit(1)
	}
	password := os.Getenv("PROVISION_PASSWORD")
	passwordHash, err := auth.HashPassword(password)
	if err != nil {
		fmt.Fprintf(os.Stderr, "invalid password: %v\n", err)
		os.Exit(1)
	}
	tenantID, err := uuid.Parse(*tenantIDText)
	if err != nil {
		fmt.Fprintln(os.Stderr, "tenant-id must be a valid UUID")
		os.Exit(1)
	}
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "configuration error: %v\n", err)
		os.Exit(1)
	}
	dbConfig, err := store.DatabaseConfigFromEnv()
	if err != nil {
		fmt.Fprintf(os.Stderr, "database configuration error: %v\n", err)
		os.Exit(1)
	}
	ctx := context.Background()
	database, err := store.OpenDatabase(ctx, dbConfig)
	if err != nil {
		fmt.Fprintf(os.Stderr, "database error: %v\n", err)
		os.Exit(1)
	}
	defer database.Close()
	repository := store.NewRepository(database)
	user, err := repository.CreateUser(ctx, generated.CreateUserParams{
		TenantID:     pgtype.UUID{Bytes: [16]byte(tenantID), Valid: true},
		Username:     normalized,
		PasswordHash: passwordHash,
		Status:       "active",
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "account provisioning failed\n")
		os.Exit(1)
	}
	_ = cfg
	fmt.Printf("Provisioned admin user %s for tenant %s\n", user.Username, *tenantIDText)
}
