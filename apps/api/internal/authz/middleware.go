package authz

import (
	"context"
	"net/http"

	"github.com/hetawk0/sweetlife-web/apps/api/internal/httpapi"
)

type Principal struct {
	UserID       string
	PlatformRole PlatformRole
	CompanyRoles map[string]CompanyRole
}

type principalContextKey struct{}

func WithPrincipal(ctx context.Context, principal Principal) context.Context {
	return context.WithValue(ctx, principalContextKey{}, principal)
}

func PrincipalFromContext(ctx context.Context) (Principal, bool) {
	principal, ok := ctx.Value(principalContextKey{}).(Principal)
	return principal, ok
}

func RequireCompanyPermission(permission Permission, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		principal, ok := PrincipalFromContext(r.Context())
		if !ok {
			httpapi.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Sign in to continue.")
			return
		}
		companyID := r.PathValue("companyID")
		if companyID == "" {
			httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "A company identifier is required.")
			return
		}
		if permission == PermissionUsersManage &&
			HasPlatformPermission(principal.PlatformRole, PermissionPlatformManage) {
			next.ServeHTTP(w, r)
			return
		}
		role, member := principal.CompanyRoles[companyID]
		if !member || !HasCompanyPermission(role, permission) {
			httpapi.WriteProblem(w, r, http.StatusForbidden, "Forbidden", "You are not allowed to perform this operation.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func RequirePlatformPermission(permission Permission, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		principal, ok := PrincipalFromContext(r.Context())
		if !ok {
			httpapi.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Sign in to continue.")
			return
		}
		if !HasPlatformPermission(principal.PlatformRole, permission) {
			httpapi.WriteProblem(w, r, http.StatusForbidden, "Forbidden", "You are not allowed to perform this operation.")
			return
		}
		next.ServeHTTP(w, r)
	})
}
