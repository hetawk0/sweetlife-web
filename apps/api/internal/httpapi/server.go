package httpapi

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

const mutationDispatchTimeout = 8 * time.Second

type Database interface {
	Ping(context.Context) error
}

type APIHandlers struct {
	Auth          http.Handler
	Companies     http.Handler
	Contacts      http.Handler
	Accounting    http.Handler
	Products      http.Handler
	Inventory     http.Handler
	AgentStock    http.Handler
	AfterMutation func(context.Context) error
}

func NewServer(database Database, site http.Handler, routes APIHandlers) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/api/v1/healthz", methodHandler(http.MethodGet, liveness))
	mux.Handle("/api/v1/readyz", methodHandler(http.MethodGet, readiness(database)))
	if routes.Auth != nil {
		mux.Handle("/api/v1/auth", routes.Auth)
		mux.Handle("/api/v1/auth/", routes.Auth)
	} else {
		mux.HandleFunc("/api/v1/auth", authUnavailable)
		mux.HandleFunc("/api/v1/auth/", authUnavailable)
	}
	if routes.Companies != nil {
		mux.Handle("/api/v1/companies", routes.Companies)
		mux.Handle("/api/v1/companies/", routes.Companies)
	} else {
		mux.HandleFunc("/api/v1/companies", companiesUnavailable)
		mux.HandleFunc("/api/v1/companies/", companiesUnavailable)
	}
	if routes.Accounting != nil {
		mux.Handle("/api/v1/companies/{companyID}/accounts", routes.Accounting)
		mux.Handle("/api/v1/companies/{companyID}/accounts/export", routes.Accounting)
		mux.Handle("/api/v1/companies/{companyID}/accounts/{accountID}", routes.Accounting)
		mux.Handle("/api/v1/companies/{companyID}/accounts/bulk-status", routes.Accounting)
		mux.Handle("/api/v1/companies/{companyID}/journal-entries", routes.Accounting)
		mux.Handle("/api/v1/companies/{companyID}/journal-entries/{entryID}/reversals", routes.Accounting)
		mux.Handle("/api/v1/companies/{companyID}/reports/trial-balance", routes.Accounting)
	}
	if routes.Contacts != nil {
		mux.Handle("/api/v1/companies/{companyID}/customers", routes.Contacts)
		mux.Handle("/api/v1/companies/{companyID}/customers/{contactID}", routes.Contacts)
		mux.Handle("/api/v1/companies/{companyID}/suppliers", routes.Contacts)
		mux.Handle("/api/v1/companies/{companyID}/suppliers/{contactID}", routes.Contacts)
	}
	if routes.Products != nil {
		mux.Handle("/api/v1/companies/{companyID}/products", routes.Products)
		mux.Handle("/api/v1/companies/{companyID}/products/{productID}", routes.Products)
	}
	if routes.Inventory != nil {
		mux.Handle("/api/v1/companies/{companyID}/inventory/locations", routes.Inventory)
		mux.Handle("/api/v1/companies/{companyID}/inventory/balances", routes.Inventory)
		mux.Handle("/api/v1/companies/{companyID}/inventory/adjustments", routes.Inventory)
		mux.Handle("/api/v1/companies/{companyID}/inventory/adjustments/{adjustmentID}", routes.Inventory)
		mux.Handle("/api/v1/companies/{companyID}/inventory/adjustments/{adjustmentID}/approval", routes.Inventory)
		mux.Handle("/api/v1/companies/{companyID}/production-runs", routes.Inventory)
		mux.Handle("/api/v1/companies/{companyID}/production-runs/{runID}/approval", routes.Inventory)
	}
	if routes.AgentStock != nil {
		mux.Handle("/api/v1/companies/{companyID}/agents", routes.AgentStock)
		mux.Handle("/api/v1/companies/{companyID}/inventory/agent-issues", routes.AgentStock)
		mux.Handle("/api/v1/companies/{companyID}/inventory/agent-issues/{issueID}", routes.AgentStock)
		mux.Handle("/api/v1/companies/{companyID}/inventory/agent-issues/{issueID}/receipt", routes.AgentStock)
		mux.Handle("/api/v1/companies/{companyID}/inventory/agent-stock", routes.AgentStock)
	}
	mux.HandleFunc("/api", apiNotFound)
	mux.HandleFunc("/api/", apiNotFound)
	mux.Handle("/", site)

	var handler http.Handler = mux
	handler = mutationDispatchMiddleware(handler, routes.AfterMutation)
	return securityHeaders(requestIDMiddleware(handler))
}

func mutationDispatchMiddleware(next http.Handler, dispatch func(context.Context) error) http.Handler {
	if dispatch == nil {
		return next
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isAPIWrite(r) {
			next.ServeHTTP(w, r)
			return
		}

		response := newMutationResponseWriter(w)
		next.ServeHTTP(response, r)
		if response.statusCode != 0 && (response.statusCode < http.StatusOK || response.statusCode >= http.StatusMultipleChoices) {
			if err := response.flush(); err != nil {
				slog.Error("API mutation response flush failed", "request_id", requestID(r), "error", err)
			}
			return
		}
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), mutationDispatchTimeout)
		defer cancel()
		if err := dispatch(ctx); err != nil {
			slog.Error("API-triggered notification dispatch failed", "request_id", requestID(r), "error", err)
		}
		if err := response.flush(); err != nil {
			slog.Error("API mutation response flush failed", "request_id", requestID(r), "error", err)
		}
	})
}

type mutationResponseWriter struct {
	http.ResponseWriter
	header     http.Header
	statusCode int
	body       bytes.Buffer
}

func newMutationResponseWriter(writer http.ResponseWriter) *mutationResponseWriter {
	header := make(http.Header)
	for key, values := range writer.Header() {
		header[key] = append([]string(nil), values...)
	}
	return &mutationResponseWriter{ResponseWriter: writer, header: header}
}

func (w *mutationResponseWriter) Header() http.Header {
	return w.header
}

func (w *mutationResponseWriter) WriteHeader(statusCode int) {
	if w.statusCode != 0 {
		return
	}
	w.statusCode = statusCode
}

func (w *mutationResponseWriter) Write(body []byte) (int, error) {
	if w.statusCode == 0 {
		w.statusCode = http.StatusOK
	}
	return w.body.Write(body)
}

func (w *mutationResponseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *mutationResponseWriter) flush() error {
	destination := w.ResponseWriter.Header()
	for key := range destination {
		delete(destination, key)
	}
	for key, values := range w.header {
		destination[key] = append([]string(nil), values...)
	}
	statusCode := w.statusCode
	if statusCode == 0 {
		statusCode = http.StatusOK
	}
	w.ResponseWriter.WriteHeader(statusCode)
	if w.body.Len() == 0 {
		return nil
	}
	_, err := w.ResponseWriter.Write(w.body.Bytes())
	if err != nil {
		return errors.New("write buffered API mutation response")
	}
	return nil
}

func isAPIWrite(r *http.Request) bool {
	if !strings.HasPrefix(r.URL.Path, "/api/v1/") ||
		r.URL.Path == "/api/v1/healthz" || r.URL.Path == "/api/v1/readyz" {
		return false
	}
	switch r.Method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

func authUnavailable(w http.ResponseWriter, r *http.Request) {
	writeProblem(w, r, http.StatusServiceUnavailable, "Service Unavailable", "Authentication is not available until the database is configured.")
}

func companiesUnavailable(w http.ResponseWriter, r *http.Request) {
	writeProblem(w, r, http.StatusServiceUnavailable, "Service Unavailable", "Company services are not available until the database is configured.")
}

func liveness(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func readiness(database Database) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if database == nil {
			writeProblem(w, r, http.StatusServiceUnavailable, "Service Unavailable", "The database is not configured.")
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := database.Ping(ctx); err != nil {
			slog.Error("database readiness check failed", "request_id", requestID(r), "error", err)
			writeProblem(w, r, http.StatusServiceUnavailable, "Service Unavailable", "The database is unavailable.")
			return
		}

		writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
	}
}

func apiNotFound(w http.ResponseWriter, r *http.Request) {
	writeProblem(w, r, http.StatusNotFound, "Not Found", "The requested API resource does not exist.")
}

func methodHandler(method string, handler http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != method {
			w.Header().Set("Allow", method)
			writeProblem(w, r, http.StatusMethodNotAllowed, "Method Not Allowed", "The HTTP method is not supported for this resource.")
			return
		}
		handler(w, r)
	})
}
