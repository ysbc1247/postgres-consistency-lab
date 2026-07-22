package database

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const defaultPort = "54329"

func OpenPool(ctx context.Context) (*pgxpool.Pool, error) {
	config, err := pgxpool.ParseConfig(connectionURL())
	if err != nil {
		return nil, fmt.Errorf("parse database configuration: %w", err)
	}
	config.MaxConns = 80
	config.MinConns = 2
	config.MaxConnIdleTime = 5 * time.Minute

	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("create connection pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return pool, nil
}

func connectionURL() string {
	if value := os.Getenv("DATABASE_URL"); value != "" {
		return value
	}

	user := envOrDefault("PGUSER", "lab")
	password := envOrDefault("PGPASSWORD", "lab")
	host := envOrDefault("PGHOST", "localhost")
	port := envOrDefault("PGPORT", defaultPort)
	database := envOrDefault("PGDATABASE", "consistency_lab")

	return (&url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(user, password),
		Host:     host + ":" + port,
		Path:     database,
		RawQuery: "sslmode=disable",
	}).String()
}

func envOrDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
