package identity

import (
	"errors"
	"net/http"

	"github.com/hetawk0/sweetlife-web/apps/api/internal/httpapi"
)

func (handler *HTTPHandler) getBusinessSetup(w http.ResponseWriter, r *http.Request) {
	session, ok := handler.authenticatedSession(w, r)
	if !ok {
		return
	}
	if session.PlatformRole != "super_admin" {
		httpapi.WriteProblem(w, r, http.StatusForbidden, "Forbidden", "This setting is available to Super Admins only.")
		return
	}
	if handler.setup == nil {
		handler.writeError(w, r, ErrBusinessSetupUnavailable)
		return
	}
	setup, err := handler.setup.Get(r.Context())
	if errors.Is(err, ErrNotFound) {
		w.Header().Set("Cache-Control", "no-store")
		httpapi.WriteJSON(w, http.StatusOK, map[string]any{"configured": false})
		return
	}
	if err != nil {
		handler.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{
		"configured": true,
		"setup":      setup,
	})
}

func (handler *HTTPHandler) initializeBusinessSetup(w http.ResponseWriter, r *http.Request) {
	if !handler.requireSameOrigin(w, r) {
		return
	}
	session, ok := handler.authenticatedSession(w, r)
	if !ok || !handler.validateCSRF(w, r, session.CSRFTokenHash) {
		return
	}
	if session.PlatformRole != "super_admin" {
		httpapi.WriteProblem(w, r, http.StatusForbidden, "Forbidden", "This setting is available to Super Admins only.")
		return
	}
	if handler.setup == nil {
		handler.writeError(w, r, ErrBusinessSetupUnavailable)
		return
	}
	var input BusinessSetupInput
	if !decodeBody(w, r, &input) {
		return
	}
	setup, err := handler.setup.Initialize(r.Context(), session.UserID, input)
	if err != nil {
		handler.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{
		"configured": true,
		"setup":      setup,
	})
}
