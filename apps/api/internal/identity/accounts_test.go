package identity

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/hetawk0/sweetlife-web/apps/api/internal/auth"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/email"
	"github.com/hetawk0/sweetlife-web/apps/api/internal/notifications"
)

type fakeAccountStore struct {
	user                      User
	invitation                Invitation
	invitationReplacesID      string
	invitationHash            []byte
	invitationEmail           []byte
	invitationIdempotency     string
	resetHash                 []byte
	resetEmail                []byte
	resetIdempotency          string
	completedHash             []byte
	passwordHash              string
	profileName               string
	changedPasswordHash       string
	passwordChangeSession     string
	passwordChangeEmail       string
	passwordChangePayload     []byte
	passwordChangeKey         string
	emailChangeHash           []byte
	emailChangeOldEmail       string
	emailChangeNewEmail       string
	emailChangePayload        []byte
	emailChangeKey            string
	emailOldNoticePayload     []byte
	emailOldNoticeKey         string
	completedEmailHash        []byte
	emailVerificationEmail    string
	emailVerificationHash     []byte
	emailVerificationCode     []byte
	emailVerificationExpiry   time.Time
	emailVerificationPayload  []byte
	emailVerificationKey      string
	completedVerificationHash []byte
	consumedVerificationHash  []byte
	consumedVerificationCode  []byte
	emailVerificationValid    bool
	resetExpiry               time.Time
	acceptResult              AcceptedInvitation
	err                       error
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
	replacesInvitationID string,
	tokenHash []byte,
	expiresAt time.Time,
	sealedPayload []byte,
	idempotencyKey string,
) (Invitation, error) {
	store.invitationHash = append([]byte(nil), tokenHash...)
	store.invitationReplacesID = replacesInvitationID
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

func (store *fakeAccountStore) UpdateProfile(_ context.Context, _, fullName string) error {
	store.profileName = fullName
	return store.err
}

func (store *fakeAccountStore) ChangePassword(
	_ context.Context,
	_, _, passwordHash, sessionID, recipient string,
	payload []byte,
	idempotencyKey string,
) error {
	store.changedPasswordHash = passwordHash
	store.passwordChangeSession = sessionID
	store.passwordChangeEmail = recipient
	store.passwordChangePayload = append([]byte(nil), payload...)
	store.passwordChangeKey = idempotencyKey
	return store.err
}

func (store *fakeAccountStore) CreateEmailChange(
	_ context.Context,
	_, oldEmail, newEmail string,
	tokenHash []byte,
	_ time.Time,
	verificationPayload []byte,
	verificationKey string,
	oldNoticePayload []byte,
	oldNoticeKey string,
) error {
	store.emailChangeHash = append([]byte(nil), tokenHash...)
	store.emailChangeOldEmail = oldEmail
	store.emailChangeNewEmail = newEmail
	store.emailChangePayload = append([]byte(nil), verificationPayload...)
	store.emailChangeKey = verificationKey
	store.emailOldNoticePayload = append([]byte(nil), oldNoticePayload...)
	store.emailOldNoticeKey = oldNoticeKey
	return store.err
}

func (store *fakeAccountStore) CompleteEmailChange(
	_ context.Context, tokenHash []byte,
) error {
	store.completedEmailHash = append([]byte(nil), tokenHash...)
	return store.err
}

func (store *fakeAccountStore) CreateEmailVerification(
	_ context.Context,
	_, emailAddress string,
	tokenHash, codeHash []byte,
	expiresAt time.Time,
	payload []byte,
	idempotencyKey string,
) error {
	store.emailVerificationEmail = emailAddress
	store.emailVerificationHash = append([]byte(nil), tokenHash...)
	store.emailVerificationCode = append([]byte(nil), codeHash...)
	store.emailVerificationExpiry = expiresAt
	store.emailVerificationPayload = append([]byte(nil), payload...)
	store.emailVerificationKey = idempotencyKey
	return store.err
}

func (store *fakeAccountStore) GetEmailVerificationChallenge(
	context.Context, string,
) ([]byte, error) {
	if len(store.emailVerificationHash) == 0 {
		return nil, ErrEmailVerificationInvalid
	}
	return append([]byte(nil), store.emailVerificationHash...), store.err
}

func (store *fakeAccountStore) CompleteEmailVerification(
	_ context.Context, tokenHash []byte,
) error {
	store.completedVerificationHash = append([]byte(nil), tokenHash...)
	return store.err
}

func (store *fakeAccountStore) ConsumeEmailVerificationCode(
	_ context.Context, _ string, challengeHash, codeHash []byte,
) (bool, error) {
	store.consumedVerificationHash = append([]byte(nil), challengeHash...)
	store.consumedVerificationCode = append([]byte(nil), codeHash...)
	return store.emailVerificationValid, store.err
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
	authService, err := NewAuthService(
		authStore, sessions, make([]byte, 32), make([]byte, 32),
	)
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

func newProfileTestAccountService(
	t *testing.T,
	store *fakeAccountStore,
	user User,
) (*AccountService, *notifications.PayloadCipher) {
	t.Helper()
	authStore := &fakeAuthenticatorStore{userByID: user, rateAllowed: true}
	sessions, err := NewSessionManager(&fakeSessionStore{})
	if err != nil {
		t.Fatalf("create session manager: %v", err)
	}
	authService, err := NewAuthService(
		authStore, sessions, make([]byte, 32), make([]byte, 32),
	)
	if err != nil {
		t.Fatalf("create auth service: %v", err)
	}
	payloadCipher, err := notifications.NewPayloadCipher(make([]byte, 32))
	if err != nil {
		t.Fatalf("create notification payload cipher: %v", err)
	}
	service, err := NewAccountService(
		store, authService, true, payloadCipher, "https://sweetlife.example",
	)
	if err != nil {
		t.Fatalf("create account service: %v", err)
	}
	return service, payloadCipher
}

func TestUpdateProfileTrimsAndValidatesName(t *testing.T) {
	t.Parallel()

	store := &fakeAccountStore{}
	service, _ := newProfileTestAccountService(t, store, User{ID: "user-1"})
	if err := service.UpdateProfile(context.Background(), "user-1", "  Ada Lovelace  "); err != nil {
		t.Fatalf("update profile: %v", err)
	}
	if store.profileName != "Ada Lovelace" {
		t.Fatalf("stored profile name = %q", store.profileName)
	}
	if err := service.UpdateProfile(context.Background(), "user-1", "   "); err != ErrInvalidAccount {
		t.Fatalf("empty profile name error = %v, want invalid account", err)
	}
}

func TestChangePasswordVerifiesAndStoresSecurityNotice(t *testing.T) {
	t.Parallel()

	oldHash, err := auth.HashPassword("old secure password phrase")
	if err != nil {
		t.Fatalf("hash old test password: %v", err)
	}
	store := &fakeAccountStore{}
	service, payloadCipher := newProfileTestAccountService(t, store, User{
		ID: "user-1", FullName: "Ada Lovelace", Email: "ada@example.test",
		PasswordHash: oldHash, IsActive: true,
	})
	if err := service.ChangePassword(
		context.Background(), "user-1", "old secure password phrase",
		"new secure password phrase", "session-current", "127.0.0.1:1234",
	); err != nil {
		t.Fatalf("change account password: %v", err)
	}
	valid, err := auth.VerifyPassword("new secure password phrase", store.changedPasswordHash)
	if err != nil || !valid {
		t.Fatalf("new password hash verification = %t, err=%v", valid, err)
	}
	if store.passwordChangeSession != "session-current" || store.passwordChangeEmail != "ada@example.test" ||
		!strings.HasPrefix(store.passwordChangeKey, "password-change:") {
		t.Fatal("password change did not preserve the current session and queue a security notice")
	}
	plaintext, err := payloadCipher.Open(store.passwordChangePayload, notifications.PayloadContext{
		Category: "account_security", TemplateKey: "security_notice",
		RecipientEmail: "ada@example.test", IdempotencyKey: store.passwordChangeKey,
	})
	if err != nil {
		t.Fatalf("decrypt password change notice: %v", err)
	}
	if strings.Contains(string(plaintext), "old secure password phrase") ||
		strings.Contains(string(plaintext), "new secure password phrase") {
		t.Fatal("security notice must not contain account passwords")
	}
}

func TestChangePasswordRejectsIncorrectCurrentPassword(t *testing.T) {
	t.Parallel()

	oldHash, err := auth.HashPassword("old secure password phrase")
	if err != nil {
		t.Fatalf("hash old test password: %v", err)
	}
	store := &fakeAccountStore{}
	service, _ := newProfileTestAccountService(t, store, User{
		ID: "user-1", PasswordHash: oldHash, IsActive: true,
	})
	if err := service.ChangePassword(
		context.Background(), "user-1", "incorrect password phrase",
		"new secure password phrase", "session-current", "127.0.0.1:1234",
	); err != ErrInvalidCredentials {
		t.Fatalf("wrong current password error = %v", err)
	}
	if store.changedPasswordHash != "" {
		t.Fatal("password must not be changed after incorrect reauthentication")
	}
}

func TestChangePasswordRejectsReusingCurrentPassword(t *testing.T) {
	t.Parallel()

	oldHash, err := auth.HashPassword("old secure password phrase")
	if err != nil {
		t.Fatalf("hash old test password: %v", err)
	}
	store := &fakeAccountStore{}
	service, _ := newProfileTestAccountService(t, store, User{
		ID: "user-1", PasswordHash: oldHash, IsActive: true,
	})
	if err := service.ChangePassword(
		context.Background(), "user-1", "old secure password phrase",
		"old secure password phrase", "session-current", "127.0.0.1:1234",
	); err != ErrPasswordReused {
		t.Fatalf("reused password error = %v, want password reuse", err)
	}
	if store.changedPasswordHash != "" {
		t.Fatal("password must not be persisted when it matches the current password")
	}
}

func TestEmailChangeUsesOneTimeTokenAndEncryptedNotifications(t *testing.T) {
	t.Parallel()

	oldHash, err := auth.HashPassword("old secure password phrase")
	if err != nil {
		t.Fatalf("hash test password: %v", err)
	}
	store := &fakeAccountStore{}
	service, payloadCipher := newProfileTestAccountService(t, store, User{
		ID: "user-1", FullName: "Ada Lovelace", Email: "ada@example.test",
		PasswordHash: oldHash, IsActive: true,
	})
	if err := service.RequestEmailChange(
		context.Background(), "user-1", "old secure password phrase",
		"New.Address@example.test", "127.0.0.1:1234",
	); err != nil {
		t.Fatalf("request email change: %v", err)
	}
	if len(store.emailChangeHash) != 32 || store.emailChangeNewEmail != "new.address@example.test" ||
		store.emailChangeOldEmail != "ada@example.test" ||
		!strings.HasPrefix(store.emailChangeKey, "email-change-verify:") ||
		!strings.HasPrefix(store.emailOldNoticeKey, "email-change-notice:") {
		t.Fatal("email change was not stored with normalized address, token hash and notice keys")
	}
	verificationPlaintext, err := payloadCipher.Open(store.emailChangePayload, notifications.PayloadContext{
		Category: "account_security", TemplateKey: "email_change_verification",
		RecipientEmail: "new.address@example.test", IdempotencyKey: store.emailChangeKey,
	})
	if err != nil {
		t.Fatalf("decrypt email verification payload: %v", err)
	}
	var verificationData email.TemplateData
	if err := json.Unmarshal(verificationPlaintext, &verificationData); err != nil {
		t.Fatalf("decode email verification payload: %v", err)
	}
	verificationURL, err := url.Parse(verificationData.ActionURL)
	if err != nil {
		t.Fatalf("parse email verification URL: %v", err)
	}
	token := strings.TrimPrefix(verificationURL.Fragment, "token=")
	if verificationURL.Path != "/verify-email-change" || verificationURL.Query().Has("token") || token == "" {
		t.Fatalf("email verification URL = %q", verificationData.ActionURL)
	}
	if strings.Contains(string(store.emailChangePayload), token) {
		t.Fatal("encrypted verification payload must not contain the plaintext token")
	}
	oldNoticePlaintext, err := payloadCipher.Open(store.emailOldNoticePayload, notifications.PayloadContext{
		Category: "account_security", TemplateKey: "security_notice",
		RecipientEmail: "ada@example.test", IdempotencyKey: store.emailOldNoticeKey,
	})
	if err != nil {
		t.Fatalf("decrypt old email security notice: %v", err)
	}
	if !strings.Contains(string(oldNoticePlaintext), "new.address@example.test") {
		t.Fatal("old email security notice must identify the requested new address")
	}
	if err := service.CompleteEmailChange(
		context.Background(), token, "127.0.0.1:1234",
	); err != nil {
		t.Fatalf("complete email change: %v", err)
	}
	if string(store.completedEmailHash) != string(store.emailChangeHash) {
		t.Fatal("email verification must consume the stored token hash")
	}
}

func TestRequestEmailVerificationSendsLinkAndOneTimeCode(t *testing.T) {
	t.Parallel()

	oldHash, err := auth.HashPassword("old secure password phrase")
	if err != nil {
		t.Fatalf("hash test password: %v", err)
	}
	store := &fakeAccountStore{}
	service, payloadCipher := newProfileTestAccountService(t, store, User{
		ID: "user-1", FullName: "Ada Lovelace", Email: "ada@example.test",
		PasswordHash: oldHash, IsActive: true,
	})
	if err := service.RequestEmailVerification(
		context.Background(), "user-1", "old secure password phrase", "127.0.0.1:1234",
	); err != nil {
		t.Fatalf("request current email verification: %v", err)
	}
	if store.emailVerificationEmail != "ada@example.test" ||
		len(store.emailVerificationHash) != 32 || len(store.emailVerificationCode) != 32 ||
		!store.emailVerificationExpiry.After(time.Now()) ||
		!strings.HasPrefix(store.emailVerificationKey, "email-verification:") {
		t.Fatal("email verification request was not stored with its expected token and expiry")
	}

	plaintext, err := payloadCipher.Open(store.emailVerificationPayload, notifications.PayloadContext{
		Category: "account_security", TemplateKey: "email_verification",
		RecipientEmail: "ada@example.test", IdempotencyKey: store.emailVerificationKey,
	})
	if err != nil {
		t.Fatalf("decrypt email verification message: %v", err)
	}
	var data email.TemplateData
	if err := json.Unmarshal(plaintext, &data); err != nil {
		t.Fatalf("decode email verification message: %v", err)
	}
	verificationURL, err := url.Parse(data.ActionURL)
	if err != nil {
		t.Fatalf("parse email verification link: %v", err)
	}
	token := strings.TrimPrefix(verificationURL.Fragment, "token=")
	tokenHash, err := auth.HashOpaqueToken(token)
	if err != nil || verificationURL.Path != "/verify-email" || token == "" ||
		string(tokenHash[:]) != string(store.emailVerificationHash) {
		t.Fatalf("email verification link does not match stored token: url=%q err=%v", data.ActionURL, err)
	}
	if !isSixDigitOTP(data.Code) {
		t.Fatalf("verification code has invalid format: %q", data.Code)
	}
	if strings.Contains(string(store.emailVerificationPayload), token) ||
		strings.Contains(string(store.emailVerificationPayload), data.Code) {
		t.Fatal("email verification link and code must remain encrypted in the outbox")
	}

	store.emailVerificationValid = true
	if err := service.VerifyEmailCode(
		context.Background(), "user-1", data.Code, "127.0.0.1:1234",
	); err != nil {
		t.Fatalf("verify email with code: %v", err)
	}
	if string(store.consumedVerificationHash) != string(store.emailVerificationHash) ||
		len(store.consumedVerificationCode) != 32 {
		t.Fatal("verification code was not checked against the active challenge hash")
	}
}

func TestCompleteEmailVerificationUsesSingleUseTokenHash(t *testing.T) {
	t.Parallel()

	oldHash, err := auth.HashPassword("old secure password phrase")
	if err != nil {
		t.Fatalf("hash test password: %v", err)
	}
	store := &fakeAccountStore{}
	service, payloadCipher := newProfileTestAccountService(t, store, User{
		ID: "user-1", FullName: "Ada Lovelace", Email: "ada@example.test",
		PasswordHash: oldHash, IsActive: true,
	})
	if err := service.RequestEmailVerification(
		context.Background(), "user-1", "old secure password phrase", "127.0.0.1:1234",
	); err != nil {
		t.Fatalf("request current email verification: %v", err)
	}
	plaintext, err := payloadCipher.Open(store.emailVerificationPayload, notifications.PayloadContext{
		Category: "account_security", TemplateKey: "email_verification",
		RecipientEmail: "ada@example.test", IdempotencyKey: store.emailVerificationKey,
	})
	if err != nil {
		t.Fatalf("decrypt email verification message: %v", err)
	}
	var data email.TemplateData
	if err := json.Unmarshal(plaintext, &data); err != nil {
		t.Fatalf("decode email verification message: %v", err)
	}
	verificationURL, err := url.Parse(data.ActionURL)
	if err != nil {
		t.Fatalf("parse email verification link: %v", err)
	}
	token := strings.TrimPrefix(verificationURL.Fragment, "token=")
	if err := service.CompleteEmailVerification(
		context.Background(), token, "127.0.0.1:1234",
	); err != nil {
		t.Fatalf("complete email verification: %v", err)
	}
	tokenHash, err := auth.HashOpaqueToken(token)
	if err != nil || string(tokenHash[:]) != string(store.completedVerificationHash) {
		t.Fatalf("email verification did not store only the token hash: err=%v", err)
	}
}

func TestCreateInvitationStoresOnlyHashAndEncryptedEmail(t *testing.T) {
	t.Parallel()

	store := &fakeAccountStore{}
	service, payloadCipher := newTestAccountService(t, store, true)
	invitation, err := service.CreateInvitation(
		context.Background(), "owner-1", "company-1", "staff@example.test", "warehouse", "",
	)
	if err != nil {
		t.Fatalf("create invitation: %v", err)
	}
	if invitation.ID != "invitation-1" || len(store.invitationHash) != 32 ||
		!store.resetExpiry.After(time.Now()) ||
		!strings.HasPrefix(store.invitationIdempotency, "invitation:") {
		t.Fatal("invitation was not saved with its expected expiry and idempotency key")
	}
	if store.invitationReplacesID != "" {
		t.Fatalf("new invitation unexpectedly replaces %q", store.invitationReplacesID)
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

func TestCreateInvitationCanReplacePendingInvitation(t *testing.T) {
	t.Parallel()

	store := &fakeAccountStore{}
	service, _ := newTestAccountService(t, store, true)
	replacedID := "11111111-1111-4111-8111-111111111111"
	if _, err := service.CreateInvitation(
		context.Background(), "owner-1", "company-1", "staff@example.test", "warehouse", replacedID,
	); err != nil {
		t.Fatalf("replace pending invitation: %v", err)
	}
	if store.invitationReplacesID != replacedID {
		t.Fatalf("replaced invitation ID = %q, want %q", store.invitationReplacesID, replacedID)
	}
	if _, err := service.CreateInvitation(
		context.Background(), "owner-1", "company-1", "staff@example.test", "warehouse", "invalid",
	); err != ErrInvalidAccount {
		t.Fatalf("invalid replacement ID error = %v", err)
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
		context.Background(), "owner-1", "company-1", "staff@example.test", "warehouse", "",
	); err != ErrEmailUnavailable {
		t.Fatalf("expected email to be unavailable, got %v", err)
	}
	if len(store.invitationHash) != 0 {
		t.Fatal("invitation must not be persisted when delivery is not configured")
	}
}
