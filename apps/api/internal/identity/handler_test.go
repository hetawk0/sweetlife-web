package identity

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/hetawk0/sweetlife-web/apps/api/internal/auth"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/notifications"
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

func TestPasswordValidationErrorsReturnHelpfulBadRequest(t *testing.T) {
	tests := []struct {
		name   string
		err    error
		detail string
	}{
		{
			name:   "too short",
			err:    auth.ErrPasswordTooShort,
			detail: "Choose a password with at least 8 characters.",
		},
		{
			name:   "too long",
			err:    auth.ErrPasswordTooLong,
			detail: "Choose a password with 128 characters or fewer.",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/password", nil)
			(&HTTPHandler{}).writeError(response, request, test.err)
			if response.Code != http.StatusBadRequest {
				t.Fatalf("password validation status = %d, want %d", response.Code, http.StatusBadRequest)
			}
			if !strings.Contains(response.Body.String(), test.detail) {
				t.Fatalf("password validation response %q does not explain the requirement", response.Body.String())
			}
		})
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

func TestMFAEmailBackupRoutesRequireChallengeAndRequestCode(t *testing.T) {
	t.Parallel()

	store := &fakeAuthenticatorStore{
		challenge: Challenge{
			UserID: "super-admin-1", Purpose: ChallengeMFAlogin,
		},
		mfaEmailOptions: MFAEmailOptions{Available: true},
	}
	sessions, err := NewSessionManager(&fakeSessionStore{})
	if err != nil {
		t.Fatalf("create session manager: %v", err)
	}
	service, err := NewAuthService(store, sessions, make([]byte, 32), make([]byte, 32))
	if err != nil {
		t.Fatalf("create auth service: %v", err)
	}
	handler, err := NewHTTPHandler(service, sessions, "https://sweetlife.example")
	if err != nil {
		t.Fatalf("create auth handler: %v", err)
	}
	challengeToken, _, err := auth.NewOpaqueToken()
	if err != nil {
		t.Fatalf("create MFA challenge: %v", err)
	}

	request := httptest.NewRequest(http.MethodGet, "/api/v1/auth/mfa/options", nil)
	request.AddCookie(&http.Cookie{Name: challengeCookieName, Value: challengeToken})
	response := httptest.NewRecorder()
	handler.Routes().ServeHTTP(response, request)
	if response.Code != http.StatusOK ||
		!strings.Contains(response.Body.String(), `"emailCodeAvailable":true`) {
		t.Fatalf("MFA options response = %d / %s", response.Code, response.Body.String())
	}

	request = httptest.NewRequest(http.MethodPost, "/api/v1/auth/mfa/email-codes", nil)
	request.Header.Set("Origin", "https://sweetlife.example")
	request.AddCookie(&http.Cookie{Name: challengeCookieName, Value: challengeToken})
	response = httptest.NewRecorder()
	handler.Routes().ServeHTTP(response, request)
	if response.Code != http.StatusAccepted ||
		!strings.Contains(response.Body.String(), `"emailCodeRequested":true`) {
		t.Fatalf("MFA email request response = %d / %s", response.Code, response.Body.String())
	}
	if store.mfaEmailQueued != 1 {
		t.Fatalf("email code queued %d times, want exactly once", store.mfaEmailQueued)
	}
}

func TestCurrentEmailVerificationLinkRouteUsesSingleUseToken(t *testing.T) {
	t.Parallel()

	store := &fakeAccountStore{}
	payloadCipher, err := notifications.NewPayloadCipher(make([]byte, 32))
	if err != nil {
		t.Fatalf("create email payload cipher: %v", err)
	}
	sessions, err := NewSessionManager(&fakeSessionStore{})
	if err != nil {
		t.Fatalf("create session manager: %v", err)
	}
	authService, err := NewAuthService(
		&fakeAuthenticatorStore{rateAllowed: true}, sessions, nil, make([]byte, 32),
	)
	if err != nil {
		t.Fatalf("create auth service: %v", err)
	}
	accounts, err := NewAccountService(
		store, authService, true, payloadCipher, "https://sweetlife.example",
	)
	if err != nil {
		t.Fatalf("create account service: %v", err)
	}
	handler, err := NewHTTPHandler(authService, sessions, "https://sweetlife.example")
	if err != nil {
		t.Fatalf("create auth handler: %v", err)
	}
	handler.SetAccountService(accounts)
	token, tokenHash, err := auth.NewOpaqueToken()
	if err != nil {
		t.Fatalf("create email verification token: %v", err)
	}
	request := httptest.NewRequest(
		http.MethodPost, "/api/v1/auth/email-verifications/verify",
		strings.NewReader(`{"token":"`+token+`"}`),
	)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "https://sweetlife.example")
	response := httptest.NewRecorder()
	handler.Routes().ServeHTTP(response, request)

	if response.Code != http.StatusNoContent ||
		string(store.completedVerificationHash) != string(tokenHash[:]) {
		t.Fatalf("email verification link response = %d / %s", response.Code, response.Body.String())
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

func TestMFASettingsArePerAccountAndGlobalPolicyRouteIsRemoved(t *testing.T) {
	t.Parallel()

	accessToken, _, err := auth.NewOpaqueToken()
	if err != nil {
		t.Fatalf("create access token: %v", err)
	}
	store := &fakeAuthenticatorStore{
		userByID: User{ID: "user-1", IsActive: true, MFAEnabled: true},
	}
	sessions, err := NewSessionManager(&fakeSessionStore{session: Session{
		ID: "session-1", UserID: "user-1", PlatformRole: "user",
	}})
	if err != nil {
		t.Fatalf("create session manager: %v", err)
	}
	authService, err := NewAuthService(store, sessions, make([]byte, 32), make([]byte, 32))
	if err != nil {
		t.Fatalf("create auth service: %v", err)
	}
	handler, err := NewHTTPHandler(authService, sessions, "https://sweetlife.example")
	if err != nil {
		t.Fatalf("create auth handler: %v", err)
	}

	request := httptest.NewRequest(http.MethodGet, "/api/v1/auth/mfa", nil)
	request.AddCookie(&http.Cookie{Name: accessCookieName, Value: accessToken})
	response := httptest.NewRecorder()
	handler.Routes().ServeHTTP(response, request)
	if response.Code != http.StatusOK ||
		!strings.Contains(response.Body.String(), `"enabled":true`) ||
		!strings.Contains(response.Body.String(), `"emailBackupAvailable":false`) ||
		!strings.Contains(response.Body.String(), `"emailBackupEnabled":false`) {
		t.Fatalf("per-account MFA status response = %d / %s", response.Code, response.Body.String())
	}

	request = httptest.NewRequest(http.MethodGet, "/api/v1/auth/system/security-settings", nil)
	request.AddCookie(&http.Cookie{Name: accessCookieName, Value: accessToken})
	response = httptest.NewRecorder()
	handler.Routes().ServeHTTP(response, request)
	if response.Code != http.StatusNotFound {
		t.Fatalf("legacy system MFA policy route returned %d, want 404", response.Code)
	}
}

func TestSuperAdminCanExplicitlyEnableEmailMFABackup(t *testing.T) {
	t.Parallel()

	const password = "correct horse battery staple"
	passwordHash, err := auth.HashPassword(password)
	if err != nil {
		t.Fatalf("hash test password: %v", err)
	}
	accessToken, _, err := auth.NewOpaqueToken()
	if err != nil {
		t.Fatalf("create access token: %v", err)
	}
	csrfToken, csrfHash, err := auth.NewOpaqueToken()
	if err != nil {
		t.Fatalf("create CSRF token: %v", err)
	}
	now := time.Now().UTC()
	store := &fakeAuthenticatorStore{
		userByID: User{
			ID: "admin-1", PasswordHash: passwordHash, PlatformRole: "super_admin",
			IsActive: true, MFAEnabled: true,
		},
		mfaAccountSettings: MFAAccountSettings{EmailBackupAvailable: true},
		rateAllowed:        true,
	}
	sessions, err := NewSessionManager(&fakeSessionStore{session: Session{
		ID: "session-1", UserID: "admin-1", CreatedAt: now, CSRFTokenHash: csrfHash[:],
	}})
	if err != nil {
		t.Fatalf("create session manager: %v", err)
	}
	authService, err := NewAuthService(store, sessions, make([]byte, 32), make([]byte, 32))
	if err != nil {
		t.Fatalf("create auth service: %v", err)
	}
	accounts, err := NewAccountService(
		&fakeAccountStore{}, authService, false, nil, "https://sweetlife.example",
	)
	if err != nil {
		t.Fatalf("create account service: %v", err)
	}
	handler, err := NewHTTPHandler(authService, sessions, "https://sweetlife.example")
	if err != nil {
		t.Fatalf("create auth handler: %v", err)
	}
	handler.SetAccountService(accounts)

	request := httptest.NewRequest(http.MethodPut, "/api/v1/auth/mfa/email-backup", strings.NewReader(
		`{"enabled":true,"currentPassword":"`+password+`"}`,
	))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "https://sweetlife.example")
	request.Header.Set("X-CSRF-Token", csrfToken)
	request.AddCookie(&http.Cookie{Name: accessCookieName, Value: accessToken})
	request.AddCookie(&http.Cookie{Name: csrfCookieName, Value: csrfToken})
	response := httptest.NewRecorder()
	handler.Routes().ServeHTTP(response, request)

	if response.Code != http.StatusOK ||
		!strings.Contains(response.Body.String(), `"emailBackupAvailable":true`) ||
		!strings.Contains(response.Body.String(), `"emailBackupEnabled":true`) {
		t.Fatalf("enable email backup response = %d / %s", response.Code, response.Body.String())
	}
}

func TestMFAEnrollmentRoutesRequireAccountSessionAndReturnRecoveryCodes(t *testing.T) {
	t.Parallel()

	const password = "correct horse battery staple"
	passwordHash, err := auth.HashPassword(password)
	if err != nil {
		t.Fatalf("hash test password: %v", err)
	}
	accessToken, _, err := auth.NewOpaqueToken()
	if err != nil {
		t.Fatalf("create access token: %v", err)
	}
	csrfToken, csrfHash, err := auth.NewOpaqueToken()
	if err != nil {
		t.Fatalf("create CSRF token: %v", err)
	}
	now := time.Now().UTC()
	store := &fakeAuthenticatorStore{
		userByID:    User{ID: "user-1", PasswordHash: passwordHash, IsActive: true},
		rateAllowed: true,
	}
	sessionStore := &fakeSessionStore{session: Session{
		ID: "session-1", UserID: "user-1", CreatedAt: now, CSRFTokenHash: csrfHash[:],
	}}
	sessions, err := NewSessionManager(sessionStore)
	if err != nil {
		t.Fatalf("create session manager: %v", err)
	}
	authService, err := NewAuthService(
		store, sessions, []byte("01234567890123456789012345678901"), make([]byte, 32),
	)
	if err != nil {
		t.Fatalf("create auth service: %v", err)
	}
	accounts, err := NewAccountService(&fakeAccountStore{}, authService, false, nil, "https://sweetlife.example")
	if err != nil {
		t.Fatalf("create account service: %v", err)
	}
	handler, err := NewHTTPHandler(authService, sessions, "https://sweetlife.example")
	if err != nil {
		t.Fatalf("create auth handler: %v", err)
	}
	handler.SetAccountService(accounts)

	request := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/auth/mfa/enrollments",
		strings.NewReader(`{"currentPassword":"`+password+`"}`),
	)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "https://sweetlife.example")
	request.Header.Set("X-CSRF-Token", csrfToken)
	request.AddCookie(&http.Cookie{Name: accessCookieName, Value: accessToken})
	request.AddCookie(&http.Cookie{Name: csrfCookieName, Value: csrfToken})
	response := httptest.NewRecorder()
	handler.Routes().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("start MFA enrollment response = %d / %s", response.Code, response.Body.String())
	}
	var enrollment TOTPEnrollment
	if err := json.Unmarshal(response.Body.Bytes(), &enrollment); err != nil {
		t.Fatalf("decode MFA enrollment: %v", err)
	}

	request = httptest.NewRequest(
		http.MethodPost,
		"/api/v1/auth/mfa/enrollments/confirm",
		strings.NewReader(`{"code":"`+testTOTPCode(t, enrollment.Secret, now)+`"}`),
	)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "https://sweetlife.example")
	request.Header.Set("X-CSRF-Token", csrfToken)
	request.AddCookie(&http.Cookie{Name: accessCookieName, Value: accessToken})
	request.AddCookie(&http.Cookie{Name: csrfCookieName, Value: csrfToken})
	response = httptest.NewRecorder()
	handler.Routes().ServeHTTP(response, request)
	if response.Code != http.StatusCreated || !strings.Contains(response.Body.String(), `"enabled":true`) ||
		!strings.Contains(response.Body.String(), `"recoveryCodes"`) {
		t.Fatalf("confirm MFA enrollment response = %d / %s", response.Code, response.Body.String())
	}
}

func TestBusinessSetupRoutesGetAndInitializeWorkspace(t *testing.T) {
	t.Parallel()

	accessToken, _, err := auth.NewOpaqueToken()
	if err != nil {
		t.Fatalf("create access token: %v", err)
	}
	csrfToken, csrfHash, err := auth.NewOpaqueToken()
	if err != nil {
		t.Fatalf("create CSRF token: %v", err)
	}
	sessionStore := &fakeSessionStore{session: Session{
		ID: "session-1", UserID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
		PlatformRole: "super_admin", CSRFTokenHash: csrfHash[:],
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
	setupStore := &fakeBusinessSetupStore{}
	setupService, err := NewBusinessSetupService(setupStore)
	if err != nil {
		t.Fatalf("create business setup service: %v", err)
	}
	handler.SetBusinessSetupService(setupService)

	request := httptest.NewRequest(http.MethodGet, "/api/v1/auth/system/business-setup", nil)
	request.AddCookie(&http.Cookie{Name: accessCookieName, Value: accessToken})
	response := httptest.NewRecorder()
	handler.Routes().ServeHTTP(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"configured":false`) {
		t.Fatalf("initial setup state = %d / %s", response.Code, response.Body.String())
	}

	request = httptest.NewRequest(
		http.MethodPut,
		"/api/v1/auth/system/business-setup",
		strings.NewReader(`{"groupName":"Sweet Life Group of Company","companyName":"Sweet Life Mineral Water","baseCurrency":"USD","financialYearStartMonth":1,"financialYearStartDay":1}`),
	)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "https://sweetlife.example")
	request.Header.Set("X-CSRF-Token", csrfToken)
	request.AddCookie(&http.Cookie{Name: accessCookieName, Value: accessToken})
	request.AddCookie(&http.Cookie{Name: csrfCookieName, Value: csrfToken})
	response = httptest.NewRecorder()
	handler.Routes().ServeHTTP(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"configured":true`) {
		t.Fatalf("save business setup = %d / %s", response.Code, response.Body.String())
	}
	if setupStore.initCalls != 1 || setupStore.actorID != "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa" {
		t.Fatalf("business setup store calls = %d, actor = %q", setupStore.initCalls, setupStore.actorID)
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
