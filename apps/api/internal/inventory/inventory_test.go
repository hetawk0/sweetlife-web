package inventory

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/httpapi"
)

type testStore struct {
	createLocationCalls   int
	createRunCalls        int
	createAdjustmentCalls int
	locationWrite         string
	productionWrite       productionWrite
	adjustmentWrite       stockAdjustmentWrite
}

func (store *testStore) ListLocations(
	_ context.Context,
	_ string,
	cursor *locationCursor,
	_, _ string,
	_ int,
) ([]Location, error) {
	first := Location{ID: "10000000-0000-4000-8000-000000000001", Name: "A warehouse"}
	second := Location{ID: "10000000-0000-4000-8000-000000000002", Name: "B warehouse"}
	if cursor == nil {
		return []Location{first, second}, nil
	}
	if cursor.Name == first.Name {
		return []Location{second}, nil
	}
	return []Location{}, nil
}

func (*testStore) CountLocations(context.Context, string, string, string) (int, error) {
	return 2, nil
}

func (store *testStore) CreateLocation(
	_ context.Context,
	_, _, _, _, _, name string,
) (Location, error) {
	store.createLocationCalls++
	store.locationWrite = name
	return Location{Name: name, Created: true}, nil
}

func (*testStore) ListBalances(context.Context, string, string, *balanceCursor, string, string, int) ([]Balance, error) {
	return []Balance{}, nil
}

func (*testStore) CountBalances(context.Context, string, string, string, string) (int, error) {
	return 0, nil
}

func (*testStore) ListProductionRuns(
	context.Context, string, *productionCursor, string, string, string, int,
) ([]ProductionRun, error) {
	return []ProductionRun{}, nil
}

func (*testStore) CountProductionRuns(context.Context, string, string, string, string) (int, error) {
	return 0, nil
}

func (store *testStore) CreateProductionRun(
	_ context.Context,
	_, _, _, _, _ string,
	write productionWrite,
) (ProductionRun, error) {
	store.createRunCalls++
	store.productionWrite = write
	return ProductionRun{Status: "draft", ProductionDate: write.ProductionDate.Format("2006-01-02")}, nil
}

func (*testStore) ApproveProductionRun(
	context.Context, string, string, string, string, string, string,
) (ProductionRun, error) {
	return ProductionRun{Status: "approved"}, nil
}

func (*testStore) ListStockAdjustments(
	_ context.Context, _ string, cursor *stockAdjustmentCursor, _, _, _, _ string, _ int,
) ([]StockAdjustment, error) {
	first := StockAdjustment{ID: "10000000-0000-4000-8000-000000000001", AdjustmentDate: "2026-11-30"}
	second := StockAdjustment{ID: "10000000-0000-4000-8000-000000000002", AdjustmentDate: "2026-11-29"}
	if cursor == nil {
		return []StockAdjustment{first, second}, nil
	}
	return []StockAdjustment{second}, nil
}

func (*testStore) CountStockAdjustments(context.Context, string, string, string, string, string) (int, error) {
	return 2, nil
}

func (*testStore) GetStockAdjustment(context.Context, string, string) (StockAdjustment, error) {
	return StockAdjustment{Status: "draft"}, nil
}

func (store *testStore) CreateStockAdjustment(
	_ context.Context,
	_, _, _, _, _ string,
	write stockAdjustmentWrite,
) (StockAdjustment, error) {
	store.createAdjustmentCalls++
	store.adjustmentWrite = write
	return StockAdjustment{Status: "draft", AdjustmentDate: write.AdjustmentDate.Format("2006-01-02")}, nil
}

func (*testStore) ApproveStockAdjustment(
	context.Context, string, string, string, string, string, string,
) (StockAdjustment, error) {
	return StockAdjustment{Status: "approved"}, nil
}

func TestLocationCursorPaginationIsBoundToFilters(t *testing.T) {
	service, err := NewService(&testStore{})
	if err != nil {
		t.Fatalf("create inventory service: %v", err)
	}
	companyID := uuid.NewString()
	first, err := service.ListLocations(context.Background(), companyID, LocationQuery{
		Page: httpapi.PageQuery{Limit: 1}, Status: "active",
	})
	if err != nil || len(first.Items) != 1 || first.Items[0].Name != "A warehouse" ||
		first.TotalCount != 2 || first.Page.NextCursor == nil {
		t.Fatalf("first location page = %#v, error %v", first, err)
	}
	second, err := service.ListLocations(context.Background(), companyID, LocationQuery{
		Page: httpapi.PageQuery{Limit: 1, Cursor: *first.Page.NextCursor}, Status: "active",
	})
	if err != nil || len(second.Items) != 1 || second.Items[0].Name != "B warehouse" ||
		second.Page.NextCursor != nil {
		t.Fatalf("second location page = %#v, error %v", second, err)
	}
	if _, err := service.ListLocations(context.Background(), companyID, LocationQuery{
		Page: httpapi.PageQuery{Limit: 1, Cursor: *first.Page.NextCursor}, Search: "different", Status: "active",
	}); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("cursor filter mismatch error = %v", err)
	}
	largePage, err := service.ListLocations(context.Background(), companyID, LocationQuery{
		Page: httpapi.PageQuery{Limit: httpapi.MaxExtendedPageLimit}, Status: "active",
	})
	if err != nil || largePage.Page.Limit != httpapi.MaxExtendedPageLimit {
		t.Fatalf("extended location page = %#v, error %v", largePage, err)
	}
}

func TestProductionInputValidationAndNormalization(t *testing.T) {
	store := &testStore{}
	service, err := NewService(store)
	if err != nil {
		t.Fatalf("create inventory service: %v", err)
	}
	companyID, actorID := uuid.NewString(), uuid.NewString()
	productID, locationID := uuid.NewString(), uuid.NewString()
	invalid := []ProductionInput{
		{ProductID: productID, LocationID: locationID, ProductionDate: "2026-02-31",
			QuantityProduced: 10, ResponsiblePerson: "Shift lead"},
		{ProductID: productID, LocationID: locationID, ProductionDate: "2026-11-30",
			QuantityProduced: 10, QuantityWasted: 2, ResponsiblePerson: "Shift lead"},
		{ProductID: productID, LocationID: locationID, ProductionDate: "2026-11-30",
			QuantityProduced: 10, QuantityWasted: 11, WasteReason: "damage", ResponsiblePerson: "Shift lead"},
	}
	for _, input := range invalid {
		if _, err := service.CreateProductionRun(
			context.Background(), companyID, actorID, "production-invalid", "", input,
		); !errors.Is(err, ErrInvalidRequest) {
			t.Fatalf("invalid production input error = %v", err)
		}
	}
	if store.createRunCalls != 0 {
		t.Fatal("invalid production input reached storage")
	}

	run, err := service.CreateProductionRun(
		context.Background(), companyID, actorID, "production-valid", "",
		ProductionInput{
			ProductID: productID, LocationID: locationID, ProductionDate: "2026-11-30",
			QuantityProduced: 10, QuantityWasted: 2, WasteReason: "  Seal damage ",
			BatchReference: "  BATCH-01 ", ResponsiblePerson: " Shift lead ", Notes: " Day shift ",
		},
	)
	if err != nil || run.Status != "draft" || store.createRunCalls != 1 {
		t.Fatalf("create valid production draft = %#v, error %v", run, err)
	}
	write := store.productionWrite
	if write.ResponsiblePerson != "Shift lead" || write.WasteReason == nil ||
		*write.WasteReason != "Seal damage" || write.BatchReference == nil ||
		*write.BatchReference != "BATCH-01" || write.Notes == nil || *write.Notes != "Day shift" {
		t.Fatalf("normalized production write = %#v", write)
	}
}

func TestLocationNameIsTrimmedBeforeStorage(t *testing.T) {
	store := &testStore{}
	service, err := NewService(store)
	if err != nil {
		t.Fatalf("create inventory service: %v", err)
	}
	location, err := service.CreateLocation(
		context.Background(), uuid.NewString(), uuid.NewString(), "location-valid", "",
		LocationInput{Name: "  Main warehouse  "},
	)
	if err != nil || location.Name != "Main warehouse" || store.locationWrite != "Main warehouse" {
		t.Fatalf("create normalized location = %#v, stored name %q, error %v",
			location, store.locationWrite, err)
	}
}

func TestStockAdjustmentInputValidationAndNormalization(t *testing.T) {
	store := &testStore{}
	service, err := NewService(store)
	if err != nil {
		t.Fatalf("create inventory service: %v", err)
	}
	companyID, actorID := uuid.NewString(), uuid.NewString()
	productID, locationID := uuid.NewString(), uuid.NewString()
	invalid := []StockAdjustmentInput{
		{ProductID: productID, LocationID: locationID, AdjustmentDate: "2026-02-31",
			QuantityDelta: -1, Reason: "Count variance"},
		{ProductID: productID, LocationID: locationID, AdjustmentDate: "2026-11-30",
			QuantityDelta: 0, Reason: "Count variance"},
		{ProductID: productID, LocationID: locationID, AdjustmentDate: "2026-11-30",
			QuantityDelta: maxQuantity + 1, Reason: "Count variance"},
		{ProductID: productID, LocationID: locationID, AdjustmentDate: "2026-11-30",
			QuantityDelta: 1, Reason: "  "},
	}
	for _, input := range invalid {
		if _, err := service.CreateStockAdjustment(
			context.Background(), companyID, actorID, "adjustment-invalid", "", input,
		); !errors.Is(err, ErrInvalidRequest) {
			t.Fatalf("invalid stock adjustment input error = %v", err)
		}
	}
	if store.createAdjustmentCalls != 0 {
		t.Fatal("invalid stock adjustment reached storage")
	}

	adjustment, err := service.CreateStockAdjustment(
		context.Background(), companyID, actorID, "adjustment-valid", "",
		StockAdjustmentInput{
			ProductID: productID, LocationID: locationID, AdjustmentDate: "2026-11-30",
			QuantityDelta: -3, Reason: "  Physical count variance  ",
		},
	)
	if err != nil || adjustment.Status != "draft" || store.createAdjustmentCalls != 1 {
		t.Fatalf("create valid stock adjustment = %#v, error %v", adjustment, err)
	}
	if store.adjustmentWrite.Reason != "Physical count variance" ||
		store.adjustmentWrite.QuantityDelta != -3 ||
		store.adjustmentWrite.ProductID != productID ||
		store.adjustmentWrite.LocationID != locationID {
		t.Fatalf("normalized stock adjustment write = %#v", store.adjustmentWrite)
	}
}

func TestStockAdjustmentCursorPaginationIsBoundToFilters(t *testing.T) {
	service, err := NewService(&testStore{})
	if err != nil {
		t.Fatalf("create inventory service: %v", err)
	}
	companyID := uuid.NewString()
	first, err := service.ListStockAdjustments(context.Background(), companyID, StockAdjustmentQuery{
		Page: httpapi.PageQuery{Limit: 1}, Status: "draft",
	})
	if err != nil || len(first.Items) != 1 || first.TotalCount != 2 || first.Page.NextCursor == nil {
		t.Fatalf("first adjustment page = %#v, error %v", first, err)
	}
	second, err := service.ListStockAdjustments(context.Background(), companyID, StockAdjustmentQuery{
		Page: httpapi.PageQuery{Limit: 1, Cursor: *first.Page.NextCursor}, Status: "draft",
	})
	if err != nil || len(second.Items) != 1 ||
		second.Items[0].ID == first.Items[0].ID || second.Page.NextCursor != nil {
		t.Fatalf("second adjustment page = %#v, error %v", second, err)
	}
	if _, err := service.ListStockAdjustments(context.Background(), companyID, StockAdjustmentQuery{
		Page: httpapi.PageQuery{Limit: 1, Cursor: *first.Page.NextCursor}, Search: "different", Status: "draft",
	}); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("adjustment cursor filter mismatch error = %v", err)
	}
}
