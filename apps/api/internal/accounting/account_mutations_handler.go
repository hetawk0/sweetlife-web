package accounting

import (
	"fmt"
	"net/http"

	"github.com/hetawk0/sweetlife-web/apps/api/internal/authz"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/httpapi"
)

func (handler *HTTPHandler) createAccount(w http.ResponseWriter, r *http.Request) {
	if err := allowAccountingQuery(r.URL.Query()); err != nil {
		writeInvalidAccountingQuery(w, r)
		return
	}
	keys := r.Header.Values("Idempotency-Key")
	if len(keys) != 1 {
		httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Provide one valid idempotency key.")
		return
	}
	var input AccountCreateInput
	if err := decodeAccountingJSONBody(w, r, &input); err != nil {
		httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "The account body is invalid.")
		return
	}
	principal, ok := authz.PrincipalFromContext(r.Context())
	if !ok {
		httpapi.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Sign in to continue.")
		return
	}
	companyID := r.PathValue("companyID")
	account, err := handler.service.CreateAccount(
		r.Context(), companyID, principal.UserID, keys[0],
		r.Header.Get("X-Request-ID"), input,
	)
	if err != nil {
		handler.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Location", fmt.Sprintf(
		"/api/v1/companies/%s/accounts/%s", companyID, account.ID,
	))
	httpapi.WriteJSON(w, http.StatusCreated, account)
}

func (handler *HTTPHandler) updateAccount(w http.ResponseWriter, r *http.Request) {
	if err := allowAccountingQuery(r.URL.Query()); err != nil {
		writeInvalidAccountingQuery(w, r)
		return
	}
	keys := r.Header.Values("Idempotency-Key")
	if len(keys) != 1 {
		httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Provide one valid idempotency key.")
		return
	}
	var input AccountUpdateInput
	if err := decodeAccountingJSONBody(w, r, &input); err != nil {
		httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "The account body is invalid.")
		return
	}
	principal, ok := authz.PrincipalFromContext(r.Context())
	if !ok {
		httpapi.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Sign in to continue.")
		return
	}
	account, err := handler.service.UpdateAccount(
		r.Context(), r.PathValue("companyID"), principal.UserID,
		r.PathValue("accountID"), keys[0], r.Header.Get("X-Request-ID"), input,
	)
	if err != nil {
		handler.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpapi.WriteJSON(w, http.StatusOK, account)
}
