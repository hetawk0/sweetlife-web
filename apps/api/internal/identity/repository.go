package identity

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/hetawk0/sweetlife-web/apps/api/internal/auth"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/notifications"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool                  *pgxpool.Pool
	mfaEmailPayloadCipher *notifications.PayloadCipher
}

func NewRepository(pool *pgxpool.Pool) (*Repository, error) {
	if pool == nil {
		return nil, errors.New("identity database is required")
	}
	return &Repository{pool: pool}, nil
}

func (repo *Repository) FindUserByLogin(ctx context.Context, identifier string) (User, error) {
	var user User
	err := repo.pool.QueryRow(ctx, `
		SELECT id::text, full_name, COALESCE(email, ''), COALESCE(password_hash, ''),
		       platform_role, is_active, totp_enabled_at IS NOT NULL,
		       password_change_required
		FROM users
		WHERE CASE WHEN position('@' IN $1) > 0
			THEN lower(email) = lower($1)
			ELSE phone = $1
		END
	`, identifier).Scan(
		&user.ID,
		&user.FullName,
		&user.Email,
		&user.PasswordHash,
		&user.PlatformRole,
		&user.IsActive,
		&user.MFAEnabled,
		&user.PasswordChangeRequired,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrInvalidCredentials
	}
	if err != nil {
		return User{}, fmt.Errorf("find identity account: %w", err)
	}
	return user, nil
}

func (repo *Repository) FindUserByID(ctx context.Context, userID string) (User, error) {
	var user User
	err := repo.pool.QueryRow(ctx, `
		SELECT id::text, full_name, COALESCE(email, ''), COALESCE(password_hash, ''),
		       platform_role, is_active, totp_enabled_at IS NOT NULL,
		       password_change_required
		FROM users
		WHERE id = $1
	`, userID).Scan(
		&user.ID,
		&user.FullName,
		&user.Email,
		&user.PasswordHash,
		&user.PlatformRole,
		&user.IsActive,
		&user.MFAEnabled,
		&user.PasswordChangeRequired,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("find identity account: %w", err)
	}
	return user, nil
}

func (repo *Repository) FindUserByEmail(ctx context.Context, email string) (User, error) {
	var user User
	err := repo.pool.QueryRow(ctx, `
		SELECT id::text, full_name, COALESCE(email, ''), COALESCE(password_hash, ''),
		       platform_role, is_active, totp_enabled_at IS NOT NULL,
		       password_change_required
		FROM users
		WHERE lower(email) = lower($1)
	`, email).Scan(
		&user.ID, &user.FullName, &user.Email, &user.PasswordHash,
		&user.PlatformRole, &user.IsActive, &user.MFAEnabled,
		&user.PasswordChangeRequired,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("find account by email: %w", err)
	}
	return user, nil
}

func (repo *Repository) FindUserByGoogleSubject(ctx context.Context, subject string) (User, error) {
	var user User
	err := repo.pool.QueryRow(ctx, `
		SELECT u.id::text, u.full_name, COALESCE(u.email, ''), COALESCE(u.password_hash, ''),
		       u.platform_role, u.is_active, u.totp_enabled_at IS NOT NULL,
		       u.password_change_required
		FROM oauth_identities i
		JOIN users u ON u.id = i.user_id
		WHERE i.provider = 'google' AND i.subject = $1
	`, subject).Scan(
		&user.ID, &user.FullName, &user.Email, &user.PasswordHash,
		&user.PlatformRole, &user.IsActive, &user.MFAEnabled,
		&user.PasswordChangeRequired,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("find Google account identity: %w", err)
	}
	if !user.IsActive {
		return User{}, ErrForbidden
	}
	if _, err := repo.pool.Exec(ctx, `
		UPDATE oauth_identities SET last_used_at = now()
		WHERE provider = 'google' AND subject = $1
	`, subject); err != nil {
		return User{}, fmt.Errorf("update Google identity last-used time: %w", err)
	}
	return user, nil
}

func (repo *Repository) LinkGoogleIdentity(
	ctx context.Context,
	userID string,
	identity auth.GoogleIdentity,
) error {
	if !identity.EmailVerified || identity.Subject == "" || identity.Email == "" {
		return errors.New("verified Google identity details are required")
	}
	tx, err := repo.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin Google identity linking: %w", err)
	}
	defer rollback(ctx, tx)

	var userEmail string
	var active bool
	err = tx.QueryRow(ctx, `
		SELECT COALESCE(email, ''), is_active
		FROM users
		WHERE id = $1
		FOR UPDATE
	`, userID).Scan(&userEmail, &active)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("load account for Google linking: %w", err)
	}
	if !active || !strings.EqualFold(userEmail, identity.Email) {
		return ErrForbidden
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO oauth_identities (provider, subject, user_id, email)
		VALUES ('google', $1, $2, $3)
	`, identity.Subject, userID, identity.Email)
	if err != nil {
		var postgresError *pgconn.PgError
		if errors.As(err, &postgresError) && postgresError.Code == "23505" {
			return ErrGoogleIdentityLinked
		}
		return fmt.Errorf("link Google account identity: %w", err)
	}
	metadata, err := json.Marshal(map[string]string{"provider": "google"})
	if err != nil {
		return fmt.Errorf("encode Google identity audit metadata: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_log (actor_user_id, action, entity_type, entity_id, after_values)
		VALUES ($1, 'user.oauth.linked', 'oauth_identity', $1, $2)
	`, userID, metadata); err != nil {
		return fmt.Errorf("record Google identity audit event: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit Google identity link: %w", err)
	}
	return nil
}

func (repo *Repository) AcceptGoogleInvitation(
	ctx context.Context,
	tokenHash []byte,
	identity auth.GoogleIdentity,
) (AcceptedInvitation, error) {
	if !identity.EmailVerified || identity.Subject == "" || identity.Email == "" || identity.Name == "" {
		return AcceptedInvitation{}, errors.New("verified Google account details are required")
	}
	tx, err := repo.pool.Begin(ctx)
	if err != nil {
		return AcceptedInvitation{}, fmt.Errorf("begin Google invitation acceptance: %w", err)
	}
	defer rollback(ctx, tx)

	var invitationID, companyID, email, role string
	err = tx.QueryRow(ctx, `
		SELECT id::text, company_id::text, email, role::text
		FROM user_invitations
		WHERE token_hash = $1 AND lower(email) = lower($2)
		  AND accepted_at IS NULL AND revoked_at IS NULL AND expires_at > now()
		FOR UPDATE
	`, tokenHash, identity.Email).Scan(&invitationID, &companyID, &email, &role)
	if errors.Is(err, pgx.ErrNoRows) {
		return AcceptedInvitation{}, ErrInvitationInvalid
	}
	if err != nil {
		return AcceptedInvitation{}, fmt.Errorf("validate Google invitation: %w", err)
	}

	var user User
	err = tx.QueryRow(ctx, `
		INSERT INTO users (full_name, email, password_hash, email_verified_at)
		VALUES ($1, $2, NULL, now())
		RETURNING id::text, full_name, email, COALESCE(password_hash, ''), platform_role,
		          is_active, totp_enabled_at IS NOT NULL
	`, identity.Name, email).Scan(
		&user.ID, &user.FullName, &user.Email, &user.PasswordHash,
		&user.PlatformRole, &user.IsActive, &user.MFAEnabled,
	)
	if err != nil {
		var postgresError *pgconn.PgError
		if errors.As(err, &postgresError) && postgresError.Code == "23505" {
			return AcceptedInvitation{}, ErrAccountExists
		}
		return AcceptedInvitation{}, fmt.Errorf("create Google invite account: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO oauth_identities (provider, subject, user_id, email)
		VALUES ('google', $1, $2, $3)
	`, identity.Subject, user.ID, identity.Email); err != nil {
		var postgresError *pgconn.PgError
		if errors.As(err, &postgresError) && postgresError.Code == "23505" {
			return AcceptedInvitation{}, ErrGoogleIdentityLinked
		}
		return AcceptedInvitation{}, fmt.Errorf("save Google invite identity: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO memberships (company_id, user_id, role)
		VALUES ($1, $2, $3)
	`, companyID, user.ID, role); err != nil {
		return AcceptedInvitation{}, fmt.Errorf("create Google invite membership: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE user_invitations SET accepted_at = now()
		WHERE id = $1
	`, invitationID); err != nil {
		return AcceptedInvitation{}, fmt.Errorf("mark Google invitation accepted: %w", err)
	}
	metadata, err := json.Marshal(map[string]string{"role": role, "provider": "google"})
	if err != nil {
		return AcceptedInvitation{}, fmt.Errorf("encode Google invitation audit metadata: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_log (company_id, actor_user_id, action, entity_type, entity_id, after_values)
		VALUES ($1, $2, 'user.invitation.accepted', 'user', $2, $3)
	`, companyID, user.ID, metadata); err != nil {
		return AcceptedInvitation{}, fmt.Errorf("record Google invitation acceptance: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return AcceptedInvitation{}, fmt.Errorf("commit Google invitation acceptance: %w", err)
	}
	return AcceptedInvitation{User: user, Created: true, CompanyID: companyID, Role: role}, nil
}

func (repo *Repository) CreateInvitation(
	ctx context.Context,
	inviterID, companyID, email, role string,
	replacesInvitationID string,
	tokenHash []byte,
	expiresAt time.Time,
	sealedEmailPayload []byte,
	emailIdempotencyKey string,
) (Invitation, error) {
	tx, err := repo.pool.Begin(ctx)
	if err != nil {
		return Invitation{}, fmt.Errorf("begin invitation creation: %w", err)
	}
	defer rollback(ctx, tx)

	if err := lockCompanyAdmin(ctx, tx, companyID, inviterID); err != nil {
		return Invitation{}, err
	}

	var invitation Invitation
	err = tx.QueryRow(ctx, `
		SELECT c.name, u.full_name
		FROM companies c
		JOIN users u ON u.id = $2 AND u.is_active
		WHERE c.id = $1 AND c.is_active
	`, companyID, inviterID).Scan(&invitation.CompanyName, &invitation.InviterName)
	if errors.Is(err, pgx.ErrNoRows) {
		return Invitation{}, ErrNotFound
	}
	if err != nil {
		return Invitation{}, fmt.Errorf("authorize invitation creation: %w", err)
	}

	if replacesInvitationID != "" {
		var replacedTokenHash []byte
		err = tx.QueryRow(ctx, `
			UPDATE user_invitations
			SET revoked_at = now()
			WHERE id = $1 AND company_id = $2
			  AND lower(email) = lower($3) AND role::text = $4
			  AND accepted_at IS NULL AND revoked_at IS NULL AND expires_at > now()
			RETURNING token_hash
		`, replacesInvitationID, companyID, email, role).Scan(&replacedTokenHash)
		if errors.Is(err, pgx.ErrNoRows) {
			return Invitation{}, ErrNotFound
		}
		if err != nil {
			return Invitation{}, fmt.Errorf("replace pending company invitation: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			UPDATE email_outbox
			SET status = 'failed', attempts = 20, locked_at = NULL,
			    last_error = 'invitation replaced before email delivery'
			WHERE idempotency_key = 'invitation:' || encode($1, 'hex')
			  AND status IN ('pending', 'failed')
		`, replacedTokenHash); err != nil {
			return Invitation{}, fmt.Errorf("close replaced invitation email: %w", err)
		}
		replacementAudit, err := json.Marshal(map[string]string{
			"email": strings.ToLower(email), "role": role, "status": "revoked",
		})
		if err != nil {
			return Invitation{}, fmt.Errorf("encode invitation replacement audit metadata: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO audit_log (
				company_id, actor_user_id, action, entity_type, entity_id, after_values
			)
			SELECT $1, $2, 'company.invitation.replaced', 'user_invitation', $3, $4
		`, companyID, inviterID, replacesInvitationID, replacementAudit); err != nil {
			return Invitation{}, fmt.Errorf("record invitation replacement: %w", err)
		}
	}

	if _, err := tx.Exec(ctx, `
		UPDATE user_invitations SET revoked_at = now()
		WHERE company_id = $1 AND lower(email) = lower($2)
		  AND accepted_at IS NULL AND revoked_at IS NULL AND expires_at <= now()
	`, companyID, email); err != nil {
		return Invitation{}, fmt.Errorf("expire previous invitations: %w", err)
	}

	err = tx.QueryRow(ctx, `
		INSERT INTO user_invitations (company_id, email, role, token_hash, invited_by, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id::text
	`, companyID, email, role, tokenHash, inviterID, expiresAt).Scan(&invitation.ID)
	if err != nil {
		var postgresError *pgconn.PgError
		if errors.As(err, &postgresError) && postgresError.Code == "23505" {
			return Invitation{}, ErrInvitationExists
		}
		return Invitation{}, fmt.Errorf("create company invitation: %w", err)
	}
	invitation.Email = email
	invitation.Role = role
	metadata, err := json.Marshal(map[string]string{"email": strings.ToLower(email), "role": role})
	if err != nil {
		return Invitation{}, fmt.Errorf("encode invitation audit metadata: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_log (company_id, actor_user_id, action, entity_type, entity_id, after_values)
		VALUES ($1, $2, 'user.invitation.created', 'user_invitation', $3, $4)
	`, companyID, inviterID, invitation.ID, metadata); err != nil {
		return Invitation{}, fmt.Errorf("record invitation audit event: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO email_outbox (
			category, template_key, recipient_email, payload_enc, idempotency_key
		)
		VALUES ('user_management', 'user_invitation', $1, $2, $3)
	`, email, sealedEmailPayload, emailIdempotencyKey); err != nil {
		return Invitation{}, fmt.Errorf("enqueue invitation email: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Invitation{}, fmt.Errorf("commit company invitation: %w", err)
	}
	return invitation, nil
}

func (repo *Repository) RevokeInvitation(ctx context.Context, invitationID string) error {
	if _, err := repo.pool.Exec(ctx, `
		UPDATE user_invitations SET revoked_at = now()
		WHERE id = $1 AND accepted_at IS NULL AND revoked_at IS NULL
	`, invitationID); err != nil {
		return fmt.Errorf("revoke unsent invitation: %w", err)
	}
	return nil
}

func (repo *Repository) AcceptInvitation(
	ctx context.Context,
	tokenHash []byte,
	authenticatedUserID, fullName, passwordHash string,
) (AcceptedInvitation, error) {
	tx, err := repo.pool.Begin(ctx)
	if err != nil {
		return AcceptedInvitation{}, fmt.Errorf("begin invitation acceptance: %w", err)
	}
	defer rollback(ctx, tx)

	var invitationID, companyID, email, role string
	err = tx.QueryRow(ctx, `
		SELECT id::text, company_id::text, email, role::text
		FROM user_invitations
		WHERE token_hash = $1 AND accepted_at IS NULL AND revoked_at IS NULL
		  AND expires_at > now()
		FOR UPDATE
	`, tokenHash).Scan(&invitationID, &companyID, &email, &role)
	if errors.Is(err, pgx.ErrNoRows) {
		return AcceptedInvitation{}, ErrInvitationInvalid
	}
	if err != nil {
		return AcceptedInvitation{}, fmt.Errorf("load invitation: %w", err)
	}

	var user User
	created := false
	if authenticatedUserID != "" {
		err = tx.QueryRow(ctx, `
			SELECT id::text, full_name, COALESCE(email, ''), COALESCE(password_hash, ''),
			       platform_role, is_active, totp_enabled_at IS NOT NULL
			FROM users
			WHERE id = $1 AND lower(email) = lower($2) AND is_active
			  AND email_verified_at IS NOT NULL
			FOR UPDATE
		`, authenticatedUserID, email).Scan(
			&user.ID, &user.FullName, &user.Email, &user.PasswordHash,
			&user.PlatformRole, &user.IsActive, &user.MFAEnabled,
		)
		if errors.Is(err, pgx.ErrNoRows) {
			return AcceptedInvitation{}, ErrForbidden
		}
		if err != nil {
			return AcceptedInvitation{}, fmt.Errorf("verify invited account: %w", err)
		}
	} else {
		if strings.TrimSpace(fullName) == "" || passwordHash == "" {
			return AcceptedInvitation{}, errors.New("new invited account details are required")
		}
		err = tx.QueryRow(ctx, `
			SELECT id::text
			FROM users
			WHERE lower(email) = lower($1)
			FOR UPDATE
		`, email).Scan(&user.ID)
		if err == nil {
			return AcceptedInvitation{}, ErrAccountExists
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return AcceptedInvitation{}, fmt.Errorf("check existing invited account: %w", err)
		}
		err = tx.QueryRow(ctx, `
			INSERT INTO users (full_name, email, password_hash, email_verified_at)
			VALUES ($1, $2, $3, now())
			RETURNING id::text, full_name, email, password_hash, platform_role, is_active,
			          totp_enabled_at IS NOT NULL
		`, strings.TrimSpace(fullName), email, passwordHash).Scan(
			&user.ID, &user.FullName, &user.Email, &user.PasswordHash,
			&user.PlatformRole, &user.IsActive, &user.MFAEnabled,
		)
		if err != nil {
			return AcceptedInvitation{}, fmt.Errorf("create invited account: %w", err)
		}
		created = true
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO memberships (company_id, user_id, role)
		VALUES ($1, $2, $3)
		ON CONFLICT (company_id, user_id) DO NOTHING
	`, companyID, user.ID, role); err != nil {
		return AcceptedInvitation{}, fmt.Errorf("create invited company membership: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE user_invitations SET accepted_at = now()
		WHERE id = $1
	`, invitationID); err != nil {
		return AcceptedInvitation{}, fmt.Errorf("mark invitation accepted: %w", err)
	}
	metadata, err := json.Marshal(map[string]string{"role": role})
	if err != nil {
		return AcceptedInvitation{}, fmt.Errorf("encode invitation acceptance metadata: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_log (company_id, actor_user_id, action, entity_type, entity_id, after_values)
		VALUES ($1, $2, 'user.invitation.accepted', 'user', $3, $4)
	`, companyID, user.ID, user.ID, metadata); err != nil {
		return AcceptedInvitation{}, fmt.Errorf("record invitation acceptance audit event: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return AcceptedInvitation{}, fmt.Errorf("commit invitation acceptance: %w", err)
	}
	return AcceptedInvitation{User: user, Created: created, CompanyID: companyID, Role: role}, nil
}

func (repo *Repository) CreatePasswordReset(
	ctx context.Context,
	userID string,
	tokenHash []byte,
	expiresAt time.Time,
	sealedEmailPayload []byte,
	emailIdempotencyKey string,
) error {
	tx, err := repo.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin password reset request: %w", err)
	}
	defer rollback(ctx, tx)
	if _, err := tx.Exec(ctx, `
		UPDATE password_reset_tokens SET consumed_at = now()
		WHERE user_id = $1 AND consumed_at IS NULL
	`, userID); err != nil {
		return fmt.Errorf("invalidate previous password reset tokens: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO password_reset_tokens (token_hash, user_id, expires_at)
		VALUES ($1, $2, $3)
	`, tokenHash, userID, expiresAt); err != nil {
		return fmt.Errorf("create password reset token: %w", err)
	}
	var userEmail string
	if err := tx.QueryRow(ctx, `
		SELECT COALESCE(email, '')
		FROM users
		WHERE id = $1 AND is_active
		FOR UPDATE
	`, userID).Scan(&userEmail); err != nil {
		return fmt.Errorf("load password reset recipient: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO email_outbox (
			category, template_key, recipient_email, payload_enc, idempotency_key
		)
		VALUES ('account_security', 'password_reset', $1, $2, $3)
	`, userEmail, sealedEmailPayload, emailIdempotencyKey); err != nil {
		return fmt.Errorf("enqueue password reset email: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit password reset request: %w", err)
	}
	return nil
}

func (repo *Repository) RevokePasswordReset(ctx context.Context, tokenHash []byte) error {
	if _, err := repo.pool.Exec(ctx, `
		UPDATE password_reset_tokens SET consumed_at = now()
		WHERE token_hash = $1 AND consumed_at IS NULL
	`, tokenHash); err != nil {
		return fmt.Errorf("revoke password reset token: %w", err)
	}
	return nil
}

func (repo *Repository) CompletePasswordReset(
	ctx context.Context,
	tokenHash []byte,
	passwordHash string,
) (User, error) {
	tx, err := repo.pool.Begin(ctx)
	if err != nil {
		return User{}, fmt.Errorf("begin password reset completion: %w", err)
	}
	defer rollback(ctx, tx)

	var userID string
	err = tx.QueryRow(ctx, `
		SELECT user_id::text FROM password_reset_tokens WHERE token_hash = $1
	`, tokenHash).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrResetTokenInvalid
	}
	if err != nil {
		return User{}, fmt.Errorf("validate password reset token: %w", err)
	}
	err = tx.QueryRow(ctx, `
		SELECT id::text FROM users
		WHERE id = $1 AND is_active AND email IS NOT NULL
		FOR UPDATE
	`, userID).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrResetTokenInvalid
	}
	if err != nil {
		return User{}, fmt.Errorf("lock password reset account: %w", err)
	}
	err = tx.QueryRow(ctx, `
		SELECT user_id::text FROM password_reset_tokens
		WHERE token_hash = $1 AND user_id = $2 AND consumed_at IS NULL AND expires_at > now()
		FOR UPDATE
	`, tokenHash, userID).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrResetTokenInvalid
	}
	if err != nil {
		return User{}, fmt.Errorf("lock password reset token: %w", err)
	}

	var user User
	err = tx.QueryRow(ctx, `
		UPDATE users
		SET password_hash = $2, password_change_required = false, updated_at = now()
		WHERE id = $1
		RETURNING id::text, full_name, COALESCE(email, ''), password_hash, platform_role,
		          is_active, totp_enabled_at IS NOT NULL
	`, userID, passwordHash).Scan(
		&user.ID, &user.FullName, &user.Email, &user.PasswordHash,
		&user.PlatformRole, &user.IsActive, &user.MFAEnabled,
	)
	if err != nil {
		return User{}, fmt.Errorf("update account password: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE password_reset_tokens SET consumed_at = now()
		WHERE token_hash = $1
	`, tokenHash); err != nil {
		return User{}, fmt.Errorf("consume password reset token: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE auth_sessions SET revoked_at = COALESCE(revoked_at, now())
		WHERE user_id = $1 AND revoked_at IS NULL
	`, userID); err != nil {
		return User{}, fmt.Errorf("revoke sessions after password reset: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE password_reset_tokens SET consumed_at = COALESCE(consumed_at, now())
		WHERE user_id = $1 AND consumed_at IS NULL
	`, userID); err != nil {
		return User{}, fmt.Errorf("invalidate other password reset tokens: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE auth_challenges SET consumed_at = COALESCE(consumed_at, now())
		WHERE user_id = $1 AND consumed_at IS NULL
	`, userID); err != nil {
		return User{}, fmt.Errorf("invalidate authentication challenges after password reset: %w", err)
	}
	metadata, err := json.Marshal(map[string]string{
		"name":  user.FullName,
		"event": "Your password was changed.",
	})
	if err != nil {
		return User{}, fmt.Errorf("encode password reset notification: %w", err)
	}
	idempotencyKey := "password-reset:" + hex.EncodeToString(tokenHash)
	if _, err := tx.Exec(ctx, `
		INSERT INTO email_outbox (category, template_key, recipient_email, payload, idempotency_key)
		VALUES ('account_security', 'security_notice', $1, $2, $3)
		ON CONFLICT (idempotency_key) DO NOTHING
	`, user.Email, metadata, idempotencyKey); err != nil {
		return User{}, fmt.Errorf("enqueue password reset notice: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_log (actor_user_id, action, entity_type, entity_id)
		VALUES ($1, 'user.password.reset', 'user', $1)
	`, userID); err != nil {
		return User{}, fmt.Errorf("record password reset audit event: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return User{}, fmt.Errorf("commit password reset: %w", err)
	}
	return user, nil
}

func (repo *Repository) AllowLoginAttempt(
	ctx context.Context,
	bucketHashes [][]byte,
	window time.Duration,
	limit int,
	block time.Duration,
) (bool, error) {
	windowSeconds := int64(window.Seconds())
	blockSeconds := int64(block.Seconds())
	if len(bucketHashes) == 0 || windowSeconds < 1 || limit < 1 || blockSeconds < 1 {
		return false, errors.New("login rate limit settings are invalid")
	}

	for _, bucketHash := range bucketHashes {
		if len(bucketHash) != 32 {
			return false, errors.New("login rate limit bucket hash must be 32 bytes")
		}
		var blocked bool
		err := repo.pool.QueryRow(ctx, `
			INSERT INTO auth_rate_limits (bucket_hash, window_started_at, attempts)
			VALUES ($1, now(), 1)
			ON CONFLICT (bucket_hash) DO UPDATE SET
			    window_started_at = CASE
			        WHEN auth_rate_limits.window_started_at + $2 * interval '1 second' <= now()
			        THEN now() ELSE auth_rate_limits.window_started_at
			    END,
			    attempts = CASE
			        WHEN auth_rate_limits.window_started_at + $2 * interval '1 second' <= now()
			        THEN 1 ELSE auth_rate_limits.attempts + 1
			    END,
			    blocked_until = CASE
			        WHEN auth_rate_limits.blocked_until > now()
			        THEN auth_rate_limits.blocked_until
			        WHEN CASE
			            WHEN auth_rate_limits.window_started_at + $2 * interval '1 second' <= now()
			            THEN 1 ELSE auth_rate_limits.attempts + 1
			        END >= $3
			        THEN now() + $4 * interval '1 second'
			        ELSE NULL
			    END
			RETURNING blocked_until IS NOT NULL AND blocked_until > now()
		`, bucketHash, windowSeconds, limit, blockSeconds).Scan(&blocked)
		if err != nil {
			return false, fmt.Errorf("enforce login rate limit: %w", err)
		}
		if blocked {
			return false, nil
		}
	}
	return true, nil
}

func (repo *Repository) CreateChallenge(
	ctx context.Context,
	userID string,
	purpose ChallengePurpose,
	tokenHash []byte,
	expiresAt time.Time,
) error {
	if _, err := repo.pool.Exec(ctx, `
		INSERT INTO auth_challenges (token_hash, user_id, purpose, expires_at)
		VALUES ($1, $2, $3, $4)
	`, tokenHash, userID, purpose, expiresAt); err != nil {
		return fmt.Errorf("create authentication challenge: %w", err)
	}
	return nil
}

func (repo *Repository) FindChallenge(ctx context.Context, tokenHash []byte) (Challenge, error) {
	var challenge Challenge
	err := repo.pool.QueryRow(ctx, `
		SELECT c.user_id::text, c.purpose, COALESCE(u.totp_secret_enc, '')
		FROM auth_challenges c
		JOIN users u ON u.id = c.user_id
		WHERE c.token_hash = $1 AND c.consumed_at IS NULL
		  AND c.expires_at > now() AND c.attempts < 10 AND u.is_active
	`, tokenHash).Scan(
		&challenge.UserID,
		&challenge.Purpose,
		&challenge.TOTPSecretEnc,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Challenge{}, ErrUnauthenticated
	}
	if err != nil {
		return Challenge{}, fmt.Errorf("find authentication challenge: %w", err)
	}
	return challenge, nil
}

func (repo *Repository) IncrementChallengeAttempts(ctx context.Context, tokenHash []byte) error {
	tag, err := repo.pool.Exec(ctx, `
		UPDATE auth_challenges SET attempts = attempts + 1
		WHERE token_hash = $1 AND consumed_at IS NULL
		  AND expires_at > now() AND attempts < 10
	`, tokenHash)
	if err != nil {
		return fmt.Errorf("record authentication challenge attempt: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrUnauthenticated
	}
	return nil
}

func (repo *Repository) ConsumeChallenge(ctx context.Context, tokenHash []byte) error {
	tag, err := repo.pool.Exec(ctx, `
		UPDATE auth_challenges SET consumed_at = now()
		WHERE token_hash = $1 AND consumed_at IS NULL
		  AND expires_at > now() AND attempts < 10
	`, tokenHash)
	if err != nil {
		return fmt.Errorf("consume authentication challenge: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrUnauthenticated
	}
	return nil
}

func (repo *Repository) SavePendingTOTP(ctx context.Context, userID string, encryptedSecret []byte) error {
	tag, err := repo.pool.Exec(ctx, `
		UPDATE users
		SET totp_pending_secret_enc = $2,
		    totp_pending_expires_at = now() + interval '10 minutes',
		    updated_at = now()
		WHERE id = $1 AND is_active AND totp_enabled_at IS NULL
	`, userID, encryptedSecret)
	if err != nil {
		return fmt.Errorf("save pending MFA secret: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrForbidden
	}
	return nil
}

func (repo *Repository) GetTOTPSecrets(ctx context.Context, userID string) ([]byte, []byte, error) {
	var activeSecret, pendingSecret []byte
	err := repo.pool.QueryRow(ctx, `
		SELECT COALESCE(totp_secret_enc, ''),
		       CASE WHEN totp_pending_expires_at > now()
		            THEN COALESCE(totp_pending_secret_enc, '')
		            ELSE '' END
		FROM users
		WHERE id = $1 AND is_active
	`, userID).Scan(&activeSecret, &pendingSecret)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, ErrNotFound
	}
	if err != nil {
		return nil, nil, fmt.Errorf("read account MFA secrets: %w", err)
	}
	return activeSecret, pendingSecret, nil
}

func (repo *Repository) EnableAccountMFA(
	ctx context.Context,
	userID string,
	encryptedSecret []byte,
	recoveryHashes [][]byte,
) error {
	for _, hash := range recoveryHashes {
		if len(hash) != 32 {
			return errors.New("MFA recovery code hash must be 32 bytes")
		}
	}
	tx, err := repo.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin MFA activation: %w", err)
	}
	defer rollback(ctx, tx)

	tag, err := tx.Exec(ctx, `
		UPDATE users
		SET totp_secret_enc = $2, totp_pending_secret_enc = NULL,
		    totp_pending_expires_at = NULL, totp_enabled_at = now(), updated_at = now()
		WHERE id = $1 AND is_active AND totp_enabled_at IS NULL
		  AND totp_pending_secret_enc = $2 AND totp_pending_expires_at > now()
	`, userID, encryptedSecret)
	if err != nil {
		return fmt.Errorf("activate MFA: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrMFAEnrollmentConflict
	}

	for _, hash := range recoveryHashes {
		if _, err := tx.Exec(ctx, `
			INSERT INTO mfa_recovery_codes (user_id, code_hash) VALUES ($1, $2)
		`, userID, hash); err != nil {
			return fmt.Errorf("store MFA recovery code: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit MFA activation: %w", err)
	}
	return nil
}

func (repo *Repository) DisableAccountMFA(ctx context.Context, userID string) error {
	tx, err := repo.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin MFA removal: %w", err)
	}
	defer rollback(ctx, tx)

	tag, err := tx.Exec(ctx, `
		UPDATE users
		SET totp_secret_enc = NULL, totp_pending_secret_enc = NULL,
		    totp_pending_expires_at = NULL, totp_enabled_at = NULL,
		    mfa_email_backup_enabled = false, updated_at = now()
		WHERE id = $1 AND is_active AND totp_enabled_at IS NOT NULL
	`, userID)
	if err != nil {
		return fmt.Errorf("disable account MFA: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrMFAEnrollmentConflict
	}
	if _, err := tx.Exec(ctx, `DELETE FROM mfa_recovery_codes WHERE user_id = $1`, userID); err != nil {
		return fmt.Errorf("delete account MFA recovery codes: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit MFA removal: %w", err)
	}
	return nil
}

func (repo *Repository) ConsumeRecoveryCode(ctx context.Context, userID string, codeHash []byte) (bool, error) {
	tag, err := repo.pool.Exec(ctx, `
		UPDATE mfa_recovery_codes SET used_at = now()
		WHERE user_id = $1 AND code_hash = $2 AND used_at IS NULL
	`, userID, codeHash)
	if err != nil {
		return false, fmt.Errorf("consume MFA recovery code: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

func (repo *Repository) CreateSession(ctx context.Context, input SessionInput) (Session, error) {
	tx, err := repo.pool.Begin(ctx)
	if err != nil {
		return Session{}, fmt.Errorf("begin session creation: %w", err)
	}
	defer rollback(ctx, tx)

	var sessionID string
	err = tx.QueryRow(ctx, `
		INSERT INTO auth_sessions (
			user_id, device_name, user_agent, access_token_hash, access_expires_at,
			csrf_token_hash, expires_at, mfa_verified_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id::text
	`, input.UserID, input.DeviceName, input.UserAgent, input.AccessHash,
		input.AccessExpires, input.CSRFHash, input.ExpiresAt, input.MFAVerifiedAt,
	).Scan(&sessionID)
	if err != nil {
		return Session{}, fmt.Errorf("create authentication session: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO refresh_tokens (token_hash, session_id, expires_at)
		VALUES ($1, $2, $3)
	`, input.RefreshHash, sessionID, input.ExpiresAt); err != nil {
		return Session{}, fmt.Errorf("create refresh token: %w", err)
	}
	session, err := loadSession(ctx, tx, sessionID)
	if err != nil {
		return Session{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Session{}, fmt.Errorf("commit authentication session: %w", err)
	}
	return session, nil
}

func (repo *Repository) ResolveAccess(ctx context.Context, accessHash []byte) (Session, error) {
	return loadSessionByAccess(ctx, repo.pool, accessHash)
}

func (repo *Repository) ResolveRefreshCSRF(ctx context.Context, refreshHash []byte) ([]byte, error) {
	var csrfHash []byte
	err := repo.pool.QueryRow(ctx, `
		SELECT s.csrf_token_hash
		FROM refresh_tokens r
		JOIN auth_sessions s ON s.id = r.session_id
		JOIN users u ON u.id = s.user_id
		WHERE r.token_hash = $1 AND r.consumed_at IS NULL
		  AND r.expires_at > now() AND s.revoked_at IS NULL
		  AND s.expires_at > now() AND u.is_active
	`, refreshHash).Scan(&csrfHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrUnauthenticated
	}
	if err != nil {
		return nil, fmt.Errorf("resolve refresh token CSRF state: %w", err)
	}
	return csrfHash, nil
}

func (repo *Repository) RotateRefresh(ctx context.Context, input RotationInput) (Session, error) {
	tx, err := repo.pool.Begin(ctx)
	if err != nil {
		return Session{}, fmt.Errorf("begin refresh rotation: %w", err)
	}
	defer rollback(ctx, tx)

	var sessionID string
	var refreshActive bool
	var consumedAt pgtype.Timestamptz
	err = tx.QueryRow(ctx, `
		SELECT session_id::text, consumed_at, expires_at > now()
		FROM refresh_tokens
		WHERE token_hash = $1
		FOR UPDATE
	`, input.OldRefreshHash).Scan(&sessionID, &consumedAt, &refreshActive)
	if errors.Is(err, pgx.ErrNoRows) {
		return Session{}, ErrUnauthenticated
	}
	if err != nil {
		return Session{}, fmt.Errorf("read refresh token: %w", err)
	}

	var userID string
	var sessionExpires time.Time
	var sessionActive bool
	var revokedAt pgtype.Timestamptz
	err = tx.QueryRow(ctx, `
		SELECT user_id::text, expires_at, revoked_at, expires_at > now()
		FROM auth_sessions
		WHERE id = $1
		FOR UPDATE
	`, sessionID).Scan(&userID, &sessionExpires, &revokedAt, &sessionActive)
	if errors.Is(err, pgx.ErrNoRows) {
		return Session{}, ErrUnauthenticated
	}
	if err != nil {
		return Session{}, fmt.Errorf("read refresh session: %w", err)
	}

	if consumedAt.Valid {
		if _, err := tx.Exec(ctx, `
			UPDATE auth_sessions SET revoked_at = COALESCE(revoked_at, now())
			WHERE id = $1
		`, sessionID); err != nil {
			return Session{}, fmt.Errorf("revoke session after refresh reuse: %w", err)
		}
		if err := tx.Commit(ctx); err != nil {
			return Session{}, fmt.Errorf("commit refresh reuse response: %w", err)
		}
		return Session{}, ErrRefreshReuse
	}
	if revokedAt.Valid || !refreshActive || !sessionActive {
		return Session{}, ErrUnauthenticated
	}

	_, err = tx.Exec(ctx, `
		UPDATE auth_sessions
		SET access_token_hash = $2, access_expires_at = $3,
		    csrf_token_hash = $4, last_seen_at = now()
		WHERE id = $1
	`, sessionID, input.NewAccessHash, input.AccessExpires, input.NewCSRFHash)
	if err != nil {
		return Session{}, fmt.Errorf("rotate session access token: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO refresh_tokens (token_hash, session_id, expires_at)
		VALUES ($1, $2, $3)
	`, input.NewRefreshHash, sessionID, sessionExpires); err != nil {
		return Session{}, fmt.Errorf("persist replacement refresh token: %w", err)
	}
	_, err = tx.Exec(ctx, `
		UPDATE refresh_tokens SET consumed_at = now(), replaced_by_hash = $2
		WHERE token_hash = $1
	`, input.OldRefreshHash, input.NewRefreshHash)
	if err != nil {
		return Session{}, fmt.Errorf("consume refresh token: %w", err)
	}

	session, err := loadSession(ctx, tx, sessionID)
	if err != nil {
		return Session{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Session{}, fmt.Errorf("commit refresh rotation: %w", err)
	}
	return session, nil
}

func (repo *Repository) RevokeTokens(ctx context.Context, accessHash, refreshHash []byte) error {
	if len(accessHash) > 0 {
		if _, err := repo.pool.Exec(ctx, `
			UPDATE auth_sessions SET revoked_at = COALESCE(revoked_at, now())
			WHERE access_token_hash = $1
		`, accessHash); err != nil {
			return fmt.Errorf("revoke session by access token: %w", err)
		}
	}
	if len(refreshHash) > 0 {
		if _, err := repo.pool.Exec(ctx, `
			UPDATE auth_sessions SET revoked_at = COALESCE(revoked_at, now())
			WHERE id = (SELECT session_id FROM refresh_tokens WHERE token_hash = $1)
		`, refreshHash); err != nil {
			return fmt.Errorf("revoke session by refresh token: %w", err)
		}
	}
	return nil
}

func (repo *Repository) ListSessions(ctx context.Context, userID string) ([]Session, error) {
	rows, err := repo.pool.Query(ctx, `
		SELECT id::text
		FROM auth_sessions
		WHERE user_id = $1 AND revoked_at IS NULL AND expires_at > now()
		ORDER BY last_seen_at DESC, id
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("list active sessions: %w", err)
	}
	defer rows.Close()

	sessions := make([]Session, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("read active session ID: %w", err)
		}
		session, err := loadSession(ctx, repo.pool, id)
		if err != nil {
			return nil, err
		}
		sessions = append(sessions, session)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate active sessions: %w", err)
	}
	return sessions, nil
}

func (repo *Repository) RevokeSession(ctx context.Context, userID, sessionID string) error {
	tag, err := repo.pool.Exec(ctx, `
		UPDATE auth_sessions SET revoked_at = COALESCE(revoked_at, now())
		WHERE user_id = $1 AND id = $2 AND revoked_at IS NULL
	`, userID, sessionID)
	if err != nil {
		return fmt.Errorf("revoke selected session: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

type queryer interface {
	QueryRow(context.Context, string, ...any) pgx.Row
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

func loadSession(ctx context.Context, queryer queryer, sessionID string) (Session, error) {
	var session Session
	var mfaVerified pgtype.Timestamptz
	err := queryer.QueryRow(ctx, `
		SELECT s.id::text, u.id::text, u.full_name, COALESCE(u.email, ''),
		       u.email_verified_at IS NOT NULL, u.password_change_required,
		       u.platform_role, s.device_name, s.created_at, s.last_seen_at,
		       s.access_expires_at, s.expires_at, s.csrf_token_hash, s.mfa_verified_at
		FROM auth_sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.id = $1 AND s.revoked_at IS NULL AND s.expires_at > now() AND u.is_active
	`, sessionID).Scan(
		&session.ID, &session.UserID, &session.FullName, &session.Email,
		&session.EmailVerified, &session.PasswordChangeRequired, &session.PlatformRole,
		&session.DeviceName, &session.CreatedAt,
		&session.LastSeenAt, &session.AccessExpires, &session.ExpiresAt,
		&session.CSRFTokenHash, &mfaVerified,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Session{}, ErrUnauthenticated
	}
	if err != nil {
		return Session{}, fmt.Errorf("load authenticated session: %w", err)
	}
	if mfaVerified.Valid {
		session.MFAVerifiedAt = &mfaVerified.Time
	}
	memberships, err := loadMemberships(ctx, queryer, session.UserID)
	if err != nil {
		return Session{}, err
	}
	session.Memberships = memberships
	return session, nil
}

func loadSessionByAccess(ctx context.Context, queryer queryer, accessHash []byte) (Session, error) {
	var sessionID string
	err := queryer.QueryRow(ctx, `
		SELECT id::text
		FROM auth_sessions
		WHERE access_token_hash = $1 AND revoked_at IS NULL
		  AND access_expires_at > now() AND expires_at > now()
	`, accessHash).Scan(&sessionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Session{}, ErrUnauthenticated
	}
	if err != nil {
		return Session{}, fmt.Errorf("resolve access token: %w", err)
	}
	session, err := loadSession(ctx, queryer, sessionID)
	if err != nil {
		return Session{}, err
	}
	if err := queryer.QueryRow(ctx, `
		UPDATE auth_sessions SET last_seen_at = now()
		WHERE id = $1
		RETURNING last_seen_at
	`, sessionID).Scan(&session.LastSeenAt); err != nil {
		return Session{}, fmt.Errorf("update session activity: %w", err)
	}
	return session, nil
}

func loadMemberships(ctx context.Context, queryer queryer, userID string) ([]Membership, error) {
	rows, err := queryer.Query(ctx, `
		SELECT c.id::text, c.name, m.role::text
		FROM memberships m
		JOIN companies c ON c.id = m.company_id
		WHERE m.user_id = $1 AND m.status = 'active' AND c.is_active
		ORDER BY c.name, c.id
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("load company memberships: %w", err)
	}
	defer rows.Close()

	memberships := make([]Membership, 0)
	for rows.Next() {
		var membership Membership
		if err := rows.Scan(&membership.CompanyID, &membership.Name, &membership.Role); err != nil {
			return nil, fmt.Errorf("read company membership: %w", err)
		}
		memberships = append(memberships, membership)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate company memberships: %w", err)
	}
	return memberships, nil
}

func rollback(ctx context.Context, tx pgx.Tx) {
	if err := tx.Rollback(ctx); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
		slog.Warn("authentication transaction rollback failed", "error", err)
	}
}
