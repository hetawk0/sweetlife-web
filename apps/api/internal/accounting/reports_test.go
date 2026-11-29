package accounting

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/httpapi"
)

func TestGetTrialBalancePaginatesAndIncludesGlobalTotals(t *testing.T) {
	t.Parallel()

	firstID, secondID := uuid.NewString(), uuid.NewString()
	store := &testStore{
		baseCurrency: "USD",
		trialBalanceData: TrialBalanceData{
			Items: []TrialBalanceRow{
				{AccountID: firstID, AccountCode: "1000", DebitMinor: 1250},
				{AccountID: secondID, AccountCode: "2000", CreditMinor: 1250},
			},
			TotalCount:        2,
			TotalDebitsMinor:  1250,
			TotalCreditsMinor: 1250,
		},
	}
	service, err := NewService(store)
	if err != nil {
		t.Fatalf("create accounting service: %v", err)
	}

	report, err := service.GetTrialBalance(context.Background(), uuid.NewString(), TrialBalanceQuery{
		AsOf: "2026-11-30",
		Page: httpapi.PageQuery{Limit: 1},
	})
	if err != nil {
		t.Fatalf("get trial balance: %v", err)
	}
	if report.AsOf != "2026-11-30" || report.BaseCurrency != "USD" ||
		len(report.Items) != 1 || report.Items[0].AccountID != firstID ||
		report.TotalCount != 2 || report.TotalDebitsMinor != 1250 ||
		report.TotalCreditsMinor != 1250 || !report.Balanced {
		t.Fatalf("trial balance = %#v", report)
	}
	if report.Page.NextCursor == nil || store.trialBalanceLimit != 2 ||
		store.trialBalanceDate.Format("2006-01-02") != report.AsOf {
		t.Fatalf("page metadata or store query = %#v, %#v", report.Page, store)
	}
	cursor, err := decodeTrialBalanceCursor(*report.Page.NextCursor, report.AsOf)
	if err != nil || cursor.Code != "1000" || cursor.ID != firstID {
		t.Fatalf("next cursor = %#v, error = %v", cursor, err)
	}
}

func TestGetTrialBalanceRejectsInvalidDateAndMismatchedCursor(t *testing.T) {
	t.Parallel()

	service, err := NewService(&testStore{baseCurrency: "USD"})
	if err != nil {
		t.Fatalf("create accounting service: %v", err)
	}
	companyID := uuid.NewString()
	for _, query := range []TrialBalanceQuery{
		{AsOf: "2026-02-30", Page: httpapi.PageQuery{Limit: 50}},
		{AsOf: "2026-11-30", Page: httpapi.PageQuery{Limit: 0}},
		{
			AsOf: "2026-11-30",
			Page: httpapi.PageQuery{Limit: 50, Cursor: encodeCursor(TrialBalanceCursor{
				AsOf: "2026-11-29", Code: "1000", ID: uuid.NewString(),
			})},
		},
	} {
		if _, err := service.GetTrialBalance(context.Background(), companyID, query); !errors.Is(err, ErrInvalidRequest) {
			t.Errorf("query %#v error = %v, want invalid request", query, err)
		}
	}
}

func TestParseReportAmountRejectsValuesOutsideJSONSafeRange(t *testing.T) {
	t.Parallel()

	for _, value := range []string{"-1", "9000000000000001", "not-a-number"} {
		if _, err := parseReportAmount(value); !errors.Is(err, ErrReportAmountOverflow) {
			t.Errorf("parseReportAmount(%q) error = %v", value, err)
		}
	}
	if amount, err := parseReportAmount("9000000000000000"); err != nil || amount != maxMoneyMinor {
		t.Fatalf("maximum supported amount = %d, error = %v", amount, err)
	}
}
