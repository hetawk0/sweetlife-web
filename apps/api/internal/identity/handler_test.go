package identity

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/enochdongbo/sweetlife-web/apps/api/internal/auth"
)

func TestLoginRouteSetsSecureHttpOnlySessionCookies(t *testing.T) {
	if cookiePath != "/api/v1" {
		t.Fatalf("session cookies are scoped to %q; company routes require /api/v1", cookiePath)
	}
	passwordHash, err := auth.HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatalf("hash test password: %v", err)
	}
	store := &fakeAuthenticatorStore{
		user:        User{ID: "user-1", PasswordHash: passwordHash, IsActive: true},
		rateAllowed: true,
	}
	expiresAt := time.Now().Add(time.Hour)
	sessionStore := &fakeSessionStore{
		session: Session{ID: "session-1", UserID: "user-1", ExpiresAt: expiresAt},
	}
	sessions, err := NewSessionManager(sessionStore)
	if err != nil {
		t.Fatalf("create session manager: %v", err)
	}
	service, err := NewAuthService(store, sessions, nil, make([]byte, 32))
	if err != nil {
		t.Fatalf("create auth service: %v", err)
	}
	handler, err := NewHTTPHandler(service, sessions, "https://sweetlife.example")
	if err != nil {
		t.Fatalf("create auth handler: %v", err)
	}

	request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/sessions", strings.NewReader(
		`{"identifier":"owner@example.test","password":"correct horse battery staple"}`,
	))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "https://sweetlife.example")
	response := httptest.NewRecorder()
	handler.Routes().ServeHTTP(response, request)

	if response.Code != http.StatusCreated {
		t.Fatalf("login status = %d, want %d: %s", response.Code, http.StatusCreated, response.Body.String())
	}
	var result map[string]json.RawMessage
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode login response: %v", err)
	}
	if _, ok := result["session"]; !ok {
		t.Fatal("login response is missing session data")
	}
	for _, cookie := range response.Result().Cookies() {
		expectedPath := cookiePath
		if cookie.Name == csrfCookieName {
			expectedPath = "/"
		}
		if !cookie.Secure || cookie.Path != expectedPath || cookie.SameSite != http.SameSiteStrictMode {
			t.Fatalf("cookie has unsafe attributes: %#v", cookie)
		}
		if cookie.Name != csrfCookieName && !cookie.HttpOnly {
			t.Fatalf("%s cookie must be HttpOnly", cookie.Name)
		}
		if cookie.Name == csrfCookieName && cookie.HttpOnly {
			t.Fatal("CSRF cookie must be readable by the browser client")
		}
	}
}

func TestAuthMutationRejectsUnexpectedOrigin(t *testing.T) {
	t.Parallel()

	store := &fakeAuthenticatorStore{}
	sessions, _ := NewSessionManager(&fakeSessionStore{})
	service, err := NewAuthService(store, sessions, nil, make([]byte, 32))
	if err != nil {
		t.Fatalf("create auth service: %v", err)
	}
	handler, err := NewHTTPHandler(service, sessions, "https://sweetlife.example")
	if err != nil {
		t.Fatalf("create auth handler: %v", err)
	}

	request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/sessions", strings.NewReader(`{}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "https://attacker.example")
	response := httptest.NewRecorder()
	handler.Routes().ServeHTTP(response, request)

	if response.Code != http.StatusForbidden {
		t.Fatalf("unexpected origin status = %d, want %d", response.Code, http.StatusForbidden)
	}
}

func TestProfileMutationRequiresSessionAndCSRF(t *testing.T) {
	t.Parallel()

	accessToken, _, err := auth.NewOpaqueToken()
	if err != nil {
		t.Fatalf("create access token: %v", err)
	}
	sessionStore := &fakeSessionStore{session: Session{
		ID: "session-1", UserID: "user-1", CSRFTokenHash: make([]byte, 32),
	}}
	sessions, err := NewSessionManager(sessionStore)
	if err != nil {
		t.Fatalf("create session manager: %v", err)
	}
	authService, err := NewAuthService(&fakeAuthenticatorStore{}, sessions, nil, make([]byte, 32))
	if err != nil {
		t.Fatalf("create auth service: %v", err)
	}
	handler, err := NewHTTPHandler(authService, sessions, "https://sweetlife.example")
	if err != nil {
		t.Fatalf("create auth handler: %v", err)
	}

	request := httptest.NewRequest(http.MethodPatch, "/api/v1/auth/profile", strings.NewReader(
		`{"fullName":"Ada Lovelace"}`,
	))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "https://sweetlife.example")
	response := httptest.NewRecorder()
	handler.Routes().ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("profile update without a session returned %d, want 401", response.Code)
	}

	request = httptest.NewRequest(http.MethodPatch, "/api/v1/auth/profile", strings.NewReader(
		`{"fullName":"Ada Lovelace"}`,
	))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "https://sweetlife.example")
	request.AddCookie(&http.Cookie{Name: accessCookieName, Value: accessToken})
	response = httptest.NewRecorder()
	handler.Routes().ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("profile update without CSRF token returned %d, want 403", response.Code)
	}
}

func TestGoogleSignInStartsWithProtectedOAuthState(t *testing.T) {
	t.Parallel()

	store := &fakeAuthenticatorStore{}
	sessions, _ := NewSessionManager(&fakeSessionStore{})
	service, err := NewAuthService(store, sessions, nil, make([]byte, 32))
	if err != nil {
		t.Fatalf("create auth service: %v", err)
	}
	googleOAuth, err := auth.NewGoogleOAuth(auth.GoogleOAuthConfig{
		ClientID: "client-id", ClientSecret: "client-secret",
		RedirectURL: "https://sweetlife.example/api/v1/auth/google_oauth2/callback",
	})
	if err != nil {
		t.Fatalf("create Google OAuth client: %v", err)
	}
	handler, err := NewHTTPHandler(service, sessions, "https://sweetlife.example", googleOAuth)
	if err != nil {
		t.Fatalf("create auth handler: %v", err)
	}

	request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/google", strings.NewReader(
		`{"invitationToken":"invite-token"}`,
	))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "https://sweetlife.example")
	response := httptest.NewRecorder()
	handler.Routes().ServeHTTP(response, request)

	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "https://accounts.google.com/") {
		t.Fatalf("Google sign-in authorization response = %d / %q", response.Code, response.Body.String())
	}
	cookies := response.Result().Cookies()
	if len(cookies) != 4 {
		t.Fatalf("OAuth start set %d cookies, want state, verifier, nonce, and invitation", len(cookies))
	}
	for _, cookie := range cookies {
		if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteLaxMode ||
			cookie.Path != cookiePath || cookie.MaxAge > int((10*time.Minute).Seconds()) {
			t.Fatalf("OAuth cookie has unsafe attributes: %#v", cookie)
		}
	}
}
