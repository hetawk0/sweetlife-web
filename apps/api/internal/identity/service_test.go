package identity

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/hetawk0/sweetlife-web/apps/api/internal/auth"
)

type fakeAuthenticatorStore struct {
	user            User
	userByID        User
	userByEmail     User
	userByGoogle    User
	googleLinked    bool
	acceptedInvite  AcceptedInvitation
	invitationAdded bool
	requiresMFA     bool
	rateAllowed     bool
	challenge       Challenge
	createdPurpose  ChallengePurpose
	err             error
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

func (store *fakeAuthenticatorStore) RequiresMFA(context.Context, string) (bool, error) {
	return store.requiresMFA, store.err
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

func (store *fakeAuthenticatorStore) IncrementChallengeAttempts(context.Context, []byte) error {
	return store.err
}

func (store *fakeAuthenticatorStore) ConsumeChallenge(context.Context, []byte) error {
	return store.err
}

func (store *fakeAuthenticatorStore) SavePendingTOTP(context.Context, string, []byte) error {
	return store.err
}

func (store *fakeAuthenticatorStore) EnableMFA(context.Context, string, []byte, []byte, [][]byte) error {
	return store.err
}

func (store *fakeAuthenticatorStore) ConsumeRecoveryCode(context.Context, string, []byte) (bool, error) {
	return false, store.err
}

func TestLoginRequiresMFAWhenPolicyRequiresIt(t *testing.T) {
	t.Parallel()

	passwordHash, err := auth.HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatalf("hash test password: %v", err)
	}
	store := &fakeAuthenticatorStore{
		user:        User{ID: "user-1", PasswordHash: passwordHash, IsActive: true},
		requiresMFA: true,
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
	if result.Challenge == "" || result.NextStep != "enroll_mfa" || result.Session != nil {
		t.Fatalf("privileged login did not require MFA enrollment: %#v", result)
	}
	if store.createdPurpose != ChallengeMFAEnrollment {
		t.Fatalf("challenge purpose = %q, want MFA enrollment", store.createdPurpose)
	}
}

func TestLoginStillRequiresMFAForAnEnrolledAccount(t *testing.T) {
	t.Parallel()

	passwordHash, err := auth.HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatalf("hash test password: %v", err)
	}
	store := &fakeAuthenticatorStore{
		user:        User{ID: "user-1", PasswordHash: passwordHash, IsActive: true, MFAEnabled: true},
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
	if result.Challenge == "" || result.NextStep != "verify_mfa" || result.Session != nil {
		t.Fatalf("enrolled account did not require MFA verification: %#v", result)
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
