package inventory

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/httpapi"
)

const maxQuantity int64 = 1_000_000_000

var (
	ErrInvalidRequest    = errors.New("invalid inventory request")
	ErrNotFound          = errors.New("inventory resource not found")
	ErrLocationConflict  = errors.New("inventory location already exists")
	ErrConflict          = errors.New("inventory operation conflicts with current state")
	ErrInsufficientStock = errors.New("stock adjustment would exceed available quantity")
	ErrIdempotency       = errors.New("idempotency key was reused with a different request")
	idempotencyPattern   = regexp.MustCompile(`^[A-Za-z0-9._:-]{8,200}$`)
)

type Location struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	IsActive bool   `json:"isActive"`
	Created  bool   `json:"-"`
}

type Balance struct {
	ProductID      string `json:"productId"`
	SKU            string `json:"sku"`
	ProductName    string `json:"productName"`
	Unit           string `json:"unit"`
	QuantityOnHand int64  `json:"quantityOnHand"`
}

type ProductionRun struct {
	ID                string     `json:"id"`
	ProductID         string     `json:"productId"`
	ProductSKU        string     `json:"productSku"`
	ProductName       string     `json:"productName"`
	LocationID        string     `json:"locationId"`
	LocationName      string     `json:"locationName"`
	ProductionDate    string     `json:"productionDate"`
	QuantityProduced  int64      `json:"quantityProduced"`
	QuantityWasted    int64      `json:"quantityWasted"`
	WasteReason       *string    `json:"wasteReason,omitempty"`
	BatchReference    *string    `json:"batchReference,omitempty"`
	ResponsiblePerson string     `json:"responsiblePerson"`
	Notes             *string    `json:"notes,omitempty"`
	Status            string     `json:"status"`
	CreatedBy         string     `json:"createdBy"`
	ApprovedBy        *string    `json:"approvedBy,omitempty"`
	ApprovedAt        *time.Time `json:"approvedAt,omitempty"`
	CreatedAt         time.Time  `json:"createdAt"`
	Created           bool       `json:"-"`
}

type StockAdjustment struct {
	ID             string     `json:"id"`
	ProductID      string     `json:"productId"`
	ProductSKU     string     `json:"productSku"`
	ProductName    string     `json:"productName"`
	LocationID     string     `json:"locationId"`
	LocationName   string     `json:"locationName"`
	AdjustmentDate string     `json:"adjustmentDate"`
	QuantityDelta  int64      `json:"quantityDelta"`
	Reason         string     `json:"reason"`
	Status         string     `json:"status"`
	CreatedBy      string     `json:"createdBy"`
	ApprovedBy     *string    `json:"approvedBy,omitempty"`
	ApprovedAt     *time.Time `json:"approvedAt,omitempty"`
	CreatedAt      time.Time  `json:"createdAt"`
	Created        bool       `json:"-"`
}

type LocationPage struct {
	Items      []Location       `json:"items"`
	Page       httpapi.PageInfo `json:"page"`
	TotalCount int              `json:"totalCount"`
}

type BalancePage struct {
	Items      []Balance        `json:"items"`
	Page       httpapi.PageInfo `json:"page"`
	TotalCount int              `json:"totalCount"`
	LocationID string           `json:"locationId"`
}

type ProductionPage struct {
	Items      []ProductionRun  `json:"items"`
	Page       httpapi.PageInfo `json:"page"`
	TotalCount int              `json:"totalCount"`
}

type StockAdjustmentPage struct {
	Items      []StockAdjustment `json:"items"`
	Page       httpapi.PageInfo  `json:"page"`
	TotalCount int               `json:"totalCount"`
}

type LocationInput struct {
	Name string `json:"name"`
}

type StockAdjustmentInput struct {
	ProductID      string `json:"productId"`
	LocationID     string `json:"locationId"`
	AdjustmentDate string `json:"adjustmentDate"`
	QuantityDelta  int64  `json:"quantityDelta"`
	Reason         string `json:"reason"`
}

type ProductionInput struct {
	ProductID         string `json:"productId"`
	LocationID        string `json:"locationId"`
	ProductionDate    string `json:"productionDate"`
	QuantityProduced  int64  `json:"quantityProduced"`
	QuantityWasted    int64  `json:"quantityWasted"`
	WasteReason       string `json:"wasteReason"`
	BatchReference    string `json:"batchReference"`
	ResponsiblePerson string `json:"responsiblePerson"`
	Notes             string `json:"notes"`
}

type LocationQuery struct {
	Page   httpapi.PageQuery
	Search string
	Status string
}

type BalanceQuery struct {
	Page       httpapi.PageQuery
	LocationID string
	Search     string
	Status     string
}

type ProductionQuery struct {
	Page       httpapi.PageQuery
	LocationID string
	Search     string
	Status     string
}

type StockAdjustmentQuery struct {
	Page       httpapi.PageQuery
	LocationID string
	ProductID  string
	Search     string
	Status     string
}

type locationCursor struct {
	Name   string `json:"name"`
	ID     string `json:"id"`
	Search string `json:"search"`
	Status string `json:"status"`
}

type balanceCursor struct {
	SKU        string `json:"sku"`
	ID         string `json:"id"`
	Search     string `json:"search"`
	Status     string `json:"status"`
	LocationID string `json:"locationId"`
}

type productionCursor struct {
	Date       string `json:"date"`
	ID         string `json:"id"`
	Search     string `json:"search"`
	Status     string `json:"status"`
	LocationID string `json:"locationId"`
}

type stockAdjustmentCursor struct {
	Date       string `json:"date"`
	ID         string `json:"id"`
	Search     string `json:"search"`
	Status     string `json:"status"`
	LocationID string `json:"locationId"`
	ProductID  string `json:"productId"`
}

type productionWrite struct {
	ProductID         string
	LocationID        string
	ProductionDate    time.Time
	QuantityProduced  int64
	QuantityWasted    int64
	WasteReason       *string
	BatchReference    *string
	ResponsiblePerson string
	Notes             *string
}

type stockAdjustmentWrite struct {
	ProductID      string
	LocationID     string
	AdjustmentDate time.Time
	QuantityDelta  int64
	Reason         string
}

type Store interface {
	ListLocations(context.Context, string, *locationCursor, string, string, int) ([]Location, error)
	CountLocations(context.Context, string, string, string) (int, error)
	CreateLocation(context.Context, string, string, string, string, string, string) (Location, error)
	ListBalances(context.Context, string, string, *balanceCursor, string, string, int) ([]Balance, error)
	CountBalances(context.Context, string, string, string, string) (int, error)
	ListProductionRuns(context.Context, string, *productionCursor, string, string, string, int) ([]ProductionRun, error)
	CountProductionRuns(context.Context, string, string, string, string) (int, error)
	CreateProductionRun(context.Context, string, string, string, string, string, productionWrite) (ProductionRun, error)
	ApproveProductionRun(context.Context, string, string, string, string, string, string) (ProductionRun, error)
	ListStockAdjustments(context.Context, string, *stockAdjustmentCursor, string, string, string, string, int) ([]StockAdjustment, error)
	CountStockAdjustments(context.Context, string, string, string, string, string) (int, error)
	GetStockAdjustment(context.Context, string, string) (StockAdjustment, error)
	CreateStockAdjustment(context.Context, string, string, string, string, string, stockAdjustmentWrite) (StockAdjustment, error)
	ApproveStockAdjustment(context.Context, string, string, string, string, string, string) (StockAdjustment, error)
}

type Service struct {
	store Store
}

func NewService(store Store) (*Service, error) {
	if store == nil {
		return nil, errors.New("inventory store is required")
	}
	return &Service{store: store}, nil
}

func (service *Service) ListLocations(ctx context.Context, companyID string, query LocationQuery) (LocationPage, error) {
	if !validCompanyPage(companyID, query.Page.Limit) {
		return LocationPage{}, ErrInvalidRequest
	}
	search, err := normalizeSearch(query.Search)
	if err != nil {
		return LocationPage{}, err
	}
	status, err := normalizeStatus(query.Status, "active", "active", "inactive")
	if err != nil {
		return LocationPage{}, err
	}
	cursor, err := decodeCursor[locationCursor](query.Page.Cursor)
	if err != nil || cursor != nil &&
		(cursor.Search != search || cursor.Status != status || cursor.Name == "" || !isUUID(cursor.ID)) {
		return LocationPage{}, ErrInvalidRequest
	}
	count, err := service.store.CountLocations(ctx, companyID, search, status)
	if err != nil {
		return LocationPage{}, err
	}
	items, err := service.store.ListLocations(ctx, companyID, cursor, search, status, query.Page.Limit+1)
	if err != nil {
		return LocationPage{}, err
	}
	next := (*string)(nil)
	if len(items) > query.Page.Limit {
		items = items[:query.Page.Limit]
		encoded, err := encodeCursor(locationCursor{
			Name: items[len(items)-1].Name, ID: items[len(items)-1].ID, Search: search, Status: status,
		})
		if err != nil {
			return LocationPage{}, err
		}
		next = &encoded
	}
	if items == nil {
		items = []Location{}
	}
	return LocationPage{Items: items, Page: httpapi.PageInfo{Limit: query.Page.Limit, NextCursor: next}, TotalCount: count}, nil
}

func (service *Service) CreateLocation(
	ctx context.Context,
	companyID, actorID, key, requestID string,
	input LocationInput,
) (Location, error) {
	company, err := uuid.Parse(companyID)
	if err != nil {
		return Location{}, ErrInvalidRequest
	}
	actor, err := uuid.Parse(actorID)
	if err != nil {
		return Location{}, ErrInvalidRequest
	}
	name := strings.TrimSpace(input.Name)
	if !validText(name, 120) || !idempotencyPattern.MatchString(key) {
		return Location{}, ErrInvalidRequest
	}
	payload, err := json.Marshal(struct {
		Operation string `json:"operation"`
		Name      string `json:"name"`
	}{"location.create", strings.ToLower(name)})
	if err != nil {
		return Location{}, fmt.Errorf("encode location mutation: %w", err)
	}
	return service.store.CreateLocation(ctx, company.String(), actor.String(), key, requestID, hash(payload), name)
}

func (service *Service) ListBalances(ctx context.Context, companyID string, query BalanceQuery) (BalancePage, error) {
	if !validCompanyPage(companyID, query.Page.Limit) {
		return BalancePage{}, ErrInvalidRequest
	}
	locationID, err := parseUUID(query.LocationID)
	if err != nil {
		return BalancePage{}, err
	}
	search, err := normalizeSearch(query.Search)
	if err != nil {
		return BalancePage{}, err
	}
	status, err := normalizeStatus(query.Status, "all", "active", "inactive")
	if err != nil {
		return BalancePage{}, err
	}
	cursor, err := decodeCursor[balanceCursor](query.Page.Cursor)
	if err != nil || cursor != nil &&
		(cursor.Search != search || cursor.Status != status || cursor.LocationID != locationID ||
			cursor.SKU == "" || !isUUID(cursor.ID)) {
		return BalancePage{}, ErrInvalidRequest
	}
	count, err := service.store.CountBalances(ctx, companyID, locationID, search, status)
	if err != nil {
		return BalancePage{}, err
	}
	items, err := service.store.ListBalances(ctx, companyID, locationID, cursor, search, status, query.Page.Limit+1)
	if err != nil {
		return BalancePage{}, err
	}
	next := (*string)(nil)
	if len(items) > query.Page.Limit {
		items = items[:query.Page.Limit]
		encoded, err := encodeCursor(balanceCursor{
			SKU: items[len(items)-1].SKU, ID: items[len(items)-1].ProductID,
			Search: search, Status: status, LocationID: locationID,
		})
		if err != nil {
			return BalancePage{}, err
		}
		next = &encoded
	}
	if items == nil {
		items = []Balance{}
	}
	return BalancePage{
		Items: items, Page: httpapi.PageInfo{Limit: query.Page.Limit, NextCursor: next},
		TotalCount: count, LocationID: locationID,
	}, nil
}

func (service *Service) ListProductionRuns(
	ctx context.Context,
	companyID string,
	query ProductionQuery,
) (ProductionPage, error) {
	if !validCompanyPage(companyID, query.Page.Limit) {
		return ProductionPage{}, ErrInvalidRequest
	}
	locationID := ""
	var err error
	if query.LocationID != "" {
		locationID, err = parseUUID(query.LocationID)
		if err != nil {
			return ProductionPage{}, err
		}
	}
	search, err := normalizeSearch(query.Search)
	if err != nil {
		return ProductionPage{}, err
	}
	status, err := normalizeStatus(query.Status, "all", "draft", "approved")
	if err != nil {
		return ProductionPage{}, err
	}
	cursor, err := decodeCursor[productionCursor](query.Page.Cursor)
	if err != nil || cursor != nil &&
		(cursor.Search != search || cursor.Status != status || cursor.LocationID != locationID ||
			cursor.Date == "" || !isUUID(cursor.ID)) {
		return ProductionPage{}, ErrInvalidRequest
	}
	if cursor != nil {
		date, err := time.Parse("2006-01-02", cursor.Date)
		if err != nil || date.Format("2006-01-02") != cursor.Date {
			return ProductionPage{}, ErrInvalidRequest
		}
	}
	count, err := service.store.CountProductionRuns(ctx, companyID, locationID, search, status)
	if err != nil {
		return ProductionPage{}, err
	}
	items, err := service.store.ListProductionRuns(ctx, companyID, cursor, locationID, search, status, query.Page.Limit+1)
	if err != nil {
		return ProductionPage{}, err
	}
	next := (*string)(nil)
	if len(items) > query.Page.Limit {
		items = items[:query.Page.Limit]
		encoded, err := encodeCursor(productionCursor{
			Date: items[len(items)-1].ProductionDate, ID: items[len(items)-1].ID,
			Search: search, Status: status, LocationID: locationID,
		})
		if err != nil {
			return ProductionPage{}, err
		}
		next = &encoded
	}
	if items == nil {
		items = []ProductionRun{}
	}
	return ProductionPage{Items: items, Page: httpapi.PageInfo{Limit: query.Page.Limit, NextCursor: next}, TotalCount: count}, nil
}

func (service *Service) CreateProductionRun(
	ctx context.Context,
	companyID, actorID, key, requestID string,
	input ProductionInput,
) (ProductionRun, error) {
	if _, err := uuid.Parse(companyID); err != nil {
		return ProductionRun{}, ErrInvalidRequest
	}
	if _, err := uuid.Parse(actorID); err != nil {
		return ProductionRun{}, ErrInvalidRequest
	}
	productID, err := parseUUID(input.ProductID)
	if err != nil {
		return ProductionRun{}, err
	}
	locationID, err := parseUUID(input.LocationID)
	if err != nil || !idempotencyPattern.MatchString(key) {
		return ProductionRun{}, ErrInvalidRequest
	}
	date, err := time.Parse("2006-01-02", input.ProductionDate)
	if err != nil || date.Format("2006-01-02") != input.ProductionDate {
		return ProductionRun{}, ErrInvalidRequest
	}
	input.ResponsiblePerson = strings.TrimSpace(input.ResponsiblePerson)
	input.WasteReason = strings.TrimSpace(input.WasteReason)
	input.BatchReference = strings.TrimSpace(input.BatchReference)
	input.Notes = strings.TrimSpace(input.Notes)
	if input.QuantityProduced < 1 || input.QuantityProduced > maxQuantity ||
		input.QuantityWasted < 0 || input.QuantityWasted > input.QuantityProduced ||
		!validText(input.ResponsiblePerson, 160) ||
		!validOptional(input.BatchReference, 120) ||
		!validNotes(input.Notes, 2000) ||
		input.QuantityWasted == 0 && input.WasteReason != "" ||
		input.QuantityWasted > 0 && !validText(input.WasteReason, 500) {
		return ProductionRun{}, ErrInvalidRequest
	}
	write := productionWrite{
		ProductID: productID, LocationID: locationID, ProductionDate: date,
		QuantityProduced: input.QuantityProduced, QuantityWasted: input.QuantityWasted,
		ResponsiblePerson: input.ResponsiblePerson,
	}
	if input.QuantityWasted > 0 {
		write.WasteReason = stringPointer(input.WasteReason)
	}
	if input.BatchReference != "" {
		write.BatchReference = stringPointer(input.BatchReference)
	}
	if input.Notes != "" {
		write.Notes = stringPointer(input.Notes)
	}
	payload, err := json.Marshal(struct {
		Operation string          `json:"operation"`
		Write     productionWrite `json:"write"`
	}{"production.create", write})
	if err != nil {
		return ProductionRun{}, fmt.Errorf("encode production mutation: %w", err)
	}
	return service.store.CreateProductionRun(
		ctx, companyID, actorID, key, requestID, hash(payload), write,
	)
}

func (service *Service) ApproveProductionRun(
	ctx context.Context,
	companyID, actorID, runID, key, requestID string,
) (ProductionRun, error) {
	if _, err := uuid.Parse(companyID); err != nil {
		return ProductionRun{}, ErrInvalidRequest
	}
	if _, err := uuid.Parse(actorID); err != nil {
		return ProductionRun{}, ErrInvalidRequest
	}
	id, err := parseUUID(runID)
	if err != nil || !idempotencyPattern.MatchString(key) {
		return ProductionRun{}, ErrInvalidRequest
	}
	payload, err := json.Marshal(struct {
		Operation string `json:"operation"`
		RunID     string `json:"runId"`
	}{"production.approve", id})
	if err != nil {
		return ProductionRun{}, fmt.Errorf("encode production approval: %w", err)
	}
	return service.store.ApproveProductionRun(ctx, companyID, actorID, id, key, requestID, hash(payload))
}

func (service *Service) ListStockAdjustments(
	ctx context.Context,
	companyID string,
	query StockAdjustmentQuery,
) (StockAdjustmentPage, error) {
	if !validCompanyPage(companyID, query.Page.Limit) {
		return StockAdjustmentPage{}, ErrInvalidRequest
	}
	locationID, err := optionalUUID(query.LocationID)
	if err != nil {
		return StockAdjustmentPage{}, err
	}
	productID, err := optionalUUID(query.ProductID)
	if err != nil {
		return StockAdjustmentPage{}, err
	}
	search, err := normalizeSearch(query.Search)
	if err != nil {
		return StockAdjustmentPage{}, err
	}
	status, err := normalizeStatus(query.Status, "all", "draft", "approved")
	if err != nil {
		return StockAdjustmentPage{}, err
	}
	cursor, err := decodeCursor[stockAdjustmentCursor](query.Page.Cursor)
	if err != nil || cursor != nil &&
		(cursor.Search != search || cursor.Status != status ||
			cursor.LocationID != locationID || cursor.ProductID != productID ||
			cursor.Date == "" || !isUUID(cursor.ID)) {
		return StockAdjustmentPage{}, ErrInvalidRequest
	}
	if cursor != nil {
		date, err := time.Parse("2006-01-02", cursor.Date)
		if err != nil || date.Format("2006-01-02") != cursor.Date {
			return StockAdjustmentPage{}, ErrInvalidRequest
		}
	}
	count, err := service.store.CountStockAdjustments(
		ctx, companyID, locationID, productID, search, status,
	)
	if err != nil {
		return StockAdjustmentPage{}, err
	}
	items, err := service.store.ListStockAdjustments(
		ctx, companyID, cursor, locationID, productID, search, status, query.Page.Limit+1,
	)
	if err != nil {
		return StockAdjustmentPage{}, err
	}
	next := (*string)(nil)
	if len(items) > query.Page.Limit {
		items = items[:query.Page.Limit]
		encoded, err := encodeCursor(stockAdjustmentCursor{
			Date: items[len(items)-1].AdjustmentDate, ID: items[len(items)-1].ID,
			Search: search, Status: status, LocationID: locationID, ProductID: productID,
		})
		if err != nil {
			return StockAdjustmentPage{}, err
		}
		next = &encoded
	}
	if items == nil {
		items = []StockAdjustment{}
	}
	return StockAdjustmentPage{
		Items: items, Page: httpapi.PageInfo{Limit: query.Page.Limit, NextCursor: next}, TotalCount: count,
	}, nil
}

func (service *Service) GetStockAdjustment(
	ctx context.Context,
	companyID, adjustmentID string,
) (StockAdjustment, error) {
	company, err := uuid.Parse(companyID)
	if err != nil {
		return StockAdjustment{}, ErrInvalidRequest
	}
	id, err := parseUUID(adjustmentID)
	if err != nil {
		return StockAdjustment{}, err
	}
	return service.store.GetStockAdjustment(ctx, company.String(), id)
}

func (service *Service) CreateStockAdjustment(
	ctx context.Context,
	companyID, actorID, key, requestID string,
	input StockAdjustmentInput,
) (StockAdjustment, error) {
	company, err := uuid.Parse(companyID)
	if err != nil {
		return StockAdjustment{}, ErrInvalidRequest
	}
	actor, err := uuid.Parse(actorID)
	if err != nil {
		return StockAdjustment{}, ErrInvalidRequest
	}
	productID, err := parseUUID(input.ProductID)
	if err != nil {
		return StockAdjustment{}, err
	}
	locationID, err := parseUUID(input.LocationID)
	if err != nil {
		return StockAdjustment{}, err
	}
	date, err := time.Parse("2006-01-02", input.AdjustmentDate)
	if err != nil || date.Format("2006-01-02") != input.AdjustmentDate {
		return StockAdjustment{}, ErrInvalidRequest
	}
	input.Reason = strings.TrimSpace(input.Reason)
	if !idempotencyPattern.MatchString(key) || input.QuantityDelta == 0 ||
		input.QuantityDelta < -maxQuantity || input.QuantityDelta > maxQuantity ||
		!validText(input.Reason, 500) {
		return StockAdjustment{}, ErrInvalidRequest
	}
	write := stockAdjustmentWrite{
		ProductID: productID, LocationID: locationID, AdjustmentDate: date,
		QuantityDelta: input.QuantityDelta, Reason: input.Reason,
	}
	payload, err := json.Marshal(struct {
		Operation string               `json:"operation"`
		Write     stockAdjustmentWrite `json:"write"`
	}{"stock-adjustment.create", write})
	if err != nil {
		return StockAdjustment{}, fmt.Errorf("encode stock adjustment: %w", err)
	}
	return service.store.CreateStockAdjustment(
		ctx, company.String(), actor.String(), key, requestID, hash(payload), write,
	)
}

func (service *Service) ApproveStockAdjustment(
	ctx context.Context,
	companyID, actorID, adjustmentID, key, requestID string,
) (StockAdjustment, error) {
	if _, err := uuid.Parse(companyID); err != nil {
		return StockAdjustment{}, ErrInvalidRequest
	}
	if _, err := uuid.Parse(actorID); err != nil {
		return StockAdjustment{}, ErrInvalidRequest
	}
	id, err := parseUUID(adjustmentID)
	if err != nil || !idempotencyPattern.MatchString(key) {
		return StockAdjustment{}, ErrInvalidRequest
	}
	payload, err := json.Marshal(struct {
		Operation    string `json:"operation"`
		AdjustmentID string `json:"adjustmentId"`
	}{"stock-adjustment.approve", id})
	if err != nil {
		return StockAdjustment{}, fmt.Errorf("encode stock adjustment approval: %w", err)
	}
	return service.store.ApproveStockAdjustment(
		ctx, companyID, actorID, id, key, requestID, hash(payload),
	)
}

func validCompanyPage(companyID string, limit int) bool {
	_, err := uuid.Parse(companyID)
	return err == nil && limit >= 1 && limit <= httpapi.MaxExtendedPageLimit
}

func optionalUUID(value string) (string, error) {
	if strings.TrimSpace(value) == "" {
		return "", nil
	}
	return parseUUID(value)
}

func normalizeSearch(value string) (string, error) {
	value = strings.TrimSpace(value)
	if !utf8.ValidString(value) || strings.ContainsRune(value, 0) || utf8.RuneCountInString(value) > 100 {
		return "", ErrInvalidRequest
	}
	return value, nil
}

func normalizeStatus(value string, defaultValue string, allowed ...string) (string, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		value = defaultValue
	}
	if value == "all" {
		return value, nil
	}
	for _, status := range allowed {
		if value == status {
			return value, nil
		}
	}
	return "", ErrInvalidRequest
}

func validText(value string, maxRunes int) bool {
	return value != "" && utf8.ValidString(value) &&
		utf8.RuneCountInString(value) <= maxRunes &&
		!strings.ContainsAny(value, "\x00\r\n")
}

func validOptional(value string, maxRunes int) bool {
	return value == "" || validText(value, maxRunes)
}

func validNotes(value string, maxRunes int) bool {
	return value == "" || utf8.ValidString(value) &&
		utf8.RuneCountInString(value) <= maxRunes &&
		!strings.ContainsRune(value, 0)
}

func parseUUID(value string) (string, error) {
	id, err := uuid.Parse(value)
	if err != nil {
		return "", ErrInvalidRequest
	}
	return id.String(), nil
}

func isUUID(value string) bool {
	_, err := uuid.Parse(value)
	return err == nil
}

func stringPointer(value string) *string {
	return &value
}

func hash(value []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(value))
}

func encodeCursor(value any) (string, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return "", fmt.Errorf("encode inventory cursor: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(data), nil
}

func decodeCursor[T any](value string) (*T, error) {
	if value == "" {
		return nil, nil
	}
	if len(value) > 2048 {
		return nil, ErrInvalidRequest
	}
	data, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return nil, err
	}
	var decoded T
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&decoded); err != nil {
		return nil, err
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return nil, ErrInvalidRequest
		}
		return nil, err
	}
	return &decoded, nil
}
