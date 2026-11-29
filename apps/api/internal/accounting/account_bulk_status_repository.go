package accounting

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

func (repo *Repository) UpdateAccountStatuses(
	ctx context.Context,
	companyID, actorID, idempotencyKey, requestID, requestHash string,
	accountIDs []string,
	isActive bool,
) ([]Account, error) {
	tx, err := repo.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin account status update: %w", err)
	}
	defer rollback(ctx, tx)

	if err := lockAccountMutations(ctx, tx, companyID); err != nil {
		return nil, err
	}
	claimed, previousResult, err := claimAccountStatusBatch(
		ctx, tx, companyID, idempotencyKey, requestHash,
	)
	if err != nil {
		return nil, err
	}
	if !claimed {
		if err := tx.Commit(ctx); err != nil {
			return nil, fmt.Errorf("commit idempotent account status read: %w", err)
		}
		return previousResult, nil
	}

	accounts, err := lockAccountStatusTargets(ctx, tx, companyID, accountIDs)
	if err != nil {
		return nil, err
	}
	if len(accounts) != len(accountIDs) {
		return nil, ErrNotFound
	}
	if isActive {
		if err := validateAccountStatusParents(ctx, tx, companyID, accountIDs); err != nil {
			return nil, err
		}
	} else {
		hasUnselectedActiveDescendants, err := accountHasUnselectedActiveDescendants(
			ctx, tx, companyID, accountIDs,
		)
		if err != nil {
			return nil, err
		}
		if hasUnselectedActiveDescendants {
			return nil, ErrAccountHasChildren
		}
	}

	if _, err := tx.Exec(ctx, `
		UPDATE accounts
		SET is_active = $3, updated_at = now()
		WHERE company_id = $1 AND id = ANY($2::uuid[]) AND is_active <> $3
	`, companyID, accountIDs, isActive); err != nil {
		return nil, fmt.Errorf("update account statuses: %w", err)
	}
	for index := range accounts {
		before := accounts[index]
		if before.IsActive == isActive {
			continue
		}
		accounts[index].IsActive = isActive
		action := "accounting.account.deactivated"
		if isActive {
			action = "accounting.account.reactivated"
		}
		if err := recordAccountMutation(
			ctx, tx, companyID, actorID, requestID, action,
			before.ID, &before, accounts[index],
		); err != nil {
			return nil, err
		}
	}

	result, err := json.Marshal(accounts)
	if err != nil {
		return nil, fmt.Errorf("encode account status results: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE account_bulk_status_idempotency
		SET result = $3::jsonb
		WHERE company_id = $1 AND idempotency_key = $2
	`, companyID, idempotencyKey, string(result)); err != nil {
		return nil, fmt.Errorf("store idempotent account status result: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit account status update: %w", err)
	}
	return accounts, nil
}

func claimAccountStatusBatch(
	ctx context.Context,
	tx pgx.Tx,
	companyID, idempotencyKey, requestHash string,
) (bool, []Account, error) {
	var claimed int
	err := tx.QueryRow(ctx, `
		INSERT INTO account_bulk_status_idempotency (
			company_id, idempotency_key, request_hash
		)
		VALUES ($1, $2, $3)
		ON CONFLICT (company_id, idempotency_key) DO NOTHING
		RETURNING 1
	`, companyID, idempotencyKey, requestHash).Scan(&claimed)
	if err == nil {
		return true, nil, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return false, nil, fmt.Errorf("claim account status idempotency key: %w", err)
	}

	var existingHash string
	var resultJSON []byte
	if err := tx.QueryRow(ctx, `
		SELECT request_hash, result
		FROM account_bulk_status_idempotency
		WHERE company_id = $1 AND idempotency_key = $2
	`, companyID, idempotencyKey).Scan(&existingHash, &resultJSON); err != nil {
		return false, nil, fmt.Errorf("read account status idempotency key: %w", err)
	}
	if existingHash != requestHash || len(resultJSON) == 0 {
		return false, nil, ErrIdempotencyConflict
	}
	var result []Account
	if err := json.Unmarshal(resultJSON, &result); err != nil {
		return false, nil, fmt.Errorf("decode account status idempotency result: %w", err)
	}
	return false, result, nil
}

func lockAccountStatusTargets(
	ctx context.Context,
	tx pgx.Tx,
	companyID string,
	accountIDs []string,
) ([]Account, error) {
	rows, err := tx.Query(ctx, `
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
		WHERE company_id = $1 AND id = ANY($2::uuid[])
		ORDER BY id
		FOR UPDATE
	`, companyID, accountIDs)
	if err != nil {
		return nil, fmt.Errorf("lock accounts for status update: %w", err)
	}
	defer rows.Close()

	accounts := make([]Account, 0, len(accountIDs))
	for rows.Next() {
		var account Account
		if err := rows.Scan(
			&account.ID, &account.Code, &account.Name, &account.Type, &account.NormalBalance,
			&account.ParentAccountID, &account.ParentAccountCode, &account.ParentAccountName,
			&account.IsSystem, &account.IsActive,
		); err != nil {
			return nil, fmt.Errorf("scan account status target: %w", err)
		}
		accounts = append(accounts, account)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read account status targets: %w", err)
	}
	return accounts, nil
}

func validateAccountStatusParents(
	ctx context.Context,
	tx pgx.Tx,
	companyID string,
	accountIDs []string,
) error {
	var hasInactiveUnselectedParent bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM accounts child
			JOIN accounts parent
			  ON parent.company_id = child.company_id
			 AND parent.id = child.parent_account_id
			WHERE child.company_id = $1
			  AND child.id = ANY($2::uuid[])
			  AND parent.id <> ALL($2::uuid[])
			  AND NOT parent.is_active
		)
	`, companyID, accountIDs).Scan(&hasInactiveUnselectedParent); err != nil {
		return fmt.Errorf("validate account status parents: %w", err)
	}
	if hasInactiveUnselectedParent {
		return ErrInvalidRequest
	}
	return nil
}

func accountHasUnselectedActiveDescendants(
	ctx context.Context,
	tx pgx.Tx,
	companyID string,
	accountIDs []string,
) (bool, error) {
	var hasActiveDescendant bool
	if err := tx.QueryRow(ctx, `
		WITH RECURSIVE descendants(root_id, id, is_active) AS (
			SELECT id, id, is_active
			FROM accounts
			WHERE company_id = $1 AND id = ANY($2::uuid[])
			UNION
			SELECT descendants.root_id, child.id, child.is_active
			FROM accounts child
			JOIN descendants ON child.parent_account_id = descendants.id
			WHERE child.company_id = $1
		)
		SELECT EXISTS (
			SELECT 1 FROM descendants
			WHERE id <> ALL($2::uuid[]) AND is_active
		)
	`, companyID, accountIDs).Scan(&hasActiveDescendant); err != nil {
		return false, fmt.Errorf("check account status descendants: %w", err)
	}
	return hasActiveDescendant, nil
}
