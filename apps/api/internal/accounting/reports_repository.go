package accounting

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

func (repo *Repository) GetTrialBalance(
	ctx context.Context,
	companyID string,
	asOf time.Time,
	cursor *TrialBalanceCursor,
	limit int,
) (TrialBalanceData, error) {
	tx, err := repo.pool.BeginTx(ctx, pgx.TxOptions{
		IsoLevel:   pgx.RepeatableRead,
		AccessMode: pgx.ReadOnly,
	})
	if err != nil {
		return TrialBalanceData{}, fmt.Errorf("begin trial balance read: %w", err)
	}
	defer rollback(ctx, tx)

	var data TrialBalanceData
	if err := tx.QueryRow(ctx, `
		SELECT count(*)
		FROM accounts
		WHERE company_id = $1
	`, companyID).Scan(&data.TotalCount); err != nil {
		return TrialBalanceData{}, fmt.Errorf("count trial balance accounts: %w", err)
	}

	var debitText, creditText string
	if err := tx.QueryRow(ctx, `
		WITH account_balances AS (
			SELECT account.id,
			       COALESCE(sum(CASE
			           WHEN entry.id IS NULL THEN 0
			           ELSE line.debit_minor - line.credit_minor
			       END), 0) AS net_minor
			FROM accounts account
			LEFT JOIN journal_lines line
			  ON line.company_id = account.company_id
			 AND line.account_id = account.id
			LEFT JOIN journal_entries entry
			  ON entry.company_id = line.company_id
			 AND entry.id = line.journal_entry_id
			 AND entry.entry_date <= $2
			WHERE account.company_id = $1
			GROUP BY account.id
		)
		SELECT COALESCE(sum(CASE WHEN net_minor > 0 THEN net_minor ELSE 0 END), 0)::text,
		       COALESCE(sum(CASE WHEN net_minor < 0 THEN -net_minor ELSE 0 END), 0)::text
		FROM account_balances
	`, companyID, asOf).Scan(&debitText, &creditText); err != nil {
		return TrialBalanceData{}, fmt.Errorf("sum trial balance entries: %w", err)
	}
	data.TotalDebitsMinor, err = parseReportAmount(debitText)
	if err != nil {
		return TrialBalanceData{}, err
	}
	data.TotalCreditsMinor, err = parseReportAmount(creditText)
	if err != nil {
		return TrialBalanceData{}, err
	}

	var cursorCode, cursorID any
	if cursor != nil {
		cursorCode, cursorID = cursor.Code, cursor.ID
	}
	rows, err := tx.Query(ctx, `
		SELECT account.id::text, account.code, account.name, account.account_type::text,
		       GREATEST(COALESCE(sum(CASE
		           WHEN entry.id IS NULL THEN 0
		           ELSE line.debit_minor - line.credit_minor
		       END), 0), 0)::text,
		       GREATEST(-COALESCE(sum(CASE
		           WHEN entry.id IS NULL THEN 0
		           ELSE line.debit_minor - line.credit_minor
		       END), 0), 0)::text
		FROM accounts account
		LEFT JOIN journal_lines line
		  ON line.company_id = account.company_id
		 AND line.account_id = account.id
		LEFT JOIN journal_entries entry
		  ON entry.company_id = line.company_id
		 AND entry.id = line.journal_entry_id
		 AND entry.entry_date <= $2
		WHERE account.company_id = $1
		  AND ($3::text IS NULL OR (account.code, account.id::text) > ($3, $4))
		GROUP BY account.id
		ORDER BY account.code, account.id
		LIMIT $5
	`, companyID, asOf, cursorCode, cursorID, limit)
	if err != nil {
		return TrialBalanceData{}, fmt.Errorf("list trial balance accounts: %w", err)
	}
	defer rows.Close()

	data.Items = make([]TrialBalanceRow, 0, limit)
	for rows.Next() {
		var row TrialBalanceRow
		var rowDebitText, rowCreditText string
		if err := rows.Scan(
			&row.AccountID, &row.AccountCode, &row.AccountName, &row.AccountType,
			&rowDebitText, &rowCreditText,
		); err != nil {
			return TrialBalanceData{}, fmt.Errorf("scan trial balance account: %w", err)
		}
		row.DebitMinor, err = parseReportAmount(rowDebitText)
		if err != nil {
			return TrialBalanceData{}, err
		}
		row.CreditMinor, err = parseReportAmount(rowCreditText)
		if err != nil {
			return TrialBalanceData{}, err
		}
		data.Items = append(data.Items, row)
	}
	if err := rows.Err(); err != nil {
		return TrialBalanceData{}, fmt.Errorf("read trial balance accounts: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return TrialBalanceData{}, fmt.Errorf("commit trial balance read: %w", err)
	}
	return data, nil
}
