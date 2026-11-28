package db

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const migrationLockName = "sweetlife:schema-migrations"

type migration struct {
	version string
	source  string
}

func ApplyMigrations(ctx context.Context, pool *pgxpool.Pool) (applied int, err error) {
	if pool == nil {
		return 0, errors.New("database pool is required")
	}

	migrations, err := loadMigrations(Migrations())
	if err != nil {
		return 0, err
	}

	conn, err := pool.Acquire(ctx)
	if err != nil {
		return 0, fmt.Errorf("acquire migration connection: %w", err)
	}
	defer conn.Release()

	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock(hashtextextended($1, 0))", migrationLockName); err != nil {
		return 0, fmt.Errorf("lock database migrations: %w", err)
	}
	defer func() {
		unlockCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if _, unlockErr := conn.Exec(unlockCtx, "SELECT pg_advisory_unlock(hashtextextended($1, 0))", migrationLockName); unlockErr != nil {
			err = errors.Join(err, fmt.Errorf("unlock database migrations: %w", unlockErr))
		}
	}()

	if _, err := conn.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version text PRIMARY KEY,
			applied_at timestamptz NOT NULL DEFAULT now()
		)
	`); err != nil {
		return 0, fmt.Errorf("create migration ledger: %w", err)
	}

	for _, current := range migrations {
		var alreadyApplied bool
		if err := conn.QueryRow(ctx,
			"SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = $1)",
			current.version,
		).Scan(&alreadyApplied); err != nil {
			return applied, fmt.Errorf("check migration %s: %w", current.version, err)
		}
		if alreadyApplied {
			continue
		}

		tx, err := conn.Begin(ctx)
		if err != nil {
			return applied, fmt.Errorf("begin migration %s: %w", current.version, err)
		}
		if _, err = tx.Exec(ctx, current.source, pgx.QueryExecModeSimpleProtocol); err != nil {
			return applied, rollbackMigration(ctx, tx, fmt.Errorf("execute migration %s: %w", current.version, err))
		}
		if _, err = tx.Exec(ctx, "INSERT INTO schema_migrations (version) VALUES ($1)", current.version); err != nil {
			return applied, rollbackMigration(ctx, tx, fmt.Errorf("record migration %s: %w", current.version, err))
		}
		if err = tx.Commit(ctx); err != nil {
			return applied, fmt.Errorf("commit migration %s: %w", current.version, err)
		}
		applied++
	}

	return applied, nil
}

func loadMigrations(files fs.FS) ([]migration, error) {
	entries, err := fs.ReadDir(files, "migrations")
	if err != nil {
		return nil, fmt.Errorf("read embedded migrations: %w", err)
	}

	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() && strings.EqualFold(path.Ext(entry.Name()), ".sql") {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	if len(names) == 0 {
		return nil, errors.New("no SQL migrations found")
	}

	migrations := make([]migration, 0, len(names))
	for _, name := range names {
		source, err := fs.ReadFile(files, path.Join("migrations", name))
		if err != nil {
			return nil, fmt.Errorf("read migration %s: %w", name, err)
		}
		if strings.TrimSpace(string(source)) == "" {
			return nil, fmt.Errorf("migration %s is empty", name)
		}
		migrations = append(migrations, migration{version: name, source: string(source)})
	}

	return migrations, nil
}

func rollbackMigration(ctx context.Context, tx pgx.Tx, cause error) error {
	if err := tx.Rollback(ctx); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
		return errors.Join(cause, fmt.Errorf("rollback failed: %w", err))
	}
	return cause
}
