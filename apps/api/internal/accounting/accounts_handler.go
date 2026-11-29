package accounting

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/hetawk0/sweetlife-web/apps/api/internal/authz"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/httpapi"
)

func (handler *HTTPHandler) listAccounts(w http.ResponseWriter, r *http.Request) {
	queryValues := r.URL.Query()
	if err := allowAccountingQuery(queryValues, "limit", "cursor", "search", "type", "status"); err != nil {
		writeInvalidAccountingQuery(w, r)
		return
	}
	pageQuery, err := parseAccountPageQuery(queryValues)
	if err != nil {
		writeInvalidAccountingQuery(w, r)
		return
	}
	search, accountType, status, err := accountFilterValues(queryValues)
	if err != nil {
		writeInvalidAccountingQuery(w, r)
		return
	}
	result, err := handler.service.ListAccounts(
		r.Context(),
		r.PathValue("companyID"),
		AccountQuery{Page: pageQuery, Search: search, Type: accountType, Status: status},
	)
	if err != nil {
		handler.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpapi.WriteJSON(w, http.StatusOK, result)
}

func (handler *HTTPHandler) exportAccounts(w http.ResponseWriter, r *http.Request) {
	queryValues := r.URL.Query()
	if err := allowAccountingQuery(queryValues, "format", "search", "type", "status"); err != nil {
		writeInvalidAccountingQuery(w, r)
		return
	}
	format, err := singleAccountingQueryValue(queryValues, "format")
	if err != nil || (format != accountExportCSV && format != accountExportXLSX) {
		writeInvalidAccountingQuery(w, r)
		return
	}
	search, accountType, status, err := accountFilterValues(queryValues)
	if err != nil {
		writeInvalidAccountingQuery(w, r)
		return
	}
	reasons := r.Header.Values("X-Export-Reason")
	principal, ok := authz.PrincipalFromContext(r.Context())
	if !ok {
		httpapi.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Sign in to continue.")
		return
	}
	if len(reasons) != 1 {
		httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Provide a reason for this export.")
		return
	}
	accounts, err := handler.service.ExportAccounts(
		r.Context(), r.PathValue("companyID"), search, accountType, status,
	)
	if err != nil {
		handler.writeError(w, r, err)
		return
	}
	data, contentType, extension, err := encodeAccountExport(accounts, format)
	if err != nil {
		handler.writeError(w, r, err)
		return
	}
	if err := handler.service.RecordAccountExport(
		r.Context(), r.PathValue("companyID"), principal.UserID, AccountExportAudit{
			Format: format, Search: search, Type: accountType, Status: status,
			RowCount: len(accounts), Reason: reasons[0], RequestID: r.Header.Get("X-Request-ID"),
		},
	); err != nil {
		handler.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", `attachment; filename="chart-of-accounts.`+extension+`"`)
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(data); err != nil {
		slog.Warn("account export response could not be written",
			"request_id", r.Header.Get("X-Request-ID"), "error", err)
	}
}

func accountFilterValues(values url.Values) (string, string, string, error) {
	search, err := singleAccountingQueryValue(values, "search")
	if err != nil {
		return "", "", "", err
	}
	accountType, err := singleAccountingQueryValue(values, "type")
	if err != nil {
		return "", "", "", err
	}
	status, err := singleAccountingQueryValue(values, "status")
	if err != nil {
		return "", "", "", err
	}
	return search, accountType, status, nil
}

func parseAccountPageQuery(values url.Values) (httpapi.PageQuery, error) {
	limitValue, err := singleAccountingQueryValue(values, "limit")
	if err != nil {
		return httpapi.PageQuery{}, err
	}
	limit := httpapi.DefaultPageLimit
	if _, provided := values["limit"]; provided {
		if strings.TrimSpace(limitValue) == "" {
			return httpapi.PageQuery{}, errors.New("limit must not be blank")
		}
		limit, err = strconv.Atoi(limitValue)
		if err != nil || limit < 1 || limit > maxAccountPageLimit {
			return httpapi.PageQuery{}, errors.New("limit must be between 1 and 200")
		}
	}
	cursor, err := singleAccountingQueryValue(values, "cursor")
	if err != nil {
		return httpapi.PageQuery{}, err
	}
	if _, provided := values["cursor"]; provided && strings.TrimSpace(cursor) == "" {
		return httpapi.PageQuery{}, errors.New("cursor must not be blank")
	}
	if len(cursor) > 2048 {
		return httpapi.PageQuery{}, errors.New("cursor is too long")
	}
	return httpapi.PageQuery{Limit: limit, Cursor: cursor}, nil
}
