package accounting

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/authz"
)

func TestUpdateAccountStatusesNormalizesAndHashesSelectedIDs(t *testing.T) {
	firstID, secondID := uuid.NewString(), uuid.NewString()
	store := &testStore{bulkAccounts: []Account{{ID: firstID}, {ID: secondID}}}
	service, err := NewService(store)
	if err != nil {
		t.Fatalf("create accounting service: %v", err)
	}
	companyID, actorID := uuid.NewString(), uuid.NewString()

	_, err = service.UpdateAccountStatuses(
		context.Background(), companyID, actorID, "bulk-status-1", "",
		AccountBulkStatusInput{
			AccountIDs: []string{strings.ToUpper(secondID), strings.ToUpper(firstID)},
			IsActive:   accountActive(false),
		},
	)
	if err != nil {
		t.Fatalf("update account statuses: %v", err)
	}
	if store.bulkCompany != companyID || store.bulkActor != actorID ||
		store.bulkKey != "bulk-status-1" || store.bulkIsActive {
		t.Fatalf("bulk update store request = %#v", store)
	}
	if len(store.bulkAccountIDs) != 2 ||
		store.bulkAccountIDs[0] != min(firstID, secondID) ||
		store.bulkAccountIDs[1] != max(firstID, secondID) {
		t.Fatalf("normalized account IDs = %#v", store.bulkAccountIDs)
	}
	firstHash := store.bulkHash

	_, err = service.UpdateAccountStatuses(
		context.Background(), companyID, actorID, "bulk-status-2", "",
		AccountBulkStatusInput{
			AccountIDs: []string{firstID, secondID},
			IsActive:   accountActive(false),
		},
	)
	if err != nil {
		t.Fatalf("repeat bulk update normalization: %v", err)
	}
	if store.bulkHash != firstHash {
		t.Fatalf("request hash changed with selection order: %s != %s", store.bulkHash, firstHash)
	}
}

func TestUpdateAccountStatusesRejectsInvalidInputBeforeStorage(t *testing.T) {
	store := &testStore{}
	service, err := NewService(store)
	if err != nil {
		t.Fatalf("create accounting service: %v", err)
	}
	companyID, actorID, accountID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	tooManyIDs := make([]string, maxAccountBulkStatusCount+1)
	for index := range tooManyIDs {
		tooManyIDs[index] = uuid.NewString()
	}
	tests := map[string]struct {
		companyID string
		actorID   string
		key       string
		input     AccountBulkStatusInput
	}{
		"missing selection": {
			companyID: companyID, actorID: actorID, key: "bulk-status-1",
			input: AccountBulkStatusInput{IsActive: accountActive(false)},
		},
		"too many accounts": {
			companyID: companyID, actorID: actorID, key: "bulk-status-1",
			input: AccountBulkStatusInput{AccountIDs: tooManyIDs, IsActive: accountActive(false)},
		},
		"duplicate account": {
			companyID: companyID, actorID: actorID, key: "bulk-status-1",
			input: AccountBulkStatusInput{
				AccountIDs: []string{accountID, accountID}, IsActive: accountActive(false),
			},
		},
		"invalid account": {
			companyID: companyID, actorID: actorID, key: "bulk-status-1",
			input: AccountBulkStatusInput{
				AccountIDs: []string{"not-a-uuid"}, IsActive: accountActive(false),
			},
		},
		"missing status": {
			companyID: companyID, actorID: actorID, key: "bulk-status-1",
			input: AccountBulkStatusInput{AccountIDs: []string{accountID}},
		},
		"invalid idempotency key": {
			companyID: companyID, actorID: actorID, key: "short",
			input: AccountBulkStatusInput{
				AccountIDs: []string{accountID}, IsActive: accountActive(false),
			},
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := service.UpdateAccountStatuses(
				context.Background(), test.companyID, test.actorID, test.key, "", test.input,
			)
			if !errors.Is(err, ErrInvalidRequest) {
				t.Fatalf("bulk status error = %v, want invalid request", err)
			}
		})
	}
	if store.bulkKey != "" {
		t.Fatal("invalid batch reached storage")
	}
}

func TestUpdateAccountStatusesHandlerReturnsSelectedAccounts(t *testing.T) {
	accountID := uuid.NewString()
	store := &testStore{bulkAccounts: []Account{{
		ID: accountID, Code: "6010", Name: "Agent commissions",
		Type: "expense", NormalBalance: "debit", IsActive: false,
	}}}
	service, err := NewService(store)
	if err != nil {
		t.Fatalf("create accounting service: %v", err)
	}
	companyID, actorID := uuid.NewString(), uuid.NewString()
	request := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/companies/"+companyID+"/accounts/bulk-status",
		strings.NewReader(`{"accountIds":["`+accountID+`"],"isActive":false}`),
	)
	request.SetPathValue("companyID", companyID)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Idempotency-Key", "bulk-status-1")
	request = request.WithContext(authz.WithPrincipal(request.Context(), authz.Principal{UserID: actorID}))
	response := httptest.NewRecorder()

	(&HTTPHandler{service: service}).updateAccountStatuses(response, request)
	if response.Code != http.StatusOK ||
		!strings.Contains(response.Body.String(), `"count":1`) ||
		!strings.Contains(response.Body.String(), `"isActive":false`) {
		t.Fatalf("bulk status response = %d, %s", response.Code, response.Body.String())
	}
	if store.bulkAccountIDs[0] != accountID || store.bulkIsActive {
		t.Fatalf("bulk status storage request = %#v", store)
	}

	request = httptest.NewRequest(http.MethodPost, "/api/v1/companies/"+companyID+"/accounts/bulk-status", strings.NewReader(`{}`))
	request.SetPathValue("companyID", companyID)
	request.Header.Set("Content-Type", "application/json")
	response = httptest.NewRecorder()
	(&HTTPHandler{service: service}).updateAccountStatuses(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("missing bulk idempotency key status = %d", response.Code)
	}
}
