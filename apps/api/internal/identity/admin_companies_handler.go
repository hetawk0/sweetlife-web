package identity

import (
	"net/http"

	"github.com/hetawk0/sweetlife-web/apps/api/internal/httpapi"
)

func (handler *HTTPHandler) listSystemCompanies(w http.ResponseWriter, r *http.Request) {
	session, ok := handler.authenticatedSession(w, r)
	if !ok {
		return
	}
	if session.PlatformRole != "super_admin" {
		httpapi.WriteProblem(w, r, http.StatusForbidden, "Forbidden", "This resource is available to Super Admins only.")
		return
	}
	if handler.members == nil {
		httpapi.WriteProblem(w, r, http.StatusServiceUnavailable, "Service Unavailable", "Company administration is unavailable.")
		return
	}

	queryValues := r.URL.Query()
	if err := allowQueryKeys(queryValues, "limit", "cursor", "search"); err != nil {
		writeInvalidMemberQuery(w, r)
		return
	}
	page, err := httpapi.ParsePageQuery(queryValues)
	if err != nil {
		writeInvalidMemberQuery(w, r)
		return
	}
	search, err := oneQueryValue(queryValues, "search")
	if err != nil {
		writeInvalidMemberQuery(w, r)
		return
	}
	result, err := handler.members.ListAdminCompanies(r.Context(), AdminCompanyQuery{
		Page: page, Search: search,
	})
	if err != nil {
		handler.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpapi.WriteJSON(w, http.StatusOK, result)
}
