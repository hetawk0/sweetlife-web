package accounting

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/csv"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/authz"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/httpapi"
	"github.com/xuri/excelize/v2"
)

type testStore struct {
	baseCurrency       string
	accounts           []Account
	entries            []JournalEntry
	createdEntry       JournalEntry
	createdCompany     string
	createdActor       string
	createdKey         string
	createdHash        string
	createdDate        time.Time
	createdMemo        string
	createdLines       []JournalLine
	createdAccount     Account
	updatedAccount     Account
	createAccountError error
	updateAccountError error
	bulkAccounts       []Account
	bulkAccountIDs     []string
	bulkCompany        string
	bulkActor          string
	bulkKey            string
	bulkHash           string
	bulkIsActive       bool
	bulkStatusError    error
	accountWrite       AccountWrite
	accountID          string
	accountKey         string
	accountHash        string
	exportAudit        AccountExportAudit
	exportCompany      string
	exportActor        string
	trialBalanceData   TrialBalanceData
	trialBalanceCursor *TrialBalanceCursor
	trialBalanceDate   time.Time
	trialBalanceLimit  int
}

func (store *testStore) GetBaseCurrency(context.Context, string) (string, error) {
	return store.baseCurrency, nil
}

func (store *testStore) CountAccounts(
	_ context.Context,
	_ string,
	search string,
	accountType string,
	status string,
) (int, error) {
	count := 0
	for _, account := range store.accounts {
		if search != "" && !strings.Contains(
			strings.ToLower(account.Code+" "+account.Name), strings.ToLower(search),
		) {
			continue
		}
		if accountType != "" && account.Type != accountType {
			continue
		}
		if status == "active" && !account.IsActive {
			continue
		}
		if status == "inactive" && account.IsActive {
			continue
		}
		count++
	}
	return count, nil
}

func (store *testStore) ListAccounts(
	_ context.Context,
	_ string,
	cursor *AccountCursor,
	search string,
	accountType string,
	status string,
	limit int,
) ([]Account, error) {
	accounts := make([]Account, 0, len(store.accounts))
	for _, account := range store.accounts {
		if search != "" && !strings.Contains(
			strings.ToLower(account.Code+" "+account.Name), strings.ToLower(search),
		) {
			continue
		}
		if accountType != "" && account.Type != accountType {
			continue
		}
		if status == "active" && !account.IsActive {
			continue
		}
		if status == "inactive" && account.IsActive {
			continue
		}
		accounts = append(accounts, account)
	}
	if cursor != nil {
		start := 0
		for start < len(accounts) && (accounts[start].Code < cursor.Code ||
			(accounts[start].Code == cursor.Code && accounts[start].ID <= cursor.ID)) {
			start++
		}
		accounts = accounts[start:]
	}
	if len(accounts) > limit {
		accounts = accounts[:limit]
	}
	return accounts, nil
}

func (store *testStore) CreateAccount(
	_ context.Context,
	_, _, key, _, requestHash string,
	write AccountWrite,
) (Account, error) {
	store.accountKey = key
	store.accountHash = requestHash
	store.accountWrite = write
	return store.createdAccount, store.createAccountError
}

func (store *testStore) UpdateAccount(
	_ context.Context,
	_, _, accountID, key, _, requestHash string,
	write AccountWrite,
) (Account, error) {
	store.accountID = accountID
	store.accountKey = key
	store.accountHash = requestHash
	store.accountWrite = write
	return store.updatedAccount, store.updateAccountError
}

func (store *testStore) UpdateAccountStatuses(
	_ context.Context,
	companyID, actorID, key, _, requestHash string,
	accountIDs []string,
	isActive bool,
) ([]Account, error) {
	store.bulkCompany = companyID
	store.bulkActor = actorID
	store.bulkKey = key
	store.bulkHash = requestHash
	store.bulkAccountIDs = append([]string(nil), accountIDs...)
	store.bulkIsActive = isActive
	return store.bulkAccounts, store.bulkStatusError
}

func (store *testStore) RecordAccountExport(
	_ context.Context,
	companyID, actorID string,
	audit AccountExportAudit,
) error {
	store.exportAudit = audit
	store.exportCompany = companyID
	store.exportActor = actorID
	return nil
}

func (store *testStore) ListJournalEntries(
	_ context.Context,
	_ string,
	cursor *JournalCursor,
	limit int,
) ([]JournalEntry, error) {
	entries := store.entries
	if cursor != nil {
		start := 0
		for start < len(entries) && (entries[start].Date > cursor.Date ||
			(entries[start].Date == cursor.Date && entries[start].ID >= cursor.ID)) {
			start++
		}
		entries = entries[start:]
	}
	if len(entries) > limit {
		entries = entries[:limit]
	}
	return entries, nil
}

func (store *testStore) GetTrialBalance(
	_ context.Context,
	_ string,
	asOf time.Time,
	cursor *TrialBalanceCursor,
	limit int,
) (TrialBalanceData, error) {
	store.trialBalanceDate = asOf
	store.trialBalanceCursor = cursor
	store.trialBalanceLimit = limit
	return store.trialBalanceData, nil
}

func (store *testStore) CreateJournal(
	_ context.Context,
	companyID, actorID, idempotencyKey, requestHash string,
	entryDate time.Time,
	memo string,
	lines []JournalLine,
) (JournalEntry, error) {
	store.createdCompany = companyID
	store.createdActor = actorID
	store.createdKey = idempotencyKey
	store.createdHash = requestHash
	store.createdDate = entryDate
	store.createdMemo = memo
	store.createdLines = lines
	return store.createdEntry, nil
}

func (store *testStore) ReverseJournal(
	_ context.Context,
	_, _, originalID, _, _ string,
	_ time.Time,
	_ string,
) (JournalEntry, error) {
	return JournalEntry{ReversalOf: originalID, Created: true}, nil
}

func TestCreateJournalBalancesConvertedAmountsAndNormalizesRetryHash(t *testing.T) {
	t.Parallel()

	store := &testStore{baseCurrency: "USD"}
	service, err := NewService(store)
	if err != nil {
		t.Fatalf("create accounting service: %v", err)
	}
	companyID, actorID := uuid.NewString(), uuid.NewString()
	debitAccountID, creditAccountID := uuid.NewString(), uuid.NewString()
	input := JournalInput{
		Date: "2026-01-15",
		Memo: "Opening balances",
		Lines: []JournalLineInput{
			{
				AccountID: debitAccountID, Side: "debit", Currency: "USD", AmountMinor: 1000,
			},
			{
				AccountID: creditAccountID, Side: "credit", Currency: "LRD",
				AmountMinor: 2000, ExchangeRate: "0.5000", ExchangeRateSource: "Approved opening rate",
			},
		},
	}
	if _, err := service.CreateJournal(
		context.Background(), companyID, actorID, "opening-entry-1", input,
	); err != nil {
		t.Fatalf("create balanced journal: %v", err)
	}
	if len(store.createdLines) != 2 || store.createdLines[0].DebitMinor != 1000 ||
		store.createdLines[0].ExchangeRate != "1" || store.createdLines[1].CreditMinor != 1000 ||
		store.createdLines[1].ExchangeRate != "0.5" {
		t.Fatalf("normalized journal lines = %#v", store.createdLines)
	}
	if store.createdMemo != "Opening balances" || store.createdDate.Format("2006-01-02") != input.Date {
		t.Fatalf("normalized journal header = %q, %s", store.createdMemo, store.createdDate)
	}
	if store.createdCompany != companyID || store.createdActor != actorID ||
		store.createdKey != "opening-entry-1" || len(store.createdHash) != 64 {
		t.Fatalf("journal context = %#v", store)
	}
	firstHash := store.createdHash

	retry := input
	retry.Memo = " Opening balances "
	retry.Lines = append([]JournalLineInput(nil), input.Lines...)
	retry.Lines[1].ExchangeRate = "0.5"
	if _, err := service.CreateJournal(
		context.Background(), companyID, actorID, "opening-entry-1", retry,
	); err != nil {
		t.Fatalf("retry equivalent journal: %v", err)
	}
	if store.createdHash != firstHash {
		t.Fatal("equivalent journal retry produced a different idempotency hash")
	}
}

func TestCreateJournalRejectsUnbalancedAndInvalidCurrencyLines(t *testing.T) {
	t.Parallel()

	service, err := NewService(&testStore{baseCurrency: "USD"})
	if err != nil {
		t.Fatalf("create accounting service: %v", err)
	}
	base := JournalInput{
		Date: "2026-01-15",
		Memo: "Unbalanced",
		Lines: []JournalLineInput{
			{AccountID: uuid.NewString(), Side: "debit", Currency: "USD", AmountMinor: 1000},
			{AccountID: uuid.NewString(), Side: "credit", Currency: "USD", AmountMinor: 999},
		},
	}
	if _, err := service.CreateJournal(
		context.Background(), uuid.NewString(), uuid.NewString(), "journal-entry-1", base,
	); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("unbalanced journal error = %v", err)
	}

	base.Lines[1].Currency = "LRD"
	if _, err := service.CreateJournal(
		context.Background(), uuid.NewString(), uuid.NewString(), "journal-entry-2", base,
	); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("foreign currency without rate error = %v", err)
	}
}

func TestReverseJournalValidatesRequestAndUsesOriginalEntry(t *testing.T) {
	t.Parallel()

	service, err := NewService(&testStore{})
	if err != nil {
		t.Fatalf("create accounting service: %v", err)
	}
	companyID, actorID, entryID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	reversal, err := service.ReverseJournal(
		context.Background(), companyID, actorID, entryID, "reverse-entry-1",
		ReversalInput{Date: "2026-03-01", Memo: "Correcting entry"},
	)
	if err != nil {
		t.Fatalf("reverse journal entry: %v", err)
	}
	if reversal.ReversalOf != entryID || !reversal.Created {
		t.Fatalf("reversal result = %#v", reversal)
	}

	if _, err := service.ReverseJournal(
		context.Background(), companyID, actorID, entryID, "reverse-entry-2",
		ReversalInput{Date: "2026-03-01", Memo: " "},
	); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("invalid reversal error = %v", err)
	}
}

func TestListAccountsUsesStableCursorPages(t *testing.T) {
	t.Parallel()

	accounts := []Account{
		{ID: uuid.NewString(), Code: "1000", IsActive: true},
		{ID: uuid.NewString(), Code: "1010", IsActive: true},
	}
	companyID := uuid.NewString()
	service, err := NewService(&testStore{accounts: accounts})
	if err != nil {
		t.Fatalf("create accounting service: %v", err)
	}
	first, err := service.ListAccounts(
		context.Background(), companyID, AccountQuery{Page: httpapi.PageQuery{Limit: 1}},
	)
	if err != nil {
		t.Fatalf("list first account page: %v", err)
	}
	if len(first.Items) != 1 || first.Items[0].ID != accounts[0].ID || first.Page.NextCursor == nil {
		t.Fatalf("first account page = %#v", first)
	}
	if first.TotalCount != 2 {
		t.Fatalf("first account page total count = %d, want 2", first.TotalCount)
	}
	second, err := service.ListAccounts(
		context.Background(),
		companyID,
		AccountQuery{Page: httpapi.PageQuery{Limit: 1, Cursor: *first.Page.NextCursor}},
	)
	if err != nil {
		t.Fatalf("list second account page: %v", err)
	}
	if len(second.Items) != 1 || second.Items[0].ID != accounts[1].ID || second.Page.NextCursor != nil {
		t.Fatalf("second account page = %#v", second)
	}
	if second.TotalCount != 2 {
		t.Fatalf("second account page total count = %d, want 2", second.TotalCount)
	}
}

func TestAccountPaginationSupportsTwoHundredRows(t *testing.T) {
	t.Parallel()

	accounts := make([]Account, 201)
	for index := range accounts {
		accounts[index] = Account{
			ID: uuid.NewString(), Code: fmt.Sprintf("%04d", index), IsActive: true,
		}
	}
	service, err := NewService(&testStore{accounts: accounts})
	if err != nil {
		t.Fatalf("create accounting service: %v", err)
	}
	companyID := uuid.NewString()
	first, err := service.ListAccounts(context.Background(), companyID, AccountQuery{
		Page: httpapi.PageQuery{Limit: 200},
	})
	if err != nil {
		t.Fatalf("list first 200 account rows: %v", err)
	}
	if len(first.Items) != 200 || first.Page.Limit != 200 || first.Page.NextCursor == nil {
		t.Fatalf("first 200-account page = %#v", first)
	}
	second, err := service.ListAccounts(context.Background(), companyID, AccountQuery{
		Page: httpapi.PageQuery{Limit: 200, Cursor: *first.Page.NextCursor},
	})
	if err != nil {
		t.Fatalf("list next account page: %v", err)
	}
	if len(second.Items) != 1 || second.Items[0].Code != "0200" ||
		second.Page.NextCursor != nil {
		t.Fatalf("final account page = %#v", second)
	}
	if _, err := service.ListAccounts(context.Background(), companyID, AccountQuery{
		Page: httpapi.PageQuery{Limit: 201},
	}); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("201-row page error = %v", err)
	}
}

func TestParseAccountPageQueryAllowsUpToTwoHundredRows(t *testing.T) {
	t.Parallel()

	query, err := parseAccountPageQuery(map[string][]string{"limit": {"200"}})
	if err != nil || query.Limit != 200 {
		t.Fatalf("200-row query = %#v, err=%v", query, err)
	}
	if _, err := parseAccountPageQuery(map[string][]string{"limit": {"201"}}); err == nil {
		t.Fatal("201-row account page unexpectedly accepted")
	}
	if _, err := parseAccountPageQuery(map[string][]string{"limit": {"30", "50"}}); err == nil {
		t.Fatal("duplicate account page limit unexpectedly accepted")
	}
}

func TestListAccountsFiltersBeforePagination(t *testing.T) {
	t.Parallel()

	accounts := []Account{
		{ID: uuid.NewString(), Code: "1000", Name: "Cash", Type: "asset", IsActive: true},
		{ID: uuid.NewString(), Code: "1010", Name: "Cash reserve", Type: "asset", IsActive: true},
		{ID: uuid.NewString(), Code: "4000", Name: "Sales", Type: "income", IsActive: true},
		{ID: uuid.NewString(), Code: "1020", Name: "Old cash", Type: "asset", IsActive: false},
	}
	service, err := NewService(&testStore{accounts: accounts})
	if err != nil {
		t.Fatalf("create accounting service: %v", err)
	}

	page, err := service.ListAccounts(context.Background(), uuid.NewString(), AccountQuery{
		Page: httpapi.PageQuery{Limit: 1}, Search: "cash", Type: "asset", Status: "active",
	})
	if err != nil {
		t.Fatalf("list filtered accounts: %v", err)
	}
	if len(page.Items) != 1 || page.Items[0].Name != "Cash" || page.Page.NextCursor == nil {
		t.Fatalf("filtered first page = %#v", page)
	}
	if page.TotalCount != 2 {
		t.Fatalf("filtered total count = %d, want 2", page.TotalCount)
	}
	next, err := service.ListAccounts(context.Background(), uuid.NewString(), AccountQuery{
		Page:   httpapi.PageQuery{Limit: 1, Cursor: *page.Page.NextCursor},
		Search: "cash", Type: "asset", Status: "active",
	})
	if err != nil {
		t.Fatalf("continue filtered account list: %v", err)
	}
	if len(next.Items) != 1 || next.Items[0].Name != "Cash reserve" || next.Page.NextCursor != nil {
		t.Fatalf("filtered second page = %#v", next)
	}
}

func TestListAccountsRejectsInvalidFilters(t *testing.T) {
	t.Parallel()

	service, err := NewService(&testStore{})
	if err != nil {
		t.Fatalf("create accounting service: %v", err)
	}
	for name, query := range map[string]AccountQuery{
		"unknown type": {
			Page: httpapi.PageQuery{Limit: 1}, Type: "cash",
		},
		"unknown status": {
			Page: httpapi.PageQuery{Limit: 1}, Status: "archived",
		},
		"overlong search": {
			Page: httpapi.PageQuery{Limit: 1}, Search: strings.Repeat("x", 101),
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := service.ListAccounts(context.Background(), uuid.NewString(), query); !errors.Is(err, ErrInvalidRequest) {
				t.Fatalf("invalid account filter error = %v", err)
			}
		})
	}
}

func TestExportAccountsAppliesFiltersAndBoundsResultSize(t *testing.T) {
	t.Parallel()

	store := &testStore{accounts: []Account{
		{Code: "1000", Name: "Cash", Type: "asset", IsActive: true},
		{Code: "1010", Name: "Cash reserve", Type: "asset", IsActive: true},
		{Code: "1020", Name: "Old cash", Type: "asset", IsActive: false},
		{Code: "4000", Name: "Sales", Type: "income", IsActive: true},
	}}
	service, err := NewService(store)
	if err != nil {
		t.Fatalf("create accounting service: %v", err)
	}
	accounts, err := service.ExportAccounts(
		context.Background(), uuid.NewString(), " cash ", "ASSET", "",
	)
	if err != nil {
		t.Fatalf("export filtered accounts: %v", err)
	}
	if len(accounts) != 2 || accounts[0].Code != "1000" || accounts[1].Code != "1010" {
		t.Fatalf("filtered export accounts = %#v", accounts)
	}

	tooManyAccounts := make([]Account, maxAccountExportRows+1)
	for index := range tooManyAccounts {
		tooManyAccounts[index] = Account{Code: "1", Name: "Account", IsActive: true}
	}
	largeService, err := NewService(&testStore{accounts: tooManyAccounts})
	if err != nil {
		t.Fatalf("create large accounting service: %v", err)
	}
	if _, err := largeService.ExportAccounts(
		context.Background(), uuid.NewString(), "", "", "all",
	); !errors.Is(err, ErrExportTooLarge) {
		t.Fatalf("oversized export error = %v", err)
	}
}

func TestRecordAccountExportRequiresReasonAndStoresNormalizedFilters(t *testing.T) {
	t.Parallel()

	store := &testStore{}
	service, err := NewService(store)
	if err != nil {
		t.Fatalf("create accounting service: %v", err)
	}
	companyID, actorID := uuid.NewString(), uuid.NewString()
	audit := AccountExportAudit{
		Format: accountExportCSV, Search: " Cash ", Type: "ASSET",
		RowCount: 2, Reason: "Monthly reconciliation", RequestID: "req-123",
	}
	if err := service.RecordAccountExport(context.Background(), companyID, actorID, audit); err != nil {
		t.Fatalf("record account export: %v", err)
	}
	if store.exportCompany != companyID || store.exportActor != actorID ||
		store.exportAudit.Search != "Cash" || store.exportAudit.Type != "asset" ||
		store.exportAudit.Status != "active" || store.exportAudit.Reason != "Monthly reconciliation" {
		t.Fatalf("account export audit record = %#v", store.exportAudit)
	}
	audit.Reason = " "
	if err := service.RecordAccountExport(context.Background(), companyID, actorID, audit); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("empty account export reason error = %v", err)
	}
}

func TestExportAccountsHandlerReturnsAuditedFilteredCSV(t *testing.T) {
	t.Parallel()

	store := &testStore{accounts: []Account{
		{ID: uuid.NewString(), Code: "1000", Name: "Cash", Type: "asset", IsActive: true},
		{ID: uuid.NewString(), Code: "1010", Name: "Bank", Type: "asset", IsActive: true},
	}}
	service, err := NewService(store)
	if err != nil {
		t.Fatalf("create accounting service: %v", err)
	}
	companyID, actorID := uuid.NewString(), uuid.NewString()
	request := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/companies/"+companyID+"/accounts/export?format=csv&search=cash",
		nil,
	)
	request.SetPathValue("companyID", companyID)
	request.Header.Set("X-Export-Reason", "Monthly cash review")
	request = request.WithContext(authz.WithPrincipal(request.Context(), authz.Principal{
		UserID: actorID,
	}))
	response := httptest.NewRecorder()
	(&HTTPHandler{service: service}).exportAccounts(response, request)

	if response.Code != http.StatusOK ||
		response.Header().Get("Content-Type") != "text/csv; charset=utf-8" ||
		response.Header().Get("Content-Disposition") != `attachment; filename="chart-of-accounts.csv"` {
		t.Fatalf("account export response = %d, %#v", response.Code, response.Header())
	}
	rows, err := csv.NewReader(response.Body).ReadAll()
	if err != nil {
		t.Fatalf("read exported account CSV: %v", err)
	}
	if len(rows) != 2 || rows[1][0] != "1000" {
		t.Fatalf("filtered account export rows = %#v", rows)
	}
	if store.exportCompany != companyID || store.exportActor != actorID ||
		store.exportAudit.Reason != "Monthly cash review" ||
		store.exportAudit.Search != "cash" || store.exportAudit.RowCount != 1 {
		t.Fatalf("account export audit values = %#v", store.exportAudit)
	}

	missingReason := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/companies/"+companyID+"/accounts/export?format=csv",
		nil,
	)
	missingReason.SetPathValue("companyID", companyID)
	missingReason = missingReason.WithContext(authz.WithPrincipal(
		missingReason.Context(), authz.Principal{UserID: actorID},
	))
	missingReasonResponse := httptest.NewRecorder()
	(&HTTPHandler{service: service}).exportAccounts(missingReasonResponse, missingReason)
	if missingReasonResponse.Code != http.StatusBadRequest {
		t.Fatalf("missing export reason status = %d", missingReasonResponse.Code)
	}
}

func TestAccountExportsProduceSafeCSVAndValidExcelWorkbook(t *testing.T) {
	t.Parallel()

	accounts := []Account{{
		Code: "1000", Name: "=HYPERLINK(\"https://example.test\")", Type: "asset",
		NormalBalance: "debit", IsActive: true, IsSystem: true,
	}}
	csvData, csvType, csvExtension, err := encodeAccountExport(accounts, accountExportCSV)
	if err != nil {
		t.Fatalf("encode account CSV: %v", err)
	}
	if csvType != "text/csv; charset=utf-8" || csvExtension != "csv" {
		t.Fatalf("CSV metadata = %q, %q", csvType, csvExtension)
	}
	csvRows, err := csv.NewReader(bytes.NewReader(csvData)).ReadAll()
	if err != nil {
		t.Fatalf("read exported CSV: %v", err)
	}
	if len(csvRows) != 2 || csvRows[1][1] != "'=HYPERLINK(\"https://example.test\")" {
		t.Fatalf("CSV formula protection = %#v", csvRows)
	}

	xlsxData, xlsxType, xlsxExtension, err := encodeAccountExport(accounts, accountExportXLSX)
	if err != nil {
		t.Fatalf("encode account Excel workbook: %v", err)
	}
	if xlsxType != "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" ||
		xlsxExtension != "xlsx" {
		t.Fatalf("Excel metadata = %q, %q", xlsxType, xlsxExtension)
	}
	workbook, err := excelize.OpenReader(bytes.NewReader(xlsxData))
	if err != nil {
		t.Fatalf("open exported Excel workbook: %v", err)
	}
	defer workbook.Close()
	rows, err := workbook.GetRows("Accounts")
	if err != nil {
		t.Fatalf("read exported Excel rows: %v", err)
	}
	if len(rows) != 2 || rows[1][1] != accounts[0].Name || rows[1][5] != "Yes" {
		t.Fatalf("Excel export rows = %#v", rows)
	}
}

func TestAccountingCursorRejectsTrailingJSON(t *testing.T) {
	t.Parallel()

	cursor := encodeCursor(AccountCursor{
		Code: "1000", ID: uuid.NewString(), Status: "active",
	})
	decoded, err := decodeAccountCursor(cursor, "", "", "active")
	if err != nil || decoded == nil || decoded.Code != "1000" {
		t.Fatalf("decode valid cursor: cursor=%#v err=%v", decoded, err)
	}
	invalid := base64CursorForTest(t, `{"code":"1000","id":"`+uuid.NewString()+`","search":"","type":"","status":"active"} {}`)
	if _, err := decodeAccountCursor(invalid, "", "", "active"); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("trailing JSON cursor error = %v", err)
	}
	if _, err := decodeAccountCursor(cursor, "cash", "", "active"); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("cursor filter mismatch error = %v", err)
	}
}

func base64CursorForTest(t *testing.T, value string) string {
	t.Helper()
	return base64.RawURLEncoding.EncodeToString([]byte(value))
}
