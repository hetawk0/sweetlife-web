package contacts

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/httpapi"
)

const maxCreditLimitMinor int64 = 9_000_000_000_000_000

var (
	ErrInvalidRequest      = errors.New("invalid contact request")
	ErrNotFound            = errors.New("contact not found")
	ErrIdempotencyConflict = errors.New("idempotency key was reused with a different request")
)

type ContactType string

const (
	Customer ContactType = "customer"
	Supplier ContactType = "supplier"
)

type Contact struct {
	ID               string      `json:"id"`
	Type             ContactType `json:"type"`
	Name             string      `json:"name"`
	Phone            string      `json:"phone"`
	Email            string      `json:"email"`
	Address          string      `json:"address"`
	CreditLimitMinor int64       `json:"creditLimitMinor"`
	PaymentTermsDays int         `json:"paymentTermsDays"`
	Notes            string      `json:"notes"`
	IsActive         bool        `json:"isActive"`
	CreatedAt        string      `json:"createdAt"`
	Created          bool        `json:"-"`
}

type ContactInput struct {
	Name             string `json:"name"`
	Phone            string `json:"phone"`
	Email            string `json:"email"`
	Address          string `json:"address"`
	CreditLimitMinor int64  `json:"creditLimitMinor"`
	PaymentTermsDays int    `json:"paymentTermsDays"`
	Notes            string `json:"notes"`
}

type ContactUpdateInput struct {
	ContactInput
	IsActive *bool `json:"isActive"`
}

type ContactQuery struct {
	Page   httpapi.PageQuery
	Search string
	Status string
	Scope  string
}

type ContactPage struct {
	Items        []Contact        `json:"items"`
	Page         httpapi.PageInfo `json:"page"`
	TotalCount   int              `json:"totalCount"`
	BaseCurrency string           `json:"baseCurrency"`
}

type contactCursor struct {
	Name   string      `json:"name"`
	ID     string      `json:"id"`
	Type   ContactType `json:"type"`
	Search string      `json:"search"`
	Status string      `json:"status"`
	Scope  string      `json:"scope"`
}

type contactWrite struct {
	Type             ContactType `json:"type"`
	Name             string      `json:"name"`
	Phone            string      `json:"phone"`
	Email            string      `json:"email"`
	Address          string      `json:"address"`
	CreditLimitMinor int64       `json:"creditLimitMinor"`
	PaymentTermsDays int         `json:"paymentTermsDays"`
	Notes            string      `json:"notes"`
	IsActive         bool        `json:"isActive"`
}

type Store interface {
	BaseCurrency(context.Context, string) (string, error)
	CountContacts(context.Context, string, ContactType, string, string, string) (int, error)
	ListContacts(context.Context, string, ContactType, *contactCursor, string, string, string, int) ([]Contact, error)
	GetContact(context.Context, string, ContactType, string, string) (Contact, error)
	CreateContact(context.Context, string, string, string, string, string, string, contactWrite) (Contact, error)
	UpdateContact(context.Context, string, string, ContactType, string, string, string, string, string, contactWrite) (Contact, error)
}

type Service struct {
	store Store
}

func NewService(store Store) (*Service, error) {
	if store == nil {
		return nil, errors.New("contact store is required")
	}
	return &Service{store: store}, nil
}

func (service *Service) List(
	ctx context.Context,
	companyID string,
	kind ContactType,
	query ContactQuery,
) (ContactPage, error) {
	company, err := uuid.Parse(companyID)
	if err != nil || !validType(kind) || query.Page.Limit < 1 ||
		query.Page.Limit > httpapi.MaxExtendedPageLimit {
		return ContactPage{}, ErrInvalidRequest
	}
	scope := ""
	if query.Scope != "" {
		parsedScope, err := uuid.Parse(query.Scope)
		if err != nil || kind != Customer {
			return ContactPage{}, ErrInvalidRequest
		}
		scope = parsedScope.String()
	}
	search := strings.TrimSpace(query.Search)
	if !utf8.ValidString(search) || strings.ContainsRune(search, '\x00') ||
		utf8.RuneCountInString(search) > 100 {
		return ContactPage{}, ErrInvalidRequest
	}
	status := strings.ToLower(strings.TrimSpace(query.Status))
	if status == "" {
		status = "active"
	}
	if status != "active" && status != "inactive" && status != "all" {
		return ContactPage{}, ErrInvalidRequest
	}
	cursor, err := decodeCursor(query.Page.Cursor, kind, search, status, scope)
	if err != nil {
		return ContactPage{}, ErrInvalidRequest
	}
	currency, err := service.store.BaseCurrency(ctx, company.String())
	if err != nil {
		return ContactPage{}, err
	}
	count, err := service.store.CountContacts(ctx, company.String(), kind, search, status, scope)
	if err != nil {
		return ContactPage{}, err
	}
	items, err := service.store.ListContacts(
		ctx, company.String(), kind, cursor, search, status, scope, query.Page.Limit+1,
	)
	if err != nil {
		return ContactPage{}, err
	}
	var next *string
	if len(items) > query.Page.Limit {
		items = items[:query.Page.Limit]
		encoded, err := encodeCursor(contactCursor{
			Name: strings.ToLower(items[len(items)-1].Name), ID: items[len(items)-1].ID,
			Type: kind, Search: search, Status: status, Scope: scope,
		})
		if err != nil {
			return ContactPage{}, err
		}
		next = &encoded
	}
	if items == nil {
		items = []Contact{}
	}
	return ContactPage{
		Items: items, Page: httpapi.PageInfo{Limit: query.Page.Limit, NextCursor: next},
		TotalCount: count, BaseCurrency: currency,
	}, nil
}

func (service *Service) Get(
	ctx context.Context, companyID string, kind ContactType, contactID, scope string,
) (Contact, error) {
	company, err := uuid.Parse(companyID)
	if err != nil || !validType(kind) {
		return Contact{}, ErrInvalidRequest
	}
	id, err := uuid.Parse(contactID)
	if err != nil {
		return Contact{}, ErrInvalidRequest
	}
	if scope != "" {
		actor, err := uuid.Parse(scope)
		if err != nil || kind != Customer {
			return Contact{}, ErrInvalidRequest
		}
		scope = actor.String()
	}
	return service.store.GetContact(ctx, company.String(), kind, id.String(), scope)
}

func (service *Service) Create(
	ctx context.Context, companyID, actorID string, kind ContactType, scope string,
	key, requestID string, input ContactInput,
) (Contact, error) {
	company, err := uuid.Parse(companyID)
	if err != nil || !validType(kind) {
		return Contact{}, ErrInvalidRequest
	}
	actor, err := uuid.Parse(actorID)
	if err != nil || !validIdempotencyKey(key) {
		return Contact{}, ErrInvalidRequest
	}
	if scope != "" {
		owner, err := uuid.Parse(scope)
		if err != nil || kind != Customer || owner.String() != actor.String() {
			return Contact{}, ErrInvalidRequest
		}
		scope = owner.String()
	}
	write, err := normalizeWrite(kind, input, true)
	if err != nil {
		return Contact{}, err
	}
	write.Type = kind
	payload, err := json.Marshal(struct {
		Operation string       `json:"operation"`
		Write     contactWrite `json:"write"`
	}{"contact.create", write})
	if err != nil {
		return Contact{}, fmt.Errorf("encode contact create request: %w", err)
	}
	return service.store.CreateContact(
		ctx, company.String(), actor.String(), key, requestID, hash(payload), scope, write,
	)
}

func (service *Service) Update(
	ctx context.Context, companyID, actorID string, kind ContactType, contactID,
	key, requestID, scope string, input ContactUpdateInput,
) (Contact, error) {
	company, err := uuid.Parse(companyID)
	if err != nil || !validType(kind) {
		return Contact{}, ErrInvalidRequest
	}
	actor, err := uuid.Parse(actorID)
	if err != nil || !validIdempotencyKey(key) || input.IsActive == nil {
		return Contact{}, ErrInvalidRequest
	}
	id, err := uuid.Parse(contactID)
	if err != nil {
		return Contact{}, ErrInvalidRequest
	}
	if scope != "" {
		owner, err := uuid.Parse(scope)
		if err != nil || kind != Customer || owner.String() != actor.String() {
			return Contact{}, ErrInvalidRequest
		}
		scope = owner.String()
	}
	write, err := normalizeWrite(kind, input.ContactInput, *input.IsActive)
	if err != nil {
		return Contact{}, err
	}
	write.Type = kind
	payload, err := json.Marshal(struct {
		Operation string       `json:"operation"`
		ContactID string       `json:"contactId"`
		Write     contactWrite `json:"write"`
	}{"contact.update", id.String(), write})
	if err != nil {
		return Contact{}, fmt.Errorf("encode contact update request: %w", err)
	}
	return service.store.UpdateContact(
		ctx, company.String(), actor.String(), kind, id.String(), key, requestID,
		hash(payload), scope, write,
	)
}

func normalizeWrite(kind ContactType, input ContactInput, active bool) (contactWrite, error) {
	input.Name = strings.TrimSpace(input.Name)
	input.Phone = strings.TrimSpace(input.Phone)
	input.Email = strings.TrimSpace(input.Email)
	input.Address = strings.TrimSpace(input.Address)
	input.Notes = strings.TrimSpace(input.Notes)
	if !validText(input.Name, 160) || !validOptionalText(input.Phone, 40) ||
		!validOptionalText(input.Email, 254) || !validOptionalText(input.Address, 500) ||
		!validOptionalText(input.Notes, 2000) || input.CreditLimitMinor < 0 ||
		input.CreditLimitMinor > maxCreditLimitMinor || input.PaymentTermsDays < 0 ||
		input.PaymentTermsDays > 3650 {
		return contactWrite{}, ErrInvalidRequest
	}
	if kind == Supplier && input.CreditLimitMinor != 0 {
		return contactWrite{}, ErrInvalidRequest
	}
	if input.Email != "" {
		parsed, err := mail.ParseAddress(input.Email)
		if err != nil || parsed.Address != input.Email {
			return contactWrite{}, ErrInvalidRequest
		}
	}
	return contactWrite{
		Name: input.Name, Phone: input.Phone, Email: input.Email, Address: input.Address,
		CreditLimitMinor: input.CreditLimitMinor, PaymentTermsDays: input.PaymentTermsDays,
		Notes: input.Notes, IsActive: active,
	}, nil
}

func decodeCursor(encoded string, kind ContactType, search, status, scope string) (*contactCursor, error) {
	if encoded == "" {
		return nil, nil
	}
	data, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil || len(data) > 2048 {
		return nil, ErrInvalidRequest
	}
	var cursor contactCursor
	if err := json.Unmarshal(data, &cursor); err != nil ||
		cursor.Name == "" || cursor.ID == "" || !validType(cursor.Type) ||
		cursor.Type != kind || cursor.Search != search || cursor.Status != status ||
		cursor.Scope != scope {
		return nil, ErrInvalidRequest
	}
	if _, err := uuid.Parse(cursor.ID); err != nil {
		return nil, ErrInvalidRequest
	}
	return &cursor, nil
}

func encodeCursor(cursor contactCursor) (string, error) {
	data, err := json.Marshal(cursor)
	if err != nil {
		return "", fmt.Errorf("encode contact cursor: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(data), nil
}

func hash(payload []byte) string {
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:])
}

func validType(kind ContactType) bool {
	return kind == Customer || kind == Supplier
}

func validIdempotencyKey(key string) bool {
	if len(key) < 8 || len(key) > 200 {
		return false
	}
	for _, char := range key {
		if !(char >= 'A' && char <= 'Z' || char >= 'a' && char <= 'z' ||
			char >= '0' && char <= '9' || strings.ContainsRune("._:-", char)) {
			return false
		}
	}
	return true
}

func validText(value string, max int) bool {
	return utf8.ValidString(value) && strings.TrimSpace(value) != "" &&
		!strings.ContainsRune(value, '\x00') && utf8.RuneCountInString(value) <= max
}

func validOptionalText(value string, max int) bool {
	return value == "" || validText(value, max)
}
