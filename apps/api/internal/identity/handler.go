package identity

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/hetawk0/sweetlife-web/apps/api/internal/auth"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/authz"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/httpapi"
)

const (
	accessCookieName    = "sl_access"
	refreshCookieName   = "sl_refresh"
	csrfCookieName      = "sl_csrf"
	challengeCookieName = "sl_mfa_challenge"
	oauthStateCookie    = "sl_google_state"
	oauthVerifierCookie = "sl_google_verifier"
	oauthNonceCookie    = "sl_google_nonce"
	invitationCookie    = "sl_invitation"
	cookiePath          = "/api/v1"
	maxAuthBodyBytes    = 16 * 1024
)

type HTTPHandler struct {
	authService *AuthService
	sessions    *SessionManager
	origin      string
	secure      bool
	googleOAuth *auth.GoogleOAuth
	accounts    *AccountService
	setup       *BusinessSetupService
	members     *MemberService
}

func NewHTTPHandler(
	authService *AuthService,
	sessions *SessionManager,
	appOrigin string,
	googleOAuth ...*auth.GoogleOAuth,
) (*HTTPHandler, error) {
	if authService == nil || sessions == nil {
		return nil, errors.New("authentication services are required")
	}
	parsed, err := url.Parse(appOrigin)
	if err != nil || parsed.Host == "" || parsed.User != nil ||
		parsed.RawQuery != "" || parsed.Fragment != "" ||
		(parsed.Scheme != "https" && parsed.Scheme != "http") {
		return nil, errors.New("application origin is invalid")
	}
	handler := &HTTPHandler{
		authService: authService,
		sessions:    sessions,
		origin:      parsed.Scheme + "://" + parsed.Host,
		secure:      parsed.Scheme == "https",
	}
	if len(googleOAuth) > 0 {
		handler.googleOAuth = googleOAuth[0]
	}
	return handler, nil
}

func (handler *HTTPHandler) SetAccountService(accounts *AccountService) {
	handler.accounts = accounts
}

func (handler *HTTPHandler) SetBusinessSetupService(setup *BusinessSetupService) {
	handler.setup = setup
}

func (handler *HTTPHandler) SetMemberService(members *MemberService) {
	handler.members = members
}

func (handler *HTTPHandler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /google", handler.beginGoogleOAuth)
	mux.HandleFunc("POST /google", handler.beginGoogleOAuth)
	mux.HandleFunc("GET /google_oauth2/callback", handler.completeGoogleOAuth)
	mux.HandleFunc("POST /companies/{companyID}/invitations", handler.createInvitation)
	mux.HandleFunc("POST /invitations/accept", handler.acceptInvitation)
	mux.HandleFunc("PATCH /profile", handler.updateProfile)
	mux.HandleFunc("PUT /password", handler.changePassword)
	mux.HandleFunc("POST /email-changes", handler.requestEmailChange)
	mux.HandleFunc("POST /email-changes/verify", handler.completeEmailChange)
	mux.HandleFunc("POST /email-verifications", handler.requestEmailVerification)
	mux.HandleFunc("POST /email-verifications/code", handler.verifyEmailCode)
	mux.HandleFunc("POST /email-verifications/verify", handler.completeEmailVerification)
	mux.HandleFunc("GET /system/business-setup", handler.getBusinessSetup)
	mux.HandleFunc("PUT /system/business-setup", handler.initializeBusinessSetup)
	mux.HandleFunc("GET /system/companies", handler.listSystemCompanies)
	mux.HandleFunc("POST /password-resets", handler.requestPasswordReset)
	mux.HandleFunc("POST /password-resets/complete", handler.completePasswordReset)
	mux.HandleFunc("POST /sessions", handler.createSession)
	mux.HandleFunc("GET /mfa", handler.getMFASettings)
	mux.HandleFunc("POST /mfa/enrollments", handler.startMFAEnrollment)
	mux.HandleFunc("POST /mfa/enrollments/confirm", handler.confirmMFAEnrollment)
	mux.HandleFunc("DELETE /mfa", handler.disableMFA)
	mux.HandleFunc("PUT /mfa/email-backup", handler.setMFAEmailBackup)
	mux.HandleFunc("GET /mfa/options", handler.mfaOptions)
	mux.HandleFunc("POST /mfa/email-codes", handler.requestMFAEmailCode)
	mux.HandleFunc("POST /mfa/email-codes/verify", handler.verifyMFAEmailCode)
	mux.HandleFunc("POST /mfa/challenges", handler.verifyMFA)
	mux.HandleFunc("POST /tokens", handler.refreshSession)
	mux.HandleFunc("GET /session", handler.currentSession)
	mux.HandleFunc("GET /sessions", handler.listSessions)
	mux.HandleFunc("DELETE /sessions/{sessionID}", handler.revokeSession)
	mux.HandleFunc("POST /logout", handler.logout)
	return http.StripPrefix("/api/v1/auth", mux)
}

func (handler *HTTPHandler) createInvitation(w http.ResponseWriter, r *http.Request) {
	if !handler.requireSameOrigin(w, r) {
		return
	}
	session, ok := handler.authenticatedSession(w, r)
	if !ok || !handler.validateCSRF(w, r, session.CSRFTokenHash) {
		return
	}
	var body struct {
		Email                string `json:"email"`
		Role                 string `json:"role"`
		ReplacesInvitationID string `json:"replacesInvitationId"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if handler.accounts == nil {
		handler.writeError(w, r, ErrEmailUnavailable)
		return
	}
	invitation, err := handler.accounts.CreateInvitation(
		r.Context(), session.UserID, r.PathValue("companyID"), body.Email, body.Role,
		body.ReplacesInvitationID,
	)
	if err != nil {
		handler.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpapi.WriteJSON(w, http.StatusCreated, map[string]string{
		"id": invitation.ID, "email": invitation.Email, "role": invitation.Role,
	})
}

func (handler *HTTPHandler) acceptInvitation(w http.ResponseWriter, r *http.Request) {
	if !handler.requireSameOrigin(w, r) {
		return
	}
	var authenticatedUserID string
	if _, err := r.Cookie(accessCookieName); err == nil {
		session, ok := handler.authenticatedSession(w, r)
		if !ok || !handler.validateCSRF(w, r, session.CSRFTokenHash) {
			return
		}
		authenticatedUserID = session.UserID
	}
	var body struct {
		Token    string `json:"token"`
		FullName string `json:"fullName"`
		Password string `json:"password"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if handler.accounts == nil {
		handler.writeError(w, r, ErrEmailUnavailable)
		return
	}
	result, err := handler.accounts.AcceptInvitation(
		r.Context(), body.Token, body.FullName, body.Password, authenticatedUserID,
	)
	if err != nil {
		handler.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpapi.WriteJSON(w, http.StatusOK, map[string]bool{"accountCreated": result.Created})
}

func (handler *HTTPHandler) updateProfile(w http.ResponseWriter, r *http.Request) {
	if !handler.requireSameOrigin(w, r) {
		return
	}
	session, ok := handler.authenticatedSession(w, r)
	if !ok || !handler.validateCSRF(w, r, session.CSRFTokenHash) {
		return
	}
	var body struct {
		FullName string `json:"fullName"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if handler.accounts == nil {
		handler.writeError(w, r, ErrAccountUnavailable)
		return
	}
	fullName := strings.TrimSpace(body.FullName)
	if err := handler.accounts.UpdateProfile(r.Context(), session.UserID, fullName); err != nil {
		handler.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{
		"profile": map[string]string{"fullName": fullName},
	})
}

func (handler *HTTPHandler) changePassword(w http.ResponseWriter, r *http.Request) {
	if !handler.requireSameOrigin(w, r) {
		return
	}
	session, ok := handler.authenticatedSession(w, r)
	if !ok || !handler.validateCSRF(w, r, session.CSRFTokenHash) {
		return
	}
	var body struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if handler.accounts == nil {
		handler.writeError(w, r, ErrAccountUnavailable)
		return
	}
	if err := handler.accounts.ChangePassword(
		r.Context(), session.UserID, body.CurrentPassword, body.NewPassword, session.ID, r.RemoteAddr,
	); err != nil {
		handler.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

func (handler *HTTPHandler) requestEmailChange(w http.ResponseWriter, r *http.Request) {
	if !handler.requireSameOrigin(w, r) {
		return
	}
	session, ok := handler.authenticatedSession(w, r)
	if !ok || !handler.validateCSRF(w, r, session.CSRFTokenHash) {
		return
	}
	var body struct {
		CurrentPassword string `json:"currentPassword"`
		NewEmail        string `json:"newEmail"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if handler.accounts == nil {
		handler.writeError(w, r, ErrAccountUnavailable)
		return
	}
	if err := handler.accounts.RequestEmailChange(
		r.Context(), session.UserID, body.CurrentPassword, body.NewEmail, r.RemoteAddr,
	); err != nil {
		handler.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpapi.WriteJSON(w, http.StatusAccepted, map[string]string{
		"message": "A verification link has been sent to the new email address.",
	})
}

func (handler *HTTPHandler) completeEmailChange(w http.ResponseWriter, r *http.Request) {
	if !handler.requireSameOrigin(w, r) {
		return
	}
	var body struct {
		Token string `json:"token"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if handler.accounts == nil {
		handler.writeError(w, r, ErrAccountUnavailable)
		return
	}
	if err := handler.accounts.CompleteEmailChange(r.Context(), body.Token, r.RemoteAddr); err != nil {
		handler.writeError(w, r, err)
		return
	}
	handler.clearSessionCookies(w)
	handler.clearChallengeCookie(w)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

func (handler *HTTPHandler) requestEmailVerification(w http.ResponseWriter, r *http.Request) {
	if !handler.requireSameOrigin(w, r) {
		return
	}
	session, ok := handler.authenticatedSession(w, r)
	if !ok || !handler.validateCSRF(w, r, session.CSRFTokenHash) {
		return
	}
	var body struct {
		CurrentPassword string `json:"currentPassword"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if handler.accounts == nil {
		handler.writeError(w, r, ErrAccountUnavailable)
		return
	}
	if err := handler.accounts.RequestEmailVerification(
		r.Context(), session.UserID, body.CurrentPassword, r.RemoteAddr,
	); err != nil {
		handler.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpapi.WriteJSON(w, http.StatusAccepted, map[string]string{
		"message": "A verification email with a link and code has been queued for your current address.",
	})
}

func (handler *HTTPHandler) verifyEmailCode(w http.ResponseWriter, r *http.Request) {
	if !handler.requireSameOrigin(w, r) {
		return
	}
	session, ok := handler.authenticatedSession(w, r)
	if !ok || !handler.validateCSRF(w, r, session.CSRFTokenHash) {
		return
	}
	var body struct {
		Code string `json:"code"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if handler.accounts == nil {
		handler.writeError(w, r, ErrAccountUnavailable)
		return
	}
	if err := handler.accounts.VerifyEmailCode(
		r.Context(), session.UserID, body.Code, r.RemoteAddr,
	); err != nil {
		handler.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

func (handler *HTTPHandler) completeEmailVerification(w http.ResponseWriter, r *http.Request) {
	if !handler.requireSameOrigin(w, r) {
		return
	}
	var body struct {
		Token string `json:"token"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if handler.accounts == nil {
		handler.writeError(w, r, ErrAccountUnavailable)
		return
	}
	if err := handler.accounts.CompleteEmailVerification(
		r.Context(), body.Token, r.RemoteAddr,
	); err != nil {
		handler.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

func (handler *HTTPHandler) requestPasswordReset(w http.ResponseWriter, r *http.Request) {
	if !handler.requireSameOrigin(w, r) {
		return
	}
	var body struct {
		Email string `json:"email"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if handler.accounts == nil {
		handler.writeError(w, r, ErrEmailUnavailable)
		return
	}
	if err := handler.accounts.RequestPasswordReset(r.Context(), body.Email, r.RemoteAddr); err != nil {
		handler.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpapi.WriteJSON(w, http.StatusAccepted, map[string]string{
		"message": "If an active account matches that email, reset instructions will be sent. Check your inbox and spam folder.",
	})
}

func (handler *HTTPHandler) completePasswordReset(w http.ResponseWriter, r *http.Request) {
	if !handler.requireSameOrigin(w, r) {
		return
	}
	var body struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if handler.accounts == nil {
		handler.writeError(w, r, ErrEmailUnavailable)
		return
	}
	if err := handler.accounts.CompletePasswordReset(r.Context(), body.Token, body.Password); err != nil {
		handler.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

func (handler *HTTPHandler) beginGoogleOAuth(w http.ResponseWriter, r *http.Request) {
	if handler.googleOAuth == nil {
		httpapi.WriteProblem(w, r, http.StatusServiceUnavailable, "Service Unavailable", "Google sign-in is not configured.")
		return
	}
	invitation := ""
	if r.Method == http.MethodPost {
		if !handler.requireSameOrigin(w, r) {
			return
		}
		var body struct {
			InvitationToken string `json:"invitationToken"`
		}
		if !decodeBody(w, r, &body) {
			return
		}
		invitation = body.InvitationToken
	}
	if len(invitation) > 128 {
		httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "The invitation link is invalid.")
		return
	}
	attempt, err := handler.googleOAuth.Begin()
	if err != nil {
		handler.writeError(w, r, err)
		return
	}
	handler.setOAuthCookie(w, oauthStateCookie, attempt.State)
	handler.setOAuthCookie(w, oauthVerifierCookie, attempt.Verifier)
	handler.setOAuthCookie(w, oauthNonceCookie, attempt.Nonce)
	if invitation == "" {
		http.SetCookie(w, handler.clearCookie(invitationCookie, true))
	} else {
		handler.setOAuthCookie(w, invitationCookie, invitation)
	}
	if r.Method == http.MethodPost {
		w.Header().Set("Cache-Control", "no-store")
		httpapi.WriteJSON(w, http.StatusOK, map[string]string{"authorizationUrl": attempt.AuthorizationURL})
		return
	}
	http.Redirect(w, r, attempt.AuthorizationURL, http.StatusFound)
}

func (handler *HTTPHandler) completeGoogleOAuth(w http.ResponseWriter, r *http.Request) {
	stateCookie, stateErr := r.Cookie(oauthStateCookie)
	verifierCookie, verifierErr := r.Cookie(oauthVerifierCookie)
	nonceCookie, nonceErr := r.Cookie(oauthNonceCookie)
	invitation := ""
	if cookie, err := r.Cookie(invitationCookie); err == nil {
		invitation = cookie.Value
	}
	defer handler.clearOAuthCookies(w)
	if handler.googleOAuth == nil || stateErr != nil || verifierErr != nil || nonceErr != nil ||
		r.URL.Query().Get("error") != "" {
		http.Redirect(w, r, handler.origin+"/login?error=google", http.StatusSeeOther)
		return
	}
	identity, err := handler.googleOAuth.Complete(
		r.Context(),
		r.URL.Query().Get("state"),
		stateCookie.Value,
		r.URL.Query().Get("code"),
		verifierCookie.Value,
		nonceCookie.Value,
	)
	if err != nil {
		slog.Warn("Google OAuth callback rejected", "request_id", r.Header.Get("X-Request-ID"), "error", err)
		http.Redirect(w, r, handler.origin+"/login?error=google", http.StatusSeeOther)
		return
	}
	result, err := handler.authService.LoginWithGoogle(
		r.Context(), identity, invitation, "Web browser", r.UserAgent(), r.RemoteAddr,
	)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvitationRequired):
			http.Redirect(w, r, handler.origin+"/login?error=invitation_required", http.StatusSeeOther)
		case errors.Is(err, ErrInvitationInvalid):
			http.Redirect(w, r, handler.origin+"/login?error=invitation_invalid", http.StatusSeeOther)
		case errors.Is(err, ErrAccountExists):
			http.Redirect(w, r, handler.origin+"/login?error=account_exists", http.StatusSeeOther)
		default:
			slog.Warn("Google sign-in failed", "request_id", r.Header.Get("X-Request-ID"), "error", err)
			http.Redirect(w, r, handler.origin+"/login?error=google", http.StatusSeeOther)
		}
		return
	}
	if result.Session != nil {
		handler.setSessionCookies(w, *result.Session)
		http.Redirect(w, r, handler.origin+"/", http.StatusSeeOther)
		return
	}
	handler.setChallengeCookie(w, result.Challenge)
	http.Redirect(w, r, handler.origin+"/login?step="+url.QueryEscape(result.NextStep), http.StatusSeeOther)
}

func (handler *HTTPHandler) setOAuthCookie(w http.ResponseWriter, name, value string) {
	cookie := handler.cookie(name, value, cookiePath, true, 10*time.Minute, time.Now().Add(10*time.Minute))
	cookie.SameSite = http.SameSiteLaxMode
	http.SetCookie(w, cookie)
}

func (handler *HTTPHandler) clearOAuthCookies(w http.ResponseWriter) {
	for _, name := range []string{oauthStateCookie, oauthVerifierCookie, oauthNonceCookie, invitationCookie} {
		http.SetCookie(w, handler.clearCookie(name, true))
	}
}

func (handler *HTTPHandler) RequireCompanyPermission(
	permission authz.Permission,
	next http.Handler,
) http.Handler {
	return handler.Authenticate(authz.RequireCompanyPermission(permission, next))
}

func (handler *HTTPHandler) RequireCompanyMutation(
	permission authz.Permission,
	next http.Handler,
) http.Handler {
	return handler.RequireCompanyPermission(permission, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !handler.requireSameOrigin(w, r) {
			return
		}
		session, ok := handler.authenticatedSession(w, r)
		if !ok || !handler.validateCSRF(w, r, session.CSRFTokenHash) {
			return
		}
		next.ServeHTTP(w, r)
	}))
}

func (handler *HTTPHandler) RequirePlatformPermission(
	permission authz.Permission,
	next http.Handler,
) http.Handler {
	return handler.Authenticate(authz.RequirePlatformPermission(permission, next))
}

func (handler *HTTPHandler) Authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		session, ok := handler.authenticatedSession(w, r)
		if !ok {
			return
		}
		if session.PasswordChangeRequired {
			httpapi.WriteProblem(
				w, r, http.StatusForbidden, "Password Change Required",
				"Change your password before accessing company resources.",
			)
			return
		}
		roles := make(map[string]authz.CompanyRole, len(session.Memberships))
		for _, membership := range session.Memberships {
			roles[membership.CompanyID] = authz.CompanyRole(membership.Role)
		}
		principal := authz.Principal{
			UserID:       session.UserID,
			PlatformRole: authz.PlatformRole(session.PlatformRole),
			CompanyRoles: roles,
		}
		next.ServeHTTP(w, r.WithContext(authz.WithPrincipal(r.Context(), principal)))
	})
}

func (handler *HTTPHandler) createSession(w http.ResponseWriter, r *http.Request) {
	if !handler.requireSameOrigin(w, r) {
		return
	}
	var body struct {
		Identifier string `json:"identifier"`
		Password   string `json:"password"`
		DeviceName string `json:"deviceName"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if body.DeviceName == "" {
		body.DeviceName = "Web browser"
	}
	if len(r.UserAgent()) > 512 {
		httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "The browser details are too long.")
		return
	}

	result, err := handler.authService.Login(
		r.Context(), body.Identifier, body.Password, body.DeviceName, r.UserAgent(), r.RemoteAddr,
	)
	if err != nil {
		handler.writeError(w, r, err)
		return
	}
	if result.Session != nil {
		handler.setSessionCookies(w, *result.Session)
		handler.clearChallengeCookie(w)
		w.Header().Set("Cache-Control", "no-store")
		httpapi.WriteJSON(w, http.StatusCreated, map[string]any{
			"session": result.Session.Session,
		})
		return
	}
	handler.setChallengeCookie(w, result.Challenge)
	w.Header().Set("Cache-Control", "no-store")
	httpapi.WriteJSON(w, http.StatusAccepted, map[string]string{"nextStep": result.NextStep})
}

func (handler *HTTPHandler) startMFAEnrollment(w http.ResponseWriter, r *http.Request) {
	if !handler.requireSameOrigin(w, r) {
		return
	}
	session, ok := handler.authenticatedSession(w, r)
	if !ok || !handler.validateCSRF(w, r, session.CSRFTokenHash) {
		return
	}
	if handler.accounts == nil {
		handler.writeError(w, r, ErrAccountUnavailable)
		return
	}
	var body struct {
		CurrentPassword string `json:"currentPassword"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if len(body.CurrentPassword) > 1024 {
		httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "The current password is too long.")
		return
	}
	enrollment, err := handler.accounts.StartMFAEnrollment(
		r.Context(), session.UserID, body.CurrentPassword, session.CreatedAt, r.RemoteAddr,
	)
	if err != nil {
		handler.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpapi.WriteJSON(w, http.StatusOK, enrollment)
}

func (handler *HTTPHandler) confirmMFAEnrollment(w http.ResponseWriter, r *http.Request) {
	if !handler.requireSameOrigin(w, r) {
		return
	}
	session, ok := handler.authenticatedSession(w, r)
	if !ok || !handler.validateCSRF(w, r, session.CSRFTokenHash) {
		return
	}
	if handler.accounts == nil {
		handler.writeError(w, r, ErrAccountUnavailable)
		return
	}
	var body struct {
		Code string `json:"code"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	recoveryCodes, err := handler.accounts.ConfirmMFAEnrollment(
		r.Context(), session.UserID, body.Code, r.RemoteAddr,
	)
	if err != nil {
		handler.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpapi.WriteJSON(w, http.StatusCreated, map[string]any{
		"enabled":       true,
		"recoveryCodes": recoveryCodes,
	})
}

func (handler *HTTPHandler) getMFASettings(w http.ResponseWriter, r *http.Request) {
	session, ok := handler.authenticatedSession(w, r)
	if !ok {
		return
	}
	settings, err := handler.authService.store.GetMFAAccountSettings(r.Context(), session.UserID)
	if err != nil {
		handler.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpapi.WriteJSON(w, http.StatusOK, settings)
}

func (handler *HTTPHandler) setMFAEmailBackup(w http.ResponseWriter, r *http.Request) {
	if !handler.requireSameOrigin(w, r) {
		return
	}
	session, ok := handler.authenticatedSession(w, r)
	if !ok || !handler.validateCSRF(w, r, session.CSRFTokenHash) {
		return
	}
	if handler.accounts == nil {
		handler.writeError(w, r, ErrAccountUnavailable)
		return
	}
	var body struct {
		Enabled         *bool  `json:"enabled"`
		CurrentPassword string `json:"currentPassword"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if body.Enabled == nil || len(body.CurrentPassword) > 1024 {
		httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "The email backup setting is invalid.")
		return
	}
	settings, err := handler.accounts.SetMFAEmailBackup(
		r.Context(),
		session.UserID,
		body.CurrentPassword,
		*body.Enabled,
		session.CreatedAt,
		r.RemoteAddr,
	)
	if err != nil {
		handler.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpapi.WriteJSON(w, http.StatusOK, settings)
}

func (handler *HTTPHandler) disableMFA(w http.ResponseWriter, r *http.Request) {
	if !handler.requireSameOrigin(w, r) {
		return
	}
	session, ok := handler.authenticatedSession(w, r)
	if !ok || !handler.validateCSRF(w, r, session.CSRFTokenHash) {
		return
	}
	if handler.accounts == nil {
		handler.writeError(w, r, ErrAccountUnavailable)
		return
	}
	var body struct {
		CurrentPassword string `json:"currentPassword"`
		Code            string `json:"code"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if len(body.CurrentPassword) > 1024 || len(body.Code) > 32 {
		httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "The security details are invalid.")
		return
	}
	if err := handler.accounts.DisableMFA(
		r.Context(), session.UserID, body.CurrentPassword, body.Code, session.CreatedAt, r.RemoteAddr,
	); err != nil {
		handler.writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (handler *HTTPHandler) mfaOptions(w http.ResponseWriter, r *http.Request) {
	challenge, ok := handler.challengeCookie(w, r)
	if !ok {
		return
	}
	options, err := handler.authService.MFAEmailOptions(r.Context(), challenge)
	if err != nil {
		handler.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpapi.WriteJSON(w, http.StatusOK, options)
}

func (handler *HTTPHandler) requestMFAEmailCode(w http.ResponseWriter, r *http.Request) {
	if !handler.requireSameOrigin(w, r) {
		return
	}
	challenge, ok := handler.challengeCookie(w, r)
	if !ok {
		return
	}
	options, err := handler.authService.RequestMFAEmailCode(r.Context(), challenge)
	if err != nil {
		handler.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpapi.WriteJSON(w, http.StatusAccepted, options)
}

func (handler *HTTPHandler) verifyMFAEmailCode(w http.ResponseWriter, r *http.Request) {
	if !handler.requireSameOrigin(w, r) {
		return
	}
	challenge, ok := handler.challengeCookie(w, r)
	if !ok {
		return
	}
	var body struct {
		Code       string `json:"code"`
		DeviceName string `json:"deviceName"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if body.DeviceName == "" {
		body.DeviceName = "Web browser"
	}
	if len(r.UserAgent()) > 512 {
		httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "The browser details are too long.")
		return
	}
	session, err := handler.authService.VerifyMFAEmailCode(
		r.Context(), challenge, body.Code, body.DeviceName, r.UserAgent(),
	)
	if err != nil {
		handler.writeError(w, r, err)
		return
	}
	handler.setSessionCookies(w, session)
	handler.clearChallengeCookie(w)
	w.Header().Set("Cache-Control", "no-store")
	httpapi.WriteJSON(w, http.StatusCreated, map[string]any{"session": session.Session})
}

func (handler *HTTPHandler) verifyMFA(w http.ResponseWriter, r *http.Request) {
	if !handler.requireSameOrigin(w, r) {
		return
	}
	challenge, ok := handler.challengeCookie(w, r)
	if !ok {
		return
	}
	var body struct {
		Code       string `json:"code"`
		DeviceName string `json:"deviceName"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if body.DeviceName == "" {
		body.DeviceName = "Web browser"
	}
	if len(r.UserAgent()) > 512 {
		httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "The browser details are too long.")
		return
	}
	session, err := handler.authService.VerifyMFA(
		r.Context(), challenge, body.Code, body.DeviceName, r.UserAgent(),
	)
	if err != nil {
		handler.writeError(w, r, err)
		return
	}
	handler.setSessionCookies(w, session)
	handler.clearChallengeCookie(w)
	w.Header().Set("Cache-Control", "no-store")
	httpapi.WriteJSON(w, http.StatusCreated, map[string]any{"session": session.Session})
}

func (handler *HTTPHandler) refreshSession(w http.ResponseWriter, r *http.Request) {
	if !handler.requireSameOrigin(w, r) {
		return
	}
	refresh, err := r.Cookie(refreshCookieName)
	if err != nil {
		handler.clearSessionCookies(w)
		httpapi.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Your session has expired. Sign in again.")
		return
	}
	csrfHash, err := handler.sessions.RefreshCSRFHash(r.Context(), refresh.Value)
	if err != nil {
		handler.clearSessionCookies(w)
		handler.writeError(w, r, err)
		return
	}
	if !handler.validateCSRF(w, r, csrfHash) {
		return
	}
	session, err := handler.sessions.Refresh(r.Context(), refresh.Value)
	if err != nil {
		handler.clearSessionCookies(w)
		handler.writeError(w, r, err)
		return
	}
	handler.setSessionCookies(w, session)
	w.Header().Set("Cache-Control", "no-store")
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"session": session.Session})
}

func (handler *HTTPHandler) currentSession(w http.ResponseWriter, r *http.Request) {
	session, ok := handler.authenticatedSession(w, r)
	if !ok {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"session": session})
}

func (handler *HTTPHandler) listSessions(w http.ResponseWriter, r *http.Request) {
	current, ok := handler.authenticatedSession(w, r)
	if !ok {
		return
	}
	sessions, err := handler.sessions.List(r.Context(), current.UserID)
	if err != nil {
		handler.writeError(w, r, err)
		return
	}
	type sessionView struct {
		Session
		Current bool `json:"current"`
	}
	result := make([]sessionView, 0, len(sessions))
	for _, session := range sessions {
		result = append(result, sessionView{Session: session, Current: session.ID == current.ID})
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": result})
}

func (handler *HTTPHandler) revokeSession(w http.ResponseWriter, r *http.Request) {
	if !handler.requireSameOrigin(w, r) {
		return
	}
	current, ok := handler.authenticatedSession(w, r)
	if !ok || !handler.validateCSRF(w, r, current.CSRFTokenHash) {
		return
	}
	if err := handler.sessions.RevokeDevice(r.Context(), current.UserID, r.PathValue("sessionID")); err != nil {
		handler.writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (handler *HTTPHandler) logout(w http.ResponseWriter, r *http.Request) {
	if !handler.requireSameOrigin(w, r) {
		return
	}
	access, _ := r.Cookie(accessCookieName)
	refresh, _ := r.Cookie(refreshCookieName)
	if access != nil {
		if session, err := handler.sessions.Resolve(r.Context(), access.Value); err == nil {
			if !handler.validateCSRF(w, r, session.CSRFTokenHash) {
				return
			}
			if err := handler.sessions.Revoke(r.Context(), access.Value, ""); err != nil {
				handler.writeError(w, r, err)
				return
			}
		} else if refresh != nil {
			if csrfHash, refreshErr := handler.sessions.RefreshCSRFHash(r.Context(), refresh.Value); refreshErr == nil {
				if !handler.validateCSRF(w, r, csrfHash) {
					return
				}
				if err := handler.sessions.Revoke(r.Context(), "", refresh.Value); err != nil {
					handler.writeError(w, r, err)
					return
				}
			}
		}
	} else if refresh != nil {
		if csrfHash, err := handler.sessions.RefreshCSRFHash(r.Context(), refresh.Value); err == nil {
			if !handler.validateCSRF(w, r, csrfHash) {
				return
			}
			if err := handler.sessions.Revoke(r.Context(), "", refresh.Value); err != nil {
				handler.writeError(w, r, err)
				return
			}
		}
	}
	handler.clearSessionCookies(w)
	handler.clearChallengeCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (handler *HTTPHandler) authenticatedSession(w http.ResponseWriter, r *http.Request) (Session, bool) {
	cookie, err := r.Cookie(accessCookieName)
	if err != nil {
		httpapi.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Sign in to continue.")
		return Session{}, false
	}
	session, err := handler.sessions.Resolve(r.Context(), cookie.Value)
	if err != nil {
		if errors.Is(err, ErrUnauthenticated) {
			http.SetCookie(w, handler.clearCookie(accessCookieName, true))
		}
		handler.writeError(w, r, err)
		return Session{}, false
	}
	return session, true
}

func (handler *HTTPHandler) challengeCookie(w http.ResponseWriter, r *http.Request) (string, bool) {
	cookie, err := r.Cookie(challengeCookieName)
	if err != nil {
		httpapi.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Restart sign-in to continue.")
		return "", false
	}
	return cookie.Value, true
}

func (handler *HTTPHandler) requireSameOrigin(w http.ResponseWriter, r *http.Request) bool {
	if r.Header.Get("Origin") == handler.origin {
		return true
	}
	httpapi.WriteProblem(w, r, http.StatusForbidden, "Forbidden", "The request origin is not allowed.")
	return false
}

func (handler *HTTPHandler) validateCSRF(w http.ResponseWriter, r *http.Request, expectedHash []byte) bool {
	cookie, err := r.Cookie(csrfCookieName)
	header := r.Header.Get("X-CSRF-Token")
	if err != nil || header == "" || subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(header)) != 1 {
		httpapi.WriteProblem(w, r, http.StatusForbidden, "Forbidden", "The security token is missing or invalid.")
		return false
	}
	hash, err := auth.HashOpaqueToken(header)
	if err != nil || len(expectedHash) != len(hash) || subtle.ConstantTimeCompare(hash[:], expectedHash) != 1 {
		httpapi.WriteProblem(w, r, http.StatusForbidden, "Forbidden", "The security token is missing or invalid.")
		return false
	}
	return true
}

func (handler *HTTPHandler) setSessionCookies(w http.ResponseWriter, credentials SessionCredentials) {
	expiresAt := credentials.Session.ExpiresAt
	http.SetCookie(w, handler.cookie(accessCookieName, credentials.AccessToken, cookiePath, true, accessCookieLifetime, expiresAt))
	http.SetCookie(w, handler.cookie(refreshCookieName, credentials.RefreshToken, cookiePath, true, refreshTokenLifetime, expiresAt))
	http.SetCookie(w, handler.cookie(csrfCookieName, credentials.CSRFToken, "/", false, refreshTokenLifetime, expiresAt))
}

func (handler *HTTPHandler) setChallengeCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, handler.cookie(challengeCookieName, token, cookiePath, true, 10*time.Minute, time.Now().Add(10*time.Minute)))
}

func (handler *HTTPHandler) clearChallengeCookie(w http.ResponseWriter) {
	http.SetCookie(w, handler.clearCookie(challengeCookieName, true))
}

func (handler *HTTPHandler) clearSessionCookies(w http.ResponseWriter) {
	http.SetCookie(w, handler.clearCookie(accessCookieName, true))
	http.SetCookie(w, handler.clearCookie(refreshCookieName, true))
	http.SetCookie(w, handler.clearCookieAtPath(csrfCookieName, false, "/"))
}

func (handler *HTTPHandler) cookie(
	name, value, path string,
	httpOnly bool,
	maxAge time.Duration,
	expires time.Time,
) *http.Cookie {
	return &http.Cookie{
		Name: name, Value: value, Path: path, HttpOnly: httpOnly, Secure: handler.secure,
		SameSite: http.SameSiteStrictMode, MaxAge: int(maxAge.Seconds()), Expires: expires,
	}
}

func (handler *HTTPHandler) clearCookie(name string, httpOnly bool) *http.Cookie {
	return handler.clearCookieAtPath(name, httpOnly, cookiePath)
}

func (handler *HTTPHandler) clearCookieAtPath(name string, httpOnly bool, path string) *http.Cookie {
	return &http.Cookie{
		Name: name, Value: "", Path: path, HttpOnly: httpOnly, Secure: handler.secure,
		SameSite: http.SameSiteStrictMode, MaxAge: -1, Expires: time.Unix(1, 0),
	}
}

func (handler *HTTPHandler) writeError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrInvalidCredentials), errors.Is(err, ErrInvalidMFA),
		errors.Is(err, ErrUnauthenticated), errors.Is(err, ErrRefreshReuse):
		httpapi.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "The provided credentials or session are invalid.")
	case errors.Is(err, ErrForbidden):
		httpapi.WriteProblem(w, r, http.StatusForbidden, "Forbidden", "You are not allowed to perform this operation.")
	case errors.Is(err, ErrRecentAuthentication):
		httpapi.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Sign in again before changing multi-factor settings.")
	case errors.Is(err, ErrMFAEnrollmentConflict):
		httpapi.WriteProblem(w, r, http.StatusConflict, "Conflict", "The multi-factor setup has expired or the account security setting has changed. Try again.")
	case errors.Is(err, ErrNotFound):
		httpapi.WriteProblem(w, r, http.StatusNotFound, "Not Found", "The requested resource does not exist.")
	case errors.Is(err, ErrMFAUnavailable):
		httpapi.WriteProblem(w, r, http.StatusServiceUnavailable, "Service Unavailable", "Multi-factor authentication is not configured.")
	case errors.Is(err, ErrMFAEmailUnavailable):
		httpapi.WriteProblem(w, r, http.StatusServiceUnavailable, "Service Unavailable", "Email backup verification is not available.")
	case errors.Is(err, ErrEmailUnavailable):
		httpapi.WriteProblem(w, r, http.StatusServiceUnavailable, "Service Unavailable", "Transactional email is not configured.")
	case errors.Is(err, ErrAccountUnavailable):
		httpapi.WriteProblem(w, r, http.StatusServiceUnavailable, "Service Unavailable", "Account management is not available.")
	case errors.Is(err, ErrBusinessSetupUnavailable):
		httpapi.WriteProblem(w, r, http.StatusServiceUnavailable, "Service Unavailable", "Business setup is not available.")
	case errors.Is(err, ErrRateLimitUnavailable):
		httpapi.WriteProblem(w, r, http.StatusServiceUnavailable, "Service Unavailable", "Authentication is not ready.")
	case errors.Is(err, ErrRateLimited):
		w.Header().Set("Retry-After", "900")
		httpapi.WriteProblem(w, r, http.StatusTooManyRequests, "Too Many Requests", "Too many account security attempts. Try again later.")
	case errors.Is(err, auth.ErrPasswordTooShort):
		httpapi.WriteProblem(
			w, r, http.StatusBadRequest, "Bad Request",
			fmt.Sprintf("Choose a password with at least %d characters.", auth.MinPasswordLength),
		)
	case errors.Is(err, auth.ErrPasswordTooLong):
		httpapi.WriteProblem(
			w, r, http.StatusBadRequest, "Bad Request",
			fmt.Sprintf("Choose a password with %d characters or fewer.", auth.MaxPasswordLength),
		)
	case errors.Is(err, auth.ErrPasswordInvalidUTF8):
		httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Enter a valid password.")
	case errors.Is(err, ErrInvitationInvalid), errors.Is(err, ErrResetTokenInvalid),
		errors.Is(err, ErrEmailChangeInvalid):
		httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "The link is invalid or has expired.")
	case errors.Is(err, ErrEmailVerificationInvalid):
		httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "The email verification code or link is invalid or has expired.")
	case errors.Is(err, ErrInvalidAccount):
		httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "The account details are invalid.")
	case errors.Is(err, ErrInvalidMemberRequest):
		httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "The company member request is invalid.")
	case errors.Is(err, ErrInvalidBusinessSetup):
		httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "The business setup details are invalid.")
	case errors.Is(err, ErrPasswordReused):
		httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Choose a new password different from your current password.")
	case errors.Is(err, ErrInvitationRequired):
		httpapi.WriteProblem(w, r, http.StatusForbidden, "Forbidden", "A valid company invitation is required to create an account.")
	case errors.Is(err, ErrLastCompanyOwner):
		httpapi.WriteProblem(w, r, http.StatusConflict, "Conflict", "The company must retain at least one active owner.")
	case errors.Is(err, ErrEmailAlreadyVerified):
		httpapi.WriteProblem(w, r, http.StatusConflict, "Conflict", "This email address is already verified.")
	case errors.Is(err, ErrAccountExists), errors.Is(err, ErrInvitationExists),
		errors.Is(err, ErrGoogleIdentityLinked), errors.Is(err, ErrBusinessSetupExists):
		httpapi.WriteProblem(w, r, http.StatusConflict, "Conflict", "The account or invitation conflicts with an existing record.")
	default:
		slog.Error("identity request failed", "request_id", r.Header.Get("X-Request-ID"), "error", err)
		httpapi.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "An unexpected error occurred.")
	}
}

func decodeBody(w http.ResponseWriter, r *http.Request, target any) bool {
	contentType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || contentType != "application/json" {
		httpapi.WriteProblem(w, r, http.StatusUnsupportedMediaType, "Unsupported Media Type", "Send a JSON request body.")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxAuthBodyBytes)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "The request body is invalid.")
		return false
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "The request body must contain one JSON object.")
		return false
	}
	return true
}

const accessCookieLifetime = 15 * time.Minute
