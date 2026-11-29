package products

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
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/httpapi"
)

const (
	maxMoneyMinor int64 = 9_000_000_000_000_000
	maxPageLimit        = httpapi.MaxExtendedPageLimit
)

var (
	ErrInvalidRequest      = errors.New("invalid product request")
	ErrNotFound            = errors.New("product not found")
	ErrProductConflict     = errors.New("product SKU already exists")
	ErrIdempotencyConflict = errors.New("idempotency key was reused with a different request")
	skuPattern             = regexp.MustCompile(`^[A-Z0-9][A-Z0-9._-]{0,39}$`)
	idempotencyPattern     = regexp.MustCompile(`^[A-Za-z0-9._:-]{8,200}$`)
)

type Product struct {
	ID            string `json:"id"`
	SKU           string `json:"sku"`
	Name          string `json:"name"`
	PackageSize   string `json:"packageSize"`
	Unit          string `json:"unit"`
	PriceUSDMinor *int64 `json:"priceUsdMinor"`
	PriceLRDMinor *int64 `json:"priceLrdMinor"`
	UnitCostMinor *int64 `json:"unitCostMinor"`
	IsActive      bool   `json:"isActive"`
	Created       bool   `json:"-"`
}

type ProductInput struct {
	SKU           string `json:"sku"`
	Name          string `json:"name"`
	PackageSize   string `json:"packageSize"`
	Unit          string `json:"unit"`
	PriceUSDMinor *int64 `json:"priceUsdMinor"`
	PriceLRDMinor *int64 `json:"priceLrdMinor"`
	UnitCostMinor *int64 `json:"unitCostMinor"`
}

type ProductUpdateInput struct {
	ProductInput
	IsActive *bool `json:"isActive"`
}

type ProductWrite struct {
	SKU           string
	Name          string
	PackageSize   string
	Unit          string
	PriceUSDMinor *int64
	PriceLRDMinor *int64
	UnitCostMinor *int64
	IsActive      bool
}

type PageQuery struct {
	Page   httpapi.PageQuery
	Search string
	Status string
}

type Page struct {
	Items        []Product        `json:"items"`
	Page         httpapi.PageInfo `json:"page"`
	TotalCount   int              `json:"totalCount"`
	BaseCurrency string           `json:"baseCurrency"`
}

type cursor struct {
	SKU    string `json:"sku"`
	ID     string `json:"id"`
	Search string `json:"search"`
	Status string `json:"status"`
}

type Store interface {
	ListProducts(context.Context, string, *cursor, string, string, int) ([]Product, error)
	CountProducts(context.Context, string, string, string) (int, error)
	BaseCurrency(context.Context, string) (string, error)
	CreateProduct(context.Context, string, string, string, string, string, ProductWrite) (Product, error)
	UpdateProduct(context.Context, string, string, string, string, string, string, ProductWrite) (Product, error)
}

type Service struct {
	store Store
}

func NewService(store Store) (*Service, error) {
	if store == nil {
		return nil, errors.New("product store is required")
	}
	return &Service{store: store}, nil
}

func (service *Service) List(
	ctx context.Context,
	companyID string,
	query PageQuery,
) (Page, error) {
	if _, err := uuid.Parse(companyID); err != nil ||
		query.Page.Limit < 1 || query.Page.Limit > maxPageLimit {
		return Page{}, ErrInvalidRequest
	}
	search := strings.TrimSpace(query.Search)
	if !utf8.ValidString(search) || strings.ContainsRune(search, '\x00') ||
		utf8.RuneCountInString(search) > 100 {
		return Page{}, ErrInvalidRequest
	}
	status := strings.ToLower(strings.TrimSpace(query.Status))
	if status == "" {
		status = "active"
	}
	if status != "active" && status != "inactive" && status != "all" {
		return Page{}, ErrInvalidRequest
	}
	decoded, err := decodeCursor(query.Page.Cursor, search, status)
	if err != nil {
		return Page{}, ErrInvalidRequest
	}
	currency, err := service.store.BaseCurrency(ctx, companyID)
	if err != nil {
		return Page{}, err
	}
	total, err := service.store.CountProducts(ctx, companyID, search, status)
	if err != nil {
		return Page{}, err
	}
	products, err := service.store.ListProducts(
		ctx, companyID, decoded, search, status, query.Page.Limit+1,
	)
	if err != nil {
		return Page{}, err
	}
	items := products
	var next *string
	if len(products) > query.Page.Limit {
		items = products[:query.Page.Limit]
		encoded, err := encodeCursor(cursor{
			SKU: items[len(items)-1].SKU, ID: items[len(items)-1].ID,
			Search: search, Status: status,
		})
		if err != nil {
			return Page{}, err
		}
		next = &encoded
	}
	if items == nil {
		items = []Product{}
	}
	return Page{
		Items: items, Page: httpapi.PageInfo{Limit: query.Page.Limit, NextCursor: next},
		TotalCount: total, BaseCurrency: currency,
	}, nil
}

func (service *Service) Create(
	ctx context.Context,
	companyID, actorID, key, requestID string,
	input ProductInput,
) (Product, error) {
	write, hash, err := normalizeWrite(companyID, actorID, "", key, "create", input, true)
	if err != nil {
		return Product{}, err
	}
	return service.store.CreateProduct(ctx, companyID, actorID, key, requestID, hash, write)
}

func (service *Service) Update(
	ctx context.Context,
	companyID, actorID, productID, key, requestID string,
	input ProductUpdateInput,
) (Product, error) {
	if input.IsActive == nil {
		return Product{}, ErrInvalidRequest
	}
	write, hash, err := normalizeWrite(
		companyID, actorID, productID, key, "update", input.ProductInput, *input.IsActive,
	)
	if err != nil {
		return Product{}, err
	}
	return service.store.UpdateProduct(
		ctx, companyID, actorID, productID, key, requestID, hash, write,
	)
}

func normalizeWrite(
	companyID, actorID, productID, key, operation string,
	input ProductInput,
	isActive bool,
) (ProductWrite, string, error) {
	if _, err := uuid.Parse(companyID); err != nil {
		return ProductWrite{}, "", ErrInvalidRequest
	}
	if _, err := uuid.Parse(actorID); err != nil {
		return ProductWrite{}, "", ErrInvalidRequest
	}
	if productID != "" {
		id, err := uuid.Parse(productID)
		if err != nil {
			return ProductWrite{}, "", ErrInvalidRequest
		}
		productID = id.String()
	}
	if !idempotencyPattern.MatchString(key) {
		return ProductWrite{}, "", ErrInvalidRequest
	}
	input.SKU = strings.ToUpper(strings.TrimSpace(input.SKU))
	input.Name = strings.TrimSpace(input.Name)
	input.PackageSize = strings.TrimSpace(input.PackageSize)
	input.Unit = strings.TrimSpace(input.Unit)
	if !skuPattern.MatchString(input.SKU) ||
		!validText(input.Name, 160) ||
		!validText(input.PackageSize, 80) ||
		!validText(input.Unit, 40) ||
		!validMinor(input.PriceUSDMinor) ||
		!validMinor(input.PriceLRDMinor) ||
		!validMinor(input.UnitCostMinor) {
		return ProductWrite{}, "", ErrInvalidRequest
	}
	write := ProductWrite{
		SKU:           input.SKU,
		Name:          input.Name,
		PackageSize:   input.PackageSize,
		Unit:          input.Unit,
		PriceUSDMinor: input.PriceUSDMinor, PriceLRDMinor: input.PriceLRDMinor,
		UnitCostMinor: input.UnitCostMinor,
		IsActive:      isActive,
	}
	payload, err := json.Marshal(struct {
		Operation string       `json:"operation"`
		ProductID string       `json:"productId"`
		Product   ProductWrite `json:"product"`
	}{operation, productID, write})
	if err != nil {
		return ProductWrite{}, "", fmt.Errorf("encode product mutation: %w", err)
	}
	return write, fmt.Sprintf("%x", sha256.Sum256(payload)), nil
}

func validText(value string, maxRunes int) bool {
	return value != "" && utf8.ValidString(value) &&
		utf8.RuneCountInString(value) <= maxRunes &&
		!strings.ContainsAny(value, "\x00\r\n")
}

func validMinor(value *int64) bool {
	return value == nil || (*value >= 0 && *value <= maxMoneyMinor)
}

func encodeCursor(value cursor) (string, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return "", fmt.Errorf("encode product cursor: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(data), nil
}

func decodeCursor(encoded, search, status string) (*cursor, error) {
	if encoded == "" {
		return nil, nil
	}
	if len(encoded) > 2048 {
		return nil, ErrInvalidRequest
	}
	data, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	var value cursor
	if err := decoder.Decode(&value); err != nil {
		return nil, err
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return nil, ErrInvalidRequest
	}
	if value.SKU == "" || value.Search != search || value.Status != status {
		return nil, ErrInvalidRequest
	}
	if _, err := uuid.Parse(value.ID); err != nil {
		return nil, ErrInvalidRequest
	}
	return &value, nil
}
