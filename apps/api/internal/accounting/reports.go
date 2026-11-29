package accounting

import (
	"context"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/httpapi"
)

type TrialBalanceCursor struct {
	AsOf string `json:"asOf"`
	Code string `json:"code"`
	ID   string `json:"id"`
}

type TrialBalanceRow struct {
	AccountID   string `json:"accountId"`
	AccountCode string `json:"accountCode"`
	AccountName string `json:"accountName"`
	AccountType string `json:"accountType"`
	DebitMinor  int64  `json:"debitMinor"`
	CreditMinor int64  `json:"creditMinor"`
}

type TrialBalanceData struct {
	Items             []TrialBalanceRow
	TotalCount        int
	TotalDebitsMinor  int64
	TotalCreditsMinor int64
}

type TrialBalanceReport struct {
	AsOf              string            `json:"asOf"`
	BaseCurrency      string            `json:"baseCurrency"`
	Items             []TrialBalanceRow `json:"items"`
	Page              httpapi.PageInfo  `json:"page"`
	TotalCount        int               `json:"totalCount"`
	TotalDebitsMinor  int64             `json:"totalDebitsMinor"`
	TotalCreditsMinor int64             `json:"totalCreditsMinor"`
	Balanced          bool              `json:"balanced"`
}

type TrialBalanceQuery struct {
	AsOf string
	Page httpapi.PageQuery
}

func (service *Service) GetTrialBalance(
	ctx context.Context,
	companyID string,
	query TrialBalanceQuery,
) (TrialBalanceReport, error) {
	if _, err := uuid.Parse(companyID); err != nil {
		return TrialBalanceReport{}, ErrInvalidRequest
	}
	asOf, err := time.Parse("2006-01-02", query.AsOf)
	if err != nil || asOf.Format("2006-01-02") != query.AsOf ||
		query.Page.Limit < 1 || query.Page.Limit > httpapi.MaxPageLimit {
		return TrialBalanceReport{}, ErrInvalidRequest
	}
	cursor, err := decodeTrialBalanceCursor(query.Page.Cursor, query.AsOf)
	if err != nil {
		return TrialBalanceReport{}, ErrInvalidRequest
	}

	baseCurrency, err := service.store.GetBaseCurrency(ctx, companyID)
	if err != nil {
		return TrialBalanceReport{}, err
	}
	data, err := service.store.GetTrialBalance(
		ctx, companyID, asOf, cursor, query.Page.Limit+1,
	)
	if err != nil {
		return TrialBalanceReport{}, err
	}

	items := data.Items
	var nextCursor *string
	if len(items) > query.Page.Limit {
		items = items[:query.Page.Limit]
		last := items[len(items)-1]
		value := encodeCursor(TrialBalanceCursor{
			AsOf: query.AsOf, Code: last.AccountCode, ID: last.AccountID,
		})
		nextCursor = &value
	}
	if items == nil {
		items = []TrialBalanceRow{}
	}
	return TrialBalanceReport{
		AsOf:              query.AsOf,
		BaseCurrency:      baseCurrency,
		Items:             items,
		Page:              httpapi.PageInfo{Limit: query.Page.Limit, NextCursor: nextCursor},
		TotalCount:        data.TotalCount,
		TotalDebitsMinor:  data.TotalDebitsMinor,
		TotalCreditsMinor: data.TotalCreditsMinor,
		Balanced:          data.TotalDebitsMinor == data.TotalCreditsMinor,
	}, nil
}

func decodeTrialBalanceCursor(value, asOf string) (*TrialBalanceCursor, error) {
	if value == "" {
		return nil, nil
	}
	var cursor TrialBalanceCursor
	if err := decodeCursor(value, &cursor); err != nil ||
		cursor.AsOf != asOf || !accountCodePattern.MatchString(cursor.Code) {
		return nil, ErrInvalidRequest
	}
	if _, err := uuid.Parse(cursor.ID); err != nil {
		return nil, ErrInvalidRequest
	}
	return &cursor, nil
}

func parseReportAmount(value string) (int64, error) {
	amount, err := strconv.ParseInt(value, 10, 64)
	if err != nil || amount < 0 || amount > maxMoneyMinor {
		return 0, ErrReportAmountOverflow
	}
	return amount, nil
}
