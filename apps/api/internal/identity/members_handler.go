package identity

import (
	"errors"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"github.com/hetawk0/sweetlife-web/apps/api/internal/authz"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/httpapi"
)

type CompanyHTTPHandler struct {
	auth    *HTTPHandler
	members *MemberService
}

func NewCompanyHTTPHandler(auth *HTTPHandler, members *MemberService) (*CompanyHTTPHandler, error) {
	if auth == nil || members == nil {
		return nil, errors.New("company administration services are required")
	}
	auth.SetMemberService(members)
	return &CompanyHTTPHandler{auth: auth, members: members}, nil
}

func (handler *CompanyHTTPHandler) Routes() http.Handler {
	mux := http.NewServeMux()
	registerCompanyRoutes(mux, "/api/v1/companies/{companyID}/members", map[string]http.Handler{
		http.MethodGet: handler.auth.RequireCompanyPermission(
			authz.PermissionUsersManage, http.HandlerFunc(handler.listMembers),
		),
		http.MethodPost: handler.auth.RequireCompanyMutation(
			authz.PermissionUsersManage, http.HandlerFunc(handler.createMember),
		),
	})
	registerCompanyRoutes(mux, "/api/v1/companies/{companyID}/members/{userID}", map[string]http.Handler{
		http.MethodGet: handler.auth.RequireCompanyPermission(
			authz.PermissionUsersManage, http.HandlerFunc(handler.getMember),
		),
		http.MethodPatch: handler.auth.RequireCompanyPermission(
			authz.PermissionUsersManage, http.HandlerFunc(handler.updateMember),
		),
		http.MethodDelete: handler.auth.RequireCompanyPermission(
			authz.PermissionUsersManage, http.HandlerFunc(handler.deactivateMember),
		),
	})
	registerCompanyRoutes(mux, "/api/v1/companies/{companyID}/members/{userID}/password", map[string]http.Handler{
		http.MethodPut: handler.auth.RequireCompanyPermission(
			authz.PermissionUsersManage, http.HandlerFunc(handler.setMemberPassword),
		),
	})
	registerCompanyRoutes(mux, "/api/v1/companies/{companyID}/invitations", map[string]http.Handler{
		http.MethodGet: handler.auth.RequireCompanyPermission(
			authz.PermissionUsersManage, http.HandlerFunc(handler.listInvitations),
		),
		http.MethodPost: http.HandlerFunc(handler.auth.createInvitation),
	})
	registerCompanyRoutes(mux, "/api/v1/companies/{companyID}/invitations/{invitationID}", map[string]http.Handler{
		http.MethodDelete: handler.auth.RequireCompanyPermission(
			authz.PermissionUsersManage, http.HandlerFunc(handler.revokeInvitation),
		),
	})
	mux.HandleFunc("/api/v1/companies", companyRouteNotFound)
	mux.HandleFunc("/api/v1/companies/", companyRouteNotFound)
	return mux
}

func (handler *CompanyHTTPHandler) createMember(w http.ResponseWriter, r *http.Request) {
	session, ok := handler.auth.authenticatedSession(w, r)
	if !ok {
		return
	}
	var input MemberCreate
	if !decodeBody(w, r, &input) {
		return
	}
	member, err := handler.members.CreateMember(
		r.Context(), session.UserID, r.PathValue("companyID"), input,
	)
	if err != nil {
		handler.auth.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpapi.WriteJSON(w, http.StatusCreated, member)
}

func registerCompanyRoutes(mux *http.ServeMux, pattern string, handlers map[string]http.Handler) {
	mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		handler, ok := handlers[r.Method]
		if !ok {
			allowed := make([]string, 0, len(handlers))
			for method := range handlers {
				allowed = append(allowed, method)
			}
			sort.Strings(allowed)
			w.Header().Set("Allow", strings.Join(allowed, ", "))
			httpapi.WriteProblem(w, r, http.StatusMethodNotAllowed, "Method Not Allowed", "The HTTP method is not supported for this resource.")
			return
		}
		handler.ServeHTTP(w, r)
	})
}

func (handler *CompanyHTTPHandler) getMember(w http.ResponseWriter, r *http.Request) {
	member, err := handler.members.GetMember(
		r.Context(), r.PathValue("companyID"), r.PathValue("userID"),
	)
	if err != nil {
		handler.auth.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpapi.WriteJSON(w, http.StatusOK, member)
}

func companyRouteNotFound(w http.ResponseWriter, r *http.Request) {
	httpapi.WriteProblem(w, r, http.StatusNotFound, "Not Found", "The requested API resource does not exist.")
}

func (handler *CompanyHTTPHandler) deactivateMember(w http.ResponseWriter, r *http.Request) {
	if !handler.auth.requireSameOrigin(w, r) {
		return
	}
	session, ok := handler.auth.authenticatedSession(w, r)
	if !ok || !handler.auth.validateCSRF(w, r, session.CSRFTokenHash) {
		return
	}
	status := "deactivated"
	if _, err := handler.members.UpdateMember(
		r.Context(), session.UserID, r.PathValue("companyID"), r.PathValue("userID"),
		MemberUpdate{Status: &status},
	); err != nil {
		handler.auth.writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (handler *CompanyHTTPHandler) setMemberPassword(w http.ResponseWriter, r *http.Request) {
	if !handler.auth.requireSameOrigin(w, r) {
		return
	}
	session, ok := handler.auth.authenticatedSession(w, r)
	if !ok || !handler.auth.validateCSRF(w, r, session.CSRFTokenHash) {
		return
	}
	var body struct {
		Password               string `json:"password"`
		PasswordChangeRequired bool   `json:"passwordChangeRequired"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if err := handler.members.SetMemberPassword(
		r.Context(), session.UserID, r.PathValue("companyID"), r.PathValue("userID"),
		body.Password, body.PasswordChangeRequired,
	); err != nil {
		handler.auth.writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (handler *CompanyHTTPHandler) listMembers(w http.ResponseWriter, r *http.Request) {
	queryValues := r.URL.Query()
	if err := allowQueryKeys(queryValues, "limit", "cursor", "status", "role", "search"); err != nil {
		writeInvalidMemberQuery(w, r)
		return
	}
	page, err := httpapi.ParsePageQuery(queryValues)
	if err != nil {
		writeInvalidMemberQuery(w, r)
		return
	}
	status, err := oneQueryValue(queryValues, "status")
	if err != nil {
		writeInvalidMemberQuery(w, r)
		return
	}
	role, err := oneQueryValue(queryValues, "role")
	if err != nil {
		writeInvalidMemberQuery(w, r)
		return
	}
	search, err := oneQueryValue(queryValues, "search")
	if err != nil {
		writeInvalidMemberQuery(w, r)
		return
	}
	result, err := handler.members.ListMembers(r.Context(), r.PathValue("companyID"), MemberQuery{
		Page: page, Status: status, Role: role, Search: search,
	})
	if err != nil {
		handler.auth.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpapi.WriteJSON(w, http.StatusOK, result)
}

func (handler *CompanyHTTPHandler) updateMember(w http.ResponseWriter, r *http.Request) {
	if !handler.auth.requireSameOrigin(w, r) {
		return
	}
	session, ok := handler.auth.authenticatedSession(w, r)
	if !ok || !handler.auth.validateCSRF(w, r, session.CSRFTokenHash) {
		return
	}
	var update MemberUpdate
	if !decodeBody(w, r, &update) {
		return
	}
	member, err := handler.members.UpdateMember(
		r.Context(), session.UserID, r.PathValue("companyID"), r.PathValue("userID"), update,
	)
	if err != nil {
		handler.auth.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpapi.WriteJSON(w, http.StatusOK, member)
}

func (handler *CompanyHTTPHandler) listInvitations(w http.ResponseWriter, r *http.Request) {
	queryValues := r.URL.Query()
	if err := allowQueryKeys(queryValues, "limit", "cursor"); err != nil {
		writeInvalidMemberQuery(w, r)
		return
	}
	page, err := httpapi.ParsePageQuery(queryValues)
	if err != nil {
		writeInvalidMemberQuery(w, r)
		return
	}
	result, err := handler.members.ListInvitations(r.Context(), r.PathValue("companyID"), page)
	if err != nil {
		handler.auth.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpapi.WriteJSON(w, http.StatusOK, result)
}

func (handler *CompanyHTTPHandler) revokeInvitation(w http.ResponseWriter, r *http.Request) {
	if !handler.auth.requireSameOrigin(w, r) {
		return
	}
	session, ok := handler.auth.authenticatedSession(w, r)
	if !ok || !handler.auth.validateCSRF(w, r, session.CSRFTokenHash) {
		return
	}
	if err := handler.members.RevokeInvitation(
		r.Context(), session.UserID, r.PathValue("companyID"), r.PathValue("invitationID"),
	); err != nil {
		handler.auth.writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func allowQueryKeys(values url.Values, allowed ...string) error {
	allowlist := make(map[string]struct{}, len(allowed))
	for _, key := range allowed {
		allowlist[key] = struct{}{}
	}
	for key := range values {
		if _, ok := allowlist[key]; !ok {
			return errors.New("unsupported query parameter")
		}
	}
	return nil
}

func oneQueryValue(values url.Values, key string) (string, error) {
	matches, ok := values[key]
	if !ok {
		return "", nil
	}
	if len(matches) != 1 {
		return "", errors.New("query parameter must be provided at most once")
	}
	return matches[0], nil
}

func writeInvalidMemberQuery(w http.ResponseWriter, r *http.Request) {
	httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "The member list query is invalid.")
}
