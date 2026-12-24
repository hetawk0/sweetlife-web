package website

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

func TestHandlerServesAssetsAndApplicationFallback(t *testing.T) {
	t.Parallel()

	handler := NewWithFS(fstest.MapFS{
		"pages/index.html":                       &fstest.MapFile{Data: []byte("<html>app</html>")},
		"pages/200.html":                         &fstest.MapFile{Data: []byte("<html>shell</html>")},
		"pages/about.html":                       &fstest.MapFile{Data: []byte("<html>about</html>")},
		"pages/reports/index.html":               &fstest.MapFile{Data: []byte("<html>reports</html>")},
		"assets/favicon.ico":                     &fstest.MapFile{Data: []byte("icon")},
		"assets/logo.webp":                       &fstest.MapFile{Data: []byte("image")},
		"assets/_app/immutable/app.js":           &fstest.MapFile{Data: []byte("export {};")},
		"assets/_app/immutable/app.js.map":       &fstest.MapFile{Data: []byte("{}")},
		"assets/_app/immutable/chunks/shared.js": &fstest.MapFile{Data: []byte("export {};")},
	})

	tests := []struct {
		name            string
		path            string
		wantStatus      int
		wantContentType string
		wantBody        string
	}{
		{name: "root page", path: "/", wantStatus: http.StatusOK, wantContentType: "text/html; charset=utf-8", wantBody: "<html>app</html>"},
		{name: "prerendered flat page", path: "/about", wantStatus: http.StatusOK, wantContentType: "text/html; charset=utf-8", wantBody: "<html>about</html>"},
		{name: "prerendered page", path: "/reports", wantStatus: http.StatusOK, wantContentType: "text/html; charset=utf-8", wantBody: "<html>reports</html>"},
		{name: "spa route", path: "/users/active", wantStatus: http.StatusOK, wantContentType: "text/html; charset=utf-8", wantBody: "<html>shell</html>"},
		{name: "contacts workspace route", path: "/contacts", wantStatus: http.StatusOK, wantContentType: "text/html; charset=utf-8", wantBody: "<html>shell</html>"},
		{name: "static asset", path: "/favicon.ico", wantStatus: http.StatusOK, wantBody: "icon"},
		{name: "webp asset", path: "/logo.webp", wantStatus: http.StatusOK, wantContentType: "image/webp", wantBody: "image"},
		{name: "missing asset", path: "/missing.js", wantStatus: http.StatusNotFound},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, test.path, nil))
			if response.Code != test.wantStatus {
				t.Fatalf("got status %d and body %q, want status %d and body %q",
					response.Code, response.Body.String(), test.wantStatus, test.wantBody)
			}
			if test.wantBody != "" && response.Body.String() != test.wantBody {
				t.Fatalf("got body %q, want %q", response.Body.String(), test.wantBody)
			}
			if test.wantContentType != "" && response.Header().Get("Content-Type") != test.wantContentType {
				t.Fatalf("got content type %q, want %q", response.Header().Get("Content-Type"), test.wantContentType)
			}
		})
	}
}

func TestHandlerRejectsUnsupportedMethod(t *testing.T) {
	t.Parallel()

	handler := NewWithFS(fstest.MapFS{"pages/index.html": &fstest.MapFile{Data: []byte("app")}})
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/", nil))

	if response.Code != http.StatusMethodNotAllowed || response.Header().Get("Allow") != "GET, HEAD" {
		t.Fatalf("expected 405 and Allow header, got %d and %q", response.Code, response.Header().Get("Allow"))
	}
}

func TestHandlerRedirectsTrailingSlashToCanonicalPath(t *testing.T) {
	t.Parallel()

	handler := NewWithFS(fstest.MapFS{"pages/about.html": &fstest.MapFile{Data: []byte("about")}})
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/about/?source=campaign", nil))

	if response.Code != http.StatusPermanentRedirect || response.Header().Get("Location") != "/about?source=campaign" {
		t.Fatalf("got status %d and location %q, want 308 to /about?source=campaign",
			response.Code, response.Header().Get("Location"))
	}
}

func TestHandlerKeepsApplicationShellOutOfSearch(t *testing.T) {
	t.Parallel()

	handler := NewWithFS(fstest.MapFS{
		"pages/index.html": &fstest.MapFile{Data: []byte("home")},
		"pages/200.html":   &fstest.MapFile{Data: []byte("shell")},
	})
	for path, want := range map[string]string{"/": "", "/dashboard": "noindex"} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if got := response.Header().Get("X-Robots-Tag"); got != want {
			t.Fatalf("%s: got X-Robots-Tag %q, want %q", path, got, want)
		}
	}
}
