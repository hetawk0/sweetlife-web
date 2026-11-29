package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hetawk0/sweetlife-web/apps/api/internal/website"
	"testing/fstest"
)

type fakeDatabase struct {
	err error
}

func (f fakeDatabase) Ping(context.Context) error {
	return f.err
}

func testServer(database Database) http.Handler {
	site := website.NewWithFS(fstest.MapFS{
		"pages/index.html": &fstest.MapFile{Data: []byte("<html>Sweet Life</html>")},
	})
	return NewServer(database, site, APIHandlers{})
}

func TestLivenessDoesNotRequireDatabase(t *testing.T) {
	t.Parallel()

	response := httptest.NewRecorder()
	testServer(nil).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/healthz", nil))

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, response.Code)
	}
	if response.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("expected JSON content type, got %q", response.Header().Get("Content-Type"))
	}
}

func TestReadinessReturnsProblemWhenDatabaseMissing(t *testing.T) {
	t.Parallel()

	response := httptest.NewRecorder()
	testServer(nil).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/readyz", nil))

	assertProblem(t, response, http.StatusServiceUnavailable)
}

func TestReadinessReturnsProblemWhenDatabasePingFails(t *testing.T) {
	t.Parallel()

	response := httptest.NewRecorder()
	testServer(fakeDatabase{err: errors.New("connection failed")}).ServeHTTP(
		response,
		httptest.NewRequest(http.MethodGet, "/api/v1/readyz", nil),
	)

	assertProblem(t, response, http.StatusServiceUnavailable)
}

func TestReadinessReturnsReadyWhenDatabasePingSucceeds(t *testing.T) {
	t.Parallel()

	response := httptest.NewRecorder()
	testServer(fakeDatabase{}).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/readyz", nil))

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, response.Code)
	}
}

func TestUnknownAPIPathUsesProblemResponse(t *testing.T) {
	t.Parallel()

	response := httptest.NewRecorder()
	testServer(nil).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/not-found", nil))

	assertProblem(t, response, http.StatusNotFound)
}

func TestAuthenticationIsUnavailableWithoutDatabase(t *testing.T) {
	t.Parallel()

	response := httptest.NewRecorder()
	testServer(nil).ServeHTTP(
		response,
		httptest.NewRequest(http.MethodPost, "/api/v1/auth/sessions", nil),
	)

	assertProblem(t, response, http.StatusServiceUnavailable)
}

func TestCompanyAdministrationIsUnavailableWithoutDatabase(t *testing.T) {
	t.Parallel()

	response := httptest.NewRecorder()
	testServer(nil).ServeHTTP(
		response,
		httptest.NewRequest(http.MethodGet, "/api/v1/companies/8ce86e1e-1a81-4f4c-9a7a-f488fabffb5a/members", nil),
	)

	assertProblem(t, response, http.StatusServiceUnavailable)
}

func TestAuthenticationHandlerReceivesVersionedAuthPath(t *testing.T) {
	t.Parallel()

	authHandler := http.StripPrefix("/api/v1/auth", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/sessions" {
			t.Errorf("authentication handler path = %q, want /sessions", r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	site := website.NewWithFS(fstest.MapFS{
		"pages/index.html": &fstest.MapFile{Data: []byte("<html>Sweet Life</html>")},
	})
	response := httptest.NewRecorder()
	NewServer(nil, site, APIHandlers{Auth: authHandler}).ServeHTTP(
		response,
		httptest.NewRequest(http.MethodPost, "/api/v1/auth/sessions", nil),
	)

	if response.Code != http.StatusNoContent {
		t.Fatalf("expected status %d, got %d", http.StatusNoContent, response.Code)
	}
}

func TestCompanyHandlerReceivesVersionedCompanyPath(t *testing.T) {
	t.Parallel()

	companyHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/companies/test/members" {
			t.Errorf("company handler path = %q, want /api/v1/companies/test/members", r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	site := website.NewWithFS(fstest.MapFS{
		"pages/index.html": &fstest.MapFile{Data: []byte("<html>Sweet Life</html>")},
	})
	response := httptest.NewRecorder()
	NewServer(nil, site, APIHandlers{Companies: companyHandler}).ServeHTTP(
		response,
		httptest.NewRequest(http.MethodGet, "/api/v1/companies/test/members", nil),
	)

	if response.Code != http.StatusNoContent {
		t.Fatalf("expected status %d, got %d", http.StatusNoContent, response.Code)
	}
}

func TestAccountingHandlerTakesPrecedenceOverCompanyFallback(t *testing.T) {
	t.Parallel()

	companyHandler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "company fallback", http.StatusNotFound)
	})
	accountingHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/companies/test/accounts" &&
			r.URL.Path != "/api/v1/companies/test/accounts/export" &&
			r.URL.Path != "/api/v1/companies/test/accounts/account-id" &&
			r.URL.Path != "/api/v1/companies/test/accounts/bulk-status" &&
			r.URL.Path != "/api/v1/companies/test/journal-entries/entry/reversals" {
			t.Errorf("accounting handler path = %q", r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	site := website.NewWithFS(fstest.MapFS{
		"pages/index.html": &fstest.MapFile{Data: []byte("<html>Sweet Life</html>")},
	})
	response := httptest.NewRecorder()
	NewServer(nil, site, APIHandlers{
		Companies:  companyHandler,
		Accounting: accountingHandler,
	}).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/companies/test/accounts", nil))

	if response.Code != http.StatusNoContent {
		t.Fatalf("expected accounting handler status %d, got %d", http.StatusNoContent, response.Code)
	}

	response = httptest.NewRecorder()
	NewServer(nil, site, APIHandlers{
		Companies:  companyHandler,
		Accounting: accountingHandler,
	}).ServeHTTP(response, httptest.NewRequest(
		http.MethodGet,
		"/api/v1/companies/test/accounts/export",
		nil,
	))
	if response.Code != http.StatusNoContent {
		t.Fatalf("expected account export status %d, got %d", http.StatusNoContent, response.Code)
	}

	response = httptest.NewRecorder()
	NewServer(nil, site, APIHandlers{
		Companies:  companyHandler,
		Accounting: accountingHandler,
	}).ServeHTTP(response, httptest.NewRequest(
		http.MethodPut,
		"/api/v1/companies/test/accounts/account-id",
		nil,
	))
	if response.Code != http.StatusNoContent {
		t.Fatalf("expected account update status %d, got %d", http.StatusNoContent, response.Code)
	}

	response = httptest.NewRecorder()
	NewServer(nil, site, APIHandlers{
		Companies:  companyHandler,
		Accounting: accountingHandler,
	}).ServeHTTP(response, httptest.NewRequest(
		http.MethodPost,
		"/api/v1/companies/test/accounts/bulk-status",
		nil,
	))
	if response.Code != http.StatusNoContent {
		t.Fatalf("expected bulk account status handler %d, got %d", http.StatusNoContent, response.Code)
	}

	response = httptest.NewRecorder()
	NewServer(nil, site, APIHandlers{
		Companies:  companyHandler,
		Accounting: accountingHandler,
	}).ServeHTTP(response, httptest.NewRequest(
		http.MethodPost,
		"/api/v1/companies/test/journal-entries/entry/reversals",
		nil,
	))
	if response.Code != http.StatusNoContent {
		t.Fatalf("expected accounting reversal handler status %d, got %d", http.StatusNoContent, response.Code)
	}
}

func TestProductHandlersTakePrecedenceOverCompanyFallback(t *testing.T) {
	t.Parallel()

	companyHandler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "company fallback", http.StatusNotFound)
	})
	productHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/companies/test/products" &&
			r.URL.Path != "/api/v1/companies/test/products/product-id" {
			t.Errorf("product handler path = %q", r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	site := website.NewWithFS(fstest.MapFS{
		"pages/index.html": &fstest.MapFile{Data: []byte("<html>Sweet Life</html>")},
	})
	for _, test := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/v1/companies/test/products"},
		{http.MethodPut, "/api/v1/companies/test/products/product-id"},
	} {
		response := httptest.NewRecorder()
		NewServer(nil, site, APIHandlers{
			Companies: companyHandler,
			Products:  productHandler,
		}).ServeHTTP(response, httptest.NewRequest(test.method, test.path, nil))
		if response.Code != http.StatusNoContent {
			t.Fatalf("product route %s %s status = %d", test.method, test.path, response.Code)
		}
	}
}

func TestContactHandlersTakePrecedenceOverCompanyFallback(t *testing.T) {
	t.Parallel()

	companyHandler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "company fallback", http.StatusNotFound)
	})
	contactHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/companies/test/customers" &&
			r.URL.Path != "/api/v1/companies/test/customers/contact-id" &&
			r.URL.Path != "/api/v1/companies/test/suppliers" &&
			r.URL.Path != "/api/v1/companies/test/suppliers/contact-id" {
			t.Errorf("contact handler path = %q", r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	site := website.NewWithFS(fstest.MapFS{
		"pages/index.html": &fstest.MapFile{Data: []byte("<html>Sweet Life</html>")},
	})
	for _, test := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/v1/companies/test/customers"},
		{http.MethodPost, "/api/v1/companies/test/customers"},
		{http.MethodPut, "/api/v1/companies/test/customers/contact-id"},
		{http.MethodGet, "/api/v1/companies/test/suppliers"},
		{http.MethodPost, "/api/v1/companies/test/suppliers"},
		{http.MethodPut, "/api/v1/companies/test/suppliers/contact-id"},
	} {
		response := httptest.NewRecorder()
		NewServer(nil, site, APIHandlers{
			Companies: companyHandler,
			Contacts:  contactHandler,
		}).ServeHTTP(response, httptest.NewRequest(test.method, test.path, nil))
		if response.Code != http.StatusNoContent {
			t.Fatalf("contact route %s %s status = %d", test.method, test.path, response.Code)
		}
	}
}

func TestInventoryHandlersTakePrecedenceOverCompanyFallback(t *testing.T) {
	t.Parallel()

	companyHandler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "company fallback", http.StatusNotFound)
	})
	inventoryHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Inventory-Path", r.URL.Path)
		w.WriteHeader(http.StatusNoContent)
	})
	site := website.NewWithFS(fstest.MapFS{
		"pages/index.html": &fstest.MapFile{Data: []byte("<html>Sweet Life</html>")},
	})
	for _, test := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/v1/companies/test/inventory/locations"},
		{http.MethodPost, "/api/v1/companies/test/inventory/locations"},
		{http.MethodGet, "/api/v1/companies/test/inventory/balances"},
		{http.MethodGet, "/api/v1/companies/test/inventory/adjustments"},
		{http.MethodPost, "/api/v1/companies/test/inventory/adjustments"},
		{http.MethodGet, "/api/v1/companies/test/inventory/adjustments/adjustment-id"},
		{http.MethodPost, "/api/v1/companies/test/inventory/adjustments/adjustment-id/approval"},
		{http.MethodGet, "/api/v1/companies/test/agents"},
		{http.MethodGet, "/api/v1/companies/test/inventory/agent-issues"},
		{http.MethodPost, "/api/v1/companies/test/inventory/agent-issues"},
		{http.MethodGet, "/api/v1/companies/test/inventory/agent-issues/issue-id"},
		{http.MethodPost, "/api/v1/companies/test/inventory/agent-issues/issue-id/receipt"},
		{http.MethodGet, "/api/v1/companies/test/inventory/agent-stock"},
		{http.MethodGet, "/api/v1/companies/test/production-runs"},
		{http.MethodPost, "/api/v1/companies/test/production-runs"},
		{http.MethodPost, "/api/v1/companies/test/production-runs/run-id/approval"},
	} {
		response := httptest.NewRecorder()
		NewServer(nil, site, APIHandlers{
			Companies:  companyHandler,
			Inventory:  inventoryHandler,
			AgentStock: inventoryHandler,
		}).ServeHTTP(response, httptest.NewRequest(test.method, test.path, nil))
		if response.Code != http.StatusNoContent || response.Header().Get("X-Inventory-Path") != test.path {
			t.Fatalf("inventory route %s %s status = %d", test.method, test.path, response.Code)
		}
	}
}

func TestMutationHookRunsOnlyAfterAPIWriteRequests(t *testing.T) {
	var dispatches int
	response := &commitTrackingResponseWriter{header: make(http.Header)}
	requestContext, cancelRequest := context.WithCancel(context.Background())
	defer cancelRequest()
	authHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/auth/sessions" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("X-Reset-Queued", "true")
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte("accepted"))
		cancelRequest()
	})
	site := website.NewWithFS(fstest.MapFS{
		"pages/index.html": &fstest.MapFile{Data: []byte("<html>Sweet Life</html>")},
	})
	server := NewServer(nil, site, APIHandlers{
		Auth: authHandler,
		AfterMutation: func(ctx context.Context) error {
			if response.statusCode != 0 || response.body.Len() != 0 {
				t.Error("API mutation response was written before notification dispatch")
			}
			if err := ctx.Err(); err != nil {
				t.Errorf("notification dispatch context was canceled with the client request: %v", err)
			}
			dispatches++
			return nil
		},
	})

	request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/sessions", nil).WithContext(requestContext)
	server.ServeHTTP(response, request)
	if response.statusCode != http.StatusAccepted || response.body.String() != "accepted" ||
		response.header.Get("X-Reset-Queued") != "true" || dispatches != 1 {
		t.Fatalf("write request: status=%d dispatches=%d, want status=%d dispatches=1",
			response.statusCode, dispatches, http.StatusAccepted)
	}

	server.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/api/v1/auth/not-found", nil))
	server.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v1/auth/sessions", nil))
	server.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/api/v1/healthz", nil))
	if dispatches != 1 {
		t.Fatalf("failed, read, and health requests dispatched %d times, want 1", dispatches)
	}
}

type commitTrackingResponseWriter struct {
	header     http.Header
	statusCode int
	body       bytes.Buffer
}

func (w *commitTrackingResponseWriter) Header() http.Header {
	return w.header
}

func (w *commitTrackingResponseWriter) WriteHeader(statusCode int) {
	if w.statusCode == 0 {
		w.statusCode = statusCode
	}
}

func (w *commitTrackingResponseWriter) Write(body []byte) (int, error) {
	if w.statusCode == 0 {
		w.statusCode = http.StatusOK
	}
	return w.body.Write(body)
}

func TestHealthEndpointRejectsUnsupportedMethod(t *testing.T) {
	t.Parallel()

	response := httptest.NewRecorder()
	testServer(nil).ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/v1/healthz", nil))

	assertProblem(t, response, http.StatusMethodNotAllowed)
	if response.Header().Get("Allow") != http.MethodGet {
		t.Fatalf("expected Allow header to be GET, got %q", response.Header().Get("Allow"))
	}
}

func assertProblem(t *testing.T, response *httptest.ResponseRecorder, status int) {
	t.Helper()

	if response.Code != status {
		t.Fatalf("expected status %d, got %d", status, response.Code)
	}
	if response.Header().Get("Content-Type") != "application/problem+json" {
		t.Fatalf("expected problem content type, got %q", response.Header().Get("Content-Type"))
	}

	var problem Problem
	if err := json.Unmarshal(response.Body.Bytes(), &problem); err != nil {
		t.Fatalf("decode problem response: %v", err)
	}
	if problem.RequestID == "" || response.Header().Get("X-Request-ID") != problem.RequestID {
		t.Fatalf("problem request ID %q does not match response header %q", problem.RequestID, response.Header().Get("X-Request-ID"))
	}
}
