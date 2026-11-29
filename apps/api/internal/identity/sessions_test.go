package identity

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeSessionStore struct {
	createInput   SessionInput
	rotateInput   RotationInput
	revokeAccess  []byte
	revokeRefresh []byte
	session       Session
	err           error
}

func (store *fakeSessionStore) CreateSession(_ context.Context, input SessionInput) (Session, error) {
	store.createInput = input
	return store.session, store.err
}

func (store *fakeSessionStore) ResolveAccess(context.Context, []byte) (Session, error) {
	return store.session, store.err
}

func (store *fakeSessionStore) ResolveRefreshCSRF(context.Context, []byte) ([]byte, error) {
	return nil, store.err
}

func (store *fakeSessionStore) RotateRefresh(_ context.Context, input RotationInput) (Session, error) {
	store.rotateInput = input
	return store.session, store.err
}

func (store *fakeSessionStore) RevokeTokens(_ context.Context, accessHash, refreshHash []byte) error {
	store.revokeAccess = accessHash
	store.revokeRefresh = refreshHash
	return store.err
}

func (store *fakeSessionStore) ListSessions(context.Context, string) ([]Session, error) {
	return nil, store.err
}

func (store *fakeSessionStore) RevokeSession(context.Context, string, string) error {
	return store.err
}

func TestSessionManagerCreatesHashedTokensAndEnforcesLifetimes(t *testing.T) {
	t.Parallel()

	store := &fakeSessionStore{}
	manager, err := NewSessionManager(store)
	if err != nil {
		t.Fatalf("create session manager: %v", err)
	}
	now := time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)
	manager.now = func() time.Time { return now }

	credentials, err := manager.Create(context.Background(), "user-id", "Laptop", "Browser", true)
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	if credentials.AccessToken == "" || credentials.RefreshToken == "" || credentials.CSRFToken == "" {
		t.Fatal("expected opaque access, refresh, and CSRF tokens")
	}
	if string(store.createInput.AccessHash) == credentials.AccessToken ||
		string(store.createInput.RefreshHash) == credentials.RefreshToken {
		t.Fatal("raw tokens must not be persisted")
	}
	if store.createInput.AccessExpires.Sub(now) != accessTokenLifetime ||
		store.createInput.ExpiresAt.Sub(now) != refreshTokenLifetime {
		t.Fatal("session token lifetimes do not match configured bounds")
	}
	if store.createInput.MFAVerifiedAt == nil || !store.createInput.MFAVerifiedAt.Equal(now) {
		t.Fatal("expected verified MFA timestamp to be recorded")
	}
	if len(store.createInput.CSRFHash) != 32 {
		t.Fatalf("CSRF token hash size = %d, want 32", len(store.createInput.CSRFHash))
	}
}

func TestSessionManagerRefreshRotatesAllTokens(t *testing.T) {
	t.Parallel()

	store := &fakeSessionStore{}
	manager, _ := NewSessionManager(store)
	credentials, err := manager.Refresh(context.Background(), "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA")
	if err != nil {
		t.Fatalf("refresh session: %v", err)
	}
	if credentials.AccessToken == "" || credentials.RefreshToken == "" || credentials.CSRFToken == "" {
		t.Fatal("expected replacement access, refresh, and CSRF tokens")
	}
	if len(store.rotateInput.OldRefreshHash) != 32 ||
		len(store.rotateInput.NewAccessHash) != 32 ||
		len(store.rotateInput.NewRefreshHash) != 32 ||
		len(store.rotateInput.NewCSRFHash) != 32 {
		t.Fatal("expected old and replacement tokens to be stored as SHA-256 hashes")
	}
}

func TestSessionManagerRejectsMalformedAccessToken(t *testing.T) {
	t.Parallel()

	manager, _ := NewSessionManager(&fakeSessionStore{})
	if _, err := manager.Resolve(context.Background(), "not-a-token"); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("expected unauthenticated error, got %v", err)
	}
}

func TestSessionManagerAllowsLogoutWithExpiredOrMalformedCookies(t *testing.T) {
	t.Parallel()

	store := &fakeSessionStore{}
	manager, _ := NewSessionManager(store)
	if err := manager.Revoke(context.Background(), "invalid", ""); err != nil {
		t.Fatalf("logout should clear malformed cookies without exposing errors: %v", err)
	}
	if len(store.revokeAccess) != 0 || len(store.revokeRefresh) != 0 {
		t.Fatal("malformed cookie should not result in a database token lookup")
	}
}
