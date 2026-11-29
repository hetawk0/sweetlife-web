package identity

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func (repo *Repository) UpdateProfile(ctx context.Context, userID, fullName string) error {
	tx, err := repo.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin profile update: %w", err)
	}
	defer tx.Rollback(ctx)

	var previousName string
	err = tx.QueryRow(ctx, `
		SELECT full_name FROM users
		WHERE id = $1 AND is_active
		FOR UPDATE
	`, userID).Scan(&previousName)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("load account profile: %w", err)
	}
	if previousName == fullName {
		if err := tx.Commit(ctx); err != nil {
			return fmt.Errorf("commit unchanged account profile: %w", err)
		}
		return nil
	}
	if _, err := tx.Exec(ctx, `
		UPDATE users SET full_name = $2, updated_at = now()
		WHERE id = $1
	`, userID, fullName); err != nil {
		return fmt.Errorf("update account profile: %w", err)
	}
	before, err := json.Marshal(map[string]string{"fullName": previousName})
	if err != nil {
		return fmt.Errorf("encode previous account profile: %w", err)
	}
	after, err := json.Marshal(map[string]string{"fullName": fullName})
	if err != nil {
		return fmt.Errorf("encode updated account profile: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_log
			(actor_user_id, action, entity_type, entity_id, before_values, after_values)
		VALUES ($1, 'user.profile.updated', 'user', $1, $2, $3)
	`, userID, before, after); err != nil {
		return fmt.Errorf("record account profile update: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit account profile update: %w", err)
	}
	return nil
}

func (repo *Repository) ChangePassword(
	ctx context.Context,
	userID, expectedHash, passwordHash, currentSessionID, recipient string,
	sealedPayload []byte,
	idempotencyKey string,
) error {
	if recipient == "" {
		if len(sealedPayload) != 0 || idempotencyKey != "" {
			return errors.New("password notification details are incomplete")
		}
	} else if len(sealedPayload) == 0 || idempotencyKey == "" {
		return errors.New("password notification details are incomplete")
	}
	tx, err := repo.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin account password change: %w", err)
	}
	defer tx.Rollback(ctx)

	var currentHash string
	err = tx.QueryRow(ctx, `
		SELECT password_hash FROM users
		WHERE id = $1 AND is_active
		FOR UPDATE
	`, userID).Scan(&currentHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("load account password: %w", err)
	}
	if currentHash != expectedHash {
		return ErrInvalidCredentials
	}
	if _, err := tx.Exec(ctx, `
		UPDATE users SET password_hash = $2, updated_at = now()
		WHERE id = $1
	`, userID, passwordHash); err != nil {
		return fmt.Errorf("update account password: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE auth_sessions SET revoked_at = COALESCE(revoked_at, now())
		WHERE user_id = $1 AND id <> $2 AND revoked_at IS NULL
	`, userID, currentSessionID); err != nil {
		return fmt.Errorf("revoke other sessions after password change: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE password_reset_tokens SET consumed_at = COALESCE(consumed_at, now())
		WHERE user_id = $1 AND consumed_at IS NULL
	`, userID); err != nil {
		return fmt.Errorf("invalidate password reset tokens after password change: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE auth_challenges SET consumed_at = COALESCE(consumed_at, now())
		WHERE user_id = $1 AND consumed_at IS NULL
	`, userID); err != nil {
		return fmt.Errorf("invalidate authentication challenges after password change: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_log
			(actor_user_id, action, entity_type, entity_id, before_values, after_values)
		VALUES ($1, 'user.password.changed', 'user', $1, '{"passwordSet":true}', '{"passwordSet":true}')
	`, userID); err != nil {
		return fmt.Errorf("record account password change: %w", err)
	}
	if recipient != "" {
		if _, err := tx.Exec(ctx, `
			INSERT INTO email_outbox
				(category, template_key, recipient_email, payload_enc, idempotency_key)
			VALUES ('account_security', 'security_notice', $1, $2, $3)
			ON CONFLICT (idempotency_key) DO NOTHING
		`, recipient, sealedPayload, idempotencyKey); err != nil {
			return fmt.Errorf("enqueue password change notice: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit account password change: %w", err)
	}
	return nil
}

func (repo *Repository) CreateEmailChange(
	ctx context.Context,
	userID, oldEmail, newEmail string,
	tokenHash []byte,
	expiresAt time.Time,
	verificationPayload []byte,
	verificationKey string,
	oldNoticePayload []byte,
	oldNoticeKey string,
) error {
	if userID == "" || len(tokenHash) != 32 || !expiresAt.After(time.Now()) ||
		len(verificationPayload) == 0 || verificationKey == "" ||
		(oldEmail == "" && (len(oldNoticePayload) != 0 || oldNoticeKey != "")) ||
		(oldEmail != "" && (len(oldNoticePayload) == 0 || oldNoticeKey == "")) {
		return ErrInvalidAccount
	}
	tx, err := repo.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin email change request: %w", err)
	}
	defer tx.Rollback(ctx)

	var currentEmail string
	err = tx.QueryRow(ctx, `
		SELECT COALESCE(email, '') FROM users
		WHERE id = $1 AND is_active
		FOR UPDATE
	`, userID).Scan(&currentEmail)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("load current account email: %w", err)
	}
	if currentEmail != oldEmail {
		return ErrInvalidAccount
	}
	var emailExists bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM users
			WHERE lower(email) = lower($1) AND id <> $2
		)
	`, newEmail, userID).Scan(&emailExists); err != nil {
		return fmt.Errorf("check requested account email: %w", err)
	}
	if emailExists {
		return ErrAccountExists
	}
	if _, err := tx.Exec(ctx, `
		UPDATE email_change_tokens SET consumed_at = now()
		WHERE consumed_at IS NULL AND expires_at <= now()
	`); err != nil {
		return fmt.Errorf("expire old email change requests: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE email_change_tokens SET consumed_at = now()
		WHERE user_id = $1 AND consumed_at IS NULL
	`, userID); err != nil {
		return fmt.Errorf("replace previous email change request: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO email_change_tokens (
			token_hash, user_id, old_email, new_email,
			old_notification_payload_enc, old_notification_idempotency_key, expires_at
		)
		VALUES ($1, $2, $3, $4, NULLIF($5, ''::bytea), NULLIF($6, ''), $7)
	`, tokenHash, userID, oldEmail, newEmail, oldNoticePayload, oldNoticeKey, expiresAt); err != nil {
		var postgresError *pgconn.PgError
		if errors.As(err, &postgresError) && postgresError.Code == "23505" {
			return ErrAccountExists
		}
		return fmt.Errorf("save email change request: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO email_outbox (
			category, template_key, recipient_email, payload_enc, idempotency_key
		)
		VALUES ('account_security', 'email_change_verification', $1, $2, $3)
	`, newEmail, verificationPayload, verificationKey); err != nil {
		return fmt.Errorf("enqueue email change verification: %w", err)
	}
	before, err := json.Marshal(map[string]string{"email": oldEmail})
	if err != nil {
		return fmt.Errorf("encode previous email audit values: %w", err)
	}
	after, err := json.Marshal(map[string]string{"pendingEmail": newEmail})
	if err != nil {
		return fmt.Errorf("encode pending email audit values: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_log
			(actor_user_id, action, entity_type, entity_id, before_values, after_values)
		VALUES ($1, 'user.email.change_requested', 'user', $1, $2, $3)
	`, userID, before, after); err != nil {
		return fmt.Errorf("record email change request: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit email change request: %w", err)
	}
	return nil
}

func (repo *Repository) CompleteEmailChange(ctx context.Context, tokenHash []byte) error {
	if len(tokenHash) != 32 {
		return ErrEmailChangeInvalid
	}
	tx, err := repo.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin email change verification: %w", err)
	}
	defer tx.Rollback(ctx)

	var userID string
	err = tx.QueryRow(ctx, `
		SELECT user_id::text FROM email_change_tokens WHERE token_hash = $1
	`, tokenHash).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrEmailChangeInvalid
	}
	if err != nil {
		return fmt.Errorf("find email change account: %w", err)
	}
	err = tx.QueryRow(ctx, `
		SELECT id::text FROM users WHERE id = $1 AND is_active FOR UPDATE
	`, userID).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrEmailChangeInvalid
	}
	if err != nil {
		return fmt.Errorf("lock email change account: %w", err)
	}

	var oldEmail, newEmail, oldNoticeKey string
	var oldNoticePayload []byte
	err = tx.QueryRow(ctx, `
		SELECT old_email, new_email,
		       COALESCE(t.old_notification_payload_enc, ''::bytea),
		       COALESCE(t.old_notification_idempotency_key, '')
		FROM email_change_tokens t
		WHERE token_hash = $1 AND user_id = $2
		  AND consumed_at IS NULL AND expires_at > now()
		FOR UPDATE
	`, tokenHash, userID).Scan(&oldEmail, &newEmail, &oldNoticePayload, &oldNoticeKey)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrEmailChangeInvalid
	}
	if err != nil {
		return fmt.Errorf("validate email change token: %w", err)
	}
	result, err := tx.Exec(ctx, `
		UPDATE users SET email = $2, email_verified_at = now(), updated_at = now()
		WHERE id = $1 AND COALESCE(email, '') = $3
	`, userID, newEmail, oldEmail)
	if err != nil {
		var postgresError *pgconn.PgError
		if errors.As(err, &postgresError) && postgresError.Code == "23505" {
			return ErrAccountExists
		}
		return fmt.Errorf("verify new account email: %w", err)
	}
	if result.RowsAffected() != 1 {
		return ErrEmailChangeInvalid
	}
	if _, err := tx.Exec(ctx, `
		UPDATE email_change_tokens SET consumed_at = now()
		WHERE user_id = $1 AND consumed_at IS NULL
	`, userID); err != nil {
		return fmt.Errorf("consume email change token: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE auth_sessions SET revoked_at = COALESCE(revoked_at, now())
		WHERE user_id = $1 AND revoked_at IS NULL
	`, userID); err != nil {
		return fmt.Errorf("revoke sessions after email change: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE password_reset_tokens SET consumed_at = COALESCE(consumed_at, now())
		WHERE user_id = $1 AND consumed_at IS NULL
	`, userID); err != nil {
		return fmt.Errorf("invalidate password reset tokens after email change: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE auth_challenges SET consumed_at = COALESCE(consumed_at, now())
		WHERE user_id = $1 AND consumed_at IS NULL
	`, userID); err != nil {
		return fmt.Errorf("invalidate authentication challenges after email change: %w", err)
	}
	before, err := json.Marshal(map[string]string{"email": oldEmail})
	if err != nil {
		return fmt.Errorf("encode previous email audit values: %w", err)
	}
	after, err := json.Marshal(map[string]string{"email": newEmail})
	if err != nil {
		return fmt.Errorf("encode verified email audit values: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_log
			(actor_user_id, action, entity_type, entity_id, before_values, after_values)
		VALUES ($1, 'user.email.changed', 'user', $1, $2, $3)
	`, userID, before, after); err != nil {
		return fmt.Errorf("record email change: %w", err)
	}
	if oldEmail != "" {
		if len(oldNoticePayload) == 0 || oldNoticeKey == "" {
			return errors.New("email change security notice is incomplete")
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO email_outbox (
				category, template_key, recipient_email, payload_enc, idempotency_key
			)
			VALUES ('account_security', 'security_notice', $1, $2, $3)
			ON CONFLICT (idempotency_key) DO NOTHING
		`, oldEmail, oldNoticePayload, oldNoticeKey); err != nil {
			return fmt.Errorf("enqueue email change security notice: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit verified email change: %w", err)
	}
	return nil
}
