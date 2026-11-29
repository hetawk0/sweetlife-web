package identity

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

const businessSetupLockID = 917532942

func (repo *Repository) GetBusinessSetup(ctx context.Context) (BusinessSetup, error) {
	return scanBusinessSetup(repo.pool.QueryRow(ctx, businessSetupQuery))
}

func (repo *Repository) InitializeBusinessSetup(
	ctx context.Context,
	actorID string,
	input BusinessSetupInput,
) (BusinessSetup, error) {
	tx, err := repo.pool.Begin(ctx)
	if err != nil {
		return BusinessSetup{}, fmt.Errorf("begin business setup: %w", err)
	}
	defer rollback(ctx, tx)

	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1, $2)", businessSetupLockID, 1); err != nil {
		return BusinessSetup{}, fmt.Errorf("lock business setup: %w", err)
	}
	var isSuperAdmin bool
	if err := tx.QueryRow(ctx, `
		SELECT is_active AND platform_role = 'super_admin'
		FROM users
		WHERE id = $1
		FOR UPDATE
	`, actorID).Scan(&isSuperAdmin); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return BusinessSetup{}, ErrForbidden
		}
		return BusinessSetup{}, fmt.Errorf("verify business setup administrator: %w", err)
	}
	if !isSuperAdmin {
		return BusinessSetup{}, ErrForbidden
	}
	existing, err := scanBusinessSetup(tx.QueryRow(ctx, businessSetupQuery))
	if err == nil {
		if !sameBusinessSetup(existing, input) {
			return BusinessSetup{}, ErrBusinessSetupExists
		}
		return existing, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return BusinessSetup{}, err
	}

	var groupID, companyID string
	if err := tx.QueryRow(ctx, `
		INSERT INTO company_groups (name)
		VALUES ($1)
		RETURNING id::text
	`, input.GroupName).Scan(&groupID); err != nil {
		return BusinessSetup{}, fmt.Errorf("create company group: %w", err)
	}
	if err := tx.QueryRow(ctx, `
		INSERT INTO companies (
			group_id, name, base_currency, time_zone,
			financial_year_start_month, financial_year_start_day
		)
		VALUES ($1, $2, $3, 'Africa/Monrovia', $4, $5)
		RETURNING id::text
	`, groupID, input.CompanyName, input.BaseCurrency,
		input.FinancialYearStartMonth, input.FinancialYearStartDay,
	).Scan(&companyID); err != nil {
		return BusinessSetup{}, fmt.Errorf("create water company: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO memberships (company_id, user_id, role)
		VALUES ($1, $2, 'owner')
	`, companyID, actorID); err != nil {
		return BusinessSetup{}, fmt.Errorf("assign setup administrator as company owner: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO system_business_setup (id, group_id, water_company_id, configured_by)
		VALUES (true, $1, $2, $3)
	`, groupID, companyID, actorID); err != nil {
		return BusinessSetup{}, fmt.Errorf("save business setup state: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_log (actor_user_id, action, entity_type, entity_id, after_values)
		VALUES (
			$1, 'platform.business_setup.completed', 'company_group', $2,
			jsonb_build_object(
				'groupName', $3::text, 'companyName', $4::text, 'companyId', $5::text,
				'baseCurrency', $6::text, 'financialYearStartMonth', $7::integer,
				'financialYearStartDay', $8::integer
			)
		)
	`, actorID, groupID, input.GroupName, input.CompanyName, companyID,
		input.BaseCurrency, input.FinancialYearStartMonth, input.FinancialYearStartDay,
	); err != nil {
		return BusinessSetup{}, fmt.Errorf("audit business setup: %w", err)
	}
	result, err := scanBusinessSetup(tx.QueryRow(ctx, businessSetupQuery))
	if err != nil {
		return BusinessSetup{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return BusinessSetup{}, fmt.Errorf("commit business setup: %w", err)
	}
	return result, nil
}

const businessSetupQuery = `
	SELECT setup.group_id::text, groups.name, setup.water_company_id::text,
	       companies.name, companies.base_currency,
	       companies.financial_year_start_month, companies.financial_year_start_day,
	       companies.time_zone
	FROM system_business_setup setup
	JOIN company_groups groups ON groups.id = setup.group_id
	JOIN companies ON companies.id = setup.water_company_id
	WHERE setup.id = true
`

func scanBusinessSetup(row pgx.Row) (BusinessSetup, error) {
	var setup BusinessSetup
	err := row.Scan(
		&setup.GroupID, &setup.GroupName, &setup.CompanyID, &setup.CompanyName,
		&setup.BaseCurrency, &setup.FinancialYearStartMonth,
		&setup.FinancialYearStartDay, &setup.TimeZone,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return BusinessSetup{}, ErrNotFound
	}
	if err != nil {
		return BusinessSetup{}, fmt.Errorf("read business setup: %w", err)
	}
	return setup, nil
}

func sameBusinessSetup(existing BusinessSetup, input BusinessSetupInput) bool {
	return existing.GroupName == input.GroupName &&
		existing.CompanyName == input.CompanyName &&
		existing.BaseCurrency == input.BaseCurrency &&
		existing.FinancialYearStartMonth == input.FinancialYearStartMonth &&
		existing.FinancialYearStartDay == input.FinancialYearStartDay
}
