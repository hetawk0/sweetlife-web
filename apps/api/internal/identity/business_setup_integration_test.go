package identity

import (
	"errors"
	"testing"

	"github.com/google/uuid"
)

func TestPostgresBusinessSetupCreatesCompanyOwnerAndIsIdempotent(t *testing.T) {
	ctx, pool := openIntegrationTestDatabase(t)
	repository, err := NewRepository(pool)
	if err != nil {
		t.Fatalf("create identity repository: %v", err)
	}
	input := BusinessSetupInput{
		GroupName:               "Sweet Life Group of Company",
		CompanyName:             "Sweet Life Mineral Water",
		BaseCurrency:            "USD",
		FinancialYearStartMonth: 1,
		FinancialYearStartDay:   1,
	}

	setup, err := repository.GetBusinessSetup(ctx)
	var adminID string
	switch {
	case errors.Is(err, ErrNotFound):
		adminID = uuid.NewString()
		if _, err := pool.Exec(ctx, `
			INSERT INTO users (id, full_name, email, password_hash, platform_role, email_verified_at)
			VALUES ($1, 'Setup Integration Admin', $2, 'unused-test-hash', 'super_admin', now())
		`, adminID, "business-setup-"+adminID+"@example.test"); err != nil {
			t.Fatalf("create setup administrator: %v", err)
		}
		setup, err = repository.InitializeBusinessSetup(ctx, adminID, input)
	case err == nil:
		if !sameBusinessSetup(setup, input) {
			t.Skip("isolated integration database already has a different business setup")
		}
		if err := pool.QueryRow(ctx, `
			SELECT configured_by::text FROM system_business_setup WHERE id = true
		`).Scan(&adminID); err != nil {
			t.Fatalf("read setup administrator: %v", err)
		}
		setup, err = repository.InitializeBusinessSetup(ctx, adminID, input)
	default:
		t.Fatalf("read existing business setup: %v", err)
	}
	if err != nil {
		t.Fatalf("initialize business setup: %v", err)
	}
	if !sameBusinessSetup(setup, input) || setup.TimeZone != "Africa/Monrovia" {
		t.Fatalf("stored business setup = %#v", setup)
	}

	var role string
	if err := pool.QueryRow(ctx, `
		SELECT role::text FROM memberships
		WHERE company_id = $1 AND user_id = $2
	`, setup.CompanyID, adminID).Scan(&role); err != nil {
		t.Fatalf("read setup administrator membership: %v", err)
	}
	if role != "owner" {
		t.Fatalf("setup administrator role = %q, want owner", role)
	}

	var auditedGroupName, auditedCompanyName, auditedCurrency string
	if err := pool.QueryRow(ctx, `
		SELECT after_values->>'groupName', after_values->>'companyName',
		       after_values->>'baseCurrency'
		FROM audit_log
		WHERE action = 'platform.business_setup.completed' AND entity_id = $1
		ORDER BY occurred_at DESC
		LIMIT 1
	`, setup.GroupID).Scan(&auditedGroupName, &auditedCompanyName, &auditedCurrency); err != nil {
		t.Fatalf("read business setup audit record: %v", err)
	}
	if auditedGroupName != input.GroupName || auditedCompanyName != input.CompanyName ||
		auditedCurrency != input.BaseCurrency {
		t.Fatalf("business setup audit values = %q, %q, %q", auditedGroupName, auditedCompanyName, auditedCurrency)
	}

	input.CompanyName = "Different Company"
	if _, err := repository.InitializeBusinessSetup(ctx, adminID, input); !errors.Is(err, ErrBusinessSetupExists) {
		t.Fatalf("changed setup retry error = %v", err)
	}
}

func TestPostgresBusinessSetupRejectsNonAdmin(t *testing.T) {
	ctx, pool := openIntegrationTestDatabase(t)
	repository, err := NewRepository(pool)
	if err != nil {
		t.Fatalf("create identity repository: %v", err)
	}
	userID := uuid.NewString()
	if _, err := pool.Exec(ctx, `
		INSERT INTO users (id, full_name, email, password_hash)
		VALUES ($1, 'Regular User', $2, 'unused-test-hash')
	`, userID, "business-setup-user-"+userID+"@example.test"); err != nil {
		t.Fatalf("create regular user: %v", err)
	}
	_, err = repository.InitializeBusinessSetup(ctx, userID, BusinessSetupInput{
		GroupName:               "Not Allowed",
		CompanyName:             "Not Allowed",
		BaseCurrency:            "USD",
		FinancialYearStartMonth: 1,
		FinancialYearStartDay:   1,
	})
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("non-admin business setup error = %v", err)
	}
}
