package accounting

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"github.com/hetawk0/sweetlife-web/apps/api/internal/authz"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/httpapi"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/identity"
)

const maxAccountingBodyBytes = 64 * 1024

type HTTPHandler struct {
	auth    *identity.HTTPHandler
	service *Service
}

func NewHTTPHandler(auth *identity.HTTPHandler, service *Service) (*HTTPHandler, error) {
	if auth == nil || service == nil {
		return nil, errors.New("accounting handler dependencies are required")
	}
	return &HTTPHandler{auth: auth, service: service}, nil
}

func (handler *HTTPHandler) Routes() http.Handler {
	mux := http.NewServeMux()
	registerAccountingRoutes(mux, "/api/v1/companies/{companyID}/accounts", map[string]http.Handler{
		http.MethodGet: handler.auth.RequireCompanyPermission(
			authz.PermissionAccountsManage, http.HandlerFunc(handler.listAccounts),
		),
		http.MethodPost: handler.auth.RequireCompanyMutation(
			authz.PermissionAccountsManage, http.HandlerFunc(handler.createAccount),
		),
	})
	registerAccountingRoutes(mux, "/api/v1/companies/{companyID}/accounts/{accountID}", map[string]http.Handler{
		http.MethodPut: handler.auth.RequireCompanyMutation(
			authz.PermissionAccountsManage, http.HandlerFunc(handler.updateAccount),
		),
	})
	registerAccountingRoutes(mux, "/api/v1/companies/{companyID}/accounts/bulk-status", map[string]http.Handler{
		http.MethodPost: handler.auth.RequireCompanyMutation(
			authz.PermissionAccountsManage, http.HandlerFunc(handler.updateAccountStatuses),
		),
	})
	registerAccountingRoutes(mux, "/api/v1/companies/{companyID}/accounts/export", map[string]http.Handler{
		http.MethodGet: handler.auth.RequireCompanyPermission(
			authz.PermissionAccountsManage, http.HandlerFunc(handler.exportAccounts),
		),
	})
	registerAccountingRoutes(mux, "/api/v1/companies/{companyID}/journal-entries", map[string]http.Handler{
		http.MethodGet: handler.auth.RequireCompanyPermission(
			authz.PermissionJournalsManage, http.HandlerFunc(handler.listJournalEntries),
		),
		http.MethodPost: handler.auth.RequireCompanyMutation(
			authz.PermissionJournalsManage, http.HandlerFunc(handler.createJournal),
		),
	})
	registerAccountingRoutes(mux, "/api/v1/companies/{companyID}/journal-entries/{entryID}/reversals", map[string]http.Handler{
		http.MethodPost: handler.auth.RequireCompanyMutation(
			authz.PermissionJournalsManage, http.HandlerFunc(handler.reverseJournal),
		),
	})
	registerAccountingRoutes(mux, "/api/v1/companies/{companyID}/reports/trial-balance", map[string]http.Handler{
		http.MethodGet: handler.auth.RequireCompanyPermission(
			authz.PermissionReportsRead, http.HandlerFunc(handler.getTrialBalance),
		),
	})
	return mux
}

func registerAccountingRoutes(mux *http.ServeMux, pattern string, handlers map[string]http.Handler) {
	mux.Handle(pattern, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
	}))
}

func (handler *HTTPHandler) listJournalEntries(w http.ResponseWriter, r *http.Request) {
	queryValues := r.URL.Query()
	if err := allowAccountingQuery(queryValues, "limit", "cursor"); err != nil {
		writeInvalidAccountingQuery(w, r)
		return
	}
	pageQuery, err := httpapi.ParsePageQuery(queryValues)
	if err != nil {
		writeInvalidAccountingQuery(w, r)
		return
	}
	result, err := handler.service.ListJournalEntries(r.Context(), r.PathValue("companyID"), pageQuery)
	if err != nil {
		handler.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpapi.WriteJSON(w, http.StatusOK, result)
}

func (handler *HTTPHandler) createJournal(w http.ResponseWriter, r *http.Request) {
	var input JournalInput
	if err := decodeAccountingJSONBody(w, r, &input); err != nil {
		httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "The journal entry body is invalid.")
		return
	}
	idempotencyKey := r.Header.Get("Idempotency-Key")
	principal, ok := authz.PrincipalFromContext(r.Context())
	if !ok {
		httpapi.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Sign in to continue.")
		return
	}
	entry, err := handler.service.CreateJournal(
		r.Context(), r.PathValue("companyID"), principal.UserID, idempotencyKey, input,
	)
	if err != nil {
		handler.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	status := http.StatusOK
	if entry.Created {
		status = http.StatusCreated
	}
	httpapi.WriteJSON(w, status, entry)
}

func (handler *HTTPHandler) reverseJournal(w http.ResponseWriter, r *http.Request) {
	var input ReversalInput
	if err := decodeAccountingJSONBody(w, r, &input); err != nil {
		httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "The journal reversal body is invalid.")
		return
	}
	idempotencyKey := r.Header.Get("Idempotency-Key")
	principal, ok := authz.PrincipalFromContext(r.Context())
	if !ok {
		httpapi.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Sign in to continue.")
		return
	}
	entry, err := handler.service.ReverseJournal(
		r.Context(), r.PathValue("companyID"), principal.UserID, r.PathValue("entryID"),
		idempotencyKey, input,
	)
	if err != nil {
		handler.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	status := http.StatusOK
	if entry.Created {
		status = http.StatusCreated
	}
	httpapi.WriteJSON(w, status, entry)
}

func (handler *HTTPHandler) writeError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrInvalidRequest):
		httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "The accounting request is invalid.")
	case errors.Is(err, ErrNotFound):
		httpapi.WriteProblem(w, r, http.StatusNotFound, "Not Found", "The requested accounting resource does not exist.")
	case errors.Is(err, ErrAccountConflict):
		httpapi.WriteProblem(w, r, http.StatusConflict, "Conflict", "An account with this code already exists.")
	case errors.Is(err, ErrAccountInUse):
		httpapi.WriteProblem(w, r, http.StatusConflict, "Conflict", "Account type, normal balance, and parent cannot change after transactions are posted.")
	case errors.Is(err, ErrAccountHasChildren):
		httpapi.WriteProblem(w, r, http.StatusConflict, "Conflict", "Deactivate active subaccounts before deactivating this account.")
	case errors.Is(err, ErrExportTooLarge):
		httpapi.WriteProblem(w, r, http.StatusRequestEntityTooLarge, "Export Too Large", "Narrow the account filters and try the export again.")
	case errors.Is(err, ErrIdempotencyConflict):
		httpapi.WriteProblem(w, r, http.StatusConflict, "Conflict", "This idempotency key was already used for a different request.")
	case errors.Is(err, ErrPeriodLocked), errors.Is(err, ErrAlreadyReversed):
		httpapi.WriteProblem(w, r, http.StatusConflict, "Conflict", "The journal entry cannot be posted in the current accounting state.")
	case errors.Is(err, ErrReportAmountOverflow):
		slog.Error("trial balance amount exceeds supported range", "request_id", r.Header.Get("X-Request-ID"))
		httpapi.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "This report exceeds the supported amount range.")
	default:
		slog.Error("accounting request failed", "request_id", r.Header.Get("X-Request-ID"), "error", err)
		httpapi.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "The accounting request could not be completed.")
	}
}

func allowAccountingQuery(values url.Values, allowed ...string) error {
	allowedKeys := make(map[string]struct{}, len(allowed))
	for _, key := range allowed {
		allowedKeys[key] = struct{}{}
	}
	for key := range values {
		if _, ok := allowedKeys[key]; !ok {
			return errors.New("unsupported query parameter")
		}
	}
	return nil
}

func singleAccountingQueryValue(values url.Values, key string) (string, error) {
	items := values[key]
	if len(items) > 1 {
		return "", errors.New("query parameter must occur once")
	}
	if len(items) == 0 {
		return "", nil
	}
	return items[0], nil
}

func writeInvalidAccountingQuery(w http.ResponseWriter, r *http.Request) {
	httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "The accounting list query is invalid.")
}

func decodeAccountingJSONBody(w http.ResponseWriter, r *http.Request, target any) error {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return errors.New("content type must be application/json")
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxAccountingBodyBytes)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("multiple JSON values are not allowed")
		}
		return err
	}
	return nil
}
