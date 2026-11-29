package products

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
		return nil, errors.New("product handler dependencies are required")
	}
	return &HTTPHandler{auth: auth, service: service}, nil
}

func (handler *HTTPHandler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/api/v1/companies/{companyID}/products", productMethod(map[string]http.Handler{
		http.MethodGet: handler.auth.RequireCompanyPermission(
			authz.PermissionProductsRead, http.HandlerFunc(handler.list),
		),
		http.MethodPost: handler.auth.RequireCompanyMutation(
			authz.PermissionProductsManage, http.HandlerFunc(handler.create),
		),
	}))
	mux.Handle("/api/v1/companies/{companyID}/products/{productID}", productMethod(map[string]http.Handler{
		http.MethodPut: handler.auth.RequireCompanyMutation(
			authz.PermissionProductsManage, http.HandlerFunc(handler.update),
		),
	}))
	return mux
}

func productMethod(handlers map[string]http.Handler) http.Handler {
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

func (handler *HTTPHandler) list(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	if err := allowQuery(query, "limit", "cursor", "search", "status"); err != nil {
		httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "The product list query is invalid.")
		return
	}
	pageQuery, err := httpapi.ParsePageQueryWithMax(query, httpapi.MaxExtendedPageLimit)
	if err != nil {
		httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "The product list query is invalid.")
		return
	}
	search, err := queryValue(query, "search")
	if err != nil {
		httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "The product list query is invalid.")
		return
	}
	status, err := queryValue(query, "status")
	if err != nil {
		httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "The product list query is invalid.")
		return
	}
	page, err := handler.service.List(r.Context(), r.PathValue("companyID"), PageQuery{
		Page: pageQuery, Search: search, Status: status,
	})
	if err != nil {
		handler.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpapi.WriteJSON(w, http.StatusOK, page)
}

func (handler *HTTPHandler) create(w http.ResponseWriter, r *http.Request) {
	var input ProductInput
	if err := decodeBody(w, r, &input); err != nil {
		httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "The product body is invalid.")
		return
	}
	keys := r.Header.Values("Idempotency-Key")
	if len(keys) != 1 {
		httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Provide one valid idempotency key.")
		return
	}
	principal, ok := authz.PrincipalFromContext(r.Context())
	if !ok {
		httpapi.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Sign in to continue.")
		return
	}
	companyID := r.PathValue("companyID")
	product, err := handler.service.Create(
		r.Context(), companyID, principal.UserID, keys[0], r.Header.Get("X-Request-ID"), input,
	)
	if err != nil {
		handler.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Location", fmt.Sprintf(
		"/api/v1/companies/%s/products/%s", companyID, product.ID,
	))
	status := http.StatusOK
	if product.Created {
		status = http.StatusCreated
	}
	httpapi.WriteJSON(w, status, product)
}

func (handler *HTTPHandler) update(w http.ResponseWriter, r *http.Request) {
	var input ProductUpdateInput
	if err := decodeBody(w, r, &input); err != nil {
		httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "The product body is invalid.")
		return
	}
	keys := r.Header.Values("Idempotency-Key")
	if len(keys) != 1 {
		httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Provide one valid idempotency key.")
		return
	}
	principal, ok := authz.PrincipalFromContext(r.Context())
	if !ok {
		httpapi.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Sign in to continue.")
		return
	}
	product, err := handler.service.Update(
		r.Context(), r.PathValue("companyID"), principal.UserID,
		r.PathValue("productID"), keys[0], r.Header.Get("X-Request-ID"), input,
	)
	if err != nil {
		handler.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpapi.WriteJSON(w, http.StatusOK, product)
}

func (handler *HTTPHandler) writeError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrInvalidRequest):
		httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "The product request is invalid.")
	case errors.Is(err, ErrNotFound):
		httpapi.WriteProblem(w, r, http.StatusNotFound, "Not Found", "The requested product does not exist.")
	case errors.Is(err, ErrProductConflict):
		httpapi.WriteProblem(w, r, http.StatusConflict, "Conflict", "A product with this SKU already exists.")
	case errors.Is(err, ErrIdempotencyConflict):
		httpapi.WriteProblem(w, r, http.StatusConflict, "Conflict", "This idempotency key was already used for a different product request.")
	default:
		slog.Error("product request failed", "request_id", r.Header.Get("X-Request-ID"), "error", err)
		httpapi.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "The product request could not be completed.")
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
