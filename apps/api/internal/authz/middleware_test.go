package authz

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCompanyPermissionRequiresExplicitMembership(t *testing.T) {
	t.Parallel()

	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	handler := RequireCompanyPermission(PermissionReportsRead, next)
	request := httptest.NewRequest(http.MethodGet, "/api/v1/companies/acme/reports", nil)
	request.SetPathValue("companyID", "acme")

	principal := Principal{UserID: "admin", PlatformRole: PlatformSuperAdmin}
	request = request.WithContext(WithPrincipal(request.Context(), principal))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("platform admin without company membership got status %d, want %d", response.Code, http.StatusForbidden)
	}

	principal.CompanyRoles = map[string]CompanyRole{"acme": RoleOwner}
	request = request.WithContext(WithPrincipal(request.Context(), principal))
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatalf("company owner got status %d, want %d", response.Code, http.StatusNoContent)
	}
}

func TestPlatformSuperAdminCanManageUsersWithoutCompanyDataAccess(t *testing.T) {
	t.Parallel()

	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	principal := Principal{UserID: "admin", PlatformRole: PlatformSuperAdmin}
	request := httptest.NewRequest(http.MethodGet, "/api/v1/companies/acme/members", nil)
	request.SetPathValue("companyID", "acme")
	request = request.WithContext(WithPrincipal(request.Context(), principal))
	response := httptest.NewRecorder()
	RequireCompanyPermission(PermissionUsersManage, next).ServeHTTP(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatalf("platform admin member management status = %d, want %d", response.Code, http.StatusNoContent)
	}

	request = httptest.NewRequest(http.MethodGet, "/api/v1/companies/acme/reports", nil)
	request.SetPathValue("companyID", "acme")
	request = request.WithContext(WithPrincipal(request.Context(), principal))
	response = httptest.NewRecorder()
	RequireCompanyPermission(PermissionReportsRead, next).ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("platform admin company data access status = %d, want %d", response.Code, http.StatusForbidden)
	}
}

func TestPlatformPermissionDoesNotUseCompanyRole(t *testing.T) {
	t.Parallel()

	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	handler := RequirePlatformPermission(PermissionPlatformManage, next)
	request := httptest.NewRequest(http.MethodGet, "/api/v1/platform", nil)
	request = request.WithContext(WithPrincipal(request.Context(), Principal{
		UserID:       "owner",
		PlatformRole: PlatformUser,
		CompanyRoles: map[string]CompanyRole{"acme": RoleOwner},
	}))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusForbidden {
		t.Fatalf("company owner got platform status %d, want %d", response.Code, http.StatusForbidden)
	}
}
