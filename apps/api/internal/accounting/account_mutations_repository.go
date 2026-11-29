package accounting

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type accountRowQuerier interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func (repo *Repository) CreateAccount(
	ctx context.Context,
	companyID, actorID, idempotencyKey, requestID, requestHash string,
	write AccountWrite,
) (Account, error) {
	tx, err := repo.pool.Begin(ctx)
	if err != nil {
		return Account{}, fmt.Errorf("begin account creation: %w", err)
	}
	defer rollback(ctx, tx)

	if err := lockAccountMutations(ctx, tx, companyID); err != nil {
		return Account{}, err
	}
	claimed, account, err := claimAccountWrite(
		ctx, tx, companyID, idempotencyKey, requestHash,
	)
	if err != nil {
		return Account{}, err
	}
	if !claimed {
		if err := tx.Commit(ctx); err != nil {
			return Account{}, fmt.Errorf("commit idempotent account read: %w", err)
		}
		return account, nil
	}
	if err := validateAccountParent(
		ctx, tx, companyID, "", write.ParentAccountID, write.Type, write.IsActive,
	); err != nil {
		return Account{}, err
	}

	var accountID string
	if err := tx.QueryRow(ctx, `
		INSERT INTO accounts (
			company_id, code, name, account_type, normal_balance,
			parent_account_id, is_active, created_by
		)
		VALUES ($1, $2, $3, $4, $5, NULLIF($6, '')::uuid, $7, $8)
		RETURNING id::text
	`, companyID, write.Code, write.Name, write.Type, write.NormalBalance,
		write.ParentAccountID, write.IsActive, actorID).Scan(&accountID); err != nil {
		return Account{}, mapAccountWriteDatabaseError(err)
	}
	account, err = loadAccount(ctx, tx, companyID, accountID)
	if err != nil {
		return Account{}, err
	}
	if err := setAccountWriteResult(ctx, tx, companyID, idempotencyKey, accountID); err != nil {
		return Account{}, err
	}
	if err := recordAccountMutation(
		ctx, tx, companyID, actorID, requestID, "accounting.account.created",
		accountID, nil, account,
	); err != nil {
		return Account{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Account{}, mapAccountWriteDatabaseError(err)
	}
	return account, nil
}

func (repo *Repository) UpdateAccount(
	ctx context.Context,
	companyID, actorID, accountID, idempotencyKey, requestID, requestHash string,
	write AccountWrite,
) (Account, error) {
	tx, err := repo.pool.Begin(ctx)
	if err != nil {
		return Account{}, fmt.Errorf("begin account update: %w", err)
	}
	defer rollback(ctx, tx)

	if err := lockAccountMutations(ctx, tx, companyID); err != nil {
		return Account{}, err
	}
	claimed, account, err := claimAccountWrite(
		ctx, tx, companyID, idempotencyKey, requestHash,
	)
	if err != nil {
		return Account{}, err
	}
	if !claimed {
		if err := tx.Commit(ctx); err != nil {
			return Account{}, fmt.Errorf("commit idempotent account read: %w", err)
		}
		return account, nil
	}

	before, err := loadAccountForUpdate(ctx, tx, companyID, accountID)
	if err != nil {
		return Account{}, err
	}
	structureChanged := before.Type != write.Type ||
		before.NormalBalance != write.NormalBalance ||
		before.ParentAccountID != write.ParentAccountID
	if structureChanged {
		var inUse bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM journal_lines
				WHERE company_id = $1 AND account_id = $2
			)
		`, companyID, accountID).Scan(&inUse); err != nil {
			return Account{}, fmt.Errorf("check account posting history: %w", err)
		}
		if inUse {
			return Account{}, ErrAccountInUse
		}
	}
	if before.Type != write.Type {
		var mismatchedChild bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM accounts
				WHERE company_id = $1 AND parent_account_id = $2
				  AND account_type <> $3
			)
		`, companyID, accountID, write.Type).Scan(&mismatchedChild); err != nil {
			return Account{}, fmt.Errorf("check account subaccount types: %w", err)
		}
		if mismatchedChild {
			return Account{}, ErrInvalidRequest
		}
	}
	if err := validateAccountParent(
		ctx, tx, companyID, accountID, write.ParentAccountID, write.Type, write.IsActive,
	); err != nil {
		return Account{}, err
	}
	if before.IsActive && !write.IsActive {
		hasActiveDescendant, err := accountHasActiveDescendants(ctx, tx, companyID, accountID)
		if err != nil {
			return Account{}, err
		}
		if hasActiveDescendant {
			return Account{}, ErrAccountHasChildren
		}
	}

	if before.Code != write.Code || before.Name != write.Name ||
		before.Type != write.Type || before.NormalBalance != write.NormalBalance ||
		before.ParentAccountID != write.ParentAccountID || before.IsActive != write.IsActive {
		if _, err := tx.Exec(ctx, `
			UPDATE accounts
			SET code = $3, name = $4, account_type = $5, normal_balance = $6,
			    parent_account_id = NULLIF($7, '')::uuid, is_active = $8, updated_at = now()
			WHERE company_id = $1 AND id = $2
		`, companyID, accountID, write.Code, write.Name, write.Type,
			write.NormalBalance, write.ParentAccountID, write.IsActive); err != nil {
			return Account{}, mapAccountWriteDatabaseError(err)
		}
	}

	account, err = loadAccount(ctx, tx, companyID, accountID)
	if err != nil {
		return Account{}, err
	}
	if err := setAccountWriteResult(ctx, tx, companyID, idempotencyKey, accountID); err != nil {
		return Account{}, err
	}
	if !sameAccount(before, account) {
		action := "accounting.account.updated"
		if before.IsActive && !account.IsActive {
			action = "accounting.account.deactivated"
		} else if !before.IsActive && account.IsActive {
			action = "accounting.account.reactivated"
		}
		if err := recordAccountMutation(
			ctx, tx, companyID, actorID, requestID, action, accountID, &before, account,
		); err != nil {
			return Account{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Account{}, mapAccountWriteDatabaseError(err)
	}
	return account, nil
}

func lockAccountMutations(ctx context.Context, tx pgx.Tx, companyID string) error {
	if _, err := tx.Exec(ctx, `
		SELECT pg_advisory_xact_lock(hashtext($1), 11001)
	`, companyID); err != nil {
		return fmt.Errorf("lock company account mutations: %w", err)
	}
	return nil
}

func claimAccountWrite(
	ctx context.Context,
	tx pgx.Tx,
	companyID, idempotencyKey, requestHash string,
) (bool, Account, error) {
	var claimed int
	err := tx.QueryRow(ctx, `
		INSERT INTO account_write_idempotency (company_id, idempotency_key, request_hash)
		VALUES ($1, $2, $3)
		ON CONFLICT (company_id, idempotency_key) DO NOTHING
		RETURNING 1
	`, companyID, idempotencyKey, requestHash).Scan(&claimed)
	if err == nil {
		return true, Account{}, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return false, Account{}, fmt.Errorf("claim account idempotency key: %w", err)
	}

	var existingHash, accountID string
	if err := tx.QueryRow(ctx, `
		SELECT request_hash, COALESCE(account_id::text, '')
		FROM account_write_idempotency
		WHERE company_id = $1 AND idempotency_key = $2
	`, companyID, idempotencyKey).Scan(&existingHash, &accountID); err != nil {
		return false, Account{}, fmt.Errorf("read account idempotency key: %w", err)
	}
	if existingHash != requestHash || accountID == "" {
		return false, Account{}, ErrIdempotencyConflict
	}
	account, err := loadAccount(ctx, tx, companyID, accountID)
	if err != nil {
		return false, Account{}, err
	}
	return false, account, nil
}

func setAccountWriteResult(
	ctx context.Context,
	tx pgx.Tx,
	companyID, idempotencyKey, accountID string,
) error {
	if _, err := tx.Exec(ctx, `
		UPDATE account_write_idempotency
		SET account_id = $3
		WHERE company_id = $1 AND idempotency_key = $2
	`, companyID, idempotencyKey, accountID); err != nil {
		return fmt.Errorf("store idempotent account result: %w", err)
	}
	return nil
}

func validateAccountParent(
	ctx context.Context,
	tx pgx.Tx,
	companyID, accountID, parentAccountID, accountType string,
	isActive bool,
) error {
	if parentAccountID == "" {
		return nil
	}
	if accountID != "" && parentAccountID == accountID {
		return ErrInvalidRequest
	}
	var parentType string
	var parentActive bool
	if err := tx.QueryRow(ctx, `
		SELECT account_type::text, is_active
		FROM accounts
		WHERE company_id = $1 AND id = $2
		FOR SHARE
	`, companyID, parentAccountID).Scan(&parentType, &parentActive); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInvalidRequest
		}
		return fmt.Errorf("read account parent: %w", err)
	}
	if parentType != accountType || (isActive && !parentActive) {
		return ErrInvalidRequest
	}
	if accountID == "" {
		return nil
	}
	var createsCycle bool
	if err := tx.QueryRow(ctx, `
		WITH RECURSIVE ancestors(id, parent_account_id) AS (
			SELECT id, parent_account_id
			FROM accounts
			WHERE company_id = $1 AND id = $2
			UNION
			SELECT parent.id, parent.parent_account_id
			FROM accounts parent
			JOIN ancestors child ON parent.id = child.parent_account_id
			WHERE parent.company_id = $1
		)
		SELECT EXISTS (SELECT 1 FROM ancestors WHERE id = $3)
	`, companyID, parentAccountID, accountID).Scan(&createsCycle); err != nil {
		return fmt.Errorf("check account hierarchy: %w", err)
	}
	if createsCycle {
		return ErrInvalidRequest
	}
	return nil
}

func accountHasActiveDescendants(
	ctx context.Context,
	tx pgx.Tx,
	companyID, accountID string,
) (bool, error) {
	var hasActive bool
	if err := tx.QueryRow(ctx, `
		WITH RECURSIVE descendants(id, is_active) AS (
			SELECT id, is_active
			FROM accounts
			WHERE company_id = $1 AND parent_account_id = $2
			UNION
			SELECT child.id, child.is_active
			FROM accounts child
			JOIN descendants parent ON child.parent_account_id = parent.id
			WHERE child.company_id = $1
		)
		SELECT EXISTS (SELECT 1 FROM descendants WHERE is_active)
	`, companyID, accountID).Scan(&hasActive); err != nil {
		return false, fmt.Errorf("check active account descendants: %w", err)
	}
	return hasActive, nil
}

func loadAccount(ctx context.Context, queryer accountRowQuerier, companyID, accountID string) (Account, error) {
	var account Account
	if err := queryer.QueryRow(ctx, `
		SELECT id::text, code, name, account_type::text, normal_balance,
		       COALESCE(parent_account_id::text, ''),
		       COALESCE((SELECT parent.code FROM accounts parent
		                 WHERE parent.company_id = accounts.company_id
		                   AND parent.id = accounts.parent_account_id), ''),
		       COALESCE((SELECT parent.name FROM accounts parent
		                 WHERE parent.company_id = accounts.company_id
		                   AND parent.id = accounts.parent_account_id), ''),
		       is_system, is_active
		FROM accounts
		WHERE company_id = $1 AND id = $2
	`, companyID, accountID).Scan(
		&account.ID, &account.Code, &account.Name, &account.Type, &account.NormalBalance,
		&account.ParentAccountID, &account.ParentAccountCode, &account.ParentAccountName,
		&account.IsSystem, &account.IsActive,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Account{}, ErrNotFound
		}
		return Account{}, fmt.Errorf("read account: %w", err)
	}
	return account, nil
}

func loadAccountForUpdate(
	ctx context.Context,
	tx pgx.Tx,
	companyID, accountID string,
) (Account, error) {
	var account Account
	if err := tx.QueryRow(ctx, `
		SELECT id::text, code, name, account_type::text, normal_balance,
		       COALESCE(parent_account_id::text, ''),
		       COALESCE((SELECT parent.code FROM accounts parent
		                 WHERE parent.company_id = accounts.company_id
		                   AND parent.id = accounts.parent_account_id), ''),
		       COALESCE((SELECT parent.name FROM accounts parent
		                 WHERE parent.company_id = accounts.company_id
		                   AND parent.id = accounts.parent_account_id), ''),
		       is_system, is_active
		FROM accounts
		WHERE company_id = $1 AND id = $2
		FOR UPDATE
	`, companyID, accountID).Scan(
		&account.ID, &account.Code, &account.Name, &account.Type, &account.NormalBalance,
		&account.ParentAccountID, &account.ParentAccountCode, &account.ParentAccountName,
		&account.IsSystem, &account.IsActive,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Account{}, ErrNotFound
		}
		return Account{}, fmt.Errorf("lock account for update: %w", err)
	}
	return account, nil
}

func recordAccountMutation(
	ctx context.Context,
	tx pgx.Tx,
	companyID, actorID, requestID, action, accountID string,
	before *Account,
	after Account,
) error {
	var beforeValues any
	if before != nil {
		encoded, err := json.Marshal(accountAuditValues(*before))
		if err != nil {
			return fmt.Errorf("encode previous account values: %w", err)
		}
		beforeValues = string(encoded)
	}
	afterValues, err := json.Marshal(accountAuditValues(after))
	if err != nil {
		return fmt.Errorf("encode account values: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_log (
			company_id, actor_user_id, action, entity_type, entity_id, request_id,
			before_values, after_values
		)
		VALUES ($1, $2, $3, 'account', $4, NULLIF($5, ''),
		        $6::jsonb, $7::jsonb)
	`, companyID, actorID, action, accountID, requestID, beforeValues, string(afterValues)); err != nil {
		return fmt.Errorf("audit account mutation: %w", err)
	}
	return nil
}

func accountAuditValues(account Account) map[string]any {
	return map[string]any{
		"code":            account.Code,
		"name":            account.Name,
		"type":            account.Type,
		"normalBalance":   account.NormalBalance,
		"parentAccountId": account.ParentAccountID,
		"isActive":        account.IsActive,
		"isSystem":        account.IsSystem,
	}
}

func sameAccount(first, second Account) bool {
	return first.Code == second.Code && first.Name == second.Name &&
		first.Type == second.Type && first.NormalBalance == second.NormalBalance &&
		first.ParentAccountID == second.ParentAccountID &&
		first.IsActive == second.IsActive && first.IsSystem == second.IsSystem
}

func mapAccountWriteDatabaseError(err error) error {
	var databaseError *pgconn.PgError
	if errors.As(err, &databaseError) {
		if databaseError.Code == "23505" && databaseError.ConstraintName == "accounts_company_code_unique" {
			return ErrAccountConflict
		}
		if databaseError.Code == "23503" && databaseError.ConstraintName == "accounts_parent_same_company_fk" {
			return ErrInvalidRequest
		}
	}
	return fmt.Errorf("write accounting account: %w", err)
}
