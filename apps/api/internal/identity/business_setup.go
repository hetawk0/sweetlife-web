package identity

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

type BusinessSetup struct {
	GroupID                 string `json:"groupId"`
	GroupName               string `json:"groupName"`
	CompanyID               string `json:"companyId"`
	CompanyName             string `json:"companyName"`
	BaseCurrency            string `json:"baseCurrency"`
	FinancialYearStartMonth int    `json:"financialYearStartMonth"`
	FinancialYearStartDay   int    `json:"financialYearStartDay"`
	TimeZone                string `json:"timeZone"`
}

type BusinessSetupInput struct {
	GroupName               string `json:"groupName"`
	CompanyName             string `json:"companyName"`
	BaseCurrency            string `json:"baseCurrency"`
	FinancialYearStartMonth int    `json:"financialYearStartMonth"`
	FinancialYearStartDay   int    `json:"financialYearStartDay"`
}

type BusinessSetupStore interface {
	GetBusinessSetup(context.Context) (BusinessSetup, error)
	InitializeBusinessSetup(context.Context, string, BusinessSetupInput) (BusinessSetup, error)
}

type BusinessSetupService struct {
	store BusinessSetupStore
}

func NewBusinessSetupService(store BusinessSetupStore) (*BusinessSetupService, error) {
	if store == nil {
		return nil, errors.New("business setup store is required")
	}
	return &BusinessSetupService{store: store}, nil
}

func (service *BusinessSetupService) Get(ctx context.Context) (BusinessSetup, error) {
	return service.store.GetBusinessSetup(ctx)
}

func (service *BusinessSetupService) Initialize(
	ctx context.Context,
	actorID string,
	input BusinessSetupInput,
) (BusinessSetup, error) {
	if _, err := uuid.Parse(actorID); err != nil {
		return BusinessSetup{}, ErrInvalidBusinessSetup
	}
	input.GroupName = strings.TrimSpace(input.GroupName)
	input.CompanyName = strings.TrimSpace(input.CompanyName)
	input.BaseCurrency = strings.ToUpper(strings.TrimSpace(input.BaseCurrency))
	if !validSetupName(input.GroupName) || !validSetupName(input.CompanyName) ||
		(input.BaseCurrency != "USD" && input.BaseCurrency != "LRD") ||
		!validFinancialYearStart(input.FinancialYearStartMonth, input.FinancialYearStartDay) {
		return BusinessSetup{}, ErrInvalidBusinessSetup
	}
	return service.store.InitializeBusinessSetup(ctx, actorID, input)
}

func validSetupName(value string) bool {
	return value != "" && utf8.ValidString(value) && !strings.ContainsRune(value, '\x00') &&
		utf8.RuneCountInString(value) <= 160
}

func validFinancialYearStart(month, day int) bool {
	if month < 1 || month > 12 || day < 1 || day > 31 {
		return false
	}
	date := time.Date(2025, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	return int(date.Month()) == month && date.Day() == day
}
