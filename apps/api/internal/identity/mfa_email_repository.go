package identity

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/hetawk0/sweetlife-web/apps/api/internal/email"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/notifications"
	"github.com/jackc/pgx/v5"
)

func (repo *Repository) SetMFAEmailPayloadCipher(payloadCipher *notifications.PayloadCipher) {
	repo.mfaEmailPayloadCipher = payloadCipher
}

func (repo *Repository) GetMFAEmailOptions(ctx context.Context, challengeHash []byte) (MFAEmailOptions, error) {
	var eligible, sent bool
	err := repo.pool.QueryRow(ctx, `
		SELECT (
			u.platform_role = 'super_admin'
			AND u.email IS NOT NULL AND length(trim(u.email)) > 0
			AND u.email_verified_at IS NOT NULL
		), c.mfa_email_code_hash IS NOT NULL
		FROM auth_challenges c
		JOIN users u ON u.id = c.user_id
		WHERE c.token_hash = $1 AND c.purpose = 'mfa_login'
		  AND c.consumed_at IS NULL AND c.expires_at > now()
		  AND c.attempts < 10 AND u.is_active
	`, challengeHash).Scan(&eligible, &sent)
	if errors.Is(err, pgx.ErrNoRows) {
		return MFAEmailOptions{}, ErrUnauthenticated
	}
	if err != nil {
		return MFAEmailOptions{}, fmt.Errorf("read MFA email backup options: %w", err)
	}
	return MFAEmailOptions{
		Available: eligible && repo.mfaEmailPayloadCipher != nil,
		Requested: eligible && sent,
	}, nil
}

func (repo *Repository) QueueMFAEmailCode(
	ctx context.Context,
	challengeHash, codeHash []byte,
	code string,
) (bool, error) {
	if repo.mfaEmailPayloadCipher == nil {
		return false, ErrMFAEmailUnavailable
	}
	if len(challengeHash) != 32 || len(codeHash) != 32 || !isSixDigitOTP(code) {
		return false, ErrInvalidMFA
	}

	tx, err := repo.pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("begin MFA email code request: %w", err)
	}
	defer rollback(ctx, tx)

	var fullName, recipient, role string
	var emailVerified, sent bool
	err = tx.QueryRow(ctx, `
		SELECT u.full_name, COALESCE(u.email, ''), u.platform_role,
		       u.email_verified_at IS NOT NULL, c.mfa_email_code_hash IS NOT NULL
		FROM auth_challenges c
		JOIN users u ON u.id = c.user_id
		WHERE c.token_hash = $1 AND c.purpose = 'mfa_login'
		  AND c.consumed_at IS NULL AND c.expires_at > now()
		  AND c.attempts < 10 AND u.is_active
		FOR UPDATE OF c, u
	`, challengeHash).Scan(&fullName, &recipient, &role, &emailVerified, &sent)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, ErrUnauthenticated
	}
	if err != nil {
		return false, fmt.Errorf("load MFA email code recipient: %w", err)
	}
	if role != "super_admin" || !emailVerified || recipient == "" {
		return false, ErrForbidden
	}
	if sent {
		if err := tx.Commit(ctx); err != nil {
			return false, fmt.Errorf("commit existing MFA email code request: %w", err)
		}
		return false, nil
	}

	idempotencyKey := "mfa-login-email:" + hex.EncodeToString(challengeHash)
	payload, err := json.Marshal(email.TemplateData{Name: fullName, Code: code})
	if err != nil {
		return false, fmt.Errorf("encode MFA email code: %w", err)
	}
	sealedPayload, err := repo.mfaEmailPayloadCipher.Seal(payload, notifications.PayloadContext{
		Category: "account_security", TemplateKey: "mfa_login_code",
		RecipientEmail: recipient, IdempotencyKey: idempotencyKey,
	})
	if err != nil {
		return false, fmt.Errorf("encrypt MFA email code: %w", err)
	}

	tag, err := tx.Exec(ctx, `
		UPDATE auth_challenges
		SET mfa_email_code_hash = $2, mfa_email_code_requested_at = now()
		WHERE token_hash = $1 AND mfa_email_code_hash IS NULL
	`, challengeHash, codeHash)
	if err != nil {
		return false, fmt.Errorf("save MFA email code hash: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return false, ErrUnauthenticated
	}
	tag, err = tx.Exec(ctx, `
		INSERT INTO email_outbox (
			category, template_key, recipient_email, payload_enc, idempotency_key
		)
		VALUES ('account_security', 'mfa_login_code', $1, $2, $3)
		ON CONFLICT (idempotency_key) DO NOTHING
	`, recipient, sealedPayload, idempotencyKey)
	if err != nil {
		return false, fmt.Errorf("enqueue MFA email code: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return false, errors.New("MFA email code outbox entry already exists")
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("commit MFA email code request: %w", err)
	}
	return true, nil
}

func (repo *Repository) ConsumeMFAEmailCode(
	ctx context.Context,
	challengeHash, codeHash []byte,
) (bool, error) {
	var userID string
	err := repo.pool.QueryRow(ctx, `
		UPDATE auth_challenges c
		SET consumed_at = now()
		FROM users u
		WHERE c.token_hash = $1 AND c.user_id = u.id
		  AND c.purpose = 'mfa_login' AND c.consumed_at IS NULL
		  AND c.expires_at > now() AND c.attempts < 10
		  AND c.mfa_email_code_hash = $2
		  AND c.mfa_email_code_requested_at > now() - interval '10 minutes'
		  AND c.mfa_email_code_attempts < 5
		  AND u.platform_role = 'super_admin' AND u.is_active
		  AND u.email_verified_at IS NOT NULL
		RETURNING c.user_id::text
	`, challengeHash, codeHash).Scan(&userID)
	if err == nil {
		return true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return false, fmt.Errorf("verify MFA email code: %w", err)
	}

	if _, err := repo.pool.Exec(ctx, `
		UPDATE auth_challenges c
		SET mfa_email_code_attempts = mfa_email_code_attempts + 1
		FROM users u
		WHERE c.token_hash = $1 AND c.user_id = u.id
		  AND c.purpose = 'mfa_login' AND c.consumed_at IS NULL
		  AND c.expires_at > now() AND c.attempts < 10
		  AND c.mfa_email_code_hash IS NOT NULL
		  AND c.mfa_email_code_requested_at > now() - interval '10 minutes'
		  AND c.mfa_email_code_attempts < 5
		  AND u.platform_role = 'super_admin' AND u.is_active
		  AND u.email_verified_at IS NOT NULL
	`, challengeHash); err != nil {
		return false, fmt.Errorf("record invalid MFA email code attempt: %w", err)
	}
	return false, nil
}
