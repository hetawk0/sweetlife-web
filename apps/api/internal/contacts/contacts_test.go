package contacts

import (
	"context"
	"errors"
	"sort"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/httpapi"
)

type testStore struct {
	currency  string
	items     []Contact
	created   Contact
	updated   Contact
	create    contactWrite
	update    contactWrite
	createKey string
	updateID  string
	err       error
}

func (store *testStore) BaseCurrency(context.Context, string) (string, error) {
	return store.currency, store.err
}

func (store *testStore) CountContacts(
	_ context.Context, _ string, kind ContactType, search, status, scope string,
) (int, error) {
	count := 0
	for _, item := range store.items {
		if item.Type != kind || status == "active" && !item.IsActive ||
			status == "inactive" && item.IsActive {
			continue
		}
		if search != "" && !strings.Contains(strings.ToLower(item.Name), strings.ToLower(search)) {
			continue
		}
		_ = scope
		count++
	}
	return count, store.err
}

func (store *testStore) ListContacts(
	_ context.Context, _ string, kind ContactType, cursor *contactCursor,
	search, status, scope string, limit int,
) ([]Contact, error) {
	items := make([]Contact, 0, len(store.items))
	for _, item := range store.items {
		if item.Type != kind || status == "active" && !item.IsActive ||
			status == "inactive" && item.IsActive {
			continue
		}
		if search != "" && !strings.Contains(strings.ToLower(item.Name), strings.ToLower(search)) {
			continue
		}
		if cursor != nil && (strings.ToLower(item.Name) < cursor.Name ||
			strings.ToLower(item.Name) == cursor.Name && item.ID <= cursor.ID) {
			continue
		}
		_ = scope
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool {
		left, right := strings.ToLower(items[i].Name), strings.ToLower(items[j].Name)
		return left < right || left == right && items[i].ID < items[j].ID
	})
	if len(items) > limit {
		items = items[:limit]
	}
	return items, store.err
}

func (store *testStore) GetContact(
	_ context.Context, _ string, _ ContactType, id, scope string,
) (Contact, error) {
	for _, item := range store.items {
		if item.ID == id {
			_ = scope
			return item, nil
		}
	}
	return Contact{}, ErrNotFound
}

func (store *testStore) CreateContact(
	_ context.Context, _, _, key, _, _, _ string, write contactWrite,
) (Contact, error) {
	store.createKey, store.create = key, write
	return store.created, store.err
}

func (store *testStore) UpdateContact(
	_ context.Context, _, _ string, _ ContactType, id, key, _, _, _ string, write contactWrite,
) (Contact, error) {
	store.updateID, store.createKey, store.update = id, key, write
	return store.updated, store.err
}

func TestCreateNormalizesCustomerAndPreservesConfiguredCreditLimit(t *testing.T) {
	store := &testStore{created: Contact{ID: uuid.NewString()}, currency: "USD"}
	service, err := NewService(store)
	if err != nil {
		t.Fatalf("create contacts service: %v", err)
	}
	contact, err := service.Create(
		context.Background(), uuid.NewString(), uuid.NewString(), Customer, "",
		"customer-create-1", "request-1",
		ContactInput{
			Name: "  Main Shop  ", Phone: " +231 555 0100 ",
			Email: " owner@example.com ", Address: " Monrovia ",
			CreditLimitMinor: 12500, PaymentTermsDays: 14, Notes: "  Retail account ",
		},
	)
	if err != nil {
		t.Fatalf("create contact: %v", err)
	}
	if store.create.Name != "Main Shop" || store.create.Phone != "+231 555 0100" ||
		store.create.Email != "owner@example.com" || store.create.Address != "Monrovia" ||
		store.create.Notes != "Retail account" || store.create.CreditLimitMinor != 12500 ||
		store.create.PaymentTermsDays != 14 || store.create.Type != Customer ||
		store.createKey != "customer-create-1" || contact.ID == "" {
		t.Fatalf("normalized customer = %#v; returned = %#v", store.create, contact)
	}
}

func TestContactWritesRejectInvalidFieldsBeforeStorage(t *testing.T) {
	store := &testStore{}
	service, err := NewService(store)
	if err != nil {
		t.Fatalf("create contacts service: %v", err)
	}
	tests := map[string]struct {
		kind  ContactType
		input ContactInput
	}{
		"blank name": {kind: Customer, input: ContactInput{Name: "  "}},
		"malformed email": {
			kind: Customer, input: ContactInput{Name: "Shop", Email: "not-an-email"},
		},
		"supplier credit limit": {
			kind: Supplier, input: ContactInput{Name: "Supplier", CreditLimitMinor: 1},
		},
		"negative credit limit": {
			kind: Customer, input: ContactInput{Name: "Shop", CreditLimitMinor: -1},
		},
		"unsupported contact type": {kind: "agent", input: ContactInput{Name: "Agent"}},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := service.Create(
				context.Background(), uuid.NewString(), uuid.NewString(), test.kind, "",
				"customer-create-1", "", test.input,
			)
			if !errors.Is(err, ErrInvalidRequest) {
				t.Fatalf("invalid create error = %v", err)
			}
		})
	}
}

func TestContactListUsesStableBoundedCursor(t *testing.T) {
	store := &testStore{
		currency: "USD",
		items: []Contact{
			{ID: "00000000-0000-0000-0000-000000000003", Type: Customer, Name: "Zeta", IsActive: true},
			{ID: "00000000-0000-0000-0000-000000000001", Type: Customer, Name: "Alpha", IsActive: true},
			{ID: "00000000-0000-0000-0000-000000000002", Type: Customer, Name: "Beta", IsActive: true},
		},
	}
	service, err := NewService(store)
	if err != nil {
		t.Fatalf("create contacts service: %v", err)
	}
	first, err := service.List(context.Background(), uuid.NewString(), Customer, ContactQuery{
		Page: httpapi.PageQuery{Limit: 2},
	})
	if err != nil {
		t.Fatalf("list first page: %v", err)
	}
	if len(first.Items) != 2 || first.Items[0].Name != "Alpha" ||
		first.Items[1].Name != "Beta" || first.Page.NextCursor == nil ||
		first.BaseCurrency != "USD" {
		t.Fatalf("first page = %#v", first)
	}
	second, err := service.List(context.Background(), uuid.NewString(), Customer, ContactQuery{
		Page: httpapi.PageQuery{Limit: 2, Cursor: *first.Page.NextCursor},
	})
	if err != nil {
		t.Fatalf("list second page: %v", err)
	}
	if len(second.Items) != 1 || second.Items[0].Name != "Zeta" || second.Page.NextCursor != nil {
		t.Fatalf("second page = %#v", second)
	}
}

func TestContactListRejectsCursorForDifferentFilters(t *testing.T) {
	store := &testStore{currency: "USD"}
	service, err := NewService(store)
	if err != nil {
		t.Fatalf("create contacts service: %v", err)
	}
	encoded, err := encodeCursor(contactCursor{
		Name: "alpha", ID: uuid.NewString(), Type: Customer, Search: "shop",
		Status: "active",
	})
	if err != nil {
		t.Fatalf("encode cursor: %v", err)
	}
	_, err = service.List(context.Background(), uuid.NewString(), Customer, ContactQuery{
		Page: httpapi.PageQuery{Limit: 50, Cursor: encoded}, Search: "supplier",
	})
	if !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("mismatched filter cursor error = %v", err)
	}
}

func TestContactUpdateRequiresActiveState(t *testing.T) {
	store := &testStore{}
	service, err := NewService(store)
	if err != nil {
		t.Fatalf("create contacts service: %v", err)
	}
	_, err = service.Update(
		context.Background(), uuid.NewString(), uuid.NewString(), Customer,
		uuid.NewString(), "customer-update-1", "", "",
		ContactUpdateInput{ContactInput: ContactInput{Name: "Shop"}},
	)
	if !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("update without active state error = %v", err)
	}
}

func TestContactCursorRoundTrip(t *testing.T) {
	expected := contactCursor{
		Name: "shop", ID: uuid.NewString(), Type: Customer, Search: "shop",
		Status: "all", Scope: uuid.NewString(),
	}
	encoded, err := encodeCursor(expected)
	if err != nil {
		t.Fatalf("encode cursor: %v", err)
	}
	decoded, err := decodeCursor(encoded, expected.Type, expected.Search, expected.Status, expected.Scope)
	if err != nil || decoded == nil || *decoded != expected {
		t.Fatalf("decoded cursor = %#v, error = %v", decoded, err)
	}
}
