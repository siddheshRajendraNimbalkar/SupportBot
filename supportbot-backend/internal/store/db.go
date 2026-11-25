package store

import (
	"context"
	"fmt"
	"os"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Database struct {
	pool *pgxpool.Pool
}

type DatabaseConfig struct {
	URL      string
	MaxConns int32
	MinConns int32
}

func DatabaseConfigFromEnv() (DatabaseConfig, error) {
	cfg := DatabaseConfig{
		URL:      os.Getenv("DATABASE_URL"),
		MaxConns: 10,
		MinConns: 0,
	}
	if cfg.URL == "" {
		return DatabaseConfig{}, fmt.Errorf("DATABASE_URL is required")
	}
	if value := os.Getenv("DB_MAX_CONNS"); value != "" {
		n, err := strconv.ParseInt(value, 10, 32)
		if err != nil || n < 1 {
			return DatabaseConfig{}, fmt.Errorf("DB_MAX_CONNS must be a positive integer")
		}
		cfg.MaxConns = int32(n)
	}
	if value := os.Getenv("DB_MIN_CONNS"); value != "" {
		n, err := strconv.ParseInt(value, 10, 32)
		if err != nil || n < 0 {
			return DatabaseConfig{}, fmt.Errorf("DB_MIN_CONNS must be a non-negative integer")
		}
		cfg.MinConns = int32(n)
	}
	if cfg.MinConns > cfg.MaxConns {
		return DatabaseConfig{}, fmt.Errorf("DB_MIN_CONNS cannot exceed DB_MAX_CONNS")
	}
	return cfg, nil
}

func OpenDatabase(ctx context.Context, cfg DatabaseConfig) (*Database, error) {
	poolConfig, err := pgxpool.ParseConfig(cfg.URL)
	if err != nil {
		return nil, fmt.Errorf("parse database connection configuration")
	}
	poolConfig.MaxConns = cfg.MaxConns
	poolConfig.MinConns = cfg.MinConns

	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return nil, fmt.Errorf("initialize database connection pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return &Database{pool: pool}, nil
}

func (d *Database) Pool() *pgxpool.Pool {
	return d.pool
}

func (d *Database) Close() {
	if d != nil && d.pool != nil {
		d.pool.Close()
	}
}
