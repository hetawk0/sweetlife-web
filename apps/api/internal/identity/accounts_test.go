package identity

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/enochdongbo/sweetlife-web/apps/api/internal/email"
	"github.com/enochdongbo/sweetlife-web/apps/api/internal/notifications"
)

type fakeAccountStore struct {
	user                  User
	invitation            Invitation
	invitationHash        []byte
	invitationEmail       []byte
	invitationIdempotency string
	resetHash             []byte
	resetEmail            []byte
	resetIdempotency      string
	completedHash         []byte
	passwordHash          string
	resetExpiry           time.Time
	acceptResult          AcceptedInvitation
	err                   error
}

func (store *fakeAccountStore) FindUserByEmail(context.Context, string) (User, error) {
	if store.err != nil {
		return User{}, store.err
	}
	if store.user.ID == "" {
		return User{}, ErrNotFound
	}
	return store.user, nil
}

func (store *fakeAccountStore) CreateInvitation(
	_ context.Context,
	_, _, emailAddress, role string,
	tokenHash []byte,
	expiresAt time.Time,
	sealedPayload []byte,
	idempotencyKey string,
) (Invitation, error) {
	store.invitationHash = append([]byte(nil), tokenHash...)
	store.resetExpiry = expiresAt
	store.invitationEmail = append([]byte(nil), sealedPayload...)
	store.invitationIdempotency = idempotencyKey
	invitation := store.invitation
	invitation.ID = "invitation-1"
	invitation.Email = emailAddress
	invitation.Role = role
	return invitation, store.err
}

func (store *fakeAccountStore) AcceptInvitation(
	context.Context, []byte, string, string, string,
) (AcceptedInvitation, error) {
	return store.acceptResult, store.err
}

func (store *fakeAccountStore) CreatePasswordReset(
	_ context.Context,
	_ string,
	tokenHash []byte,
	expiresAt time.Time,
	sealedPayload []byte,
	idempotencyKey string,
) error {
	store.resetHash = append([]byte(nil), tokenHash...)
	store.resetExpiry = expiresAt
	store.resetEmail = append([]byte(nil), sealedPayload...)
	store.resetIdempotency = idempotencyKey
	return store.err
}

func (store *fakeAccountStore) CompletePasswordReset(
	_ context.Context, tokenHash []byte, passwordHash string,
) (User, error) {
	store.completedHash = append([]byte(nil), tokenHash...)
	store.passwordHash = passwordHash
	return User{}, store.err
}

func newTestAccountService(
	t *testing.T,
	store *fakeAccountStore,
	emailEnabled bool,
) (*AccountService, *notifications.PayloadCipher) {
	t.Helper()
	authStore := &fakeAuthenticatorStore{rateAllowed: true}
	sessions, err := NewSessionManager(&fakeSessionStore{})
	if err != nil {
		t.Fatalf("create session manager: %v", err)
	}
	authService, err := NewAuthService(authStore, sessions, nil, make([]byte, 32))
	if err != nil {
		t.Fatalf("create auth service: %v", err)
	}
	payloadCipher, err := notifications.NewPayloadCipher(make([]byte, 32))
	if err != nil {
		t.Fatalf("create notification payload cipher: %v", err)
	}
	service, err := NewAccountService(
		store, authService, emailEnabled, payloadCipher, "https://sweetlife.example",
	)
	if err != nil {
		t.Fatalf("create account service: %v", err)
	}
	return service, payloadCipher
}

func TestCreateInvitationStoresOnlyHashAndEncryptedEmail(t *testing.T) {
	t.Parallel()

	store := &fakeAccountStore{}
	service, payloadCipher := newTestAccountService(t, store, true)
	invitation, err := service.CreateInvitation(
		context.Background(), "owner-1", "company-1", "staff@example.test", "warehouse",
	)
	if err != nil {
		t.Fatalf("create invitation: %v", err)
	}
	if invitation.ID != "invitation-1" || len(store.invitationHash) != 32 ||
		!store.resetExpiry.After(time.Now()) ||
		!strings.HasPrefix(store.invitationIdempotency, "invitation:") {
		t.Fatal("invitation was not saved with its expected expiry and idempotency key")
	}
	plaintext, err := payloadCipher.Open(store.invitationEmail, notifications.PayloadContext{
		Category: "user_management", TemplateKey: "user_invitation",
		RecipientEmail: "staff@example.test", IdempotencyKey: store.invitationIdempotency,
	})
	if err != nil {
		t.Fatalf("decrypt invitation email payload: %v", err)
	}
	var data email.TemplateData
	if err := json.Unmarshal(plaintext, &data); err != nil {
		t.Fatalf("decode invitation email payload: %v", err)
	}
	if !strings.HasPrefix(data.ActionURL, "https://sweetlife.example/invite/accept?token=") {
		t.Fatalf("invitation email payload has no acceptance link: %q", data.ActionURL)
	}
	if strings.Contains(string(store.invitationEmail), data.ActionURL) {
		t.Fatal("encrypted invitation payload must not contain the plaintext link")
	}
}

func TestPasswordResetRequestStoresHashAndEncryptedEmail(t *testing.T) {
	t.Parallel()

	store := &fakeAccountStore{user: User{
		ID: "user-1", Email: "person@example.test", FullName: "Person", IsActive: true,
	}}
	service, payloadCipher := newTestAccountService(t, store, true)
	before := time.Now()
	if err := service.RequestPasswordReset(context.Background(), "person@example.test", "127.0.0.1:1234"); err != nil {
		t.Fatalf("request password reset: %v", err)
	}
	if len(store.resetHash) != 32 || store.resetExpiry.Before(before.Add(29*time.Minute)) ||
		store.resetExpiry.After(before.Add(31*time.Minute)) ||
		!strings.HasPrefix(store.resetIdempotency, "password-reset:") {
		t.Fatal("password reset was not stored with the expected expiry and idempotency key")
	}
	plaintext, err := payloadCipher.Open(store.resetEmail, notifications.PayloadContext{
		Category: "account_security", TemplateKey: "password_reset",
		RecipientEmail: "person@example.test", IdempotencyKey: store.resetIdempotency,
	})
	if err != nil {
		t.Fatalf("decrypt password reset email payload: %v", err)
	}
	var data email.TemplateData
	if err := json.Unmarshal(plaintext, &data); err != nil {
		t.Fatalf("decode password reset email payload: %v", err)
	}
	if !strings.HasPrefix(data.ActionURL, "https://sweetlife.example/reset-password?token=") {
		t.Fatalf("password reset payload has no action link: %q", data.ActionURL)
	}
	if strings.Contains(string(store.resetEmail), data.ActionURL) {
		t.Fatal("encrypted reset payload must not contain the plaintext link")
	}
}

func TestAccountActionEmailRequiresConfiguredDelivery(t *testing.T) {
	t.Parallel()

	store := &fakeAccountStore{}
	service, _ := newTestAccountService(t, store, false)
	if _, err := service.CreateInvitation(
		context.Background(), "owner-1", "company-1", "staff@example.test", "warehouse",
	); err != ErrEmailUnavailable {
		t.Fatalf("expected email to be unavailable, got %v", err)
	}
	if len(store.invitationHash) != 0 {
		t.Fatal("invitation must not be persisted when delivery is not configured")
	}
}
