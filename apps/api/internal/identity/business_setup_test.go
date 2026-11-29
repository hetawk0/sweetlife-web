package identity

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

type fakeBusinessSetupStore struct {
	setup     BusinessSetup
	input     BusinessSetupInput
	actorID   string
	initCalls int
}

func (store *fakeBusinessSetupStore) GetBusinessSetup(context.Context) (BusinessSetup, error) {
	if store.setup.CompanyID == "" {
		return BusinessSetup{}, ErrNotFound
	}
	return store.setup, nil
}

func (store *fakeBusinessSetupStore) InitializeBusinessSetup(
	_ context.Context,
	actorID string,
	input BusinessSetupInput,
) (BusinessSetup, error) {
	store.actorID = actorID
	store.input = input
	store.initCalls++
	return BusinessSetup{GroupName: input.GroupName, CompanyName: input.CompanyName}, nil
}

func TestBusinessSetupInitializationNormalizesDefaults(t *testing.T) {
	t.Parallel()

	store := &fakeBusinessSetupStore{}
	service, err := NewBusinessSetupService(store)
	if err != nil {
		t.Fatalf("create business setup service: %v", err)
	}
	actorID := uuid.NewString()
	_, err = service.Initialize(context.Background(), actorID, BusinessSetupInput{
		GroupName:               " Sweet Life Group of Company ",
		CompanyName:             " Sweet Life Mineral Water ",
		BaseCurrency:            " usd ",
		FinancialYearStartMonth: 1,
		FinancialYearStartDay:   1,
	})
	if err != nil {
		t.Fatalf("initialize business setup: %v", err)
	}
	if store.initCalls != 1 || store.actorID != actorID {
		t.Fatalf("store initialization calls = %d, actor = %q", store.initCalls, store.actorID)
	}
	if store.input.GroupName != "Sweet Life Group of Company" ||
		store.input.CompanyName != "Sweet Life Mineral Water" ||
		store.input.BaseCurrency != "USD" {
		t.Fatalf("input was not normalized: %#v", store.input)
	}
}

func TestBusinessSetupRejectsInvalidFiscalStartWithoutWriting(t *testing.T) {
	t.Parallel()

	store := &fakeBusinessSetupStore{}
	service, err := NewBusinessSetupService(store)
	if err != nil {
		t.Fatalf("create business setup service: %v", err)
	}
	_, err = service.Initialize(context.Background(), uuid.NewString(), BusinessSetupInput{
		GroupName:               "Sweet Life Group of Company",
		CompanyName:             "Sweet Life Mineral Water",
		BaseCurrency:            "USD",
		FinancialYearStartMonth: 2,
		FinancialYearStartDay:   29,
	})
	if !errors.Is(err, ErrInvalidBusinessSetup) {
		t.Fatalf("invalid fiscal-year date error = %v", err)
	}
	if store.initCalls != 0 {
		t.Fatalf("invalid setup reached storage %d times", store.initCalls)
	}
}
