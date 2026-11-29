package accounting

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/httpapi"
)

type testStore struct {
	baseCurrency   string
	accounts       []Account
	entries        []JournalEntry
	createdEntry   JournalEntry
	createdCompany string
	createdActor   string
	createdKey     string
	createdHash    string
	createdDate    time.Time
	createdMemo    string
	createdLines   []JournalLine
}

func (store *testStore) GetBaseCurrency(context.Context, string) (string, error) {
	return store.baseCurrency, nil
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
