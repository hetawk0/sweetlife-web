package accounting

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/httpapi"
)

const (
	maxMoneyMinor       int64 = 9_000_000_000_000_000
	maxAccountPageLimit       = 200
)

var (
	ErrInvalidRequest       = errors.New("invalid accounting request")
	ErrNotFound             = errors.New("accounting resource not found")
	ErrAccountConflict      = errors.New("account code already exists")
	ErrAccountInUse         = errors.New("account structure cannot change after posting")
	ErrAccountHasChildren   = errors.New("account has active subaccounts")
	ErrExportTooLarge       = errors.New("account export exceeds the maximum row count")
	ErrIdempotencyConflict  = errors.New("idempotency key was already used for a different request")
	ErrPeriodLocked         = errors.New("accounting period is locked")
	ErrAlreadyReversed      = errors.New("journal entry has already been reversed")
	ErrReportAmountOverflow = errors.New("accounting report amount exceeds the supported range")
	ratePattern             = regexp.MustCompile(`^[0-9]{1,10}(\.[0-9]{1,10})?$`)
	idempotencyPattern      = regexp.MustCompile(`^[A-Za-z0-9._:-]{8,200}$`)
	accountCodePattern      = regexp.MustCompile(`^[A-Za-z0-9.-]{1,20}$`)
)

type Account struct {
	ID                string `json:"id"`
	Code              string `json:"code"`
	Name              string `json:"name"`
	Type              string `json:"type"`
	NormalBalance     string `json:"normalBalance"`
	ParentAccountID   string `json:"parentAccountId,omitempty"`
	ParentAccountCode string `json:"parentAccountCode,omitempty"`
	ParentAccountName string `json:"parentAccountName,omitempty"`
	IsSystem          bool   `json:"isSystem"`
	IsActive          bool   `json:"isActive"`
}

type AccountPage struct {
	Items        []Account        `json:"items"`
	Page         httpapi.PageInfo `json:"page"`
	BaseCurrency string           `json:"baseCurrency"`
	TotalCount   int              `json:"totalCount"`
}

type AccountCursor struct {
	Code   string `json:"code"`
	ID     string `json:"id"`
	Search string `json:"search"`
	Type   string `json:"type"`
	Status string `json:"status"`
}

type AccountQuery struct {
	Page   httpapi.PageQuery
	Search string
	Type   string
	Status string
}

type AccountCreateInput struct {
	Code            string `json:"code"`
	Name            string `json:"name"`
	Type            string `json:"type"`
	NormalBalance   string `json:"normalBalance"`
	ParentAccountID string `json:"parentAccountId"`
}

type AccountUpdateInput struct {
	AccountCreateInput
	IsActive *bool `json:"isActive"`
}

type AccountBulkStatusInput struct {
	AccountIDs []string `json:"accountIds"`
	IsActive   *bool    `json:"isActive"`
}

type AccountWrite struct {
	Code            string
	Name            string
	Type            string
	NormalBalance   string
	ParentAccountID string
	IsActive        bool
}

type AccountExportAudit struct {
	Format    string
	Search    string
	Type      string
	Status    string
	RowCount  int
	Reason    string
	RequestID string
}

type JournalCursor struct {
	Date string `json:"date"`
	ID   string `json:"id"`
}

type JournalLineInput struct {
	AccountID          string `json:"accountId"`
	Side               string `json:"side"`
	Currency           string `json:"currency"`
	AmountMinor        int64  `json:"amountMinor"`
	ExchangeRate       string `json:"exchangeRate,omitempty"`
	ExchangeRateSource string `json:"exchangeRateSource,omitempty"`
	Description        string `json:"description,omitempty"`
}

type JournalInput struct {
	Date  string             `json:"date"`
	Memo  string             `json:"memo"`
	Lines []JournalLineInput `json:"lines"`
}

type ReversalInput struct {
	Date string `json:"date"`
	Memo string `json:"memo"`
}

type JournalLine struct {
	AccountID          string `json:"accountId"`
	AccountCode        string `json:"accountCode,omitempty"`
	AccountName        string `json:"accountName,omitempty"`
	LineNumber         int    `json:"lineNumber"`
	Description        string `json:"description,omitempty"`
	Currency           string `json:"currency"`
	AmountMinor        int64  `json:"amountMinor"`
	ExchangeRate       string `json:"exchangeRate"`
	ExchangeRateSource string `json:"exchangeRateSource,omitempty"`
	DebitMinor         int64  `json:"debitMinor"`
	CreditMinor        int64  `json:"creditMinor"`
}

type JournalEntry struct {
	ID               string        `json:"id"`
	Date             string        `json:"date"`
	Memo             string        `json:"memo"`
	SourceType       string        `json:"sourceType"`
	ReversalOf       string        `json:"reversalOf,omitempty"`
	CreatedAt        time.Time     `json:"createdAt"`
	LineCount        int           `json:"lineCount"`
	DebitTotalMinor  int64         `json:"debitTotalMinor"`
	CreditTotalMinor int64         `json:"creditTotalMinor"`
	Lines            []JournalLine `json:"lines,omitempty"`
	Created          bool          `json:"-"`
}

type Store interface {
	GetBaseCurrency(context.Context, string) (string, error)
	CountAccounts(context.Context, string, string, string, string) (int, error)
	ListAccounts(context.Context, string, *AccountCursor, string, string, string, int) ([]Account, error)
	CreateAccount(context.Context, string, string, string, string, string, AccountWrite) (Account, error)
	UpdateAccount(context.Context, string, string, string, string, string, string, AccountWrite) (Account, error)
	UpdateAccountStatuses(context.Context, string, string, string, string, string, []string, bool) ([]Account, error)
	RecordAccountExport(context.Context, string, string, AccountExportAudit) error
	ListJournalEntries(context.Context, string, *JournalCursor, int) ([]JournalEntry, error)
	CreateJournal(
		context.Context, string, string, string, string, time.Time, string, []JournalLine,
	) (JournalEntry, error)
	ReverseJournal(
		context.Context, string, string, string, string, string, time.Time, string,
	) (JournalEntry, error)
	GetTrialBalance(
		context.Context, string, time.Time, *TrialBalanceCursor, int,
	) (TrialBalanceData, error)
}

type Service struct {
	store Store
}

func NewService(store Store) (*Service, error) {
	if store == nil {
		return nil, errors.New("accounting store is required")
	}
	return &Service{store: store}, nil
}

func (service *Service) ListAccounts(
	ctx context.Context,
	companyID string,
	query AccountQuery,
) (AccountPage, error) {
	if query.Page.Limit < 1 || query.Page.Limit > maxAccountPageLimit {
		return AccountPage{}, ErrInvalidRequest
	}
	search, accountType, status, err := normalizeAccountFilters(
		companyID, query.Search, query.Type, query.Status,
	)
	if err != nil {
		return AccountPage{}, err
	}
	cursor, err := decodeAccountCursor(query.Page.Cursor, search, accountType, status)
	if err != nil {
		return AccountPage{}, ErrInvalidRequest
	}
	baseCurrency, err := service.store.GetBaseCurrency(ctx, companyID)
	if err != nil {
		return AccountPage{}, err
	}
	totalCount, err := service.store.CountAccounts(
		ctx, companyID, search, accountType, status,
	)
	if err != nil {
		return AccountPage{}, err
	}
	accounts, err := service.store.ListAccounts(
		ctx, companyID, cursor, search, accountType, status, query.Page.Limit+1,
	)
	if err != nil {
		return AccountPage{}, err
	}
	pageItems := accounts
	var nextCursor *string
	if len(accounts) > query.Page.Limit {
		pageItems = accounts[:query.Page.Limit]
		lastAccount := pageItems[len(pageItems)-1]
		cursor := encodeCursor(AccountCursor{
			Code: lastAccount.Code, ID: lastAccount.ID,
			Search: search, Type: accountType, Status: status,
		})
		nextCursor = &cursor
	}
	if pageItems == nil {
		pageItems = []Account{}
	}
	return AccountPage{
		Items:        pageItems,
		Page:         httpapi.PageInfo{Limit: query.Page.Limit, NextCursor: nextCursor},
		BaseCurrency: baseCurrency,
		TotalCount:   totalCount,
	}, nil
}

func normalizeAccountFilters(
	companyID, search, accountType, status string,
) (string, string, string, error) {
	if _, err := uuid.Parse(companyID); err != nil {
		return "", "", "", ErrInvalidRequest
	}
	search = strings.TrimSpace(search)
	if !utf8.ValidString(search) || strings.ContainsRune(search, '\x00') ||
		utf8.RuneCountInString(search) > 100 {
		return "", "", "", ErrInvalidRequest
	}
	accountType = strings.TrimSpace(strings.ToLower(accountType))
	if accountType != "" && !validAccountType(accountType) {
		return "", "", "", ErrInvalidRequest
	}
	status = strings.TrimSpace(strings.ToLower(status))
	if status == "" {
		status = "active"
	}
	if status != "active" && status != "inactive" && status != "all" {
		return "", "", "", ErrInvalidRequest
	}
	return search, accountType, status, nil
}

func (service *Service) ListJournalEntries(
	ctx context.Context,
	companyID string,
	query httpapi.PageQuery,
) (httpapi.PageResponse[JournalEntry], error) {
	if _, err := uuid.Parse(companyID); err != nil {
		return httpapi.PageResponse[JournalEntry]{}, ErrInvalidRequest
	}
	cursor, err := decodeJournalCursor(query.Cursor)
	if err != nil {
		return httpapi.PageResponse[JournalEntry]{}, ErrInvalidRequest
	}
	entries, err := service.store.ListJournalEntries(ctx, companyID, cursor, query.Limit+1)
	if err != nil {
		return httpapi.PageResponse[JournalEntry]{}, err
	}
	return httpapi.NewPage(entries, query.Limit, func(entry JournalEntry) string {
		return encodeCursor(JournalCursor{Date: entry.Date, ID: entry.ID})
	})
}

func (service *Service) CreateJournal(
	ctx context.Context,
	companyID, actorID, idempotencyKey string,
	input JournalInput,
) (JournalEntry, error) {
	if _, err := uuid.Parse(companyID); err != nil {
		return JournalEntry{}, ErrInvalidRequest
	}
	if _, err := uuid.Parse(actorID); err != nil {
		return JournalEntry{}, ErrInvalidRequest
	}
	if !idempotencyPattern.MatchString(idempotencyKey) {
		return JournalEntry{}, ErrInvalidRequest
	}

	entryDate, err := time.Parse("2006-01-02", input.Date)
	if err != nil || entryDate.Format("2006-01-02") != input.Date {
		return JournalEntry{}, ErrInvalidRequest
	}
	input.Memo = strings.TrimSpace(input.Memo)
	if input.Memo == "" || len(input.Memo) > 500 || len(input.Lines) < 2 || len(input.Lines) > 100 {
		return JournalEntry{}, ErrInvalidRequest
	}

	baseCurrency, err := service.store.GetBaseCurrency(ctx, companyID)
	if err != nil {
		return JournalEntry{}, err
	}
	lines := make([]JournalLine, 0, len(input.Lines))
	var debitTotal, creditTotal int64
	for index, line := range input.Lines {
		normalized, err := normalizeJournalLine(line, baseCurrency, index+1)
		if err != nil {
			return JournalEntry{}, err
		}
		if normalized.DebitMinor > 0 {
			if debitTotal > maxMoneyMinor-normalized.DebitMinor {
				return JournalEntry{}, ErrInvalidRequest
			}
			debitTotal += normalized.DebitMinor
		} else {
			if creditTotal > maxMoneyMinor-normalized.CreditMinor {
				return JournalEntry{}, ErrInvalidRequest
			}
			creditTotal += normalized.CreditMinor
		}
		lines = append(lines, normalized)
	}
	if debitTotal != creditTotal {
		return JournalEntry{}, ErrInvalidRequest
	}

	hashPayload, err := json.Marshal(struct {
		Date  string        `json:"date"`
		Memo  string        `json:"memo"`
		Lines []JournalLine `json:"lines"`
	}{Date: input.Date, Memo: input.Memo, Lines: lines})
	if err != nil {
		return JournalEntry{}, fmt.Errorf("encode journal request: %w", err)
	}
	requestHash := fmt.Sprintf("%x", sha256.Sum256(hashPayload))
	return service.store.CreateJournal(
		ctx, companyID, actorID, idempotencyKey, requestHash, entryDate, input.Memo, lines,
	)
}

func (service *Service) ReverseJournal(
	ctx context.Context,
	companyID, actorID, entryID, idempotencyKey string,
	input ReversalInput,
) (JournalEntry, error) {
	if _, err := uuid.Parse(companyID); err != nil {
		return JournalEntry{}, ErrInvalidRequest
	}
	if _, err := uuid.Parse(actorID); err != nil {
		return JournalEntry{}, ErrInvalidRequest
	}
	if _, err := uuid.Parse(entryID); err != nil {
		return JournalEntry{}, ErrInvalidRequest
	}
	if !idempotencyPattern.MatchString(idempotencyKey) {
		return JournalEntry{}, ErrInvalidRequest
	}
	entryDate, err := time.Parse("2006-01-02", input.Date)
	if err != nil || entryDate.Format("2006-01-02") != input.Date {
		return JournalEntry{}, ErrInvalidRequest
	}
	input.Memo = strings.TrimSpace(input.Memo)
	if input.Memo == "" || len(input.Memo) > 500 {
		return JournalEntry{}, ErrInvalidRequest
	}
	hashPayload, err := json.Marshal(struct {
		EntryID string `json:"entryId"`
		Date    string `json:"date"`
		Memo    string `json:"memo"`
	}{EntryID: entryID, Date: input.Date, Memo: input.Memo})
	if err != nil {
		return JournalEntry{}, fmt.Errorf("encode journal reversal request: %w", err)
	}
	requestHash := fmt.Sprintf("%x", sha256.Sum256(hashPayload))
	return service.store.ReverseJournal(
		ctx, companyID, actorID, entryID, idempotencyKey, requestHash, entryDate, input.Memo,
	)
}

func normalizeJournalLine(input JournalLineInput, baseCurrency string, lineNumber int) (JournalLine, error) {
	accountID, err := uuid.Parse(input.AccountID)
	if err != nil {
		return JournalLine{}, ErrInvalidRequest
	}
	input.AccountID = accountID.String()
	input.Side = strings.ToLower(strings.TrimSpace(input.Side))
	input.Currency = strings.ToUpper(strings.TrimSpace(input.Currency))
	input.ExchangeRateSource = strings.TrimSpace(input.ExchangeRateSource)
	input.Description = strings.TrimSpace(input.Description)
	if input.Side != "debit" && input.Side != "credit" {
		return JournalLine{}, ErrInvalidRequest
	}
	if input.Currency != "USD" && input.Currency != "LRD" {
		return JournalLine{}, ErrInvalidRequest
	}
	if input.AmountMinor < 1 || input.AmountMinor > maxMoneyMinor ||
		len(input.ExchangeRateSource) > 80 || len(input.Description) > 300 {
		return JournalLine{}, ErrInvalidRequest
	}

	rateText := strings.TrimSpace(input.ExchangeRate)
	if input.Currency == baseCurrency {
		if input.ExchangeRateSource != "" {
			return JournalLine{}, ErrInvalidRequest
		}
		if rateText == "" {
			rateText = "1"
		}
	} else if input.ExchangeRateSource == "" {
		return JournalLine{}, ErrInvalidRequest
	}
	rate, normalizedRate, err := parseRate(rateText)
	if err != nil {
		return JournalLine{}, err
	}
	if input.Currency == baseCurrency && rate.Cmp(big.NewRat(1, 1)) != 0 {
		return JournalLine{}, ErrInvalidRequest
	}
	baseAmount, err := convertMinorAmount(input.AmountMinor, rate)
	if err != nil {
		return JournalLine{}, err
	}

	line := JournalLine{
		AccountID: input.AccountID, LineNumber: lineNumber, Description: input.Description,
		Currency: input.Currency, AmountMinor: input.AmountMinor, ExchangeRate: normalizedRate,
		ExchangeRateSource: input.ExchangeRateSource,
	}
	if input.Side == "debit" {
		line.DebitMinor = baseAmount
	} else {
		line.CreditMinor = baseAmount
	}
	return line, nil
}

func parseRate(value string) (*big.Rat, string, error) {
	if !ratePattern.MatchString(value) {
		return nil, "", ErrInvalidRequest
	}
	rate, ok := new(big.Rat).SetString(value)
	if !ok || rate.Sign() <= 0 {
		return nil, "", ErrInvalidRequest
	}
	normalized := strings.TrimRight(strings.TrimRight(rate.FloatString(10), "0"), ".")
	return rate, normalized, nil
}

func convertMinorAmount(amount int64, rate *big.Rat) (int64, error) {
	value := new(big.Rat).Mul(big.NewRat(amount, 1), rate)
	numerator := value.Num()
	denominator := value.Denom()
	quotient, remainder := new(big.Int).QuoRem(numerator, denominator, new(big.Int))
	if new(big.Int).Mul(remainder, big.NewInt(2)).Cmp(denominator) >= 0 {
		quotient.Add(quotient, big.NewInt(1))
	}
	if !quotient.IsInt64() || quotient.Int64() < 1 || quotient.Int64() > maxMoneyMinor {
		return 0, ErrInvalidRequest
	}
	return quotient.Int64(), nil
}

func decodeAccountCursor(value, search, accountType, status string) (*AccountCursor, error) {
	if value == "" {
		return nil, nil
	}
	var cursor AccountCursor
	if err := decodeCursor(value, &cursor); err != nil ||
		!accountCodePattern.MatchString(cursor.Code) || cursor.Search != search ||
		cursor.Type != accountType || cursor.Status != status {
		return nil, ErrInvalidRequest
	}
	if _, err := uuid.Parse(cursor.ID); err != nil {
		return nil, ErrInvalidRequest
	}
	return &cursor, nil
}

func validAccountType(value string) bool {
	switch value {
	case "asset", "liability", "equity", "income", "expense":
		return true
	default:
		return false
	}
}

func decodeJournalCursor(value string) (*JournalCursor, error) {
	if value == "" {
		return nil, nil
	}
	var cursor JournalCursor
	if err := decodeCursor(value, &cursor); err != nil {
		return nil, ErrInvalidRequest
	}
	if _, err := time.Parse("2006-01-02", cursor.Date); err != nil {
		return nil, ErrInvalidRequest
	}
	if _, err := uuid.Parse(cursor.ID); err != nil {
		return nil, ErrInvalidRequest
	}
	return &cursor, nil
}

func encodeCursor(value any) string {
	encoded, err := json.Marshal(value)
	if err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(encoded)
}

func decodeCursor(value string, target any) error {
	decoded, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil || len(decoded) > 1024 {
		return ErrInvalidRequest
	}
	decoder := json.NewDecoder(strings.NewReader(string(decoded)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return ErrInvalidRequest
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return ErrInvalidRequest
	}
	return nil
}
