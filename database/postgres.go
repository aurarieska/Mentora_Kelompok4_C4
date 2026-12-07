package database

import (
	"context"
	"fmt"
	"net"
	"net/url"

	"github.com/jackc/pgx/v5/pgxpool"

	"mentora/config"
)

func NewPool(ctx context.Context) (*pgxpool.Pool, error) {
	dsn := (&url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(config.GetEnv("DB_USER", "postgres"), config.GetEnv("DB_PASSWORD", "")),
		Host:     net.JoinHostPort(config.GetEnv("DB_HOST", "localhost"), config.GetEnv("DB_PORT", "5432")),
		Path:     "/" + config.GetEnv("DB_NAME", "mentora"),
		RawQuery: "sslmode=" + config.GetEnv("DB_SSLMODE", "disable"),
	}).String()

	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse db config: %w", err)
	}

	maxConns := config.GetEnvInt("DB_MAX_CONNS", 10)
	if maxConns <= 0 {
		maxConns = 10
	}
	cfg.MaxConns = int32(maxConns)

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create db pool: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping db: %w", err)
	}

	return pool, nil
}
