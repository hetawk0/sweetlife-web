package inventory

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/httpapi"
)

const maxAgentIssueLines = 50

type AgentStockIssue struct {
	ID                    string                `json:"id"`
	AgentUserID           string                `json:"agentUserId"`
	AgentName             string                `json:"agentName"`
	LocationID            string                `json:"locationId"`
	LocationName          string                `json:"locationName"`
	IssueDate             string                `json:"issueDate"`
	Status                string                `json:"status"`
	LineCount             int                   `json:"lineCount"`
	TotalIssuedQuantity   int64                 `json:"totalIssuedQuantity"`
	TotalReceivedQuantity int64                 `json:"totalReceivedQuantity"`
	IssuedBy              string                `json:"issuedBy"`
	ReceivedBy            *string               `json:"receivedBy,omitempty"`
	ReceivedAt            *time.Time            `json:"receivedAt,omitempty"`
	ReceiptVarianceReason *string               `json:"receiptVarianceReason,omitempty"`
	CreatedAt             time.Time             `json:"createdAt"`
	Lines                 []AgentStockIssueLine `json:"lines,omitempty"`
	Created               bool                  `json:"-"`
}

type AgentStockIssueLine struct {
	ProductID        string `json:"productId"`
	ProductSKU       string `json:"productSku"`
	ProductName      string `json:"productName"`
	Unit             string `json:"unit"`
	IssuedQuantity   int64  `json:"issuedQuantity"`
	ReceivedQuantity *int64 `json:"receivedQuantity"`
}

type AgentStockBalance struct {
	AgentUserID    string `json:"agentUserId"`
	ProductID      string `json:"productId"`
	ProductSKU     string `json:"productSku"`
	ProductName    string `json:"productName"`
	Unit           string `json:"unit"`
	QuantityOnHand int64  `json:"quantityOnHand"`
}

type AgentStockAgent struct {
	UserID   string `json:"userId"`
	FullName string `json:"fullName"`
}

type AgentStockIssuePage struct {
	Items      []AgentStockIssue `json:"items"`
	Page       httpapi.PageInfo  `json:"page"`
	TotalCount int               `json:"totalCount"`
}

type AgentStockAgentPage struct {
	Items      []AgentStockAgent `json:"items"`
	Page       httpapi.PageInfo  `json:"page"`
	TotalCount int               `json:"totalCount"`
}

type AgentStockBalancePage struct {
	Items       []AgentStockBalance `json:"items"`
	Page        httpapi.PageInfo    `json:"page"`
	TotalCount  int                 `json:"totalCount"`
	AgentUserID string              `json:"agentUserId"`
}

type AgentStockIssueInput struct {
	AgentUserID string                     `json:"agentUserId"`
	LocationID  string                     `json:"locationId"`
	IssueDate   string                     `json:"issueDate"`
	Lines       []AgentStockIssueLineInput `json:"lines"`
}

type AgentStockIssueLineInput struct {
	ProductID      string `json:"productId"`
	IssuedQuantity int64  `json:"issuedQuantity"`
}

type AgentStockReceiptInput struct {
	Lines          []AgentStockReceiptLineInput `json:"lines"`
	VarianceReason string                       `json:"varianceReason"`
}

type AgentStockReceiptLineInput struct {
	ProductID        string `json:"productId"`
	ReceivedQuantity int64  `json:"receivedQuantity"`
}

type AgentStockIssueQuery struct {
	Page        httpapi.PageQuery
	AgentUserID string
	LocationID  string
	Search      string
	Status      string
}

type AgentStockBalanceQuery struct {
	Page   httpapi.PageQuery
	Search string
	Status string
}

type AgentStockAgentQuery struct {
	Page   httpapi.PageQuery
	Search string
}

type agentStockAgentCursor struct {
	FullName string `json:"fullName"`
	UserID   string `json:"userId"`
	Search   string `json:"search"`
}

type agentStockIssueCursor struct {
	Date        string `json:"date"`
	ID          string `json:"id"`
	AgentUserID string `json:"agentUserId"`
	LocationID  string `json:"locationId"`
	Search      string `json:"search"`
	Status      string `json:"status"`
}

type agentStockBalanceCursor struct {
	SKU         string `json:"sku"`
	ProductID   string `json:"productId"`
	Search      string `json:"search"`
	Status      string `json:"status"`
	AgentUserID string `json:"agentUserId"`
}

type agentStockIssueWrite struct {
	AgentUserID string
	LocationID  string
	IssueDate   time.Time
	Lines       []agentStockIssueLineWrite
}

type agentStockIssueLineWrite struct {
	ProductID      string
	IssuedQuantity int64
}

type agentStockReceiptWrite struct {
	Lines          []agentStockReceiptLineWrite
	VarianceReason *string
}

type agentStockReceiptLineWrite struct {
	ProductID        string
	ReceivedQuantity int64
}

type agentStockStore interface {
	ListActiveAgentMembers(context.Context, string, *agentStockAgentCursor, string, int) ([]AgentStockAgent, error)
	CountActiveAgentMembers(context.Context, string, string) (int, error)
	ListAgentStockIssues(context.Context, string, *agentStockIssueCursor, string, string, string, string, int) ([]AgentStockIssue, error)
	CountAgentStockIssues(context.Context, string, string, string, string, string) (int, error)
	GetAgentStockIssue(context.Context, string, string) (AgentStockIssue, error)
	CreateAgentStockIssue(context.Context, string, string, string, string, string, agentStockIssueWrite) (AgentStockIssue, error)
	ConfirmAgentStockReceipt(context.Context, string, string, string, string, string, string, string, agentStockReceiptWrite) (AgentStockIssue, error)
	ListAgentStockBalances(context.Context, string, string, *agentStockBalanceCursor, string, string, int) ([]AgentStockBalance, error)
	CountAgentStockBalances(context.Context, string, string, string, string) (int, error)
}

type AgentStockService struct {
	store agentStockStore
}

func NewAgentStockService(store agentStockStore) (*AgentStockService, error) {
	if store == nil {
		return nil, errors.New("agent stock store is required")
	}
	return &AgentStockService{store: store}, nil
}

func (service *AgentStockService) ListIssues(
	ctx context.Context,
	companyID string,
	query AgentStockIssueQuery,
) (AgentStockIssuePage, error) {
	if !validCompanyPage(companyID, query.Page.Limit) {
		return AgentStockIssuePage{}, ErrInvalidRequest
	}

	agentUserID, err := optionalUUID(query.AgentUserID)
	if err != nil {
		return AgentStockIssuePage{}, err
	}
	locationID, err := optionalUUID(query.LocationID)
	if err != nil {
		return AgentStockIssuePage{}, err
	}
	search, err := normalizeSearch(query.Search)
	if err != nil {
		return AgentStockIssuePage{}, err
	}
	status, err := normalizeStatus(
		query.Status, "all", "awaiting_receipt", "received", "received_variance",
	)
	if err != nil {
		return AgentStockIssuePage{}, err
	}
	cursor, err := decodeCursor[agentStockIssueCursor](query.Page.Cursor)
	if err != nil || cursor != nil &&
		(cursor.AgentUserID != agentUserID || cursor.LocationID != locationID ||
			cursor.Search != search || cursor.Status != status ||
			cursor.Date == "" || !isUUID(cursor.ID)) {
		return AgentStockIssuePage{}, ErrInvalidRequest
	}
	if cursor != nil {
		date, err := time.Parse("2006-01-02", cursor.Date)
		if err != nil || date.Format("2006-01-02") != cursor.Date {
			return AgentStockIssuePage{}, ErrInvalidRequest
		}
	}
	count, err := service.store.CountAgentStockIssues(
		ctx, companyID, agentUserID, locationID, search, status,
	)
	if err != nil {
		return AgentStockIssuePage{}, err
	}
	items, err := service.store.ListAgentStockIssues(
		ctx, companyID, cursor, agentUserID, locationID, search, status, query.Page.Limit+1,
	)
	if err != nil {
		return AgentStockIssuePage{}, err
	}
	next := (*string)(nil)
	if len(items) > query.Page.Limit {
		items = items[:query.Page.Limit]
		encoded, err := encodeCursor(agentStockIssueCursor{
			Date: items[len(items)-1].IssueDate, ID: items[len(items)-1].ID,
			AgentUserID: agentUserID, LocationID: locationID, Search: search, Status: status,
		})
		if err != nil {
			return AgentStockIssuePage{}, err
		}
		next = &encoded
	}
	if items == nil {
		items = []AgentStockIssue{}
	}
	return AgentStockIssuePage{
		Items: items, Page: httpapi.PageInfo{Limit: query.Page.Limit, NextCursor: next}, TotalCount: count,
	}, nil
}

func (service *AgentStockService) ListAgents(
	ctx context.Context,
	companyID string,
	query AgentStockAgentQuery,
) (AgentStockAgentPage, error) {
	company, err := uuid.Parse(companyID)
	if err != nil || !validCompanyPage(companyID, query.Page.Limit) {
		return AgentStockAgentPage{}, ErrInvalidRequest
	}
	search, err := normalizeSearch(query.Search)
	if err != nil {
		return AgentStockAgentPage{}, err
	}
	cursor, err := decodeCursor[agentStockAgentCursor](query.Page.Cursor)
	if err != nil || cursor != nil &&
		(cursor.Search != search || cursor.FullName == "" || !isUUID(cursor.UserID)) {
		return AgentStockAgentPage{}, ErrInvalidRequest
	}
	count, err := service.store.CountActiveAgentMembers(ctx, company.String(), search)
	if err != nil {
		return AgentStockAgentPage{}, err
	}
	items, err := service.store.ListActiveAgentMembers(
		ctx, company.String(), cursor, search, query.Page.Limit+1,
	)
	if err != nil {
		return AgentStockAgentPage{}, err
	}
	next := (*string)(nil)
	if len(items) > query.Page.Limit {
		items = items[:query.Page.Limit]
		encoded, err := encodeCursor(agentStockAgentCursor{
			FullName: items[len(items)-1].FullName, UserID: items[len(items)-1].UserID, Search: search,
		})
		if err != nil {
			return AgentStockAgentPage{}, err
		}
		next = &encoded
	}
	if items == nil {
		items = []AgentStockAgent{}
	}
	return AgentStockAgentPage{
		Items: items, Page: httpapi.PageInfo{Limit: query.Page.Limit, NextCursor: next}, TotalCount: count,
	}, nil
}

func (service *AgentStockService) GetIssue(
	ctx context.Context,
	companyID, issueID string,
) (AgentStockIssue, error) {
	company, err := uuid.Parse(companyID)
	if err != nil {
		return AgentStockIssue{}, ErrInvalidRequest
	}
	id, err := parseUUID(issueID)
	if err != nil {
		return AgentStockIssue{}, err
	}
	return service.store.GetAgentStockIssue(ctx, company.String(), id)
}

func (service *AgentStockService) CreateIssue(
	ctx context.Context,
	companyID, actorID, key, requestID string,
	input AgentStockIssueInput,
) (AgentStockIssue, error) {
	company, err := uuid.Parse(companyID)
	if err != nil {
		return AgentStockIssue{}, ErrInvalidRequest
	}
	actor, err := uuid.Parse(actorID)
	if err != nil {
		return AgentStockIssue{}, ErrInvalidRequest
	}
	agentUserID, err := parseUUID(input.AgentUserID)
	if err != nil {
		return AgentStockIssue{}, err
	}
	locationID, err := parseUUID(input.LocationID)
	if err != nil {
		return AgentStockIssue{}, err
	}
	issueDate, err := time.Parse("2006-01-02", input.IssueDate)
	if err != nil || issueDate.Format("2006-01-02") != input.IssueDate {
		return AgentStockIssue{}, ErrInvalidRequest
	}
	if !idempotencyPattern.MatchString(key) || len(input.Lines) == 0 || len(input.Lines) > maxAgentIssueLines {
		return AgentStockIssue{}, ErrInvalidRequest
	}
	lines := make([]agentStockIssueLineWrite, 0, len(input.Lines))
	seen := make(map[string]struct{}, len(input.Lines))
	for _, line := range input.Lines {
		productID, err := parseUUID(line.ProductID)
		if err != nil || line.IssuedQuantity < 1 || line.IssuedQuantity > maxQuantity {
			return AgentStockIssue{}, ErrInvalidRequest
		}
		if _, exists := seen[productID]; exists {
			return AgentStockIssue{}, ErrInvalidRequest
		}
		seen[productID] = struct{}{}
		lines = append(lines, agentStockIssueLineWrite{
			ProductID: productID, IssuedQuantity: line.IssuedQuantity,
		})
	}
	sort.Slice(lines, func(i, j int) bool { return lines[i].ProductID < lines[j].ProductID })
	write := agentStockIssueWrite{
		AgentUserID: agentUserID, LocationID: locationID, IssueDate: issueDate, Lines: lines,
	}
	payload, err := json.Marshal(struct {
		Operation string               `json:"operation"`
		Write     agentStockIssueWrite `json:"write"`
	}{"agent-stock-issue.create", write})
	if err != nil {
		return AgentStockIssue{}, fmt.Errorf("encode agent stock issue: %w", err)
	}
	return service.store.CreateAgentStockIssue(
		ctx, company.String(), actor.String(), key, requestID, hash(payload), write,
	)
}

func (service *AgentStockService) ConfirmReceipt(
	ctx context.Context,
	companyID, actorID, agentUserID, issueID, key, requestID string,
	input AgentStockReceiptInput,
) (AgentStockIssue, error) {
	company, err := uuid.Parse(companyID)
	if err != nil {
		return AgentStockIssue{}, ErrInvalidRequest
	}
	actor, err := uuid.Parse(actorID)
	if err != nil {
		return AgentStockIssue{}, ErrInvalidRequest
	}
	agent, err := parseUUID(agentUserID)
	if err != nil {
		return AgentStockIssue{}, err
	}
	id, err := parseUUID(issueID)
	if err != nil || !idempotencyPattern.MatchString(key) ||
		len(input.Lines) == 0 || len(input.Lines) > maxAgentIssueLines {
		return AgentStockIssue{}, ErrInvalidRequest
	}
	input.VarianceReason = strings.TrimSpace(input.VarianceReason)
	if !validOptional(input.VarianceReason, 500) {
		return AgentStockIssue{}, ErrInvalidRequest
	}
	lines := make([]agentStockReceiptLineWrite, 0, len(input.Lines))
	seen := make(map[string]struct{}, len(input.Lines))
	for _, line := range input.Lines {
		productID, err := parseUUID(line.ProductID)
		if err != nil || line.ReceivedQuantity < 0 || line.ReceivedQuantity > maxQuantity {
			return AgentStockIssue{}, ErrInvalidRequest
		}
		if _, exists := seen[productID]; exists {
			return AgentStockIssue{}, ErrInvalidRequest
		}
		seen[productID] = struct{}{}
		lines = append(lines, agentStockReceiptLineWrite{
			ProductID: productID, ReceivedQuantity: line.ReceivedQuantity,
		})
	}
	sort.Slice(lines, func(i, j int) bool { return lines[i].ProductID < lines[j].ProductID })
	write := agentStockReceiptWrite{Lines: lines}
	if input.VarianceReason != "" {
		write.VarianceReason = stringPointer(input.VarianceReason)
	}
	payload, err := json.Marshal(struct {
		Operation string                 `json:"operation"`
		IssueID   string                 `json:"issueId"`
		AgentID   string                 `json:"agentId"`
		Write     agentStockReceiptWrite `json:"write"`
	}{"agent-stock-issue.receipt", id, agent, write})
	if err != nil {
		return AgentStockIssue{}, fmt.Errorf("encode agent stock receipt: %w", err)
	}
	return service.store.ConfirmAgentStockReceipt(
		ctx, company.String(), actor.String(), agent, id, key, requestID, hash(payload), write,
	)
}

func (service *AgentStockService) ListBalances(
	ctx context.Context,
	companyID, agentUserID string,
	query AgentStockBalanceQuery,
) (AgentStockBalancePage, error) {
	if !validCompanyPage(companyID, query.Page.Limit) {
		return AgentStockBalancePage{}, ErrInvalidRequest
	}
	agent, err := parseUUID(agentUserID)
	if err != nil {
		return AgentStockBalancePage{}, err
	}
	search, err := normalizeSearch(query.Search)
	if err != nil {
		return AgentStockBalancePage{}, err
	}
	status, err := normalizeStatus(query.Status, "active", "active", "inactive", "all")
	if err != nil {
		return AgentStockBalancePage{}, err
	}
	cursor, err := decodeCursor[agentStockBalanceCursor](query.Page.Cursor)
	if err != nil || cursor != nil &&
		(cursor.AgentUserID != agent || cursor.Search != search || cursor.Status != status ||
			cursor.SKU == "" || !isUUID(cursor.ProductID)) {
		return AgentStockBalancePage{}, ErrInvalidRequest
	}
	count, err := service.store.CountAgentStockBalances(ctx, companyID, agent, search, status)
	if err != nil {
		return AgentStockBalancePage{}, err
	}
	items, err := service.store.ListAgentStockBalances(
		ctx, companyID, agent, cursor, search, status, query.Page.Limit+1,
	)
	if err != nil {
		return AgentStockBalancePage{}, err
	}
	next := (*string)(nil)
	if len(items) > query.Page.Limit {
		items = items[:query.Page.Limit]
		encoded, err := encodeCursor(agentStockBalanceCursor{
			SKU: items[len(items)-1].ProductSKU, ProductID: items[len(items)-1].ProductID,
			Search: search, Status: status, AgentUserID: agent,
		})
		if err != nil {
			return AgentStockBalancePage{}, err
		}
		next = &encoded
	}
	if items == nil {
		items = []AgentStockBalance{}
	}
	return AgentStockBalancePage{
		Items: items, Page: httpapi.PageInfo{Limit: query.Page.Limit, NextCursor: next},
		TotalCount: count, AgentUserID: agent,
	}, nil
}
