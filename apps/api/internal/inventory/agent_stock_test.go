package inventory

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/httpapi"
)

type unusedAgentStockStore struct {
	agentStockStore
}

func TestAgentStockServiceRejectsInvalidIssueLines(t *testing.T) {
	service, err := NewAgentStockService(unusedAgentStockStore{})
	if err != nil {
		t.Fatal(err)
	}
	companyID, actorID, agentID, locationID, productID := uuid.NewString(), uuid.NewString(),
		uuid.NewString(), uuid.NewString(), uuid.NewString()
	base := AgentStockIssueInput{
		AgentUserID: agentID,
		LocationID:  locationID,
		IssueDate:   time.Now().Format("2006-01-02"),
		Lines:       []AgentStockIssueLineInput{{ProductID: productID, IssuedQuantity: 1}},
	}
	tests := []struct {
		name  string
		lines []AgentStockIssueLineInput
	}{
		{
			name: "duplicate product",
			lines: []AgentStockIssueLineInput{
				{ProductID: productID, IssuedQuantity: 1},
				{ProductID: productID, IssuedQuantity: 2},
			},
		},
		{name: "zero quantity", lines: []AgentStockIssueLineInput{{ProductID: productID}}},
		{name: "missing products", lines: nil},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			input := base
			input.Lines = test.lines
			if _, err := service.CreateIssue(
				context.Background(), companyID, actorID, "issue-key-123", "", input,
			); !errors.Is(err, ErrInvalidRequest) {
				t.Fatalf("CreateIssue error = %v, want invalid request", err)
			}
		})
	}
}

func TestAgentStockServiceRejectsInvalidReceiptLines(t *testing.T) {
	service, err := NewAgentStockService(unusedAgentStockStore{})
	if err != nil {
		t.Fatal(err)
	}
	companyID, actorID, agentID, issueID, productID := uuid.NewString(), uuid.NewString(),
		uuid.NewString(), uuid.NewString(), uuid.NewString()
	input := AgentStockReceiptInput{
		Lines: []AgentStockReceiptLineInput{{ProductID: productID, ReceivedQuantity: -1}},
	}
	if _, err := service.ConfirmReceipt(
		context.Background(), companyID, actorID, agentID, issueID, "receipt-key-123", "", input,
	); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("ConfirmReceipt error = %v, want invalid request", err)
	}
}

func TestAgentStockServiceRejectsMalformedAgentCursor(t *testing.T) {
	service, err := NewAgentStockService(unusedAgentStockStore{})
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.ListAgents(context.Background(), uuid.NewString(), AgentStockAgentQuery{
		Page: httpapi.PageQuery{Limit: 10, Cursor: "not-a-valid-cursor"},
	})
	if !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("ListAgents error = %v, want invalid request", err)
	}
}
