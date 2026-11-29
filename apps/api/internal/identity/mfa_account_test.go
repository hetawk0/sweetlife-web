package identity

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"testing"
	"time"

	"github.com/hetawk0/sweetlife-web/apps/api/internal/auth"
)

func TestAccountMFAEnrollmentAndRecoveryCodeDisable(t *testing.T) {
	t.Parallel()

	const password = "correct horse battery staple"
	passwordHash, err := auth.HashPassword(password)
	if err != nil {
		t.Fatalf("hash test password: %v", err)
	}
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	store := &fakeAuthenticatorStore{
		userByID: User{
			ID: "user-1", Email: "person@example.test", PasswordHash: passwordHash, IsActive: true,
		},
		rateAllowed: true,
	}
	sessions, _ := NewSessionManager(&fakeSessionStore{})
	authService, err := NewAuthService(
		store, sessions, []byte("01234567890123456789012345678901"), make([]byte, 32),
	)
	if err != nil {
		t.Fatalf("create auth service: %v", err)
	}
	authService.now = func() time.Time { return now }
	accounts, err := NewAccountService(&fakeAccountStore{}, authService, false, nil, "https://sweetlife.example")
	if err != nil {
		t.Fatalf("create account service: %v", err)
	}

	enrollment, err := accounts.StartMFAEnrollment(
		context.Background(), "user-1", password, now.Add(-time.Hour), "127.0.0.1:1234",
	)
	if err != nil {
		t.Fatalf("start account MFA enrollment: %v", err)
	}
	_, pendingSecretEnc, err := store.GetTOTPSecrets(context.Background(), "user-1")
	if err != nil {
		t.Fatalf("read pending MFA secret: %v", err)
	}
	pendingSecret, err := auth.DecryptTOTPSecret(authService.mfaKey, pendingSecretEnc)
	if err != nil || pendingSecret != enrollment.Secret {
		t.Fatalf("pending secret = %q, err=%v", pendingSecret, err)
	}

	recoveryCodes, err := accounts.ConfirmMFAEnrollment(
		context.Background(), "user-1", testTOTPCode(t, enrollment.Secret, now), "127.0.0.1:1234",
	)
	if err != nil {
		t.Fatalf("confirm account MFA enrollment: %v", err)
	}
	if len(recoveryCodes) != 10 || !store.userByID.MFAEnabled || len(store.activeTOTP) == 0 {
		t.Fatalf("MFA was not enabled with one-time recovery codes: count=%d, user=%#v", len(recoveryCodes), store.userByID)
	}
	if len(store.pendingTOTP) != 0 {
		t.Fatal("pending MFA secret remained after activation")
	}

	if err := accounts.DisableMFA(
		context.Background(), "user-1", password, recoveryCodes[0], now.Add(-time.Hour), "127.0.0.1:1234",
	); err != nil {
		t.Fatalf("disable MFA with a recovery code: %v", err)
	}
	if store.userByID.MFAEnabled || len(store.activeTOTP) != 0 || len(store.recoveryHashes) != 0 {
		t.Fatal("disabling MFA did not remove the authenticator and recovery codes")
	}
}

func TestAccountMFARequiresReauthenticationAndValidEnrollmentCode(t *testing.T) {
	t.Parallel()

	passwordHash, err := auth.HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatalf("hash test password: %v", err)
	}
	now := time.Now().UTC()
	store := &fakeAuthenticatorStore{
		userByID:    User{ID: "user-1", PasswordHash: passwordHash, IsActive: true},
		rateAllowed: true,
	}
	sessions, _ := NewSessionManager(&fakeSessionStore{})
	authService, err := NewAuthService(
		store, sessions, []byte("01234567890123456789012345678901"), make([]byte, 32),
	)
	if err != nil {
		t.Fatalf("create auth service: %v", err)
	}
	accounts, err := NewAccountService(&fakeAccountStore{}, authService, false, nil, "https://sweetlife.example")
	if err != nil {
		t.Fatalf("create account service: %v", err)
	}

	if _, err := accounts.StartMFAEnrollment(
		context.Background(), "user-1", "wrong password", now, "127.0.0.1:1234",
	); err != ErrInvalidCredentials {
		t.Fatalf("start with incorrect password returned %v, want invalid credentials", err)
	}
	_, err = accounts.StartMFAEnrollment(
		context.Background(), "user-1", "correct horse battery staple", now, "127.0.0.1:1234",
	)
	if err != nil {
		t.Fatalf("start account MFA enrollment: %v", err)
	}
	if _, err := accounts.ConfirmMFAEnrollment(
		context.Background(), "user-1", "abcdef", "127.0.0.1:1234",
	); err != ErrInvalidMFA {
		t.Fatalf("confirm with invalid code returned %v, want invalid MFA", err)
	}
	if store.userByID.MFAEnabled {
		t.Fatal("MFA was enabled without a valid authenticator code")
	}
}

func TestPasswordlessAccountRequiresRecentAuthenticationForMFASetup(t *testing.T) {
	t.Parallel()

	now := time.Now().UTC()
	store := &fakeAuthenticatorStore{
		userByID:    User{ID: "google-user", IsActive: true},
		rateAllowed: true,
	}
	sessions, _ := NewSessionManager(&fakeSessionStore{})
	authService, err := NewAuthService(
		store, sessions, []byte("01234567890123456789012345678901"), make([]byte, 32),
	)
	if err != nil {
		t.Fatalf("create auth service: %v", err)
	}
	authService.now = func() time.Time { return now }
	accounts, err := NewAccountService(&fakeAccountStore{}, authService, false, nil, "https://sweetlife.example")
	if err != nil {
		t.Fatalf("create account service: %v", err)
	}

	if _, err := accounts.StartMFAEnrollment(
		context.Background(), "google-user", "", now.Add(-6*time.Minute), "127.0.0.1:1234",
	); err != ErrRecentAuthentication {
		t.Fatalf("stale passwordless session returned %v, want recent authentication", err)
	}
	if _, err := accounts.StartMFAEnrollment(
		context.Background(), "google-user", "", now.Add(-4*time.Minute), "127.0.0.1:1234",
	); err != nil {
		t.Fatalf("recent passwordless session could not start MFA setup: %v", err)
	}
}

func TestMFAEmailBackupRequiresSuperAdminOptInAndMFA(t *testing.T) {
	t.Parallel()

	const password = "correct horse battery staple"
	passwordHash, err := auth.HashPassword(password)
	if err != nil {
		t.Fatalf("hash test password: %v", err)
	}
	now := time.Now().UTC()
	store := &fakeAuthenticatorStore{
		userByID: User{
			ID: "admin-1", PasswordHash: passwordHash, PlatformRole: "super_admin",
			IsActive: true, MFAEnabled: true,
		},
		mfaAccountSettings: MFAAccountSettings{EmailBackupAvailable: true},
		rateAllowed:        true,
	}
	sessions, _ := NewSessionManager(&fakeSessionStore{})
	authService, err := NewAuthService(
		store, sessions, []byte("01234567890123456789012345678901"), make([]byte, 32),
	)
	if err != nil {
		t.Fatalf("create auth service: %v", err)
	}
	accounts, err := NewAccountService(
		&fakeAccountStore{}, authService, false, nil, "https://sweetlife.example",
	)
	if err != nil {
		t.Fatalf("create account service: %v", err)
	}

	settings, err := accounts.SetMFAEmailBackup(
		context.Background(), "admin-1", password, true, now.Add(-time.Minute), "127.0.0.1:1234",
	)
	if err != nil || !settings.Enabled || !settings.EmailBackupEnabled {
		t.Fatalf("enable email backup: settings=%#v err=%v", settings, err)
	}
	settings, err = accounts.SetMFAEmailBackup(
		context.Background(), "admin-1", password, false, now.Add(-time.Minute), "127.0.0.1:1234",
	)
	if err != nil || settings.EmailBackupEnabled {
		t.Fatalf("disable email backup: settings=%#v err=%v", settings, err)
	}

	store.userByID.PlatformRole = "user"
	if _, err := accounts.SetMFAEmailBackup(
		context.Background(), "admin-1", password, true, now.Add(-time.Minute), "127.0.0.1:1234",
	); err != ErrForbidden {
		t.Fatalf("regular account enabling email backup returned %v, want forbidden", err)
	}
	store.userByID.PlatformRole = "super_admin"
	store.userByID.MFAEnabled = false
	if _, err := accounts.SetMFAEmailBackup(
		context.Background(), "admin-1", password, true, now.Add(-time.Minute), "127.0.0.1:1234",
	); err != ErrForbidden {
		t.Fatalf("account without MFA enabling email backup returned %v, want forbidden", err)
	}
}

func testTOTPCode(t *testing.T, secret string, now time.Time) string {
	t.Helper()
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	if err != nil {
		t.Fatalf("decode TOTP test secret: %v", err)
	}
	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], uint64(now.Unix()/30))
	mac := hmac.New(sha1.New, key)
	_, _ = mac.Write(counter[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	value := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", value%1_000_000)
}
