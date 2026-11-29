package notifications

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/hetawk0/sweetlife-web/apps/api/internal/email"
)

type testDispatcherRepository struct {
	messages []queuedEmail
	sent     []string
	failed   []queuedEmail
}

func (repo *testDispatcherRepository) claim(context.Context, int) ([]queuedEmail, error) {
	return repo.messages, nil
}

func (repo *testDispatcherRepository) markSent(_ context.Context, id string) error {
	repo.sent = append(repo.sent, id)
	return nil
}

func (repo *testDispatcherRepository) markFailed(_ context.Context, message queuedEmail) error {
	repo.failed = append(repo.failed, message)
	return nil
}

type testEmailSender func(context.Context, email.Message) (email.Receipt, error)

func (sender testEmailSender) Send(ctx context.Context, message email.Message) (email.Receipt, error) {
	return sender(ctx, message)
}

func TestDispatcherSendsInvitationAndMarksItSent(t *testing.T) {
	t.Parallel()

	const recipient = "staff@example.test"
	const idempotencyKey = "invitation:test-key"
	payload, err := json.Marshal(email.TemplateData{
		Name: "there", Company: "Sweet Life Water", Role: "agent",
		ActionURL: "https://sweetlife.example/invite/accept?token=opaque",
	})
	if err != nil {
		t.Fatalf("encode invitation email payload: %v", err)
	}
	repository := &testDispatcherRepository{messages: []queuedEmail{{
		ID: "notification-1", Category: "user_management", TemplateKey: "user_invitation",
		RecipientEmail: recipient, IdempotencyKey: idempotencyKey, Payload: payload,
	}}}
	var sentMessage email.Message
	dispatcher, err := newDispatcher(repository, testEmailSender(func(
		_ context.Context, message email.Message,
	) (email.Receipt, error) {
		sentMessage = message
		return email.Receipt{ID: "provider-message-1", Status: "queued"}, nil
	}))
	if err != nil {
		t.Fatalf("create email dispatcher: %v", err)
	}
	if err := dispatcher.DispatchPending(context.Background()); err != nil {
		t.Fatalf("dispatch invitation email: %v", err)
	}
	if len(repository.sent) != 1 || repository.sent[0] != "notification-1" ||
		len(repository.failed) != 0 {
		t.Fatalf("email delivery state: sent=%v failed=%v", repository.sent, repository.failed)
	}
	if len(sentMessage.To) != 1 || sentMessage.To[0] != recipient ||
		sentMessage.IdempotencyKey != idempotencyKey ||
		!strings.Contains(sentMessage.Text, "https://sweetlife.example/invite/accept?token=opaque") {
		t.Fatalf("invitation email sent = %#v", sentMessage)
	}
}

func TestDispatcherMarksProviderFailuresForRetry(t *testing.T) {
	t.Parallel()

	payload, err := json.Marshal(email.TemplateData{
		Name: "there", Company: "Sweet Life Water", Role: "agent",
		ActionURL: "https://sweetlife.example/invite/accept?token=opaque",
	})
	if err != nil {
		t.Fatalf("encode invitation email payload: %v", err)
	}
	repository := &testDispatcherRepository{messages: []queuedEmail{{
		ID: "notification-1", Category: "user_management", TemplateKey: "user_invitation",
		RecipientEmail: "staff@example.test", IdempotencyKey: "invitation:test-key",
		Payload: payload, Attempts: 1,
	}}}
	dispatcher, err := newDispatcher(repository, testEmailSender(func(
		context.Context, email.Message,
	) (email.Receipt, error) {
		return email.Receipt{}, errors.New("provider unavailable")
	}))
	if err != nil {
		t.Fatalf("create email dispatcher: %v", err)
	}
	if err := dispatcher.DispatchPending(context.Background()); err != nil {
		t.Fatalf("failed provider response should be recorded for retry: %v", err)
	}
	if len(repository.sent) != 0 || len(repository.failed) != 1 ||
		repository.failed[0].ID != "notification-1" {
		t.Fatalf("provider failure state: sent=%v failed=%v", repository.sent, repository.failed)
	}
}
