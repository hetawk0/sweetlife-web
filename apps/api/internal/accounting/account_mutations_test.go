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

func TestCreateAccountNormalizesAndHashesInput(t *testing.T) {
	store := &testStore{createdAccount: Account{ID: uuid.NewString()}}
	service, err := NewService(store)
	if err != nil {
		t.Fatalf("create accounting service: %v", err)
	}
	companyID, actorID, parentID := uuid.NewString(), uuid.NewString(), uuid.NewString()

	_, err = service.CreateAccount(context.Background(), companyID, actorID, "create-account-1", "", AccountCreateInput{
		Code:            " 6010 ",
		Name:            "  Agent commissions  ",
		Type:            " EXPENSE ",
		NormalBalance:   " DEBIT ",
		ParentAccountID: parentID,
	})
	if err != nil {
		t.Fatalf("create account: %v", err)
	}
	if store.accountWrite.Code != "6010" ||
		store.accountWrite.Name != "Agent commissions" ||
		store.accountWrite.Type != "expense" ||
		store.accountWrite.NormalBalance != "debit" ||
		store.accountWrite.ParentAccountID != parentID ||
		!store.accountWrite.IsActive {
		t.Fatalf("normalized account write = %#v", store.accountWrite)
	}
	if len(store.accountHash) != 64 {
		t.Fatalf("account request hash length = %d", len(store.accountHash))
	}
}

func TestAccountMutationRejectsInvalidInputsBeforeStorage(t *testing.T) {
	store := &testStore{}
	service, err := NewService(store)
	if err != nil {
		t.Fatalf("create accounting service: %v", err)
	}
	companyID, actorID, accountID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	valid := AccountCreateInput{
		Code: "6010", Name: "Agent commissions", Type: "expense", NormalBalance: "debit",
	}
	tests := map[string]struct {
		companyID      string
		actorID        string
		accountID      string
		idempotencyKey string
		input          AccountCreateInput
	}{
		"invalid company": {
			companyID: "bad", actorID: actorID, idempotencyKey: "create-account-1", input: valid,
		},
		"invalid actor": {
			companyID: companyID, actorID: "bad", idempotencyKey: "create-account-1", input: valid,
		},
		"short key": {
			companyID: companyID, actorID: actorID, idempotencyKey: "short", input: valid,
		},
		"invalid code": {
			companyID: companyID, actorID: actorID, idempotencyKey: "create-account-1",
			input: AccountCreateInput{Code: "1/2", Name: "Account", Type: "asset", NormalBalance: "debit"},
		},
		"invalid parent": {
			companyID: companyID, actorID: actorID, idempotencyKey: "create-account-1",
			input: AccountCreateInput{
				Code: "6010", Name: "Account", Type: "expense", NormalBalance: "debit",
				ParentAccountID: "not-a-uuid",
			},
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := service.CreateAccount(
				context.Background(), test.companyID, test.actorID,
				test.idempotencyKey, "", test.input,
			)
			if !errors.Is(err, ErrInvalidRequest) {
				t.Fatalf("create account error = %v, want invalid request", err)
			}
			if store.accountKey != "" {
				t.Fatal("invalid account request reached storage")
			}
		})
	}

	_, err = service.UpdateAccount(
		context.Background(), companyID, actorID, accountID, "update-account-1", "",
		AccountUpdateInput{AccountCreateInput: valid, IsActive: accountActive(true)},
	)
	if err != nil {
		t.Fatalf("valid account update: %v", err)
	}
	if store.accountID != accountID || store.accountWrite.Code != valid.Code {
		t.Fatalf("account update store call = id %q, write %#v", store.accountID, store.accountWrite)
	}
	if _, err := service.UpdateAccount(
		context.Background(), companyID, actorID, accountID, "update-account-2", "",
		AccountUpdateInput{AccountCreateInput: valid},
	); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("update without active state error = %v", err)
	}
}

func accountActive(value bool) *bool {
	return &value
}

func TestCreateAccountHandlerReturnsCreatedResource(t *testing.T) {
	accountID := uuid.NewString()
	store := &testStore{createdAccount: Account{
		ID: accountID, Code: "6010", Name: "Agent commissions", Type: "expense",
		NormalBalance: "debit", IsActive: true,
	}}
	service, err := NewService(store)
	if err != nil {
		t.Fatalf("create accounting service: %v", err)
	}
	companyID, actorID := uuid.NewString(), uuid.NewString()
	request := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/companies/"+companyID+"/accounts",
		strings.NewReader(`{"code":"6010","name":"Agent commissions","type":"expense","normalBalance":"debit"}`),
	)
	request.SetPathValue("companyID", companyID)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Idempotency-Key", "create-account-1")
	request = request.WithContext(authz.WithPrincipal(request.Context(), authz.Principal{UserID: actorID}))
	response := httptest.NewRecorder()

	(&HTTPHandler{service: service}).createAccount(response, request)
	if response.Code != http.StatusCreated {
		t.Fatalf("create account status = %d, body %s", response.Code, response.Body.String())
	}
	if response.Header().Get("Location") !=
		"/api/v1/companies/"+companyID+"/accounts/"+accountID {
		t.Fatalf("create account location = %q", response.Header().Get("Location"))
	}
	if !strings.Contains(response.Body.String(), `"id":"`+accountID+`"`) {
		t.Fatalf("created account body = %s", response.Body.String())
	}
}

func TestCreateAccountHandlerRequiresIdempotencyKey(t *testing.T) {
	service, err := NewService(&testStore{})
	if err != nil {
		t.Fatalf("create accounting service: %v", err)
	}
	companyID := uuid.NewString()
	request := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/companies/"+companyID+"/accounts",
		strings.NewReader(`{"code":"6010","name":"Account","type":"expense","normalBalance":"debit"}`),
	)
	request.SetPathValue("companyID", companyID)
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()

	(&HTTPHandler{service: service}).createAccount(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("missing idempotency key status = %d", response.Code)
	}
}
