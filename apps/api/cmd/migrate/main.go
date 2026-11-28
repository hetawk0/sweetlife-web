package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"time"

	"github.com/enochdongbo/sweetlife-web/apps/api/internal/config"
	"github.com/enochdongbo/sweetlife-web/db"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

func main() {
	if err := run(); err != nil {
		slog.Error("database migration failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if cfg.DatabaseURL == "" {
		return errors.New("DATABASE_URL must be configured before running migrations")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return errors.New("invalid database configuration")
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		return err
	}

	applied, err := db.ApplyMigrations(ctx, pool)
	if err != nil {
		return err
	}
	slog.Info("database migrations complete", "applied", applied)
	return nil
}
