package inventory

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/hetawk0/sweetlife-web/apps/api/internal/authz"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/httpapi"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/identity"
)

type AgentStockHTTPHandler struct {
	auth    *identity.HTTPHandler
	service *AgentStockService
}

func NewAgentStockHTTPHandler(
	auth *identity.HTTPHandler,
	service *AgentStockService,
) (*AgentStockHTTPHandler, error) {
	if auth == nil || service == nil {
		return nil, errors.New("agent stock handler dependencies are required")
	}
	return &AgentStockHTTPHandler{auth: auth, service: service}, nil
}

func (handler *AgentStockHTTPHandler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/api/v1/companies/{companyID}/agents", inventoryMethod(map[string]http.Handler{
		http.MethodGet: handler.auth.RequireCompanyPermission(
			authz.PermissionAgentStockRead, http.HandlerFunc(handler.listAgents),
		),
	}))
	mux.Handle("/api/v1/companies/{companyID}/inventory/agent-issues", inventoryMethod(map[string]http.Handler{
		http.MethodGet: handler.auth.RequireCompanyPermission(
			authz.PermissionAgentStockRead, http.HandlerFunc(handler.listIssues),
		),
		http.MethodPost: handler.auth.RequireCompanyMutation(
			authz.PermissionStockIssue, http.HandlerFunc(handler.createIssue),
		),
	}))
	mux.Handle("/api/v1/companies/{companyID}/inventory/agent-issues/{issueID}", inventoryMethod(map[string]http.Handler{
		http.MethodGet: handler.auth.RequireCompanyPermission(
			authz.PermissionAgentStockRead, http.HandlerFunc(handler.getIssue),
		),
	}))
	mux.Handle("/api/v1/companies/{companyID}/inventory/agent-issues/{issueID}/receipt", inventoryMethod(map[string]http.Handler{
		http.MethodPost: handler.auth.RequireCompanyMutation(
			authz.PermissionAgentStockConfirm, http.HandlerFunc(handler.confirmReceipt),
		),
	}))
	mux.Handle("/api/v1/companies/{companyID}/inventory/agent-stock", inventoryMethod(map[string]http.Handler{
		http.MethodGet: handler.auth.RequireCompanyPermission(
			authz.PermissionAgentStockRead, http.HandlerFunc(handler.listBalances),
		),
	}))
	return mux
}

func (handler *AgentStockHTTPHandler) listAgents(w http.ResponseWriter, r *http.Request) {
	principal, ok := authz.PrincipalFromContext(r.Context())
	if !ok {
		httpapi.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Sign in to continue.")
		return
	}
	if principal.CompanyRoles[r.PathValue("companyID")] == authz.RoleAgent {
		httpapi.WriteProblem(w, r, http.StatusForbidden, "Forbidden", "You cannot view the company agent directory.")
		return
	}
	query := r.URL.Query()
	if err := allowQuery(query, "limit", "cursor", "search"); err != nil {
		handler.invalidQuery(w, r)
		return
	}
	page, err := httpapi.ParsePageQueryWithMax(query, httpapi.MaxExtendedPageLimit)
	if err != nil {
		handler.invalidQuery(w, r)
		return
	}
	search, err := queryValue(query, "search")
	if err != nil {
		handler.invalidQuery(w, r)
		return
	}
	result, err := handler.service.ListAgents(r.Context(), r.PathValue("companyID"), AgentStockAgentQuery{
		Page: page, Search: search,
	})
	if err != nil {
		writeInventoryError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpapi.WriteJSON(w, http.StatusOK, result)
}

func (handler *AgentStockHTTPHandler) listIssues(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	if err := allowQuery(query, "limit", "cursor", "agentUserId", "locationId", "search", "status"); err != nil {
		handler.invalidQuery(w, r)
		return
	}
	page, err := httpapi.ParsePageQueryWithMax(query, httpapi.MaxExtendedPageLimit)
	if err != nil {
		handler.invalidQuery(w, r)
		return
	}
	agentUserID, err := queryValue(query, "agentUserId")
	if err != nil {
		handler.invalidQuery(w, r)
		return
	}
	locationID, err := queryValue(query, "locationId")
	if err != nil {
		handler.invalidQuery(w, r)
		return
	}
	search, err := queryValue(query, "search")
	if err != nil {
		handler.invalidQuery(w, r)
		return
	}
	status, err := queryValue(query, "status")
	if err != nil {
		handler.invalidQuery(w, r)
		return
	}
	principal, ok := authz.PrincipalFromContext(r.Context())
	if !ok {
		httpapi.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Sign in to continue.")
		return
	}
	role := principal.CompanyRoles[r.PathValue("companyID")]
	if role == authz.RoleAgent {
		if agentUserID != "" && agentUserID != principal.UserID {
			writeInventoryError(w, r, ErrNotFound)
			return
		}
		agentUserID = principal.UserID
	}
	result, err := handler.service.ListIssues(r.Context(), r.PathValue("companyID"), AgentStockIssueQuery{
		Page: page, AgentUserID: agentUserID, LocationID: locationID, Search: search, Status: status,
	})
	if err != nil {
		writeInventoryError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpapi.WriteJSON(w, http.StatusOK, result)
}

func (handler *AgentStockHTTPHandler) getIssue(w http.ResponseWriter, r *http.Request) {
	issue, err := handler.service.GetIssue(
		r.Context(), r.PathValue("companyID"), r.PathValue("issueID"),
	)
	if err != nil {
		writeInventoryError(w, r, err)
		return
	}
	if !agentIssueVisible(r, issue.AgentUserID) {
		writeInventoryError(w, r, ErrNotFound)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpapi.WriteJSON(w, http.StatusOK, issue)
}

func (handler *AgentStockHTTPHandler) createIssue(w http.ResponseWriter, r *http.Request) {
	var input AgentStockIssueInput
	if err := decodeBody(w, r, &input); err != nil {
		httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "The agent stock issue body is invalid.")
		return
	}
	key, ok := idempotencyKey(w, r)
	if !ok {
		return
	}
	principal, ok := authz.PrincipalFromContext(r.Context())
	if !ok {
		httpapi.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Sign in to continue.")
		return
	}
	issue, err := handler.service.CreateIssue(
		r.Context(), r.PathValue("companyID"), principal.UserID, key,
		r.Header.Get("X-Request-ID"), input,
	)
	if err != nil {
		writeInventoryError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Location", fmt.Sprintf(
		"/api/v1/companies/%s/inventory/agent-issues/%s", r.PathValue("companyID"), issue.ID,
	))
	status := http.StatusOK
	if issue.Created {
		status = http.StatusCreated
	}
	httpapi.WriteJSON(w, status, issue)
}

func (handler *AgentStockHTTPHandler) confirmReceipt(w http.ResponseWriter, r *http.Request) {
	var input AgentStockReceiptInput
	if err := decodeBody(w, r, &input); err != nil {
		httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "The receipt confirmation body is invalid.")
		return
	}
	key, ok := idempotencyKey(w, r)
	if !ok {
		return
	}
	principal, ok := authz.PrincipalFromContext(r.Context())
	if !ok {
		httpapi.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Sign in to continue.")
		return
	}
	companyID, issueID := r.PathValue("companyID"), r.PathValue("issueID")
	issue, err := handler.service.GetIssue(r.Context(), companyID, issueID)
	if err != nil {
		writeInventoryError(w, r, err)
		return
	}
	if !agentIssueVisible(r, issue.AgentUserID) {
		writeInventoryError(w, r, ErrNotFound)
		return
	}
	result, err := handler.service.ConfirmReceipt(
		r.Context(), companyID, principal.UserID, issue.AgentUserID,
		issueID, key, r.Header.Get("X-Request-ID"), input,
	)
	if err != nil {
		writeInventoryError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpapi.WriteJSON(w, http.StatusOK, result)
}

func (handler *AgentStockHTTPHandler) listBalances(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	if err := allowQuery(query, "limit", "cursor", "agentUserId", "search", "status"); err != nil {
		handler.invalidQuery(w, r)
		return
	}
	page, err := httpapi.ParsePageQueryWithMax(query, httpapi.MaxExtendedPageLimit)
	if err != nil {
		handler.invalidQuery(w, r)
		return
	}
	agentUserID, err := queryValue(query, "agentUserId")
	if err != nil {
		handler.invalidQuery(w, r)
		return
	}
	search, err := queryValue(query, "search")
	if err != nil {
		handler.invalidQuery(w, r)
		return
	}
	status, err := queryValue(query, "status")
	if err != nil {
		handler.invalidQuery(w, r)
		return
	}
	principal, ok := authz.PrincipalFromContext(r.Context())
	if !ok {
		httpapi.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Sign in to continue.")
		return
	}
	role := principal.CompanyRoles[r.PathValue("companyID")]
	if role == authz.RoleAgent {
		if agentUserID != "" && agentUserID != principal.UserID {
			writeInventoryError(w, r, ErrNotFound)
			return
		}
		agentUserID = principal.UserID
	} else if agentUserID == "" {
		handler.invalidQuery(w, r)
		return
	}
	result, err := handler.service.ListBalances(
		r.Context(), r.PathValue("companyID"), agentUserID,
		AgentStockBalanceQuery{Page: page, Search: search, Status: status},
	)
	if err != nil {
		writeInventoryError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpapi.WriteJSON(w, http.StatusOK, result)
}

func (handler *AgentStockHTTPHandler) invalidQuery(w http.ResponseWriter, r *http.Request) {
	httpapi.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "The agent stock list query is invalid.")
}

func agentIssueVisible(r *http.Request, issueAgentID string) bool {
	principal, ok := authz.PrincipalFromContext(r.Context())
	if !ok {
		return false
	}
	return principal.CompanyRoles[r.PathValue("companyID")] != authz.RoleAgent ||
		principal.UserID == issueAgentID
}
