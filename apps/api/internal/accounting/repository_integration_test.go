package accounting

import (
	"context"
	"errors"
	"net"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hetawk0/sweetlife-web/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPostgresJournalIsBalancedIdempotentAndAppendOnly(t *testing.T) {
	ctx, pool := openAccountingIntegrationDatabase(t)
	repository, err := NewRepository(pool)
	if err != nil {
		t.Fatalf("create accounting repository: %v", err)
	}
	service, err := NewService(repository)
	if err != nil {
		t.Fatalf("create accounting service: %v", err)
	}

	companyID, actorID, currency := ensureAccountingIntegrationCompany(t, ctx, pool)
	exportRequestID := "account-export-" + uuid.NewString()
	if err := repository.RecordAccountExport(ctx, companyID, actorID, AccountExportAudit{
		Format: accountExportCSV, Status: "active", RowCount: 1,
		Reason: "integration export audit", RequestID: exportRequestID,
	}); err != nil {
		t.Fatalf("record account export audit: %v", err)
	}
	var exportAction, exportEntity, exportReason string
	if err := pool.QueryRow(ctx, `
		SELECT action, entity_type, after_values->>'reason'
		FROM audit_log
		WHERE company_id = $1 AND request_id = $2
	`, companyID, exportRequestID).Scan(&exportAction, &exportEntity, &exportReason); err != nil {
		t.Fatalf("read account export audit event: %v", err)
	}
	if exportAction != "accounting.accounts.exported" ||
		exportEntity != "account" || exportReason != "integration export audit" {
		t.Fatalf("account export audit event = %q, %q, %q",
			exportAction, exportEntity, exportReason)
	}

	var cashAccountID, capitalAccountID string
	if err := pool.QueryRow(ctx, `
		SELECT id::text FROM accounts WHERE company_id = $1 AND code = '1000'
	`, companyID).Scan(&cashAccountID); err != nil {
		t.Fatalf("read default cash account: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		SELECT id::text FROM accounts WHERE company_id = $1 AND code = '3000'
	`, companyID).Scan(&capitalAccountID); err != nil {
		t.Fatalf("read default capital account: %v", err)
	}

	idempotencyKey := "integration-" + uuid.NewString()
	input := JournalInput{
		Date: "2026-01-15",
		Memo: "Integration opening entry",
		Lines: []JournalLineInput{
			{AccountID: cashAccountID, Side: "debit", Currency: currency, AmountMinor: 12500},
			{AccountID: capitalAccountID, Side: "credit", Currency: currency, AmountMinor: 12500},
		},
	}
	first, err := service.CreateJournal(
		ctx, companyID, actorID, idempotencyKey, input,
	)
	if err != nil {
		t.Fatalf("create balanced journal entry: %v", err)
	}
	if !first.Created || first.DebitTotalMinor != 12500 || first.CreditTotalMinor != 12500 {
		t.Fatalf("created journal entry = %#v", first)
	}

	retry, err := service.CreateJournal(
		ctx, companyID, actorID, idempotencyKey, input,
	)
	if err != nil {
		t.Fatalf("retry idempotent journal entry: %v", err)
	}
	if retry.Created || retry.ID != first.ID {
		t.Fatalf("idempotent retry result = %#v, original = %#v", retry, first)
	}

	reversalInput := ReversalInput{Date: "2026-01-16", Memo: "Reverse integration opening entry"}
	reversalKey := "reverse-" + uuid.NewString()
	reversal, err := service.ReverseJournal(
		ctx, companyID, actorID, first.ID, reversalKey, reversalInput,
	)
	if err != nil {
		t.Fatalf("reverse journal entry: %v", err)
	}
	if !reversal.Created || reversal.ReversalOf != first.ID ||
		reversal.DebitTotalMinor != 12500 || reversal.CreditTotalMinor != 12500 ||
		reversal.Lines[0].DebitMinor != 0 || reversal.Lines[0].CreditMinor != 12500 {
		t.Fatalf("reversal entry = %#v", reversal)
	}
	reversalRetry, err := service.ReverseJournal(
		ctx, companyID, actorID, first.ID, reversalKey, reversalInput,
	)
	if err != nil {
		t.Fatalf("retry journal reversal: %v", err)
	}
	if reversalRetry.Created || reversalRetry.ID != reversal.ID {
		t.Fatalf("reversal retry = %#v, original reversal = %#v", reversalRetry, reversal)
	}
	if _, err := service.ReverseJournal(
		ctx, companyID, actorID, first.ID, "reverse-again-"+uuid.NewString(), reversalInput,
	); !errors.Is(err, ErrAlreadyReversed) {
		t.Fatalf("second reversal error = %v", err)
	}

	input.Memo = "Different payload"
	if _, err := service.CreateJournal(
		ctx, companyID, actorID, idempotencyKey, input,
	); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("idempotency conflict error = %v", err)
	}

	if _, err := pool.Exec(ctx, `
		UPDATE journal_entries SET memo = 'changed'
		WHERE company_id = $1 AND id = $2
	`, companyID, first.ID); err == nil {
		t.Fatal("posted journal entry update unexpectedly succeeded")
	}

	if _, err := pool.Exec(ctx, `
		INSERT INTO accounting_period_locks (
			company_id, locked_from, locked_through, reason, locked_by
		)
		VALUES ($1, DATE '2026-02-01', DATE '2026-02-28', 'integration test', $2)
	`, companyID, actorID); err != nil {
		t.Fatalf("lock accounting period: %v", err)
	}
	lockedInput := JournalInput{
		Date: "2026-02-12",
		Memo: "Locked period entry",
		Lines: []JournalLineInput{
			{AccountID: cashAccountID, Side: "debit", Currency: currency, AmountMinor: 100},
			{AccountID: capitalAccountID, Side: "credit", Currency: currency, AmountMinor: 100},
		},
	}
	if _, err := service.CreateJournal(
		ctx, companyID, actorID, "locked-entry-"+uuid.NewString(), lockedInput,
	); !errors.Is(err, ErrPeriodLocked) {
		t.Fatalf("locked period error = %v", err)
	}
}

func ensureAccountingIntegrationCompany(
	t *testing.T,
	ctx context.Context,
	pool *pgxpool.Pool,
) (string, string, string) {
	t.Helper()
	var companyID, actorID, currency string
	err := pool.QueryRow(ctx, `
		SELECT setup.water_company_id::text, setup.configured_by::text, companies.base_currency
		FROM system_business_setup setup
		JOIN companies ON companies.id = setup.water_company_id
		WHERE setup.id = true
	`).Scan(&companyID, &actorID, &currency)
	if errors.Is(err, pgx.ErrNoRows) {
		actorID = uuid.NewString()
		if _, err := pool.Exec(ctx, `
			INSERT INTO users (
				id, full_name, email, password_hash, platform_role, email_verified_at
			)
			VALUES ($1, 'Accounting Integration Admin', $2, 'unused-test-hash', 'super_admin', now())
		`, actorID, "accounting-"+actorID+"@example.test"); err != nil {
			t.Fatalf("create accounting integration user: %v", err)
		}
		var groupID string
		if err := pool.QueryRow(ctx, `
			INSERT INTO company_groups (name)
			VALUES ($1)
			RETURNING id::text
		`, "Accounting Integration "+actorID).Scan(&groupID); err != nil {
			t.Fatalf("create accounting integration group: %v", err)
		}
		if err := pool.QueryRow(ctx, `
			INSERT INTO companies (group_id, name, base_currency)
			VALUES ($1, 'Mineral Water Integration', 'USD')
			RETURNING id::text
		`, groupID).Scan(&companyID); err != nil {
			t.Fatalf("create accounting integration company: %v", err)
		}
		currency = "USD"
		if _, err := pool.Exec(ctx, `
			INSERT INTO memberships (company_id, user_id, role)
			VALUES ($1, $2, 'owner')
		`, companyID, actorID); err != nil {
			t.Fatalf("create accounting integration membership: %v", err)
		}
		if _, err := pool.Exec(ctx, `
			INSERT INTO system_business_setup (id, group_id, water_company_id, configured_by)
			VALUES (true, $3, $1, $2)
		`, companyID, actorID, groupID); err != nil {
			t.Fatalf("configure accounting integration company: %v", err)
		}
		return companyID, actorID, currency
	}
	if err != nil {
		t.Fatalf("read accounting integration company: %v", err)
	}
	return companyID, actorID, currency
}

func openAccountingIntegrationDatabase(t *testing.T) (context.Context, *pgxpool.Pool) {
	t.Helper()
	databaseURL := os.Getenv("SWEETLIFE_TEST_DATABASE_URL")
	remoteTestURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		databaseURL = remoteTestURL
	}
	if databaseURL == "" {
		t.Skip("set SWEETLIFE_TEST_DATABASE_URL to an isolated local database")
	}
	parsed, err := url.Parse(databaseURL)
	if err != nil {
		t.Fatal("integration test database URL is invalid")
	}
	remoteOptIn := os.Getenv("SWEETLIFE_ALLOW_REMOTE_TEST_DATABASE") == "true" &&
		remoteTestURL != "" && databaseURL == remoteTestURL
	localTestDatabase := isLoopbackHost(parsed.Hostname()) && strings.HasSuffix(parsed.Path, "_test")
	if !localTestDatabase && !remoteOptIn {
		t.Fatal("integration tests require a loopback *_test database or explicit remote test database opt-in")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	t.Cleanup(cancel)
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal("connect to isolated PostgreSQL test database")
	}
	t.Cleanup(pool.Close)
	if _, err := db.ApplyMigrations(ctx, pool); err != nil {
		t.Fatalf("apply schema to isolated PostgreSQL test database: %v", err)
	}
	return ctx, pool
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
