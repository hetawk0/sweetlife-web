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
	"github.com/hetawk0/sweetlife-web/apps/api/internal/httpapi"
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

	adjustment, err := service.CreateJournal(
		ctx, companyID, actorID, "integration-adjustment-"+uuid.NewString(),
		JournalInput{
			Date: "2026-01-15",
			Memo: "Integration net balance adjustment",
			Lines: []JournalLineInput{
				{AccountID: cashAccountID, Side: "debit", Currency: currency, AmountMinor: 1000},
				{AccountID: cashAccountID, Side: "credit", Currency: currency, AmountMinor: 400},
				{AccountID: capitalAccountID, Side: "credit", Currency: currency, AmountMinor: 600},
			},
		},
	)
	if err != nil {
		t.Fatalf("create net balance adjustment: %v", err)
	}
	if !adjustment.Created || adjustment.DebitTotalMinor != 1000 ||
		adjustment.CreditTotalMinor != 1000 {
		t.Fatalf("net balance adjustment = %#v", adjustment)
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
	trialBalance, err := service.GetTrialBalance(ctx, companyID, TrialBalanceQuery{
		AsOf: "2026-01-15",
		Page: httpapi.PageQuery{Limit: 100},
	})
	if err != nil {
		t.Fatalf("read trial balance before reversal date: %v", err)
	}
	if trialBalance.TotalDebitsMinor != 13100 || trialBalance.TotalCreditsMinor != 13100 ||
		!trialBalance.Balanced || trialBalance.Page.NextCursor != nil {
		t.Fatalf("trial balance totals = %#v", trialBalance)
	}
	var cashBalance, capitalBalance *TrialBalanceRow
	for index := range trialBalance.Items {
		switch trialBalance.Items[index].AccountCode {
		case "1000":
			cashBalance = &trialBalance.Items[index]
		case "3000":
			capitalBalance = &trialBalance.Items[index]
		}
	}
	if cashBalance == nil || cashBalance.DebitMinor != 13100 ||
		capitalBalance == nil || capitalBalance.CreditMinor != 13100 {
		t.Fatalf("trial balance account rows = cash %#v, capital %#v", cashBalance, capitalBalance)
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

func TestPostgresAccountWritesAreIdempotentAuditedAndSafe(t *testing.T) {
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
	accountCode := "T" + strings.ToUpper(strings.ReplaceAll(uuid.NewString(), "-", "")[:10])
	createKey := "account-create-" + uuid.NewString()
	createInput := AccountCreateInput{
		Code: accountCode, Name: "Integration account", Type: "asset", NormalBalance: "debit",
	}
	account, err := service.CreateAccount(ctx, companyID, actorID, createKey, "", createInput)
	if err != nil {
		t.Fatalf("create account: %v", err)
	}
	if !account.IsActive || account.Code != accountCode || account.IsSystem {
		t.Fatalf("created account = %#v", account)
	}
	retry, err := service.CreateAccount(ctx, companyID, actorID, createKey, "", createInput)
	if err != nil || retry.ID != account.ID {
		t.Fatalf("idempotent account retry = %#v, error %v", retry, err)
	}
	conflictingRetry := createInput
	conflictingRetry.Name = "Different account"
	if _, err := service.CreateAccount(ctx, companyID, actorID, createKey, "", conflictingRetry); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("different idempotent account request error = %v", err)
	}
	if _, err := service.CreateAccount(
		ctx, companyID, actorID, "duplicate-code-"+uuid.NewString(), "", createInput,
	); !errors.Is(err, ErrAccountConflict) {
		t.Fatalf("duplicate account code error = %v", err)
	}

	childCode := "C" + strings.ToUpper(strings.ReplaceAll(uuid.NewString(), "-", "")[:10])
	child, err := service.CreateAccount(ctx, companyID, actorID, "account-child-"+uuid.NewString(), "", AccountCreateInput{
		Code: childCode, Name: "Integration subaccount", Type: "asset",
		NormalBalance: "debit", ParentAccountID: account.ID,
	})
	if err != nil {
		t.Fatalf("create subaccount: %v", err)
	}
	parentUpdate := AccountUpdateInput{
		AccountCreateInput: createInput, IsActive: accountActive(false),
	}
	cycleUpdate := AccountUpdateInput{
		AccountCreateInput: AccountCreateInput{
			Code: account.Code, Name: account.Name, Type: account.Type,
			NormalBalance: account.NormalBalance, ParentAccountID: child.ID,
		},
		IsActive: accountActive(true),
	}
	if _, err := service.UpdateAccount(
		ctx, companyID, actorID, account.ID, "account-cycle-"+uuid.NewString(), "", cycleUpdate,
	); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("create account hierarchy cycle error = %v", err)
	}
	if _, err := service.UpdateAccount(
		ctx, companyID, actorID, account.ID, "account-parent-deactivate-"+uuid.NewString(), "", parentUpdate,
	); !errors.Is(err, ErrAccountHasChildren) {
		t.Fatalf("deactivate parent with active subaccount error = %v", err)
	}
	childUpdate := AccountUpdateInput{
		AccountCreateInput: AccountCreateInput{
			Code: child.Code, Name: child.Name, Type: child.Type,
			NormalBalance: child.NormalBalance, ParentAccountID: account.ID,
		},
		IsActive: accountActive(false),
	}
	child, err = service.UpdateAccount(
		ctx, companyID, actorID, child.ID, "account-child-deactivate-"+uuid.NewString(), "", childUpdate,
	)
	if err != nil || child.IsActive {
		t.Fatalf("deactivate subaccount = %#v, error %v", child, err)
	}
	parentUpdate.IsActive = accountActive(false)
	account, err = service.UpdateAccount(
		ctx, companyID, actorID, account.ID, "account-parent-deactivate-"+uuid.NewString(), "", parentUpdate,
	)
	if err != nil || account.IsActive {
		t.Fatalf("deactivate account = %#v, error %v", account, err)
	}
	childUpdate.IsActive = accountActive(true)
	if _, err := service.UpdateAccount(
		ctx, companyID, actorID, child.ID, "account-child-reactivate-"+uuid.NewString(), "", childUpdate,
	); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("reactivate subaccount under inactive parent error = %v", err)
	}
	parentUpdate.IsActive = accountActive(true)
	account, err = service.UpdateAccount(
		ctx, companyID, actorID, account.ID, "account-parent-reactivate-"+uuid.NewString(), "", parentUpdate,
	)
	if err != nil || !account.IsActive {
		t.Fatalf("reactivate account = %#v, error %v", account, err)
	}
	childUpdate.IsActive = accountActive(true)
	child, err = service.UpdateAccount(
		ctx, companyID, actorID, child.ID, "account-child-reactivate-"+uuid.NewString(), "", childUpdate,
	)
	if err != nil || !child.IsActive {
		t.Fatalf("reactivate subaccount = %#v, error %v", child, err)
	}

	var capitalAccountID string
	if err := pool.QueryRow(ctx, `
		SELECT id::text FROM accounts WHERE company_id = $1 AND code = '3000'
	`, companyID).Scan(&capitalAccountID); err != nil {
		t.Fatalf("read default capital account: %v", err)
	}
	if _, err := service.CreateJournal(
		ctx, companyID, actorID, "account-use-"+uuid.NewString(),
		JournalInput{
			Date: "2026-01-15", Memo: "Use integration account",
			Lines: []JournalLineInput{
				{AccountID: account.ID, Side: "debit", Currency: currency, AmountMinor: 12500},
				{AccountID: capitalAccountID, Side: "credit", Currency: currency, AmountMinor: 12500},
			},
		},
	); err != nil {
		t.Fatalf("post journal using account: %v", err)
	}
	structureChange := AccountUpdateInput{
		AccountCreateInput: createInput, IsActive: accountActive(true),
	}
	structureChange.Type = "expense"
	if _, err := service.UpdateAccount(
		ctx, companyID, actorID, account.ID, "account-structure-"+uuid.NewString(), "", structureChange,
	); !errors.Is(err, ErrAccountInUse) {
		t.Fatalf("change account type after posting error = %v", err)
	}
	account.Name = "Renamed integration account"
	nameUpdate := AccountUpdateInput{
		AccountCreateInput: AccountCreateInput{
			Code: account.Code, Name: account.Name, Type: account.Type,
			NormalBalance: account.NormalBalance,
		},
		IsActive: accountActive(true),
	}
	account, err = service.UpdateAccount(
		ctx, companyID, actorID, account.ID, "account-rename-"+uuid.NewString(), "", nameUpdate,
	)
	if err != nil || account.Name != "Renamed integration account" {
		t.Fatalf("rename account after posting = %#v, error %v", account, err)
	}
	childUpdate.IsActive = accountActive(false)
	child, err = service.UpdateAccount(
		ctx, companyID, actorID, child.ID, "account-child-deactivate-before-parent-"+uuid.NewString(), "", childUpdate,
	)
	if err != nil || child.IsActive {
		t.Fatalf("deactivate subaccount before parent = %#v, error %v", child, err)
	}
	deactivateUsedAccount := AccountUpdateInput{
		AccountCreateInput: nameUpdate.AccountCreateInput, IsActive: accountActive(false),
	}
	account, err = service.UpdateAccount(
		ctx, companyID, actorID, account.ID, "account-used-deactivate-"+uuid.NewString(), "", deactivateUsedAccount,
	)
	if err != nil || account.IsActive {
		t.Fatalf("deactivate account with history = %#v, error %v", account, err)
	}

	var auditedMutations int
	if err := pool.QueryRow(ctx, `
		SELECT count(*)
		FROM audit_log
		WHERE company_id = $1 AND entity_id = $2
		  AND action LIKE 'accounting.account.%'
	`, companyID, account.ID).Scan(&auditedMutations); err != nil {
		t.Fatalf("count account audit events: %v", err)
	}
	if auditedMutations < 4 {
		t.Fatalf("account audit events = %d, want at least 4", auditedMutations)
	}

	bulkParentCode := "B" + strings.ToUpper(strings.ReplaceAll(uuid.NewString(), "-", "")[:10])
	bulkParent, err := service.CreateAccount(
		ctx, companyID, actorID, "bulk-parent-"+uuid.NewString(), "",
		AccountCreateInput{
			Code: bulkParentCode, Name: "Bulk status parent",
			Type: "asset", NormalBalance: "debit",
		},
	)
	if err != nil {
		t.Fatalf("create bulk status parent: %v", err)
	}
	bulkChildCode := "D" + strings.ToUpper(strings.ReplaceAll(uuid.NewString(), "-", "")[:10])
	bulkChild, err := service.CreateAccount(
		ctx, companyID, actorID, "bulk-child-"+uuid.NewString(), "",
		AccountCreateInput{
			Code: bulkChildCode, Name: "Bulk status child", Type: "asset",
			NormalBalance: "debit", ParentAccountID: bulkParent.ID,
		},
	)
	if err != nil {
		t.Fatalf("create bulk status child: %v", err)
	}
	accountPage, err := service.ListAccounts(ctx, companyID, AccountQuery{
		Page: httpapi.PageQuery{Limit: 30}, Search: bulkChildCode, Status: "all",
	})
	if err != nil {
		t.Fatalf("list account with parent details: %v", err)
	}
	if accountPage.TotalCount != 1 || len(accountPage.Items) != 1 ||
		accountPage.Items[0].ParentAccountCode != bulkParentCode ||
		accountPage.Items[0].ParentAccountName != "Bulk status parent" {
		t.Fatalf("account detail page = %#v", accountPage)
	}
	if _, err := service.UpdateAccountStatuses(
		ctx, companyID, actorID, "bulk-parent-only-"+uuid.NewString(), "",
		AccountBulkStatusInput{
			AccountIDs: []string{bulkParent.ID}, IsActive: accountActive(false),
		},
	); !errors.Is(err, ErrAccountHasChildren) {
		t.Fatalf("deactivate parent without selected child error = %v", err)
	}

	deactivateKey := "bulk-deactivate-" + uuid.NewString()
	deactivated, err := service.UpdateAccountStatuses(
		ctx, companyID, actorID, deactivateKey, "",
		AccountBulkStatusInput{
			AccountIDs: []string{bulkChild.ID, bulkParent.ID}, IsActive: accountActive(false),
		},
	)
	if err != nil || len(deactivated) != 2 {
		t.Fatalf("bulk deactivate selected hierarchy = %#v, error %v", deactivated, err)
	}
	inactivePage, err := service.ListAccounts(ctx, companyID, AccountQuery{
		Page: httpapi.PageQuery{Limit: 30}, Search: bulkParentCode, Status: "inactive",
	})
	if err != nil || inactivePage.TotalCount != 1 || len(inactivePage.Items) != 1 {
		t.Fatalf("filtered inactive accounts = %#v, error %v", inactivePage, err)
	}
	bulkRetry, err := service.UpdateAccountStatuses(
		ctx, companyID, actorID, deactivateKey, "",
		AccountBulkStatusInput{
			AccountIDs: []string{bulkParent.ID, bulkChild.ID}, IsActive: accountActive(false),
		},
	)
	if err != nil || len(bulkRetry) != 2 {
		t.Fatalf("idempotent bulk status retry = %#v, error %v", bulkRetry, err)
	}
	if _, err := service.UpdateAccountStatuses(
		ctx, companyID, actorID, deactivateKey, "",
		AccountBulkStatusInput{
			AccountIDs: []string{bulkParent.ID, bulkChild.ID}, IsActive: accountActive(true),
		},
	); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("bulk status key reuse error = %v", err)
	}
	if _, err := service.UpdateAccountStatuses(
		ctx, companyID, actorID, "bulk-child-only-"+uuid.NewString(), "",
		AccountBulkStatusInput{
			AccountIDs: []string{bulkChild.ID}, IsActive: accountActive(true),
		},
	); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("reactivate child without inactive parent error = %v", err)
	}
	reactivated, err := service.UpdateAccountStatuses(
		ctx, companyID, actorID, "bulk-reactivate-"+uuid.NewString(), "",
		AccountBulkStatusInput{
			AccountIDs: []string{bulkParent.ID, bulkChild.ID}, IsActive: accountActive(true),
		},
	)
	if err != nil || len(reactivated) != 2 || !reactivated[0].IsActive || !reactivated[1].IsActive {
		t.Fatalf("bulk reactivate hierarchy = %#v, error %v", reactivated, err)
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
