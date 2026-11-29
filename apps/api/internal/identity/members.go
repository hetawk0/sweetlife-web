package identity

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/auth"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/authz"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/httpapi"
)

type MemberStore interface {
	ListMembers(context.Context, string, string, string, string, *memberCursor, int) ([]CompanyMember, error)
	ListAdminCompanies(context.Context, string, *memberCursor, int) ([]AdminCompany, error)
	GetMember(context.Context, string, string) (CompanyMember, error)
	CreateMember(context.Context, string, string, MemberCreate) (CompanyMember, error)
	UpdateMember(context.Context, string, string, string, MemberUpdate) (CompanyMember, error)
	SetMemberPassword(context.Context, string, string, string, string, bool) error
	ListPendingInvitations(context.Context, string, *memberCursor, int) ([]PendingInvitation, error)
	RevokeCompanyInvitation(context.Context, string, string, string) error
}

type MemberService struct {
	store MemberStore
}

type CompanyMember struct {
	UserID                 string    `json:"userId"`
	FullName               string    `json:"fullName"`
	Email                  string    `json:"email"`
	Role                   string    `json:"role"`
	Status                 string    `json:"status"`
	JoinedAt               time.Time `json:"joinedAt"`
	UpdatedAt              time.Time `json:"updatedAt"`
	PasswordChangeRequired bool      `json:"passwordChangeRequired"`
}

type PendingInvitation struct {
	ID                  string    `json:"id"`
	Email               string    `json:"email"`
	Role                string    `json:"role"`
	InviterName         string    `json:"inviterName"`
	EmailDeliveryStatus string    `json:"emailDeliveryStatus"`
	CreatedAt           time.Time `json:"createdAt"`
	ExpiresAt           time.Time `json:"expiresAt"`
}

type AdminCompany struct {
	CompanyID    string    `json:"companyId"`
	Name         string    `json:"name"`
	BaseCurrency string    `json:"baseCurrency"`
	CreatedAt    time.Time `json:"-"`
}

type MemberQuery struct {
	Page   httpapi.PageQuery
	Status string
	Role   string
	Search string
}

type AdminCompanyQuery struct {
	Page   httpapi.PageQuery
	Search string
}

type MemberUpdate struct {
	FullName *string `json:"fullName,omitempty"`
	Role     *string `json:"role,omitempty"`
	Status   *string `json:"status,omitempty"`
}

type MemberCreate struct {
	FullName               string `json:"fullName"`
	Email                  string `json:"email"`
	Role                   string `json:"role"`
	Password               string `json:"password"`
	PasswordChangeRequired bool   `json:"passwordChangeRequired"`
}

type memberCursor struct {
	Kind      string
	CreatedAt time.Time
	ID        string
	Status    string
	Role      string
	Search    string
}

func NewMemberService(store MemberStore) (*MemberService, error) {
	if store == nil {
		return nil, errors.New("member store is required")
	}
	return &MemberService{store: store}, nil
}

func (service *MemberService) ListMembers(
	ctx context.Context,
	companyID string,
	query MemberQuery,
) (httpapi.PageResponse[CompanyMember], error) {
	if _, err := uuid.Parse(companyID); err != nil {
		return httpapi.PageResponse[CompanyMember]{}, ErrInvalidMemberRequest
	}
	if query.Page.Limit < 1 || query.Page.Limit > httpapi.MaxPageLimit {
		return httpapi.PageResponse[CompanyMember]{}, ErrInvalidMemberRequest
	}

	filter, err := normalizeMemberQuery(query)
	if err != nil {
		return httpapi.PageResponse[CompanyMember]{}, err
	}
	cursor, err := decodeMemberCursor(query.Page.Cursor, "members", filter.Status, filter.Role, filter.Search)
	if err != nil {
		return httpapi.PageResponse[CompanyMember]{}, err
	}
	items, err := service.store.ListMembers(
		ctx, companyID, filter.Status, filter.Role, filter.Search, cursor, query.Page.Limit+1,
	)
	if err != nil {
		return httpapi.PageResponse[CompanyMember]{}, err
	}
	return httpapi.NewPage(items, query.Page.Limit, func(member CompanyMember) string {
		return encodeMemberCursor(memberCursor{
			Kind: "members", CreatedAt: member.JoinedAt, ID: member.UserID,
			Status: filter.Status, Role: filter.Role, Search: filter.Search,
		})
	})
}

func (service *MemberService) ListAdminCompanies(
	ctx context.Context,
	query AdminCompanyQuery,
) (httpapi.PageResponse[AdminCompany], error) {
	if query.Page.Limit < 1 || query.Page.Limit > httpapi.MaxPageLimit {
		return httpapi.PageResponse[AdminCompany]{}, ErrInvalidMemberRequest
	}
	search := strings.TrimSpace(query.Search)
	if !utf8.ValidString(search) || strings.ContainsRune(search, '\x00') ||
		utf8.RuneCountInString(search) > 100 {
		return httpapi.PageResponse[AdminCompany]{}, ErrInvalidMemberRequest
	}
	cursor, err := decodeMemberCursor(query.Page.Cursor, "admin_companies", "all", "", search)
	if err != nil {
		return httpapi.PageResponse[AdminCompany]{}, err
	}
	items, err := service.store.ListAdminCompanies(ctx, search, cursor, query.Page.Limit+1)
	if err != nil {
		return httpapi.PageResponse[AdminCompany]{}, err
	}
	return httpapi.NewPage(items, query.Page.Limit, func(company AdminCompany) string {
		return encodeMemberCursor(memberCursor{
			Kind: "admin_companies", CreatedAt: company.CreatedAt, ID: company.CompanyID,
			Status: "all", Search: search,
		})
	})
}

func (service *MemberService) GetMember(
	ctx context.Context,
	companyID, userID string,
) (CompanyMember, error) {
	if _, err := uuid.Parse(companyID); err != nil {
		return CompanyMember{}, ErrInvalidMemberRequest
	}
	if _, err := uuid.Parse(userID); err != nil {
		return CompanyMember{}, ErrInvalidMemberRequest
	}
	return service.store.GetMember(ctx, companyID, userID)
}

func (service *MemberService) CreateMember(
	ctx context.Context,
	actorID, companyID string,
	input MemberCreate,
) (CompanyMember, error) {
	if _, err := uuid.Parse(actorID); err != nil {
		return CompanyMember{}, ErrInvalidMemberRequest
	}
	if _, err := uuid.Parse(companyID); err != nil {
		return CompanyMember{}, ErrInvalidMemberRequest
	}
	input.FullName = strings.TrimSpace(input.FullName)
	input.Email = strings.ToLower(strings.TrimSpace(input.Email))
	if !utf8.ValidString(input.FullName) || utf8.RuneCountInString(input.FullName) < 1 ||
		utf8.RuneCountInString(input.FullName) > 160 || !validEmail(input.Email) ||
		!validCompanyRole(input.Role) {
		return CompanyMember{}, ErrInvalidMemberRequest
	}
	if err := auth.ValidatePassword(input.Password); err != nil {
		return CompanyMember{}, err
	}
	passwordHash, err := auth.HashPassword(input.Password)
	if err != nil {
		return CompanyMember{}, fmt.Errorf("hash company member password: %w", err)
	}
	input.Password = passwordHash
	return service.store.CreateMember(ctx, actorID, companyID, input)
}

func (service *MemberService) UpdateMember(
	ctx context.Context,
	actorID, companyID, userID string,
	update MemberUpdate,
) (CompanyMember, error) {
	if _, err := uuid.Parse(actorID); err != nil {
		return CompanyMember{}, ErrInvalidMemberRequest
	}
	if _, err := uuid.Parse(companyID); err != nil {
		return CompanyMember{}, ErrInvalidMemberRequest
	}
	if _, err := uuid.Parse(userID); err != nil {
		return CompanyMember{}, ErrInvalidMemberRequest
	}
	if update.FullName == nil && update.Role == nil && update.Status == nil {
		return CompanyMember{}, ErrInvalidMemberRequest
	}
	if update.FullName != nil {
		name := strings.TrimSpace(*update.FullName)
		if !utf8.ValidString(name) || utf8.RuneCountInString(name) < 1 ||
			utf8.RuneCountInString(name) > 160 {
			return CompanyMember{}, ErrInvalidMemberRequest
		}
		update.FullName = &name
	}
	if update.Role != nil && !validCompanyRole(*update.Role) {
		return CompanyMember{}, ErrInvalidMemberRequest
	}
	if update.Status != nil && *update.Status != "active" && *update.Status != "deactivated" {
		return CompanyMember{}, ErrInvalidMemberRequest
	}
	return service.store.UpdateMember(ctx, actorID, companyID, userID, update)
}

func (service *MemberService) SetMemberPassword(
	ctx context.Context,
	actorID, companyID, userID, password string,
	requireChange bool,
) error {
	if _, err := uuid.Parse(actorID); err != nil {
		return ErrInvalidMemberRequest
	}
	if _, err := uuid.Parse(companyID); err != nil {
		return ErrInvalidMemberRequest
	}
	if _, err := uuid.Parse(userID); err != nil {
		return ErrInvalidMemberRequest
	}
	if actorID == userID {
		return ErrForbidden
	}
	if err := auth.ValidatePassword(password); err != nil {
		return err
	}
	passwordHash, err := auth.HashPassword(password)
	if err != nil {
		return fmt.Errorf("hash company member password reset: %w", err)
	}
	return service.store.SetMemberPassword(
		ctx, actorID, companyID, userID, passwordHash, requireChange,
	)
}

func (service *MemberService) ListInvitations(
	ctx context.Context,
	companyID string,
	page httpapi.PageQuery,
) (httpapi.PageResponse[PendingInvitation], error) {
	if _, err := uuid.Parse(companyID); err != nil {
		return httpapi.PageResponse[PendingInvitation]{}, ErrInvalidMemberRequest
	}
	if page.Limit < 1 || page.Limit > httpapi.MaxPageLimit {
		return httpapi.PageResponse[PendingInvitation]{}, ErrInvalidMemberRequest
	}
	cursor, err := decodeMemberCursor(page.Cursor, "invitations", "", "", "")
	if err != nil {
		return httpapi.PageResponse[PendingInvitation]{}, err
	}
	items, err := service.store.ListPendingInvitations(ctx, companyID, cursor, page.Limit+1)
	if err != nil {
		return httpapi.PageResponse[PendingInvitation]{}, err
	}
	return httpapi.NewPage(items, page.Limit, func(invitation PendingInvitation) string {
		return encodeMemberCursor(memberCursor{
			Kind: "invitations", CreatedAt: invitation.CreatedAt, ID: invitation.ID,
		})
	})
}

func (service *MemberService) RevokeInvitation(
	ctx context.Context,
	actorID, companyID, invitationID string,
) error {
	if _, err := uuid.Parse(actorID); err != nil {
		return ErrInvalidMemberRequest
	}
	if _, err := uuid.Parse(companyID); err != nil {
		return ErrInvalidMemberRequest
	}
	if _, err := uuid.Parse(invitationID); err != nil {
		return ErrInvalidMemberRequest
	}
	return service.store.RevokeCompanyInvitation(ctx, actorID, companyID, invitationID)
}

func normalizeMemberQuery(query MemberQuery) (memberCursor, error) {
	status := strings.TrimSpace(query.Status)
	if status == "" {
		status = "all"
	}
	if status != "all" && status != "active" && status != "deactivated" {
		return memberCursor{}, ErrInvalidMemberRequest
	}
	role := strings.TrimSpace(query.Role)
	if role != "" && !validCompanyRole(role) {
		return memberCursor{}, ErrInvalidMemberRequest
	}
	search := strings.TrimSpace(query.Search)
	if !utf8.ValidString(search) || strings.ContainsRune(search, '\x00') ||
		utf8.RuneCountInString(search) > 100 {
		return memberCursor{}, ErrInvalidMemberRequest
	}
	return memberCursor{Status: status, Role: role, Search: search}, nil
}

func validCompanyRole(role string) bool {
	switch authz.CompanyRole(role) {
	case authz.RoleOwner, authz.RoleManager, authz.RoleAccountant,
		authz.RoleWarehouse, authz.RoleAgent, authz.RoleViewer:
		return true
	default:
		return false
	}
}

func decodeMemberCursor(
	value, kind, status, role, search string,
) (*memberCursor, error) {
	if value == "" {
		return nil, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return nil, ErrInvalidMemberRequest
	}
	values, err := url.ParseQuery(string(raw))
	if err != nil || len(values) != 6 {
		return nil, ErrInvalidMemberRequest
	}
	for key := range values {
		switch key {
		case "kind", "createdAt", "id", "status", "role", "search":
		default:
			return nil, ErrInvalidMemberRequest
		}
	}
	kindValue, kindOK := oneCursorValue(values, "kind")
	createdAtValue, createdAtOK := oneCursorValue(values, "createdAt")
	id, idOK := oneCursorValue(values, "id")
	cursorStatus, statusOK := oneCursorValue(values, "status")
	cursorRole, roleOK := oneCursorValue(values, "role")
	cursorSearch, searchOK := oneCursorValue(values, "search")
	createdAt, timeErr := time.Parse(time.RFC3339Nano, createdAtValue)
	if !kindOK || !createdAtOK || !idOK || !statusOK || !roleOK || !searchOK ||
		timeErr != nil || createdAt.IsZero() {
		return nil, ErrInvalidMemberRequest
	}
	if kindValue != kind {
		return nil, ErrInvalidMemberRequest
	}
	if _, err := uuid.Parse(id); err != nil {
		return nil, ErrInvalidMemberRequest
	}
	if cursorStatus != status || cursorRole != role || cursorSearch != search {
		return nil, ErrInvalidMemberRequest
	}
	return &memberCursor{
		Kind: kindValue, CreatedAt: createdAt, ID: id,
		Status: cursorStatus, Role: cursorRole, Search: cursorSearch,
	}, nil
}

func encodeMemberCursor(cursor memberCursor) string {
	values := url.Values{}
	values.Set("kind", cursor.Kind)
	values.Set("createdAt", cursor.CreatedAt.UTC().Format(time.RFC3339Nano))
	values.Set("id", cursor.ID)
	values.Set("status", cursor.Status)
	values.Set("role", cursor.Role)
	values.Set("search", cursor.Search)
	return base64.RawURLEncoding.EncodeToString([]byte(values.Encode()))
}

func oneCursorValue(values url.Values, key string) (string, bool) {
	matches, ok := values[key]
	if !ok || len(matches) != 1 {
		return "", false
	}
	return matches[0], true
}
