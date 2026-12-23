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

func (repo *Repository) ListMembers(
	ctx context.Context,
	companyID, status, role, search string,
	cursor *memberCursor,
	limit int,
) ([]CompanyMember, error) {
	var cursorCreatedAt, cursorID any
	if cursor != nil {
		cursorCreatedAt = cursor.CreatedAt
		cursorID = cursor.ID
	}
	rows, err := repo.pool.Query(ctx, `
		SELECT m.user_id::text, u.full_name, COALESCE(u.email, ''),
		       m.role::text, m.status::text, m.created_at, m.updated_at,
		       u.password_change_required
		FROM memberships m
		JOIN users u ON u.id = m.user_id
		JOIN companies c ON c.id = m.company_id AND c.is_active
		WHERE m.company_id = $1
		  AND ($2 = 'all' OR m.status::text = $2)
		  AND ($3 = '' OR m.role::text = $3)
		  AND (
		      $4 = ''
		      OR u.full_name ILIKE '%' || $4 || '%'
		      OR COALESCE(u.email, '') ILIKE '%' || $4 || '%'
		  )
		  AND (
		      $5::timestamptz IS NULL
		      OR m.created_at < $5
		      OR (m.created_at = $5 AND m.user_id < $6::uuid)
		  )
		ORDER BY m.created_at DESC, m.user_id DESC
		LIMIT $7
	`, companyID, status, role, search, cursorCreatedAt, cursorID, limit)
	if err != nil {
		return nil, fmt.Errorf("list company members: %w", err)
	}
	defer rows.Close()

	members := make([]CompanyMember, 0, limit)
	for rows.Next() {
		var member CompanyMember
		if err := rows.Scan(
			&member.UserID, &member.FullName, &member.Email, &member.Role,
			&member.Status, &member.JoinedAt, &member.UpdatedAt,
			&member.PasswordChangeRequired,
		); err != nil {
			return nil, fmt.Errorf("scan company member: %w", err)
		}
		members = append(members, member)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate company members: %w", err)
	}
	return members, nil
}

func (repo *Repository) ListAdminCompanies(
	ctx context.Context,
	search string,
	cursor *memberCursor,
	limit int,
) ([]AdminCompany, error) {
	var cursorCreatedAt, cursorID any
	if cursor != nil {
		cursorCreatedAt = cursor.CreatedAt
		cursorID = cursor.ID
	}
	rows, err := repo.pool.Query(ctx, `
		SELECT id::text, name, base_currency, created_at
		FROM companies
		WHERE is_active
		  AND ($1 = '' OR name ILIKE '%' || $1 || '%')
		  AND (
		      $2::timestamptz IS NULL
		      OR created_at < $2
		      OR (created_at = $2 AND id < $3::uuid)
		  )
		ORDER BY created_at DESC, id DESC
		LIMIT $4
	`, search, cursorCreatedAt, cursorID, limit)
	if err != nil {
		return nil, fmt.Errorf("list companies for platform administration: %w", err)
	}
	defer rows.Close()

	companies := make([]AdminCompany, 0, limit)
	for rows.Next() {
		var company AdminCompany
		if err := rows.Scan(
			&company.CompanyID, &company.Name, &company.BaseCurrency, &company.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan platform administration company: %w", err)
		}
		companies = append(companies, company)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate platform administration companies: %w", err)
	}
	return companies, nil
}

func (repo *Repository) GetMember(
	ctx context.Context,
	companyID, userID string,
) (CompanyMember, error) {
	var member CompanyMember
	err := repo.pool.QueryRow(ctx, `
		SELECT m.user_id::text, u.full_name, COALESCE(u.email, ''),
		       m.role::text, m.status::text, m.created_at,
		       GREATEST(m.updated_at, u.updated_at), u.password_change_required
		FROM memberships m
		JOIN users u ON u.id = m.user_id
		JOIN companies c ON c.id = m.company_id AND c.is_active
		WHERE m.company_id = $1 AND m.user_id = $2
	`, companyID, userID).Scan(
		&member.UserID, &member.FullName, &member.Email, &member.Role,
		&member.Status, &member.JoinedAt, &member.UpdatedAt,
		&member.PasswordChangeRequired,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return CompanyMember{}, ErrNotFound
	}
	if err != nil {
		return CompanyMember{}, fmt.Errorf("get company member: %w", err)
	}
	return member, nil
}

func (repo *Repository) CreateMember(
	ctx context.Context,
	actorID, companyID string,
	input MemberCreate,
) (CompanyMember, error) {
	tx, err := repo.pool.Begin(ctx)
	if err != nil {
		return CompanyMember{}, fmt.Errorf("begin company member creation: %w", err)
	}
	defer rollback(ctx, tx)

	if err := lockCompanyAdmin(ctx, tx, companyID, actorID); err != nil {
		return CompanyMember{}, err
	}

	var member CompanyMember
	err = tx.QueryRow(ctx, `
		INSERT INTO users (
			full_name, email, password_hash, password_change_required
		)
		VALUES ($1, $2, $3, $4)
		RETURNING id::text, full_name, COALESCE(email, ''), password_change_required
	`, input.FullName, input.Email, input.Password, input.PasswordChangeRequired).Scan(
		&member.UserID, &member.FullName, &member.Email, &member.PasswordChangeRequired,
	)
	if err != nil {
		var postgresError *pgconn.PgError
		if errors.As(err, &postgresError) && postgresError.Code == "23505" {
			return CompanyMember{}, ErrAccountExists
		}
		return CompanyMember{}, fmt.Errorf("create company member account: %w", err)
	}

	member.Role = input.Role
	member.Status = "active"
	err = tx.QueryRow(ctx, `
		INSERT INTO memberships (company_id, user_id, role)
		VALUES ($1, $2, $3)
		RETURNING created_at, updated_at
	`, companyID, member.UserID, member.Role).Scan(&member.JoinedAt, &member.UpdatedAt)
	if err != nil {
		return CompanyMember{}, fmt.Errorf("create company member membership: %w", err)
	}

	after, err := json.Marshal(map[string]any{
		"fullName": member.FullName, "email": member.Email, "role": member.Role,
		"status": member.Status, "passwordChangeRequired": member.PasswordChangeRequired,
	})
	if err != nil {
		return CompanyMember{}, fmt.Errorf("encode company member creation audit values: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_log (
			company_id, actor_user_id, action, entity_type, entity_id, after_values
		)
		VALUES ($1, $2, 'company.member.created', 'membership', $3, $4)
	`, companyID, actorID, member.UserID, after); err != nil {
		return CompanyMember{}, fmt.Errorf("record company member creation: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return CompanyMember{}, fmt.Errorf("commit company member creation: %w", err)
	}
	return member, nil
}

func (repo *Repository) UpdateMember(
	ctx context.Context,
	actorID, companyID, userID string,
	update MemberUpdate,
) (CompanyMember, error) {
	tx, err := repo.pool.Begin(ctx)
	if err != nil {
		return CompanyMember{}, fmt.Errorf("begin company member update: %w", err)
	}
	defer rollback(ctx, tx)

	if err := lockCompanyAdmin(ctx, tx, companyID, actorID); err != nil {
		return CompanyMember{}, err
	}

	var member CompanyMember
	err = tx.QueryRow(ctx, `
		SELECT m.user_id::text, u.full_name, COALESCE(u.email, ''),
		       m.role::text, m.status::text, m.created_at,
		       GREATEST(m.updated_at, u.updated_at), u.password_change_required
		FROM memberships m
		JOIN users u ON u.id = m.user_id
		WHERE m.company_id = $1 AND m.user_id = $2
		FOR UPDATE OF m
	`, companyID, userID).Scan(
		&member.UserID, &member.FullName, &member.Email, &member.Role,
		&member.Status, &member.JoinedAt, &member.UpdatedAt,
		&member.PasswordChangeRequired,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return CompanyMember{}, ErrNotFound
	}
	if err != nil {
		return CompanyMember{}, fmt.Errorf("find company member to update: %w", err)
	}

	beforeRole, beforeStatus, beforeName := member.Role, member.Status, member.FullName
	if update.Role != nil {
		member.Role = *update.Role
	}
	if update.Status != nil {
		member.Status = *update.Status
	}
	if update.FullName != nil {
		member.FullName = *update.FullName
	}
	if member.Role == beforeRole && member.Status == beforeStatus && member.FullName == beforeName {
		if err := tx.Commit(ctx); err != nil {
			return CompanyMember{}, fmt.Errorf("commit unchanged company member: %w", err)
		}
		return member, nil
	}

	if (member.Role != beforeRole || member.Status != beforeStatus) &&
		beforeRole == "owner" && beforeStatus == "active" &&
		(member.Role != "owner" || member.Status != "active") {
		var activeOwners int
		if err := tx.QueryRow(ctx, `
			SELECT count(*)
			FROM memberships
			WHERE company_id = $1 AND role = 'owner' AND status = 'active'
		`, companyID).Scan(&activeOwners); err != nil {
			return CompanyMember{}, fmt.Errorf("count active company owners: %w", err)
		}
		if activeOwners <= 1 {
			return CompanyMember{}, ErrLastCompanyOwner
		}
	}

	if member.FullName != beforeName {
		if _, err := tx.Exec(ctx, `
			UPDATE users SET full_name = $2, updated_at = now() WHERE id = $1
		`, userID, member.FullName); err != nil {
			return CompanyMember{}, fmt.Errorf("update company member profile: %w", err)
		}
	}
	err = tx.QueryRow(ctx, `
		UPDATE memberships
		SET role = $3::company_role, status = $4::membership_status, updated_at = now()
		WHERE company_id = $1 AND user_id = $2
		RETURNING updated_at
	`, companyID, userID, member.Role, member.Status).Scan(&member.UpdatedAt)
	if err != nil {
		return CompanyMember{}, fmt.Errorf("update company member: %w", err)
	}

	before, err := json.Marshal(map[string]string{
		"fullName": beforeName, "role": beforeRole, "status": beforeStatus,
	})
	if err != nil {
		return CompanyMember{}, fmt.Errorf("encode previous company member values: %w", err)
	}
	after, err := json.Marshal(map[string]string{
		"fullName": member.FullName, "role": member.Role, "status": member.Status,
	})
	if err != nil {
		return CompanyMember{}, fmt.Errorf("encode updated company member values: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_log (
			company_id, actor_user_id, action, entity_type, entity_id, before_values, after_values
		)
		VALUES ($1, $2, 'company.member.updated', 'membership', $3, $4, $5)
	`, companyID, actorID, userID, before, after); err != nil {
		return CompanyMember{}, fmt.Errorf("record company member update: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return CompanyMember{}, fmt.Errorf("commit company member update: %w", err)
	}
	return member, nil
}

func (repo *Repository) SetMemberPassword(
	ctx context.Context,
	actorID, companyID, userID, passwordHash string,
	requireChange bool,
) error {
	tx, err := repo.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin company member password reset: %w", err)
	}
	defer rollback(ctx, tx)

	if err := lockCompanyAdmin(ctx, tx, companyID, actorID); err != nil {
		return err
	}

	var memberID string
	err = tx.QueryRow(ctx, `
		SELECT user_id::text FROM memberships
		WHERE company_id = $1 AND user_id = $2
		FOR UPDATE
	`, companyID, userID).Scan(&memberID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("find company member for password reset: %w", err)
	}

	// A password is account-wide, so a company owner may not set it for a platform
	// administrator or for someone who also belongs to another company.
	var allowed bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM users WHERE id = $2 AND platform_role = 'super_admin')
			OR NOT EXISTS (
				SELECT 1 FROM users target
				WHERE target.id = $3 AND (
					target.platform_role = 'super_admin'
					OR EXISTS (SELECT 1 FROM memberships other
						WHERE other.user_id = target.id AND other.company_id <> $1)
				)
			)
	`, companyID, actorID, userID).Scan(&allowed); err != nil {
		return fmt.Errorf("authorize company member password reset: %w", err)
	}
	if !allowed {
		return ErrForbidden
	}

	if _, err := tx.Exec(ctx, `
		UPDATE users
		SET password_hash = $2, password_change_required = $3, updated_at = now()
		WHERE id = $1
	`, userID, passwordHash, requireChange); err != nil {
		return fmt.Errorf("update company member password: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE auth_sessions SET revoked_at = COALESCE(revoked_at, now())
		WHERE user_id = $1 AND revoked_at IS NULL
	`, userID); err != nil {
		return fmt.Errorf("revoke company member sessions after password reset: %w", err)
	}
	after, err := json.Marshal(map[string]bool{"passwordChangeRequired": requireChange})
	if err != nil {
		return fmt.Errorf("encode password reset audit values: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_log (
			company_id, actor_user_id, action, entity_type, entity_id, after_values
		)
		VALUES ($1, $2, 'company.member.password_reset', 'membership', $3, $4)
	`, companyID, actorID, userID, after); err != nil {
		return fmt.Errorf("record company member password reset: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit company member password reset: %w", err)
	}
	return nil
}

func (repo *Repository) ListPendingInvitations(
	ctx context.Context,
	companyID string,
	cursor *memberCursor,
	limit int,
) ([]PendingInvitation, error) {
	var cursorCreatedAt, cursorID any
	if cursor != nil {
		cursorCreatedAt = cursor.CreatedAt
		cursorID = cursor.ID
	}
	rows, err := repo.pool.Query(ctx, `
		SELECT i.id::text, i.email, i.role::text, u.full_name,
		       CASE
		           WHEN e.id IS NULL THEN 'missing'
		           WHEN e.status = 'pending' THEN 'queued'
		           WHEN e.status = 'processing' THEN 'sending'
		           WHEN e.status = 'sent' THEN 'accepted'
		           WHEN e.status = 'failed' AND e.attempts >= 20 THEN 'failed'
		           WHEN e.status = 'failed' THEN 'retrying'
		           ELSE 'missing'
		       END,
		       i.created_at, i.expires_at
		FROM user_invitations i
		JOIN users u ON u.id = i.invited_by
		JOIN companies c ON c.id = i.company_id AND c.is_active
		LEFT JOIN email_outbox e
		  ON e.idempotency_key = 'invitation:' || encode(i.token_hash, 'hex')
		WHERE i.company_id = $1
		  AND i.accepted_at IS NULL AND i.revoked_at IS NULL AND i.expires_at > now()
		  AND (
		      $2::timestamptz IS NULL
		      OR i.created_at < $2
		      OR (i.created_at = $2 AND i.id < $3::uuid)
		  )
		ORDER BY i.created_at DESC, i.id DESC
		LIMIT $4
	`, companyID, cursorCreatedAt, cursorID, limit)
	if err != nil {
		return nil, fmt.Errorf("list company invitations: %w", err)
	}
	defer rows.Close()

	invitations := make([]PendingInvitation, 0, limit)
	for rows.Next() {
		var invitation PendingInvitation
		if err := rows.Scan(
			&invitation.ID, &invitation.Email, &invitation.Role, &invitation.InviterName,
			&invitation.EmailDeliveryStatus, &invitation.CreatedAt, &invitation.ExpiresAt,
		); err != nil {
			return nil, fmt.Errorf("scan company invitation: %w", err)
		}
		invitations = append(invitations, invitation)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate company invitations: %w", err)
	}
	return invitations, nil
}

func (repo *Repository) RevokeCompanyInvitation(
	ctx context.Context,
	actorID, companyID, invitationID string,
) error {
	tx, err := repo.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin invitation revocation: %w", err)
	}
	defer rollback(ctx, tx)

	if err := lockCompanyAdmin(ctx, tx, companyID, actorID); err != nil {
		return err
	}

	var email, role string
	var revokedAt time.Time
	err = tx.QueryRow(ctx, `
		UPDATE user_invitations
		SET revoked_at = now()
		WHERE id = $1 AND company_id = $2
		  AND accepted_at IS NULL AND revoked_at IS NULL AND expires_at > now()
		RETURNING email, role::text, revoked_at
	`, invitationID, companyID).Scan(&email, &role, &revokedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("revoke company invitation: %w", err)
	}

	after, err := json.Marshal(map[string]any{
		"email": email, "role": role, "revokedAt": revokedAt,
	})
	if err != nil {
		return fmt.Errorf("encode invitation revocation audit values: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_log (company_id, actor_user_id, action, entity_type, entity_id, after_values)
		VALUES ($1, $2, 'company.invitation.revoked', 'user_invitation', $3, $4)
	`, companyID, actorID, invitationID, after); err != nil {
		return fmt.Errorf("record invitation revocation: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit invitation revocation: %w", err)
	}
	return nil
}

func lockCompanyAdmin(ctx context.Context, tx pgx.Tx, companyID, actorID string) error {
	var lockedCompanyID string
	err := tx.QueryRow(ctx, `
		SELECT id::text FROM companies WHERE id = $1 AND is_active FOR UPDATE
	`, companyID).Scan(&lockedCompanyID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrForbidden
	}
	if err != nil {
		return fmt.Errorf("lock company for member administration: %w", err)
	}

	var platformRole string
	err = tx.QueryRow(ctx, `
		SELECT platform_role::text
		FROM users
		WHERE id = $1 AND is_active
		FOR UPDATE
	`, actorID).Scan(&platformRole)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrForbidden
	}
	if err != nil {
		return fmt.Errorf("authorize platform member administration: %w", err)
	}
	if platformRole == "super_admin" {
		return nil
	}

	var role, status string
	err = tx.QueryRow(ctx, `
		SELECT role::text, status::text
		FROM memberships
		WHERE company_id = $1 AND user_id = $2
		FOR UPDATE
	`, companyID, actorID).Scan(&role, &status)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (role != "owner" || status != "active")) {
		return ErrForbidden
	}
	if err != nil {
		return fmt.Errorf("authorize company member administration: %w", err)
	}
	return nil
}
