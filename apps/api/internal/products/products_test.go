package products

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/authz"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/httpapi"
)

type testStore struct {
	currency   string
	items      []Product
	write      ProductWrite
	productID  string
	key        string
	hash       string
	created    Product
	updated    Product
	storeError error
}

func (store *testStore) BaseCurrency(context.Context, string) (string, error) {
	return store.currency, nil
}

func (store *testStore) CountProducts(
	_ context.Context,
	_ string,
	search, status string,
) (int, error) {
	count := 0
	for _, product := range store.items {
		if search != "" && !strings.Contains(
			strings.ToLower(product.SKU+" "+product.Name), strings.ToLower(search),
		) {
			continue
		}
		if status == "active" && !product.IsActive {
			continue
		}
		if status == "inactive" && product.IsActive {
			continue
		}
		count++
	}
	return count, nil
}

func (store *testStore) ListProducts(
	_ context.Context,
	_ string,
	pageCursor *cursor,
	search, status string,
	limit int,
) ([]Product, error) {
	items := make([]Product, 0, len(store.items))
	for _, product := range store.items {
		if search != "" && !strings.Contains(
			strings.ToLower(product.SKU+" "+product.Name), strings.ToLower(search),
		) {
			continue
		}
		if status == "active" && !product.IsActive {
			continue
		}
		if status == "inactive" && product.IsActive {
			continue
		}
		if pageCursor != nil && (product.SKU < pageCursor.SKU ||
			product.SKU == pageCursor.SKU && product.ID <= pageCursor.ID) {
			continue
		}
		items = append(items, product)
	}
	if len(items) > limit {
		items = items[:limit]
	}
	return items, nil
}

func (store *testStore) CreateProduct(
	_ context.Context,
	_, _, key, _, hash string,
	write ProductWrite,
) (Product, error) {
	store.key, store.hash, store.write = key, hash, write
	return store.created, store.storeError
}

func (store *testStore) UpdateProduct(
	_ context.Context,
	_, _, productID, key, _, hash string,
	write ProductWrite,
) (Product, error) {
	store.productID, store.key, store.hash, store.write = productID, key, hash, write
	return store.updated, store.storeError
}

func TestCreateNormalizesProductAndLeavesUnconfiguredPricesEmpty(t *testing.T) {
	store := &testStore{created: Product{ID: uuid.NewString(), IsActive: true}}
	service, err := NewService(store)
	if err != nil {
		t.Fatalf("create product service: %v", err)
	}
	companyID, actorID := uuid.NewString(), uuid.NewString()
	product, err := service.Create(
		context.Background(), companyID, actorID, "product-create-1", "",
		ProductInput{SKU: " water-500 ", Name: " Sweet Water ", PackageSize: " 500 ml ", Unit: " bottle "},
	)
	if err != nil {
		t.Fatalf("create product: %v", err)
	}
	if store.write.SKU != "WATER-500" || store.write.Name != "Sweet Water" ||
		store.write.PackageSize != "500 ml" || store.write.Unit != "bottle" ||
		store.write.PriceUSDMinor != nil || store.write.PriceLRDMinor != nil ||
		store.write.UnitCostMinor != nil || len(store.hash) != 64 || product.ID == "" {
		t.Fatalf("normalized product write = %#v; product=%#v", store.write, product)
	}
}

func TestProductMutationRejectsInvalidInputBeforeStorage(t *testing.T) {
	store := &testStore{}
	service, err := NewService(store)
	if err != nil {
		t.Fatalf("create product service: %v", err)
	}
	negative := int64(-1)
	tests := map[string]ProductInput{
		"missing SKU":     {Name: "Water", PackageSize: "500 ml", Unit: "bottle"},
		"missing name":    {SKU: "WATER-1", PackageSize: "500 ml", Unit: "bottle"},
		"invalid SKU":     {SKU: "WATER / 1", Name: "Water", PackageSize: "500 ml", Unit: "bottle"},
		"invalid package": {SKU: "WATER-1", Name: "Water", Unit: "bottle"},
		"negative price": {
			SKU: "WATER-1", Name: "Water", PackageSize: "500 ml", Unit: "bottle",
			PriceUSDMinor: &negative,
		},
	}
	for name, input := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := service.Create(
				context.Background(), uuid.NewString(), uuid.NewString(), "product-create-1", "", input,
			); !errors.Is(err, ErrInvalidRequest) {
				t.Fatalf("invalid create error = %v", err)
			}
		})
	}
	if store.key != "" {
		t.Fatal("invalid product request reached storage")
	}
}

func TestProductListPaginatesAndBindsCursorToFilters(t *testing.T) {
	products := []Product{
		{ID: uuid.NewString(), SKU: "A-001", Name: "Water A", IsActive: true},
		{ID: uuid.NewString(), SKU: "A-002", Name: "Water B", IsActive: true},
		{ID: uuid.NewString(), SKU: "Z-001", Name: "Inactive", IsActive: false},
	}
	service, err := NewService(&testStore{currency: "USD", items: products})
	if err != nil {
		t.Fatalf("create product service: %v", err)
	}
	companyID := uuid.NewString()
	first, err := service.List(context.Background(), companyID, PageQuery{
		Page: httpapi.PageQuery{Limit: 1}, Search: "water", Status: "active",
	})
	if err != nil {
		t.Fatalf("list first product page: %v", err)
	}
	if len(first.Items) != 1 || first.Items[0].SKU != "A-001" ||
		first.TotalCount != 2 || first.Page.NextCursor == nil || first.BaseCurrency != "USD" {
		t.Fatalf("first product page = %#v", first)
	}
	second, err := service.List(context.Background(), companyID, PageQuery{
		Page:   httpapi.PageQuery{Limit: 1, Cursor: *first.Page.NextCursor},
		Search: "water", Status: "active",
	})
	if err != nil {
		t.Fatalf("list second product page: %v", err)
	}
	if len(second.Items) != 1 || second.Items[0].SKU != "A-002" ||
		second.TotalCount != 2 || second.Page.NextCursor != nil {
		t.Fatalf("second product page = %#v", second)
	}
	if _, err := service.List(context.Background(), companyID, PageQuery{
		Page:   httpapi.PageQuery{Limit: 1, Cursor: *first.Page.NextCursor},
		Search: "different", Status: "active",
	}); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("cursor filter mismatch error = %v", err)
	}
}

func TestProductListAcceptsTwoHundredRows(t *testing.T) {
	t.Parallel()

	service, err := NewService(&testStore{currency: "USD"})
	if err != nil {
		t.Fatalf("create product service: %v", err)
	}
	result, err := service.List(context.Background(), uuid.NewString(), PageQuery{
		Page: httpapi.PageQuery{Limit: httpapi.MaxExtendedPageLimit},
	})
	if err != nil {
		t.Fatalf("list products with extended page size: %v", err)
	}
	if result.Page.Limit != httpapi.MaxExtendedPageLimit {
		t.Fatalf("page limit = %d, want %d", result.Page.Limit, httpapi.MaxExtendedPageLimit)
	}
}

func TestProductCreateHandlerRequiresIdempotencyKey(t *testing.T) {
	service, err := NewService(&testStore{})
	if err != nil {
		t.Fatalf("create product service: %v", err)
	}
	companyID := uuid.NewString()
	request := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/companies/"+companyID+"/products",
		strings.NewReader(`{"sku":"WATER-1","name":"Water","packageSize":"500 ml","unit":"bottle"}`),
	)
	request.SetPathValue("companyID", companyID)
	request.Header.Set("Content-Type", "application/json")
	request = request.WithContext(authz.WithPrincipal(
		request.Context(), authz.Principal{UserID: uuid.NewString()},
	))
	response := httptest.NewRecorder()
	(&HTTPHandler{service: service}).create(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("missing product idempotency key status = %d", response.Code)
	}
}
