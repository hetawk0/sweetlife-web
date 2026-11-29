package accounting

import (
	"net/http"

	"github.com/hetawk0/sweetlife-web/apps/api/internal/httpapi"
)

func (handler *HTTPHandler) getTrialBalance(w http.ResponseWriter, r *http.Request) {
	queryValues := r.URL.Query()
	if err := allowAccountingQuery(queryValues, "asOf", "limit", "cursor"); err != nil {
		writeInvalidAccountingQuery(w, r)
		return
	}
	asOf, err := singleAccountingQueryValue(queryValues, "asOf")
	if err != nil || asOf == "" {
		writeInvalidAccountingQuery(w, r)
		return
	}
	pageQuery, err := httpapi.ParsePageQuery(queryValues)
	if err != nil {
		writeInvalidAccountingQuery(w, r)
		return
	}
	result, err := handler.service.GetTrialBalance(
		r.Context(), r.PathValue("companyID"), TrialBalanceQuery{AsOf: asOf, Page: pageQuery},
	)
	if err != nil {
		handler.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpapi.WriteJSON(w, http.StatusOK, result)
}
