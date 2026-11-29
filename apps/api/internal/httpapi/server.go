package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"
)

type Database interface {
	Ping(context.Context) error
}

type APIHandlers struct {
	Auth      http.Handler
	Companies http.Handler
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
	mux.HandleFunc("/api", apiNotFound)
	mux.HandleFunc("/api/", apiNotFound)
	mux.Handle("/", site)

	return securityHeaders(requestIDMiddleware(mux))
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
