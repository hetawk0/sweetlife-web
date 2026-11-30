package identity

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/auth"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/httpapi"
)

type fakeMemberStore struct {
	members               []CompanyMember
	adminCompanies        []AdminCompany
	member                CompanyMember
	listedStatus          string
	listedRole            string
	listedSearch          string
	listedCursor          *memberCursor
	listedLimit           int
	listedCompanySearch   string
	listedCompanyCursor   *memberCursor
	listedCompanyLimit    int
	update                MemberUpdate
	updateCalls           int
	create                MemberCreate
	createCalls           int
	password              string
	passwordRequireChange bool
	passwordCalls         int
	revokeCalls           int
}

func (store *fakeMemberStore) ListMembers(
	_ context.Context,
	_, status, role, search string,
	cursor *memberCursor,
	limit int,
) ([]CompanyMember, error) {
	store.listedStatus = status
	store.listedRole = role
	store.listedSearch = search
	store.listedCursor = cursor
	store.listedLimit = limit
	return store.members, nil
}

func (store *fakeMemberStore) ListAdminCompanies(
	_ context.Context,
	search string,
	cursor *memberCursor,
	limit int,
) ([]AdminCompany, error) {
	store.listedCompanySearch = search
	store.listedCompanyCursor = cursor
	store.listedCompanyLimit = limit
	return store.adminCompanies, nil
}

func (store *fakeMemberStore) GetMember(
	context.Context, string, string,
) (CompanyMember, error) {
	return store.member, nil
}

func (store *fakeMemberStore) CreateMember(
	_ context.Context, _, _ string, input MemberCreate,
) (CompanyMember, error) {
	store.createCalls++
	store.create = input
	return store.member, nil
}

func (store *fakeMemberStore) UpdateMember(
	_ context.Context,
	_, _, _ string,
	update MemberUpdate,
) (CompanyMember, error) {
	store.updateCalls++
	store.update = update
	return CompanyMember{}, nil
}

func (store *fakeMemberStore) SetMemberPassword(
	_ context.Context, _, _, _, password string, requireChange bool,
) error {
	store.passwordCalls++
	store.password = password
	store.passwordRequireChange = requireChange
	return nil
}

func (store *fakeMemberStore) ListPendingInvitations(
	context.Context, string, *memberCursor, int,
) ([]PendingInvitation, error) {
	return nil, nil
}

func (store *fakeMemberStore) RevokeCompanyInvitation(context.Context, string, string, string) error {
	store.revokeCalls++
	return nil
}

func TestMemberServiceUsesBoundedStableCursorPages(t *testing.T) {
	t.Parallel()

	store := &fakeMemberStore{
		members: []CompanyMember{
			{UserID: uuid.NewString(), JoinedAt: time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)},
			{UserID: uuid.NewString(), JoinedAt: time.Date(2026, 3, 9, 12, 0, 0, 0, time.UTC)},
		},
	}
	service, err := NewMemberService(store)
	if err != nil {
		t.Fatal(err)
	}

	page, err := service.ListMembers(context.Background(), uuid.NewString(), MemberQuery{
		Page: httpapi.PageQuery{Limit: 1}, Status: "active", Role: "manager", Search: "  Lee  ",
	})
	if err != nil {
		t.Fatalf("list members: %v", err)
	}
	if len(page.Items) != 1 || page.Page.NextCursor == nil || store.listedLimit != 2 {
		t.Fatalf("unexpected first page: page=%#v limit=%d", page, store.listedLimit)
	}
	if store.listedStatus != "active" || store.listedRole != "manager" || store.listedSearch != "Lee" {
		t.Fatalf("filters were not normalized: status=%q role=%q search=%q",
			store.listedStatus, store.listedRole, store.listedSearch)
	}

	_, err = service.ListMembers(context.Background(), uuid.NewString(), MemberQuery{
		Page:   httpapi.PageQuery{Limit: 1, Cursor: *page.Page.NextCursor},
		Status: "active", Role: "manager", Search: "Lee",
	})
	if err != nil {
		t.Fatalf("list next page: %v", err)
	}
	if store.listedCursor == nil || store.listedCursor.ID != store.members[0].UserID {
		t.Fatalf("next-page cursor was not decoded: %#v", store.listedCursor)
	}
}

func TestAdminCompanyDirectoryUsesBoundedSearchableCursorPages(t *testing.T) {
	t.Parallel()

	store := &fakeMemberStore{
		adminCompanies: []AdminCompany{
			{CompanyID: uuid.NewString(), Name: "Sweet Life Water", CreatedAt: time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)},
			{CompanyID: uuid.NewString(), Name: "Sweet Life Cargo", CreatedAt: time.Date(2026, 3, 9, 12, 0, 0, 0, time.UTC)},
		},
	}
	service, err := NewMemberService(store)
	if err != nil {
		t.Fatal(err)
	}

	page, err := service.ListAdminCompanies(context.Background(), AdminCompanyQuery{
		Page: httpapi.PageQuery{Limit: 1}, Search: "  Sweet Life  ",
	})
	if err != nil {
		t.Fatalf("list platform companies: %v", err)
	}
	if len(page.Items) != 1 || page.Page.NextCursor == nil || store.listedCompanyLimit != 2 {
		t.Fatalf("unexpected first company page: page=%#v limit=%d", page, store.listedCompanyLimit)
	}
	if store.listedCompanySearch != "Sweet Life" {
		t.Fatalf("company search was not normalized: %q", store.listedCompanySearch)
	}

	_, err = service.ListAdminCompanies(context.Background(), AdminCompanyQuery{
		Page: httpapi.PageQuery{Limit: 1, Cursor: *page.Page.NextCursor}, Search: "Sweet Life",
	})
	if err != nil {
		t.Fatalf("list next company page: %v", err)
	}
	if store.listedCompanyCursor == nil || store.listedCompanyCursor.ID != store.adminCompanies[0].CompanyID {
		t.Fatalf("next-page company cursor was not decoded: %#v", store.listedCompanyCursor)
	}
	_, err = service.ListAdminCompanies(context.Background(), AdminCompanyQuery{
		Page: httpapi.PageQuery{Limit: 1, Cursor: *page.Page.NextCursor}, Search: "Water",
	})
	if !errors.Is(err, ErrInvalidMemberRequest) {
		t.Fatalf("expected cursor bound to search filter, got %v", err)
	}
}

func TestMemberServiceRejectsInvalidFiltersAndCursorReuse(t *testing.T) {
	t.Parallel()

	store := &fakeMemberStore{members: []CompanyMember{
		{UserID: uuid.NewString(), JoinedAt: time.Now().UTC()},
		{UserID: uuid.NewString(), JoinedAt: time.Now().Add(-time.Hour).UTC()},
	}}
	service, err := NewMemberService(store)
	if err != nil {
		t.Fatal(err)
	}
	validPage, err := service.ListMembers(context.Background(), uuid.NewString(), MemberQuery{
		Page: httpapi.PageQuery{Limit: 1}, Status: "active",
	})
	if err != nil || validPage.Page.NextCursor == nil {
		t.Fatalf("prepare cursor fixture: page=%#v err=%v", validPage, err)
	}

	_, err = service.ListMembers(context.Background(), uuid.NewString(), MemberQuery{
		Page: httpapi.PageQuery{Limit: httpapi.MaxPageLimit + 1}, Status: "active",
	})
	if !errors.Is(err, ErrInvalidMemberRequest) {
		t.Fatalf("expected invalid page limit, got %v", err)
	}
	_, err = service.ListMembers(context.Background(), uuid.NewString(), MemberQuery{
		Page: httpapi.PageQuery{Limit: 1}, Status: "suspended",
	})
	if !errors.Is(err, ErrInvalidMemberRequest) {
		t.Fatalf("expected invalid status filter, got %v", err)
	}
	_, err = service.ListMembers(context.Background(), uuid.NewString(), MemberQuery{
		Page: httpapi.PageQuery{Limit: 1}, Search: "bad\x00input",
	})
	if !errors.Is(err, ErrInvalidMemberRequest) {
		t.Fatalf("expected invalid search value rejection, got %v", err)
	}
	_, err = service.ListMembers(context.Background(), uuid.NewString(), MemberQuery{
		Page: httpapi.PageQuery{Limit: 1, Cursor: *validPage.Page.NextCursor}, Status: "deactivated",
	})
	if !errors.Is(err, ErrInvalidMemberRequest) {
		t.Fatalf("expected filter-bound cursor rejection, got %v", err)
	}
	_, err = service.ListMembers(context.Background(), uuid.NewString(), MemberQuery{
		Page: httpapi.PageQuery{Limit: 1, Cursor: "not-a-cursor"}, Status: "active",
	})
	if !errors.Is(err, ErrInvalidMemberRequest) {
		t.Fatalf("expected malformed cursor rejection, got %v", err)
	}
}

func TestMemberServiceValidatesRoleUpdatesBeforeStore(t *testing.T) {
	t.Parallel()

	store := &fakeMemberStore{}
	service, err := NewMemberService(store)
	if err != nil {
		t.Fatal(err)
	}
	role := "super_admin"
	_, err = service.UpdateMember(
		context.Background(), uuid.NewString(), uuid.NewString(), uuid.NewString(),
		MemberUpdate{Role: &role},
	)
	if !errors.Is(err, ErrInvalidMemberRequest) {
		t.Fatalf("expected invalid company role rejection, got %v", err)
	}
	if store.updateCalls != 0 {
		t.Fatal("invalid role reached the member store")
	}

	role = "owner"
	if _, err := service.UpdateMember(
		context.Background(), uuid.NewString(), uuid.NewString(), uuid.NewString(),
		MemberUpdate{Role: &role},
	); err != nil {
		t.Fatalf("valid company owner role rejected: %v", err)
	}
	if store.updateCalls != 1 {
		t.Fatalf("valid update calls = %d, want 1", store.updateCalls)
	}
}

func TestMemberServiceHashesPasswordAndNormalizesCreatedMember(t *testing.T) {
	t.Parallel()

	store := &fakeMemberStore{member: CompanyMember{UserID: uuid.NewString()}}
	service, err := NewMemberService(store)
	if err != nil {
		t.Fatal(err)
	}
	member, err := service.CreateMember(
		context.Background(), uuid.NewString(), uuid.NewString(),
		MemberCreate{
			FullName: "  Jane Doe  ", Email: " JANE@EXAMPLE.TEST ", Role: "agent",
			Password: "a secure team member passphrase", PasswordChangeRequired: true,
		},
	)
	if err != nil {
		t.Fatalf("create member: %v", err)
	}
	if store.create.FullName != "Jane Doe" || store.create.Email != "jane@example.test" ||
		store.create.Role != "agent" || !store.create.PasswordChangeRequired ||
		store.create.Password == "a secure team member passphrase" || member.UserID == "" {
		t.Fatalf("normalized create input = %#v; response = %#v", store.create, member)
	}
	valid, err := auth.VerifyPassword("a secure team member passphrase", store.create.Password)
	if err != nil || !valid {
		t.Fatalf("stored password hash did not verify: valid=%t err=%v", valid, err)
	}
}

func TestMemberServiceDoesNotRequirePasswordChangeByDefault(t *testing.T) {
	t.Parallel()

	store := &fakeMemberStore{}
	service, err := NewMemberService(store)
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.CreateMember(
		context.Background(),
		uuid.NewString(),
		uuid.NewString(),
		MemberCreate{
			FullName: "Jane Doe", Email: "jane@example.test", Role: "agent",
			Password: "12345678",
		},
	)
	if err != nil {
		t.Fatalf("create member with default password-change behavior: %v", err)
	}
	if store.create.PasswordChangeRequired {
		t.Fatal("new member was required to change the supplied password")
	}
}

func TestMemberServiceRejectsInvalidCreateWithoutCallingStore(t *testing.T) {
	t.Parallel()

	store := &fakeMemberStore{}
	service, err := NewMemberService(store)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name    string
		input   MemberCreate
		wantErr error
	}{
		{
			name:    "invalid role",
			wantErr: ErrInvalidMemberRequest,
			input: MemberCreate{
				FullName: "Jane Doe", Email: "jane@example.test", Role: "super_admin",
				Password: "a secure team member passphrase",
			},
		},
		{
			name:    "short password",
			wantErr: auth.ErrPasswordTooShort,
			input: MemberCreate{
				FullName: "Jane Doe", Email: "jane@example.test", Role: "agent",
				Password: "short",
			},
		},
		{
			name:    "malformed email",
			wantErr: ErrInvalidMemberRequest,
			input: MemberCreate{
				FullName: "Jane Doe", Email: "invalid", Role: "agent",
				Password: "a secure team member passphrase",
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := service.CreateMember(
				context.Background(), uuid.NewString(), uuid.NewString(), test.input,
			)
			if !errors.Is(err, test.wantErr) {
				t.Fatalf("invalid create error = %v, want %v", err, test.wantErr)
			}
		})
	}
	if store.createCalls != 0 {
		t.Fatal("invalid member data reached the store")
	}
}

func TestMemberServiceHashesPasswordResetBeforeStore(t *testing.T) {
	t.Parallel()

	store := &fakeMemberStore{}
	service, err := NewMemberService(store)
	if err != nil {
		t.Fatal(err)
	}
	actorID, userID := uuid.NewString(), uuid.NewString()
	if err := service.SetMemberPassword(
		context.Background(), actorID, uuid.NewString(), userID,
		"another secure member passphrase", true,
	); err != nil {
		t.Fatalf("set member password: %v", err)
	}
	if store.password == "another secure member passphrase" || !store.passwordRequireChange {
		t.Fatalf("password reset was not safely prepared: %#v", store)
	}
	valid, err := auth.VerifyPassword("another secure member passphrase", store.password)
	if err != nil || !valid {
		t.Fatalf("stored reset hash did not verify: valid=%t err=%v", valid, err)
	}
	if err := service.SetMemberPassword(
		context.Background(), actorID, uuid.NewString(), actorID,
		"another secure member passphrase", true,
	); !errors.Is(err, ErrForbidden) {
		t.Fatalf("owner self-reset error = %v", err)
	}
}

func TestCompanyRoutesUseProblemDetailsForUnsupportedMethodsAndUnknownPaths(t *testing.T) {
	t.Parallel()

	sessions, err := NewSessionManager(&fakeSessionStore{})
	if err != nil {
		t.Fatal(err)
	}
	authService, err := NewAuthService(
		&fakeAuthenticatorStore{}, sessions, nil, make([]byte, 32),
	)
	if err != nil {
		t.Fatal(err)
	}
	authHandler, err := NewHTTPHandler(authService, sessions, "https://sweetlife.example")
	if err != nil {
		t.Fatal(err)
	}
	memberService, err := NewMemberService(&fakeMemberStore{})
	if err != nil {
		t.Fatal(err)
	}
	handler, err := NewCompanyHTTPHandler(authHandler, memberService)
	if err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		method string
		path   string
		status int
		allow  string
	}{
		{method: http.MethodPatch, path: "/api/v1/companies/" + uuid.NewString() + "/members", status: http.StatusMethodNotAllowed, allow: "GET, POST"},
		{method: http.MethodGet, path: "/api/v1/companies/unmatched", status: http.StatusNotFound},
	} {
		response := httptest.NewRecorder()
		handler.Routes().ServeHTTP(response, httptest.NewRequest(test.method, test.path, strings.NewReader("{}")))
		if response.Code != test.status || response.Header().Get("Content-Type") != "application/problem+json" {
			t.Fatalf("route %s %s: status=%d content-type=%q",
				test.method, test.path, response.Code, response.Header().Get("Content-Type"))
		}
		if test.allow != "" && response.Header().Get("Allow") != test.allow {
			t.Fatalf("route %s %s Allow=%q, want %q",
				test.method, test.path, response.Header().Get("Allow"), test.allow)
		}
		var problem map[string]any
		if err := json.Unmarshal(response.Body.Bytes(), &problem); err != nil {
			t.Fatalf("route %s %s returned invalid problem JSON: %v", test.method, test.path, err)
		}
	}
}

func TestCompanyAPIBlocksMembersWhoMustChangePassword(t *testing.T) {
	t.Parallel()

	accessToken, _, err := auth.NewOpaqueToken()
	if err != nil {
		t.Fatal(err)
	}
	sessions, err := NewSessionManager(&fakeSessionStore{
		session: Session{
			UserID: "user-1", PasswordChangeRequired: true,
			Memberships: []Membership{{CompanyID: uuid.NewString(), Role: "agent"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	authService, err := NewAuthService(
		&fakeAuthenticatorStore{}, sessions, nil, make([]byte, 32),
	)
	if err != nil {
		t.Fatal(err)
	}
	handler, err := NewHTTPHandler(authService, sessions, "https://sweetlife.example")
	if err != nil {
		t.Fatal(err)
	}

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/companies/"+uuid.NewString()+"/customers", nil)
	request.AddCookie(&http.Cookie{Name: accessCookieName, Value: accessToken})
	handler.Authenticate(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})).ServeHTTP(response, request)

	if response.Code != http.StatusForbidden ||
		!strings.Contains(response.Body.String(), "Change your password") {
		t.Fatalf("forced password change response = %d / %s", response.Code, response.Body.String())
	}
}
