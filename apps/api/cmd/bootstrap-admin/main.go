package main

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"os"
	"strings"
	"time"

	"github.com/enochdongbo/sweetlife-web/apps/api/internal/auth"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

const (
	bootstrapLockClass = 917532940
	bootstrapLockID    = 1
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("Initial platform administrator provisioned. Sign in and complete MFA enrollment.")
}

func run() error {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("load local environment: %w", err)
	}
	databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if databaseURL == "" {
		return errors.New("DATABASE_URL is required")
	}
	fullName := strings.TrimSpace(os.Getenv("SWEETLIFE_BOOTSTRAP_NAME"))
	emailAddress := strings.ToLower(strings.TrimSpace(os.Getenv("SWEETLIFE_BOOTSTRAP_EMAIL")))
	password := os.Getenv("SWEETLIFE_BOOTSTRAP_PASSWORD")
	if fullName == "" || len(fullName) > 160 || !validEmail(emailAddress) {
		return errors.New("a valid bootstrap name and email are required")
	}
	if err := auth.ValidatePassword(password); err != nil {
		return fmt.Errorf("bootstrap password is invalid: %w", err)
	}
	if err := os.Unsetenv("SWEETLIFE_BOOTSTRAP_PASSWORD"); err != nil {
		return errors.New("could not clear the bootstrap password from the process environment")
	}
	passwordHash, err := auth.HashPassword(password)
	if err != nil {
		return fmt.Errorf("hash bootstrap password: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return errors.New("invalid database configuration")
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		return errors.New("database is unavailable")
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin administrator provisioning: %w", err)
	}
	defer rollback(ctx, tx)
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1, $2)", bootstrapLockClass, bootstrapLockID); err != nil {
		return fmt.Errorf("lock administrator provisioning: %w", err)
	}

	var exists bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM users WHERE platform_role = 'super_admin')
	`).Scan(&exists); err != nil {
		return fmt.Errorf("check existing platform administrator: %w", err)
	}
	if exists {
		return errors.New("a platform administrator already exists; bootstrap is one-time")
	}

	var userID string
	err = tx.QueryRow(ctx, `
		SELECT id::text
		FROM users
		WHERE lower(email) = lower($1)
		FOR UPDATE
	`, emailAddress).Scan(&userID)
	switch {
	case err == nil:
		_, err = tx.Exec(ctx, `
			UPDATE users
			SET full_name = $2, password_hash = $3, platform_role = 'super_admin',
			    email_verified_at = COALESCE(email_verified_at, now()),
			    is_active = true, updated_at = now()
			WHERE id = $1
		`, userID, fullName, passwordHash)
	case errors.Is(err, pgx.ErrNoRows):
		err = tx.QueryRow(ctx, `
			INSERT INTO users (full_name, email, password_hash, platform_role, email_verified_at)
			VALUES ($1, $2, $3, 'super_admin', now())
			RETURNING id::text
		`, fullName, emailAddress, passwordHash).Scan(&userID)
	default:
		return fmt.Errorf("find bootstrap account: %w", err)
	}
	if err != nil {
		return fmt.Errorf("save bootstrap account: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_log (actor_user_id, action, entity_type, entity_id, after_values)
		VALUES ($1, 'platform.super_admin.bootstrapped', 'user', $1,
		        '{"platformRole":"super_admin"}'::jsonb)
	`, userID); err != nil {
		return fmt.Errorf("record administrator provisioning: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit administrator provisioning: %w", err)
	}
	return nil
}

func validEmail(value string) bool {
	if value == "" || len(value) > 320 || strings.ContainsAny(value, "\r\n") {
		return false
	}
	parsed, err := mail.ParseAddress(value)
	return err == nil && parsed.Address == value && strings.Contains(value, "@")
}

func rollback(ctx context.Context, tx pgx.Tx) {
	if err := tx.Rollback(ctx); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
		fmt.Fprintln(os.Stderr, "warning: administrator transaction rollback failed")
	}
}
