package contacts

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
		return nil, errors.New("contact handler dependencies are required")
	}
	return &HTTPHandler{auth: auth, service: service}, nil
}

func (handler *HTTPHandler) Routes() http.Handler {
	mux := http.NewServeMux()
	for _, resource := range []struct {
		path string
		kind ContactType
	}{
		{path: "/api/v1/companies/{companyID}/customers", kind: Customer},
		{path: "/api/v1/companies/{companyID}/suppliers", kind: Supplier},
	} {
		mux.Handle(resource.path, contactMethod(map[string]http.Handler{
			http.MethodGet: handler.auth.RequireCompanyPermission(
				authz.PermissionContactsRead,
				http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					handler.list(w, r, resource.kind)
				}),
			),
			http.MethodPost: handler.auth.RequireCompanyMutation(
				authz.PermissionContactsManage,
				http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					handler.create(w, r, resource.kind)
				}),
			),
		}))
		mux.Handle(resource.path+"/{contactID}", contactMethod(map[string]http.Handler{
			http.MethodGet: handler.auth.RequireCompanyPermission(
				authz.PermissionContactsRead,
				http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					handler.get(w, r, resource.kind)
				}),
			),
			http.MethodPut: handler.auth.RequireCompanyMutation(
				authz.PermissionContactsManage,
				http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					handler.update(w, r, resource.kind)
				}),
			),
		}))
	}
	return mux
}

func contactMethod(handlers map[string]http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next, ok := handlers[r.Method]
		if !ok {
			allowed := make([]string, 0, len(handlers))
			for method := range handlers {
				allowed = append(allowed, method)
			}
			sort.Strings(allowed)
			w.Header().Set("Allow", strings.Join(allowed, ", "))
			httpapi.WriteProblem(w, r, http.StatusMethodNotAllowed,
				"Method Not Allowed", "The HTTP method is not supported for this resource.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (handler *HTTPHandler) list(w http.ResponseWriter, r *http.Request, kind ContactType) {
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
	search, err := singleQueryValue(query, "search")
	if err != nil {
		handler.invalidQuery(w, r)
		return
	}
	status, err := singleQueryValue(query, "status")
	if err != nil {
		handler.invalidQuery(w, r)
		return
	}
	principal, ok := authz.PrincipalFromContext(r.Context())
	if !ok {
		httpapi.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Sign in to continue.")
		return
	}
	scope := ""
	if principal.CompanyRoles[r.PathValue("companyID")] == authz.RoleAgent {
		if kind != Customer {
			httpapi.WriteProblem(w, r, http.StatusForbidden, "Forbidden", "Agents can only view their own customers.")
			return
		}
		scope = principal.UserID
	}
	result, err := handler.service.List(r.Context(), r.PathValue("companyID"), kind, ContactQuery{
		Page: page, Search: search, Status: status, Scope: scope,
	})
	if err != nil {
		handler.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpapi.WriteJSON(w, http.StatusOK, result)
}

func (handler *HTTPHandler) get(w http.ResponseWriter, r *http.Request, kind ContactType) {
	principal, ok := authz.PrincipalFromContext(r.Context())
	if !ok {
		httpapi.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Sign in to continue.")
		return
	}
	scope := ""
	if principal.CompanyRoles[r.PathValue("companyID")] == authz.RoleAgent {
		if kind != Customer {
			httpapi.WriteProblem(w, r, http.StatusForbidden, "Forbidden", "Agents can only view their own customers.")
			return
		}
		scope = principal.UserID
	}
	contact, err := handler.service.Get(
		r.Context(), r.PathValue("companyID"), kind, r.PathValue("contactID"), scope,
	)
	if err != nil {
		handler.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpapi.WriteJSON(w, http.StatusOK, contact)
}

func (handler *HTTPHandler) create(w http.ResponseWriter, r *http.Request, kind ContactType) {
	principal, ok := authz.PrincipalFromContext(r.Context())
	if !ok {
		httpapi.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Sign in to continue.")
		return
	}
	if principal.CompanyRoles[r.PathValue("companyID")] == authz.RoleAgent && kind != Customer {
		httpapi.WriteProblem(w, r, http.StatusForbidden, "Forbidden", "Agents cannot manage suppliers.")
		return
	}
	scope := ""
	if principal.CompanyRoles[r.PathValue("companyID")] == authz.RoleAgent {
		scope = principal.UserID
	}
	var input ContactInput
	if err := decodeContactBody(w, r, &input); err != nil {
		httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "The contact body is invalid.")
		return
	}
	key, ok := idempotencyKey(w, r)
	if !ok {
		return
	}
	contact, err := handler.service.Create(
		r.Context(), r.PathValue("companyID"), principal.UserID, kind, scope, key,
		r.Header.Get("X-Request-ID"), input,
	)
	if err != nil {
		handler.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Location", fmt.Sprintf(
		"/api/v1/companies/%s/%ss/%s",
		r.PathValue("companyID"), string(kind), contact.ID,
	))
	status := http.StatusOK
	if contact.Created {
		status = http.StatusCreated
	}
	httpapi.WriteJSON(w, status, contact)
}

func (handler *HTTPHandler) update(w http.ResponseWriter, r *http.Request, kind ContactType) {
	principal, ok := authz.PrincipalFromContext(r.Context())
	if !ok {
		httpapi.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Sign in to continue.")
		return
	}
	scope := ""
	if principal.CompanyRoles[r.PathValue("companyID")] == authz.RoleAgent {
		if kind != Customer {
			httpapi.WriteProblem(w, r, http.StatusForbidden, "Forbidden", "Agents cannot manage suppliers.")
			return
		}
		scope = principal.UserID
	}
	var input ContactUpdateInput
	if err := decodeContactBody(w, r, &input); err != nil {
		httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "The contact body is invalid.")
		return
	}
	key, ok := idempotencyKey(w, r)
	if !ok {
		return
	}
	contact, err := handler.service.Update(
		r.Context(), r.PathValue("companyID"), principal.UserID, kind,
		r.PathValue("contactID"), key, r.Header.Get("X-Request-ID"), scope, input,
	)
	if err != nil {
		handler.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpapi.WriteJSON(w, http.StatusOK, contact)
}

func (handler *HTTPHandler) writeError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrInvalidRequest):
		httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "The contact request is invalid.")
	case errors.Is(err, ErrNotFound):
		httpapi.WriteProblem(w, r, http.StatusNotFound, "Not Found", "The requested contact does not exist.")
	case errors.Is(err, ErrIdempotencyConflict):
		httpapi.WriteProblem(w, r, http.StatusConflict, "Conflict", "This idempotency key was already used for a different contact request.")
	default:
		slog.Error("contact request failed", "request_id", r.Header.Get("X-Request-ID"), "error", err)
		httpapi.WriteProblem(w, r, http.StatusInternalServerError,
			"Internal Server Error", "The contact request could not be completed.")
	}
}

func (handler *HTTPHandler) invalidQuery(w http.ResponseWriter, r *http.Request) {
	httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "The contact list query is invalid.")
}

func decodeContactBody(w http.ResponseWriter, r *http.Request, target any) error {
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

func singleQueryValue(values url.Values, key string) (string, error) {
	items, exists := values[key]
	if !exists {
		return "", nil
	}
	if len(items) != 1 {
		return "", errors.New("query parameter must occur once")
	}
	return strings.TrimSpace(items[0]), nil
}

func idempotencyKey(w http.ResponseWriter, r *http.Request) (string, bool) {
	values := r.Header.Values("Idempotency-Key")
	if len(values) != 1 || !validIdempotencyKey(values[0]) {
		httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Provide one valid idempotency key.")
		return "", false
	}
	return values[0], true
}
