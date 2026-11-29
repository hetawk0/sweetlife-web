package accounting

import (
	"net/http"

	"github.com/hetawk0/sweetlife-web/apps/api/internal/authz"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/httpapi"
)

func (handler *HTTPHandler) updateAccountStatuses(w http.ResponseWriter, r *http.Request) {
	if err := allowAccountingQuery(r.URL.Query()); err != nil {
		writeInvalidAccountingQuery(w, r)
		return
	}
	keys := r.Header.Values("Idempotency-Key")
	if len(keys) != 1 {
		httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Provide one valid idempotency key.")
		return
	}
	var input AccountBulkStatusInput
	if err := decodeAccountingJSONBody(w, r, &input); err != nil {
		httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "The account status request is invalid.")
		return
	}
	principal, ok := authz.PrincipalFromContext(r.Context())
	if !ok {
		httpapi.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Sign in to continue.")
		return
	}
	accounts, err := handler.service.UpdateAccountStatuses(
		r.Context(), r.PathValue("companyID"), principal.UserID,
		keys[0], r.Header.Get("X-Request-ID"), input,
	)
	if err != nil {
		handler.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpapi.WriteJSON(w, http.StatusOK, struct {
		Items []Account `json:"items"`
		Count int       `json:"count"`
	}{Items: accounts, Count: len(accounts)})
}
