package accounting

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) (*Repository, error) {
	if pool == nil {
		return nil, errors.New("accounting database pool is required")
	}
	return &Repository{pool: pool}, nil
}

func (repo *Repository) GetBaseCurrency(ctx context.Context, companyID string) (string, error) {
	var currency string
	if err := repo.pool.QueryRow(ctx, `
		SELECT base_currency
		FROM companies
		WHERE id = $1 AND is_active
	`, companyID).Scan(&currency); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrNotFound
		}
		return "", fmt.Errorf("read accounting company currency: %w", err)
	}
	return currency, nil
}

func (repo *Repository) CountAccounts(
	ctx context.Context,
	companyID, search, accountType, status string,
) (int, error) {
	search = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(search)
	var count int
	if err := repo.pool.QueryRow(ctx, `
		SELECT count(*)
		FROM accounts
		WHERE company_id = $1
		  AND ($2::text = '' OR code ILIKE '%' || $2 || '%' ESCAPE '\'
		       OR name ILIKE '%' || $2 || '%' ESCAPE '\')
		  AND ($3::text = '' OR account_type::text = $3)
		  AND ($4::text = 'all' OR is_active = ($4::text = 'active'))
	`, companyID, search, accountType, status).Scan(&count); err != nil {
		return 0, fmt.Errorf("count accounting accounts: %w", err)
	}
	return count, nil
}

func (repo *Repository) ListAccounts(
	ctx context.Context,
	companyID string,
	cursor *AccountCursor,
	search string,
	accountType string,
	status string,
	limit int,
) ([]Account, error) {
	var cursorCode, cursorID any
	if cursor != nil {
		cursorCode, cursorID = cursor.Code, cursor.ID
	}
	search = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(search)
	rows, err := repo.pool.Query(ctx, `
		SELECT account.id::text, account.code, account.name, account.account_type::text,
		       account.normal_balance, COALESCE(account.parent_account_id::text, ''),
		       COALESCE(parent.code, ''), COALESCE(parent.name, ''),
		       account.is_system, account.is_active
		FROM accounts account
		LEFT JOIN accounts parent
		  ON parent.company_id = account.company_id
		 AND parent.id = account.parent_account_id
		WHERE account.company_id = $1
		  AND ($2::text = '' OR account.code ILIKE '%' || $2 || '%' ESCAPE '\'
		       OR account.name ILIKE '%' || $2 || '%' ESCAPE '\')
		  AND ($3::text = '' OR account.account_type::text = $3)
		  AND ($4::text = 'all' OR account.is_active = ($4::text = 'active'))
		  AND ($5::text IS NULL OR (account.code, account.id::text) > ($5, $6))
		ORDER BY account.code, account.id
		LIMIT $7
	`, companyID, search, accountType, status, cursorCode, cursorID, limit)
	if err != nil {
		return nil, fmt.Errorf("list accounting accounts: %w", err)
	}
	defer rows.Close()

	accounts := make([]Account, 0, limit)
	for rows.Next() {
		var account Account
		if err := rows.Scan(
			&account.ID, &account.Code, &account.Name, &account.Type, &account.NormalBalance,
			&account.ParentAccountID, &account.ParentAccountCode, &account.ParentAccountName,
			&account.IsSystem, &account.IsActive,
		); err != nil {
			return nil, fmt.Errorf("scan accounting account: %w", err)
		}
		accounts = append(accounts, account)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read accounting accounts: %w", err)
	}
	return accounts, nil
}

func (repo *Repository) ListJournalEntries(
	ctx context.Context,
	companyID string,
	cursor *JournalCursor,
	limit int,
) ([]JournalEntry, error) {
	var cursorDate, cursorID any
	if cursor != nil {
		cursorDate, cursorID = cursor.Date, cursor.ID
	}
	rows, err := repo.pool.Query(ctx, `
		SELECT entry.id::text, entry.entry_date::text, entry.memo, entry.source_type,
		       COALESCE(entry.reversal_of::text, ''), entry.created_at,
		       count(line.id)::integer,
		       COALESCE(sum(line.debit_minor), 0)::bigint,
		       COALESCE(sum(line.credit_minor), 0)::bigint
		FROM journal_entries entry
		JOIN journal_lines line
		  ON line.company_id = entry.company_id
		 AND line.journal_entry_id = entry.id
		WHERE entry.company_id = $1
		  AND ($2::date IS NULL OR (entry.entry_date, entry.id::text) < ($2, $3))
		GROUP BY entry.id
		ORDER BY entry.entry_date DESC, entry.id DESC
		LIMIT $4
	`, companyID, cursorDate, cursorID, limit)
	if err != nil {
		return nil, fmt.Errorf("list journal entries: %w", err)
	}
	defer rows.Close()

	entries := make([]JournalEntry, 0, limit)
	for rows.Next() {
		var entry JournalEntry
		if err := rows.Scan(
			&entry.ID, &entry.Date, &entry.Memo, &entry.SourceType, &entry.ReversalOf,
			&entry.CreatedAt, &entry.LineCount, &entry.DebitTotalMinor, &entry.CreditTotalMinor,
		); err != nil {
			return nil, fmt.Errorf("scan journal entry: %w", err)
		}
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read journal entries: %w", err)
	}
	return entries, nil
}

func (repo *Repository) CreateJournal(
	ctx context.Context,
	companyID, actorID, idempotencyKey, requestHash string,
	entryDate time.Time,
	memo string,
	lines []JournalLine,
) (JournalEntry, error) {
	tx, err := repo.pool.Begin(ctx)
	if err != nil {
		return JournalEntry{}, fmt.Errorf("begin journal transaction: %w", err)
	}
	defer rollback(ctx, tx)

	existingID, existingHash, err := readIdempotentJournal(ctx, tx, companyID, idempotencyKey)
	if err != nil {
		return JournalEntry{}, err
	}
	if existingID != "" {
		if existingHash != requestHash {
			return JournalEntry{}, ErrIdempotencyConflict
		}
		entry, err := loadJournalEntry(ctx, tx, companyID, existingID)
		if err != nil {
			return JournalEntry{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return JournalEntry{}, fmt.Errorf("commit idempotent journal read: %w", err)
		}
		return entry, nil
	}

	for _, line := range lines {
		var active bool
		if err := tx.QueryRow(ctx, `
			SELECT is_active
			FROM accounts
			WHERE company_id = $1 AND id = $2
			FOR SHARE
		`, companyID, line.AccountID).Scan(&active); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return JournalEntry{}, ErrNotFound
			}
			return JournalEntry{}, fmt.Errorf("verify journal account: %w", err)
		}
		if !active {
			return JournalEntry{}, ErrNotFound
		}
	}

	var entryID string
	err = tx.QueryRow(ctx, `
		INSERT INTO journal_entries (
			company_id, entry_date, memo, source_type,
			idempotency_key, request_hash, created_by
		)
		VALUES ($1, $2, $3, 'manual_journal', $4, $5, $6)
		ON CONFLICT (company_id, idempotency_key) DO NOTHING
		RETURNING id::text
	`, companyID, entryDate, memo, idempotencyKey, requestHash, actorID).Scan(&entryID)
	if errors.Is(err, pgx.ErrNoRows) {
		existingID, existingHash, err = readIdempotentJournal(ctx, tx, companyID, idempotencyKey)
		if err != nil {
			return JournalEntry{}, err
		}
		if existingID == "" || existingHash != requestHash {
			return JournalEntry{}, ErrIdempotencyConflict
		}
		entry, err := loadJournalEntry(ctx, tx, companyID, existingID)
		if err != nil {
			return JournalEntry{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return JournalEntry{}, fmt.Errorf("commit concurrent journal retry: %w", err)
		}
		return entry, nil
	}
	if err != nil {
		return JournalEntry{}, mapJournalDatabaseError(err)
	}

	for _, line := range lines {
		if _, err := tx.Exec(ctx, `
			INSERT INTO journal_lines (
				company_id, journal_entry_id, account_id, line_number, description,
				currency, transaction_amount_minor, exchange_rate, exchange_rate_source,
				debit_minor, credit_minor
			)
			VALUES ($1, $2, $3, $4, NULLIF($5, ''), $6, $7, $8, NULLIF($9, ''), $10, $11)
		`, companyID, entryID, line.AccountID, line.LineNumber, line.Description,
			line.Currency, line.AmountMinor, line.ExchangeRate, line.ExchangeRateSource,
			line.DebitMinor, line.CreditMinor); err != nil {
			return JournalEntry{}, mapJournalDatabaseError(err)
		}
	}

	auditValues, err := json.Marshal(map[string]any{
		"entryDate": entryDate.Format("2006-01-02"),
		"memo":      memo,
		"lineCount": len(lines),
	})
	if err != nil {
		return JournalEntry{}, fmt.Errorf("encode journal audit values: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_log (
			company_id, actor_user_id, action, entity_type, entity_id, after_values
		)
		VALUES ($1, $2, 'accounting.journal.posted', 'journal_entry', $3, $4::jsonb)
	`, companyID, actorID, entryID, string(auditValues)); err != nil {
		return JournalEntry{}, fmt.Errorf("audit journal posting: %w", err)
	}

	entry, err := loadJournalEntry(ctx, tx, companyID, entryID)
	if err != nil {
		return JournalEntry{}, err
	}
	entry.Created = true
	if err := tx.Commit(ctx); err != nil {
		return JournalEntry{}, mapJournalDatabaseError(err)
	}
	return entry, nil
}

func (repo *Repository) ReverseJournal(
	ctx context.Context,
	companyID, actorID, originalID, idempotencyKey, requestHash string,
	reversalDate time.Time,
	memo string,
) (JournalEntry, error) {
	tx, err := repo.pool.Begin(ctx)
	if err != nil {
		return JournalEntry{}, fmt.Errorf("begin journal reversal: %w", err)
	}
	defer rollback(ctx, tx)

	if _, err := tx.Exec(ctx, `
		SELECT pg_advisory_xact_lock(hashtext($1), hashtext($2))
	`, companyID, idempotencyKey); err != nil {
		return JournalEntry{}, fmt.Errorf("lock journal reversal request: %w", err)
	}
	existingID, existingHash, err := readIdempotentJournal(ctx, tx, companyID, idempotencyKey)
	if err != nil {
		return JournalEntry{}, err
	}
	if existingID != "" {
		if existingHash != requestHash {
			return JournalEntry{}, ErrIdempotencyConflict
		}
		entry, err := loadJournalEntry(ctx, tx, companyID, existingID)
		if err != nil {
			return JournalEntry{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return JournalEntry{}, fmt.Errorf("commit idempotent journal reversal read: %w", err)
		}
		return entry, nil
	}

	var lockedEntryID string
	if err := tx.QueryRow(ctx, `
		SELECT id::text FROM journal_entries
		WHERE company_id = $1 AND id = $2
		FOR UPDATE
	`, companyID, originalID).Scan(&lockedEntryID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return JournalEntry{}, ErrNotFound
		}
		return JournalEntry{}, fmt.Errorf("lock original journal entry: %w", err)
	}
	var alreadyReversed bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM journal_entries
			WHERE company_id = $1 AND reversal_of = $2
		)
	`, companyID, originalID).Scan(&alreadyReversed); err != nil {
		return JournalEntry{}, fmt.Errorf("check existing journal reversal: %w", err)
	}
	if alreadyReversed {
		return JournalEntry{}, ErrAlreadyReversed
	}
	original, err := loadJournalEntry(ctx, tx, companyID, originalID)
	if err != nil {
		return JournalEntry{}, err
	}

	var reversalID string
	err = tx.QueryRow(ctx, `
		INSERT INTO journal_entries (
			company_id, entry_date, memo, source_type, source_id, idempotency_key,
			request_hash, reversal_of, created_by
		)
		VALUES ($1, $2, $3, 'journal_reversal', $4, $5, $6, $4, $7)
		ON CONFLICT (company_id, idempotency_key) DO NOTHING
		RETURNING id::text
	`, companyID, reversalDate, memo, originalID, idempotencyKey, requestHash, actorID).Scan(&reversalID)
	if errors.Is(err, pgx.ErrNoRows) {
		existingID, existingHash, err = readIdempotentJournal(ctx, tx, companyID, idempotencyKey)
		if err != nil {
			return JournalEntry{}, err
		}
		if existingID == "" || existingHash != requestHash {
			return JournalEntry{}, ErrIdempotencyConflict
		}
		entry, err := loadJournalEntry(ctx, tx, companyID, existingID)
		if err != nil {
			return JournalEntry{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return JournalEntry{}, fmt.Errorf("commit concurrent journal reversal retry: %w", err)
		}
		return entry, nil
	}
	if err != nil {
		return JournalEntry{}, mapJournalDatabaseError(err)
	}

	for index, line := range original.Lines {
		if _, err := tx.Exec(ctx, `
			INSERT INTO journal_lines (
				company_id, journal_entry_id, account_id, line_number, description,
				currency, transaction_amount_minor, exchange_rate, exchange_rate_source,
				debit_minor, credit_minor
			)
			VALUES ($1, $2, $3, $4, NULLIF($5, ''), $6, $7, $8, NULLIF($9, ''), $10, $11)
		`, companyID, reversalID, line.AccountID, index+1, line.Description,
			line.Currency, line.AmountMinor, line.ExchangeRate, line.ExchangeRateSource,
			line.CreditMinor, line.DebitMinor); err != nil {
			return JournalEntry{}, mapJournalDatabaseError(err)
		}
	}

	auditValues, err := json.Marshal(map[string]string{
		"reversalOf": originalID,
		"entryDate":  reversalDate.Format("2006-01-02"),
		"memo":       memo,
	})
	if err != nil {
		return JournalEntry{}, fmt.Errorf("encode journal reversal audit values: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_log (
			company_id, actor_user_id, action, entity_type, entity_id, after_values
		)
		VALUES ($1, $2, 'accounting.journal.reversed', 'journal_entry', $3, $4::jsonb)
	`, companyID, actorID, reversalID, string(auditValues)); err != nil {
		return JournalEntry{}, fmt.Errorf("audit journal reversal: %w", err)
	}

	reversal, err := loadJournalEntry(ctx, tx, companyID, reversalID)
	if err != nil {
		return JournalEntry{}, err
	}
	reversal.Created = true
	if err := tx.Commit(ctx); err != nil {
		return JournalEntry{}, mapJournalDatabaseError(err)
	}
	return reversal, nil
}

type journalRowQuerier interface {
	QueryRow(context.Context, string, ...any) pgx.Row
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

func readIdempotentJournal(
	ctx context.Context,
	queryer interface {
		QueryRow(context.Context, string, ...any) pgx.Row
	},
	companyID, idempotencyKey string,
) (string, string, error) {
	var entryID, requestHash string
	err := queryer.QueryRow(ctx, `
		SELECT id::text, request_hash
		FROM journal_entries
		WHERE company_id = $1 AND idempotency_key = $2
	`, companyID, idempotencyKey).Scan(&entryID, &requestHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", nil
	}
	if err != nil {
		return "", "", fmt.Errorf("read idempotent journal: %w", err)
	}
	return entryID, requestHash, nil
}

func loadJournalEntry(
	ctx context.Context,
	queryer journalRowQuerier,
	companyID, entryID string,
) (JournalEntry, error) {
	var entry JournalEntry
	if err := queryer.QueryRow(ctx, `
		SELECT id::text, entry_date::text, memo, source_type,
		       COALESCE(reversal_of::text, ''), created_at
		FROM journal_entries
		WHERE company_id = $1 AND id = $2
	`, companyID, entryID).Scan(
		&entry.ID, &entry.Date, &entry.Memo, &entry.SourceType, &entry.ReversalOf, &entry.CreatedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return JournalEntry{}, ErrNotFound
		}
		return JournalEntry{}, fmt.Errorf("read journal entry: %w", err)
	}

	rows, err := queryer.Query(ctx, `
		SELECT line.account_id::text, account.code, account.name, line.line_number,
		       COALESCE(line.description, ''), line.currency, line.transaction_amount_minor,
		       line.exchange_rate::text, COALESCE(line.exchange_rate_source, ''),
		       line.debit_minor, line.credit_minor
		FROM journal_lines line
		JOIN accounts account
		  ON account.company_id = line.company_id AND account.id = line.account_id
		WHERE line.company_id = $1 AND line.journal_entry_id = $2
		ORDER BY line.line_number
	`, companyID, entryID)
	if err != nil {
		return JournalEntry{}, fmt.Errorf("read journal lines: %w", err)
	}
	defer rows.Close()
	entry.Lines = make([]JournalLine, 0, 4)
	for rows.Next() {
		var line JournalLine
		if err := rows.Scan(
			&line.AccountID, &line.AccountCode, &line.AccountName, &line.LineNumber,
			&line.Description, &line.Currency, &line.AmountMinor, &line.ExchangeRate,
			&line.ExchangeRateSource, &line.DebitMinor, &line.CreditMinor,
		); err != nil {
			return JournalEntry{}, fmt.Errorf("scan journal line: %w", err)
		}
		entry.LineCount++
		entry.DebitTotalMinor += line.DebitMinor
		entry.CreditTotalMinor += line.CreditMinor
		entry.Lines = append(entry.Lines, line)
	}
	if err := rows.Err(); err != nil {
		return JournalEntry{}, fmt.Errorf("read journal lines: %w", err)
	}
	return entry, nil
}

func mapJournalDatabaseError(err error) error {
	var databaseError *pgconn.PgError
	if errors.As(err, &databaseError) {
		switch databaseError.ConstraintName {
		case "journal_entry_period_unlocked":
			return ErrPeriodLocked
		case "journal_entries_one_reversal_idx":
			return ErrAlreadyReversed
		}
	}
	return fmt.Errorf("write accounting journal: %w", err)
}

func rollback(ctx context.Context, tx pgx.Tx) {
	_ = tx.Rollback(ctx)
}
