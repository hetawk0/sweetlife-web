package identity

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/hetawk0/sweetlife-web/apps/api/internal/auth"
)

type fakeAuthenticatorStore struct {
	user               User
	userByID           User
	userByEmail        User
	userByGoogle       User
	googleLinked       bool
	acceptedInvite     AcceptedInvitation
	invitationAdded    bool
	rateAllowed        bool
	challenge          Challenge
	activeTOTP         []byte
	pendingTOTP        []byte
	recoveryHashes     [][]byte
	usedRecovery       [][]byte
	createdPurpose     ChallengePurpose
	mfaEmailOptions    MFAEmailOptions
	mfaAccountSettings MFAAccountSettings
	mfaEmailCode       string
	mfaEmailHash       []byte
	mfaEmailQueued     int
	mfaEmailUsed       bool
	challengeTries     int
	err                error
}

func (store *fakeAuthenticatorStore) AllowLoginAttempt(
	context.Context,
	[][]byte,
	time.Duration,
	int,
	time.Duration,
) (bool, error) {
	if !store.rateAllowed {
		return false, nil
	}
	return true, nil
}

func (store *fakeAuthenticatorStore) FindUserByLogin(context.Context, string) (User, error) {
	if store.err != nil {
		return User{}, store.err
	}
	return store.user, nil
}

func (store *fakeAuthenticatorStore) FindUserByID(context.Context, string) (User, error) {
	if store.err != nil {
		return User{}, store.err
	}
	return store.userByID, nil
}

func (store *fakeAuthenticatorStore) FindUserByEmail(context.Context, string) (User, error) {
	if store.err != nil {
		return User{}, store.err
	}
	if store.userByEmail.ID == "" {
		return User{}, ErrNotFound
	}
	return store.userByEmail, nil
}

func (store *fakeAuthenticatorStore) FindUserByGoogleSubject(context.Context, string) (User, error) {
	if store.err != nil {
		return User{}, store.err
	}
	if store.userByGoogle.ID == "" {
		return User{}, ErrNotFound
	}
	return store.userByGoogle, nil
}

func (store *fakeAuthenticatorStore) LinkGoogleIdentity(context.Context, string, auth.GoogleIdentity) error {
	store.googleLinked = true
	return store.err
}

func (store *fakeAuthenticatorStore) AcceptGoogleInvitation(
	context.Context,
	[]byte,
	auth.GoogleIdentity,
) (AcceptedInvitation, error) {
	if store.err != nil {
		return AcceptedInvitation{}, store.err
	}
	return store.acceptedInvite, nil
}

func (store *fakeAuthenticatorStore) AcceptInvitation(
	context.Context, []byte, string, string, string,
) (AcceptedInvitation, error) {
	store.invitationAdded = true
	return AcceptedInvitation{}, store.err
}

func (store *fakeAuthenticatorStore) CreateChallenge(
	_ context.Context,
	_ string,
	purpose ChallengePurpose,
	_ []byte,
	_ time.Time,
) error {
	store.createdPurpose = purpose
	return store.err
}

func (store *fakeAuthenticatorStore) FindChallenge(context.Context, []byte) (Challenge, error) {
	return store.challenge, store.err
}

func (store *fakeAuthenticatorStore) GetMFAEmailOptions(context.Context, []byte) (MFAEmailOptions, error) {
	return store.mfaEmailOptions, store.err
}

func (store *fakeAuthenticatorStore) GetMFAAccountSettings(context.Context, string) (MFAAccountSettings, error) {
	settings := store.mfaAccountSettings
	settings.Enabled = store.userByID.MFAEnabled
	return settings, store.err
}

func (store *fakeAuthenticatorStore) SetMFAEmailBackup(_ context.Context, _ string, enabled bool) error {
	if store.err != nil {
		return store.err
	}
	store.mfaAccountSettings.EmailBackupEnabled = enabled
	return nil
}

func (store *fakeAuthenticatorStore) QueueMFAEmailCode(
	_ context.Context,
	_ []byte,
	codeHash []byte,
	code string,
) (bool, error) {
	if store.err != nil {
		return false, store.err
	}
	if store.mfaEmailOptions.Requested {
		return false, nil
	}
	store.mfaEmailCode = code
	store.mfaEmailHash = append([]byte(nil), codeHash...)
	store.mfaEmailQueued++
	store.mfaEmailOptions.Requested = true
	return true, nil
}

func (store *fakeAuthenticatorStore) ConsumeMFAEmailCode(
	_ context.Context,
	_ []byte,
	codeHash []byte,
) (bool, error) {
	if store.err != nil {
		return false, store.err
	}
	if store.mfaEmailUsed || !store.mfaEmailOptions.Requested || !bytes.Equal(store.mfaEmailHash, codeHash) {
		return false, nil
	}
	store.mfaEmailUsed = true
	return true, nil
}

func (store *fakeAuthenticatorStore) IncrementChallengeAttempts(context.Context, []byte) error {
	store.challengeTries++
	return store.err
}

func (store *fakeAuthenticatorStore) ConsumeChallenge(context.Context, []byte) error {
	return store.err
}

func (store *fakeAuthenticatorStore) SavePendingTOTP(_ context.Context, _ string, secret []byte) error {
	store.pendingTOTP = append([]byte(nil), secret...)
	return store.err
}

func (store *fakeAuthenticatorStore) GetTOTPSecrets(context.Context, string) ([]byte, []byte, error) {
	return append([]byte(nil), store.activeTOTP...), append([]byte(nil), store.pendingTOTP...), store.err
}

func (store *fakeAuthenticatorStore) EnableAccountMFA(
	_ context.Context, _ string, secret []byte, recoveryHashes [][]byte,
) error {
	store.activeTOTP = append([]byte(nil), secret...)
	store.pendingTOTP = nil
	store.recoveryHashes = recoveryHashes
	store.userByID.MFAEnabled = true
	return store.err
}

func (store *fakeAuthenticatorStore) DisableAccountMFA(context.Context, string) error {
	store.activeTOTP = nil
	store.pendingTOTP = nil
	store.recoveryHashes = nil
	store.usedRecovery = nil
	store.userByID.MFAEnabled = false
	store.mfaAccountSettings.EmailBackupEnabled = false
	return store.err
}

func (store *fakeAuthenticatorStore) ConsumeRecoveryCode(_ context.Context, _ string, hash []byte) (bool, error) {
	if store.err != nil {
		return false, store.err
	}
	for index, candidate := range store.recoveryHashes {
		if !bytes.Equal(candidate, hash) {
			continue
		}
		store.recoveryHashes = append(store.recoveryHashes[:index], store.recoveryHashes[index+1:]...)
		store.usedRecovery = append(store.usedRecovery, append([]byte(nil), hash...))
		return true, nil
	}
	return false, nil
}

func TestSuperAdminCanRequestAndUseOneTimeEmailMFACode(t *testing.T) {
	t.Parallel()

	mfaKey := []byte("01234567890123456789012345678901")
	secret, err := auth.NewTOTPSecret()
	if err != nil {
		t.Fatalf("create TOTP secret: %v", err)
	}
	encryptedSecret, err := auth.EncryptTOTPSecret(mfaKey, secret)
	if err != nil {
		t.Fatalf("encrypt TOTP secret: %v", err)
	}
	store := &fakeAuthenticatorStore{
		challenge: Challenge{
			UserID: "super-admin-1", Purpose: ChallengeMFAlogin, TOTPSecretEnc: encryptedSecret,
		},
		mfaEmailOptions: MFAEmailOptions{Available: true},
	}
	sessionStore := &fakeSessionStore{session: Session{ID: "session-1", UserID: "super-admin-1"}}
	sessions, err := NewSessionManager(sessionStore)
	if err != nil {
		t.Fatalf("create session manager: %v", err)
	}
	service, err := NewAuthService(store, sessions, mfaKey, make([]byte, 32))
	if err != nil {
		t.Fatalf("create auth service: %v", err)
	}
	challengeToken, _, err := auth.NewOpaqueToken()
	if err != nil {
		t.Fatalf("create login challenge: %v", err)
	}

	options, err := service.RequestMFAEmailCode(context.Background(), challengeToken)
	if err != nil {
		t.Fatalf("request email backup code: %v", err)
	}
	if !options.Available || !options.Requested || !isSixDigitOTP(store.mfaEmailCode) {
		t.Fatalf("email backup code was not requested correctly: options=%#v", options)
	}
	if _, err := service.RequestMFAEmailCode(context.Background(), challengeToken); err != nil {
		t.Fatalf("repeat email code request: %v", err)
	}
	if store.mfaEmailQueued != 1 {
		t.Fatalf("email code queued %d times, want exactly once", store.mfaEmailQueued)
	}

	wrongCode := "000000"
	if wrongCode == store.mfaEmailCode {
		wrongCode = "000001"
	}
	if _, err := service.VerifyMFAEmailCode(
		context.Background(), challengeToken, wrongCode, "Web browser", "test-agent",
	); !errors.Is(err, ErrInvalidMFA) {
		t.Fatalf("invalid email code returned %v, want invalid MFA", err)
	}
	if store.challengeTries != 1 {
		t.Fatalf("invalid email code attempts = %d, want 1", store.challengeTries)
	}

	credentials, err := service.VerifyMFAEmailCode(
		context.Background(), challengeToken, store.mfaEmailCode, "Web browser", "test-agent",
	)
	if err != nil || credentials.Session.ID != "session-1" {
		t.Fatalf("valid email backup code did not create a session: session=%#v err=%v", credentials.Session, err)
	}
	if _, err := service.VerifyMFAEmailCode(
		context.Background(), challengeToken, store.mfaEmailCode, "Web browser", "test-agent",
	); !errors.Is(err, ErrInvalidMFA) {
		t.Fatalf("reused email backup code returned %v, want invalid MFA", err)
	}
}

func TestMFAEmailBackupIsUnavailableWhenNotEnabledForChallenge(t *testing.T) {
	t.Parallel()

	store := &fakeAuthenticatorStore{}
	sessions, _ := NewSessionManager(&fakeSessionStore{})
	service, err := NewAuthService(store, sessions, make([]byte, 32), make([]byte, 32))
	if err != nil {
		t.Fatalf("create auth service: %v", err)
	}
	challengeToken, _, err := auth.NewOpaqueToken()
	if err != nil {
		t.Fatalf("create login challenge: %v", err)
	}
	if _, err := service.RequestMFAEmailCode(context.Background(), challengeToken); !errors.Is(err, ErrForbidden) {
		t.Fatalf("request for unavailable email backup returned %v, want forbidden", err)
	}
	if store.mfaEmailQueued != 0 {
		t.Fatalf("queued email codes for an unavailable challenge: %d", store.mfaEmailQueued)
	}
}

func TestLoginDoesNotForceMFAForUnenrolledAccount(t *testing.T) {
	t.Parallel()

	passwordHash, err := auth.HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatalf("hash test password: %v", err)
	}
	store := &fakeAuthenticatorStore{
		user:        User{ID: "user-1", PasswordHash: passwordHash, IsActive: true},
		rateAllowed: true,
	}
	sessionStore := &fakeSessionStore{}
	sessions, _ := NewSessionManager(sessionStore)
	service, err := NewAuthService(store, sessions, make([]byte, 32), make([]byte, 32))
	if err != nil {
		t.Fatalf("create auth service: %v", err)
	}

	result, err := service.Login(
		context.Background(),
		"owner@example.test",
		"correct horse battery staple",
		"",
		"",
		"127.0.0.1:1234",
	)
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if result.Session == nil || result.Challenge != "" || result.NextStep != "" {
		t.Fatalf("unenrolled account did not sign in directly: %#v", result)
	}
}

func TestLoginRequiresMFAForEnrolledAccount(t *testing.T) {
	t.Parallel()

	passwordHash, err := auth.HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatalf("hash test password: %v", err)
	}
	store := &fakeAuthenticatorStore{
		user:        User{ID: "user-1", PasswordHash: passwordHash, PlatformRole: "super_admin", IsActive: true, MFAEnabled: true},
		rateAllowed: true,
	}
	sessionStore := &fakeSessionStore{}
	sessions, _ := NewSessionManager(sessionStore)
	service, err := NewAuthService(store, sessions, make([]byte, 32), make([]byte, 32))
	if err != nil {
		t.Fatalf("create auth service: %v", err)
	}

	result, err := service.Login(context.Background(), "owner@example.test", "correct horse battery staple", "", "", "127.0.0.1:1234")
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if result.Session != nil || result.Challenge == "" || result.NextStep != "verify_mfa" {
		t.Fatalf("enrolled account did not receive an MFA challenge: %#v", result)
	}
	if store.createdPurpose != ChallengeMFAlogin {
		t.Fatalf("challenge purpose = %q, want MFA login", store.createdPurpose)
	}
}

func TestLoginIssuesSessionForValidNonPrivilegedAccount(t *testing.T) {
	t.Parallel()

	passwordHash, err := auth.HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatalf("hash test password: %v", err)
	}
	store := &fakeAuthenticatorStore{user: User{
		ID: "user-1", PasswordHash: passwordHash, IsActive: true,
	}, rateAllowed: true}
	sessionStore := &fakeSessionStore{}
	sessions, _ := NewSessionManager(sessionStore)
	service, err := NewAuthService(store, sessions, nil, make([]byte, 32))
	if err != nil {
		t.Fatalf("create auth service: %v", err)
	}

	result, err := service.Login(context.Background(), "user@example.test", "correct horse battery staple", "", "", "127.0.0.1:1234")
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if result.Session == nil || result.Challenge != "" {
		t.Fatalf("expected authenticated session, got %#v", result)
	}
}

func TestLoginUsesSameCredentialFailureForMissingAccount(t *testing.T) {
	t.Parallel()

	store := &fakeAuthenticatorStore{err: ErrInvalidCredentials, rateAllowed: true}
	sessions, _ := NewSessionManager(&fakeSessionStore{})
	service, err := NewAuthService(store, sessions, nil, make([]byte, 32))
	if err != nil {
		t.Fatalf("create auth service: %v", err)
	}

	if _, err := service.Login(context.Background(), "missing@example.test", "wrong password", "", "", "127.0.0.1:1234"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("expected generic invalid credentials, got %v", err)
	}
}

func TestLoginStopsWhenRateLimitIsExceeded(t *testing.T) {
	t.Parallel()

	store := &fakeAuthenticatorStore{rateAllowed: false}
	sessions, _ := NewSessionManager(&fakeSessionStore{})
	service, err := NewAuthService(store, sessions, nil, make([]byte, 32))
	if err != nil {
		t.Fatalf("create auth service: %v", err)
	}
	if _, err := service.Login(context.Background(), "owner@example.test", "password", "", "", "127.0.0.1:1234"); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("expected rate limit error, got %v", err)
	}
}

func TestGoogleLoginLinksOnlyMatchingVerifiedEmail(t *testing.T) {
	t.Parallel()

	store := &fakeAuthenticatorStore{
		userByEmail: User{ID: "existing-user", Email: "person@example.test", IsActive: true},
		rateAllowed: true,
	}
	sessions, _ := NewSessionManager(&fakeSessionStore{})
	service, err := NewAuthService(store, sessions, nil, make([]byte, 32))
	if err != nil {
		t.Fatalf("create auth service: %v", err)
	}
	result, err := service.LoginWithGoogle(context.Background(), auth.GoogleIdentity{
		Subject: "google-subject", Email: "person@example.test", EmailVerified: true, Name: "Person",
	}, "", "Web browser", "test-agent", "127.0.0.1:1234")
	if err != nil {
		t.Fatalf("Google login: %v", err)
	}
	if !store.googleLinked || result.Session == nil {
		t.Fatalf("verified matching account was not linked and signed in: %#v", result)
	}
}

func TestGoogleLoginRequiresMFAOnlyForEnrolledAccount(t *testing.T) {
	t.Parallel()

	store := &fakeAuthenticatorStore{
		userByEmail: User{
			ID: "existing-user", Email: "person@example.test", IsActive: true, MFAEnabled: true,
		},
		rateAllowed: true,
	}
	sessions, _ := NewSessionManager(&fakeSessionStore{})
	service, err := NewAuthService(store, sessions, make([]byte, 32), make([]byte, 32))
	if err != nil {
		t.Fatalf("create auth service: %v", err)
	}
	result, err := service.LoginWithGoogle(context.Background(), auth.GoogleIdentity{
		Subject: "google-subject", Email: "person@example.test", EmailVerified: true, Name: "Person",
	}, "", "Web browser", "test-agent", "127.0.0.1:1234")
	if err != nil {
		t.Fatalf("Google login: %v", err)
	}
	if result.Session != nil || result.NextStep != "verify_mfa" || result.Challenge == "" {
		t.Fatalf("enrolled Google account did not receive an MFA challenge: %#v", result)
	}
	if store.createdPurpose != ChallengeMFAlogin {
		t.Fatalf("challenge purpose = %q, want MFA login", store.createdPurpose)
	}
}

func TestGoogleLoginAcceptsInvitationForExistingAccount(t *testing.T) {
	t.Parallel()

	invitationToken, _, err := auth.NewOpaqueToken()
	if err != nil {
		t.Fatalf("create test invitation token: %v", err)
	}
	store := &fakeAuthenticatorStore{
		userByEmail: User{ID: "existing-user", Email: "person@example.test", IsActive: true},
		rateAllowed: true,
	}
	sessions, _ := NewSessionManager(&fakeSessionStore{})
	service, err := NewAuthService(store, sessions, nil, make([]byte, 32))
	if err != nil {
		t.Fatalf("create auth service: %v", err)
	}
	result, err := service.LoginWithGoogle(context.Background(), auth.GoogleIdentity{
		Subject: "google-subject", Email: "person@example.test", EmailVerified: true, Name: "Person",
	}, invitationToken, "Web browser", "test-agent", "127.0.0.1:1234")
	if err != nil {
		t.Fatalf("Google login with invitation: %v", err)
	}
	if !store.googleLinked || !store.invitationAdded || result.Session == nil {
		t.Fatalf("existing Google account did not accept invitation and sign in: %#v", result)
	}
}

func TestGoogleLoginRequiresInvitationForNewAccount(t *testing.T) {
	t.Parallel()

	store := &fakeAuthenticatorStore{rateAllowed: true}
	sessions, _ := NewSessionManager(&fakeSessionStore{})
	service, err := NewAuthService(store, sessions, nil, make([]byte, 32))
	if err != nil {
		t.Fatalf("create auth service: %v", err)
	}
	_, err = service.LoginWithGoogle(context.Background(), auth.GoogleIdentity{
		Subject: "google-subject", Email: "new@example.test", EmailVerified: true, Name: "New User",
	}, "", "Web browser", "test-agent", "127.0.0.1:1234")
	if !errors.Is(err, ErrInvitationRequired) {
		t.Fatalf("expected invitation requirement, got %v", err)
	}
}

func TestHashRecoveryCodeNormalizesInput(t *testing.T) {
	t.Parallel()

	code, _, err := newRecoveryCodes()
	if err != nil {
		t.Fatalf("generate recovery codes: %v", err)
	}
	if string(hashRecoveryCode(code[0])) != string(hashRecoveryCode(code[0][:4]+"-"+code[0][4:])) {
		t.Fatal("recovery code formatting should not affect its hash")
	}
	if hashRecoveryCode("invalid") != nil {
		t.Fatal("expected invalid recovery code to be rejected")
	}
}
