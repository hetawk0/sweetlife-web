package inventory

import (
	"encoding/json"
	"errors"
	"fmt"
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

const maxBodyBytes = 64 * 1024

type HTTPHandler struct {
	auth    *identity.HTTPHandler
	service *Service
}

func NewHTTPHandler(auth *identity.HTTPHandler, service *Service) (*HTTPHandler, error) {
	if auth == nil || service == nil {
		return nil, errors.New("inventory handler dependencies are required")
	}
	return &HTTPHandler{auth: auth, service: service}, nil
}

func (handler *HTTPHandler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/api/v1/companies/{companyID}/inventory/locations", inventoryMethod(map[string]http.Handler{
		http.MethodGet: handler.auth.RequireCompanyPermission(
			authz.PermissionStockRead, http.HandlerFunc(handler.listLocations),
		),
		http.MethodPost: handler.auth.RequireCompanyMutation(
			authz.PermissionStockAdjust, http.HandlerFunc(handler.createLocation),
		),
	}))
	mux.Handle("/api/v1/companies/{companyID}/inventory/balances", inventoryMethod(map[string]http.Handler{
		http.MethodGet: handler.auth.RequireCompanyPermission(
			authz.PermissionStockRead, http.HandlerFunc(handler.listBalances),
		),
	}))
	mux.Handle("/api/v1/companies/{companyID}/production-runs", inventoryMethod(map[string]http.Handler{
		http.MethodGet: handler.auth.RequireCompanyPermission(
			authz.PermissionStockRead, http.HandlerFunc(handler.listProductionRuns),
		),
		http.MethodPost: handler.auth.RequireCompanyMutation(
			authz.PermissionProductionRecord, http.HandlerFunc(handler.createProductionRun),
		),
	}))
	mux.Handle("/api/v1/companies/{companyID}/production-runs/{runID}/approval", inventoryMethod(map[string]http.Handler{
		http.MethodPost: handler.auth.RequireCompanyMutation(
			authz.PermissionProductionApprove, http.HandlerFunc(handler.approveProductionRun),
		),
	}))
	mux.Handle("/api/v1/companies/{companyID}/inventory/adjustments", inventoryMethod(map[string]http.Handler{
		http.MethodGet: handler.auth.RequireCompanyPermission(
			authz.PermissionStockRead, http.HandlerFunc(handler.listStockAdjustments),
		),
		http.MethodPost: handler.auth.RequireCompanyMutation(
			authz.PermissionStockAdjust, http.HandlerFunc(handler.createStockAdjustment),
		),
	}))
	mux.Handle("/api/v1/companies/{companyID}/inventory/adjustments/{adjustmentID}", inventoryMethod(map[string]http.Handler{
		http.MethodGet: handler.auth.RequireCompanyPermission(
			authz.PermissionStockRead, http.HandlerFunc(handler.getStockAdjustment),
		),
	}))
	mux.Handle("/api/v1/companies/{companyID}/inventory/adjustments/{adjustmentID}/approval", inventoryMethod(map[string]http.Handler{
		http.MethodPost: handler.auth.RequireCompanyMutation(
			authz.PermissionStockAdjust, http.HandlerFunc(handler.approveStockAdjustment),
		),
	}))
	return mux
}

func inventoryMethod(handlers map[string]http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next, ok := handlers[r.Method]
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
		next.ServeHTTP(w, r)
	})
}

func (handler *HTTPHandler) listLocations(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	if err := allowQuery(query, "limit", "cursor", "search", "status"); err != nil {
		handler.invalidQuery(w, r)
		return
	}
	page, err := httpapi.ParsePageQueryWithMax(query, httpapi.MaxExtendedPageLimit)
	if err != nil {
		handler.invalidQuery(w, r)
		return
	}
	search, err := queryValue(query, "search")
	if err != nil {
		handler.invalidQuery(w, r)
		return
	}
	status, err := queryValue(query, "status")
	if err != nil {
		handler.invalidQuery(w, r)
		return
	}
	result, err := handler.service.ListLocations(r.Context(), r.PathValue("companyID"), LocationQuery{
		Page: page, Search: search, Status: status,
	})
	if err != nil {
		handler.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpapi.WriteJSON(w, http.StatusOK, result)
}

func (handler *HTTPHandler) createLocation(w http.ResponseWriter, r *http.Request) {
	var input LocationInput
	if err := decodeBody(w, r, &input); err != nil {
		httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "The inventory location body is invalid.")
		return
	}
	key, ok := idempotencyKey(w, r)
	if !ok {
		return
	}
	principal, ok := authz.PrincipalFromContext(r.Context())
	if !ok {
		httpapi.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Sign in to continue.")
		return
	}
	location, err := handler.service.CreateLocation(
		r.Context(), r.PathValue("companyID"), principal.UserID, key,
		r.Header.Get("X-Request-ID"), input,
	)
	if err != nil {
		handler.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	status := http.StatusOK
	if location.Created {
		status = http.StatusCreated
	}
	httpapi.WriteJSON(w, status, location)
}

func (handler *HTTPHandler) listBalances(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	if err := allowQuery(query, "limit", "cursor", "locationId", "search", "status"); err != nil {
		handler.invalidQuery(w, r)
		return
	}
	page, err := httpapi.ParsePageQueryWithMax(query, httpapi.MaxExtendedPageLimit)
	if err != nil {
		handler.invalidQuery(w, r)
		return
	}
	locationID, err := queryValue(query, "locationId")
	if err != nil {
		handler.invalidQuery(w, r)
		return
	}
	search, err := queryValue(query, "search")
	if err != nil {
		handler.invalidQuery(w, r)
		return
	}
	status, err := queryValue(query, "status")
	if err != nil {
		handler.invalidQuery(w, r)
		return
	}
	result, err := handler.service.ListBalances(r.Context(), r.PathValue("companyID"), BalanceQuery{
		Page: page, LocationID: locationID, Search: search, Status: status,
	})
	if err != nil {
		handler.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpapi.WriteJSON(w, http.StatusOK, result)
}

func (handler *HTTPHandler) listProductionRuns(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	if err := allowQuery(query, "limit", "cursor", "locationId", "search", "status"); err != nil {
		handler.invalidQuery(w, r)
		return
	}
	page, err := httpapi.ParsePageQueryWithMax(query, httpapi.MaxExtendedPageLimit)
	if err != nil {
		handler.invalidQuery(w, r)
		return
	}
	locationID, err := queryValue(query, "locationId")
	if err != nil {
		handler.invalidQuery(w, r)
		return
	}
	search, err := queryValue(query, "search")
	if err != nil {
		handler.invalidQuery(w, r)
		return
	}
	status, err := queryValue(query, "status")
	if err != nil {
		handler.invalidQuery(w, r)
		return
	}
	result, err := handler.service.ListProductionRuns(r.Context(), r.PathValue("companyID"), ProductionQuery{
		Page: page, LocationID: locationID, Search: search, Status: status,
	})
	if err != nil {
		handler.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpapi.WriteJSON(w, http.StatusOK, result)
}

func (handler *HTTPHandler) createProductionRun(w http.ResponseWriter, r *http.Request) {
	var input ProductionInput
	if err := decodeBody(w, r, &input); err != nil {
		httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "The production record body is invalid.")
		return
	}
	key, ok := idempotencyKey(w, r)
	if !ok {
		return
	}
	principal, ok := authz.PrincipalFromContext(r.Context())
	if !ok {
		httpapi.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Sign in to continue.")
		return
	}
	run, err := handler.service.CreateProductionRun(
		r.Context(), r.PathValue("companyID"), principal.UserID, key,
		r.Header.Get("X-Request-ID"), input,
	)
	if err != nil {
		handler.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Location", fmt.Sprintf(
		"/api/v1/companies/%s/production-runs/%s", r.PathValue("companyID"), run.ID,
	))
	status := http.StatusOK
	if run.Created {
		status = http.StatusCreated
	}
	httpapi.WriteJSON(w, status, run)
}

func (handler *HTTPHandler) approveProductionRun(w http.ResponseWriter, r *http.Request) {
	key, ok := idempotencyKey(w, r)
	if !ok {
		return
	}
	principal, ok := authz.PrincipalFromContext(r.Context())
	if !ok {
		httpapi.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Sign in to continue.")
		return
	}
	run, err := handler.service.ApproveProductionRun(
		r.Context(), r.PathValue("companyID"), principal.UserID,
		r.PathValue("runID"), key, r.Header.Get("X-Request-ID"),
	)
	if err != nil {
		handler.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpapi.WriteJSON(w, http.StatusOK, run)
}

func (handler *HTTPHandler) listStockAdjustments(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	if err := allowQuery(query, "limit", "cursor", "locationId", "productId", "search", "status"); err != nil {
		handler.invalidQuery(w, r)
		return
	}
	page, err := httpapi.ParsePageQueryWithMax(query, httpapi.MaxExtendedPageLimit)
	if err != nil {
		handler.invalidQuery(w, r)
		return
	}
	locationID, err := queryValue(query, "locationId")
	if err != nil {
		handler.invalidQuery(w, r)
		return
	}
	productID, err := queryValue(query, "productId")
	if err != nil {
		handler.invalidQuery(w, r)
		return
	}
	search, err := queryValue(query, "search")
	if err != nil {
		handler.invalidQuery(w, r)
		return
	}
	status, err := queryValue(query, "status")
	if err != nil {
		handler.invalidQuery(w, r)
		return
	}
	result, err := handler.service.ListStockAdjustments(
		r.Context(), r.PathValue("companyID"), StockAdjustmentQuery{
			Page: page, LocationID: locationID, ProductID: productID, Search: search, Status: status,
		},
	)
	if err != nil {
		handler.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpapi.WriteJSON(w, http.StatusOK, result)
}

func (handler *HTTPHandler) getStockAdjustment(w http.ResponseWriter, r *http.Request) {
	adjustment, err := handler.service.GetStockAdjustment(
		r.Context(), r.PathValue("companyID"), r.PathValue("adjustmentID"),
	)
	if err != nil {
		handler.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpapi.WriteJSON(w, http.StatusOK, adjustment)
}

func (handler *HTTPHandler) createStockAdjustment(w http.ResponseWriter, r *http.Request) {
	var input StockAdjustmentInput
	if err := decodeBody(w, r, &input); err != nil {
		httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "The stock adjustment body is invalid.")
		return
	}
	key, ok := idempotencyKey(w, r)
	if !ok {
		return
	}
	principal, ok := authz.PrincipalFromContext(r.Context())
	if !ok {
		httpapi.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Sign in to continue.")
		return
	}
	adjustment, err := handler.service.CreateStockAdjustment(
		r.Context(), r.PathValue("companyID"), principal.UserID, key,
		r.Header.Get("X-Request-ID"), input,
	)
	if err != nil {
		handler.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Location", fmt.Sprintf(
		"/api/v1/companies/%s/inventory/adjustments/%s", r.PathValue("companyID"), adjustment.ID,
	))
	status := http.StatusOK
	if adjustment.Created {
		status = http.StatusCreated
	}
	httpapi.WriteJSON(w, status, adjustment)
}

func (handler *HTTPHandler) approveStockAdjustment(w http.ResponseWriter, r *http.Request) {
	key, ok := idempotencyKey(w, r)
	if !ok {
		return
	}
	principal, ok := authz.PrincipalFromContext(r.Context())
	if !ok {
		httpapi.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Sign in to continue.")
		return
	}
	adjustment, err := handler.service.ApproveStockAdjustment(
		r.Context(), r.PathValue("companyID"), principal.UserID,
		r.PathValue("adjustmentID"), key, r.Header.Get("X-Request-ID"),
	)
	if err != nil {
		handler.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpapi.WriteJSON(w, http.StatusOK, adjustment)
}

func (handler *HTTPHandler) invalidQuery(w http.ResponseWriter, r *http.Request) {
	httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "The inventory list query is invalid.")
}

func (handler *HTTPHandler) writeError(w http.ResponseWriter, r *http.Request, err error) {
	writeInventoryError(w, r, err)
}

func writeInventoryError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrInvalidRequest):
		httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "The inventory request is invalid.")
	case errors.Is(err, ErrNotFound):
		httpapi.WriteProblem(w, r, http.StatusNotFound, "Not Found", "The requested inventory resource does not exist.")
	case errors.Is(err, ErrLocationConflict):
		httpapi.WriteProblem(w, r, http.StatusConflict, "Conflict", "An inventory location with this name already exists.")
	case errors.Is(err, ErrInsufficientStock):
		httpapi.WriteProblem(w, r, http.StatusConflict, "Conflict", "The requested stock movement exceeds available stock or the supported balance.")
	case errors.Is(err, ErrConflict):
		httpapi.WriteProblem(w, r, http.StatusConflict, "Conflict", "The inventory record cannot be changed in its current state.")
	case errors.Is(err, ErrIdempotency):
		httpapi.WriteProblem(w, r, http.StatusConflict, "Conflict", "This idempotency key was already used for a different request.")
	default:
		slog.Error("inventory request failed", "request_id", r.Header.Get("X-Request-ID"), "error", err)
		httpapi.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "The inventory request could not be completed.")
	}
}

func decodeBody(w http.ResponseWriter, r *http.Request, target any) error {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return errors.New("content type must be application/json")
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return errors.New("request body must contain one JSON value")
	}
	return nil
}

func idempotencyKey(w http.ResponseWriter, r *http.Request) (string, bool) {
	keys := r.Header.Values("Idempotency-Key")
	if len(keys) != 1 {
		httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Provide one valid idempotency key.")
		return "", false
	}
	return keys[0], true
}

func allowQuery(values url.Values, allowed ...string) error {
	set := make(map[string]struct{}, len(allowed))
	for _, key := range allowed {
		set[key] = struct{}{}
	}
	for key := range values {
		if _, ok := set[key]; !ok {
			return errors.New("unsupported query parameter")
		}
	}
	return nil
}

func queryValue(values url.Values, key string) (string, error) {
	items := values[key]
	if len(items) > 1 {
		return "", errors.New("query parameter must occur once")
	}
	if len(items) == 0 {
		return "", nil
	}
	return items[0], nil
}
