package identity

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/enochdongbo/sweetlife-web/apps/api/internal/auth"
)

const (
	accessTokenLifetime  = 15 * time.Minute
	refreshTokenLifetime = 30 * 24 * time.Hour
)

type SessionStore interface {
	CreateSession(context.Context, SessionInput) (Session, error)
	ResolveAccess(context.Context, []byte) (Session, error)
	ResolveRefreshCSRF(context.Context, []byte) ([]byte, error)
	RotateRefresh(context.Context, RotationInput) (Session, error)
	RevokeTokens(context.Context, []byte, []byte) error
	ListSessions(context.Context, string) ([]Session, error)
	RevokeSession(context.Context, string, string) error
}

type SessionCredentials struct {
	Session      Session
	AccessToken  string
	RefreshToken string
	CSRFToken    string
}

type SessionManager struct {
	store SessionStore
	now   func() time.Time
}

func NewSessionManager(store SessionStore) (*SessionManager, error) {
	if store == nil {
		return nil, errors.New("session store is required")
	}
	return &SessionManager{store: store, now: time.Now}, nil
}

func (manager *SessionManager) Create(
	ctx context.Context,
	userID, deviceName, userAgent string,
	mfaVerified bool,
) (SessionCredentials, error) {
	if userID == "" || len(deviceName) > 120 || len(userAgent) > 512 {
		return SessionCredentials{}, errors.New("session details are invalid")
	}
	access, accessHash, err := auth.NewOpaqueToken()
	if err != nil {
		return SessionCredentials{}, err
	}
	refresh, refreshHash, err := auth.NewOpaqueToken()
	if err != nil {
		return SessionCredentials{}, err
	}
	csrf, csrfHash, err := auth.NewOpaqueToken()
	if err != nil {
		return SessionCredentials{}, err
	}

	now := manager.now()
	input := SessionInput{
		UserID:        userID,
		DeviceName:    deviceName,
		UserAgent:     userAgent,
		AccessHash:    accessHash[:],
		RefreshHash:   refreshHash[:],
		CSRFHash:      csrfHash[:],
		AccessExpires: now.Add(accessTokenLifetime),
		ExpiresAt:     now.Add(refreshTokenLifetime),
	}
	if mfaVerified {
		input.MFAVerifiedAt = &now
	}
	session, err := manager.store.CreateSession(ctx, input)
	if err != nil {
		return SessionCredentials{}, err
	}
	return SessionCredentials{
		Session:      session,
		AccessToken:  access,
		RefreshToken: refresh,
		CSRFToken:    csrf,
	}, nil
}

func (manager *SessionManager) Resolve(ctx context.Context, accessToken string) (Session, error) {
	tokenHash, err := auth.HashOpaqueToken(accessToken)
	if err != nil {
		return Session{}, ErrUnauthenticated
	}
	return manager.store.ResolveAccess(ctx, tokenHash[:])
}

func (manager *SessionManager) Refresh(ctx context.Context, refreshToken string) (SessionCredentials, error) {
	oldHash, err := auth.HashOpaqueToken(refreshToken)
	if err != nil {
		return SessionCredentials{}, ErrUnauthenticated
	}
	access, accessHash, err := auth.NewOpaqueToken()
	if err != nil {
		return SessionCredentials{}, err
	}
	refresh, refreshHash, err := auth.NewOpaqueToken()
	if err != nil {
		return SessionCredentials{}, err
	}
	csrf, csrfHash, err := auth.NewOpaqueToken()
	if err != nil {
		return SessionCredentials{}, err
	}

	session, err := manager.store.RotateRefresh(ctx, RotationInput{
		OldRefreshHash: oldHash[:],
		NewAccessHash:  accessHash[:],
		NewRefreshHash: refreshHash[:],
		NewCSRFHash:    csrfHash[:],
		AccessExpires:  manager.now().Add(accessTokenLifetime),
	})
	if err != nil {
		return SessionCredentials{}, err
	}
	return SessionCredentials{
		Session:      session,
		AccessToken:  access,
		RefreshToken: refresh,
		CSRFToken:    csrf,
	}, nil
}

func (manager *SessionManager) RefreshCSRFHash(ctx context.Context, refreshToken string) ([]byte, error) {
	hash, err := auth.HashOpaqueToken(refreshToken)
	if err != nil {
		return nil, ErrUnauthenticated
	}
	return manager.store.ResolveRefreshCSRF(ctx, hash[:])
}

func (manager *SessionManager) Revoke(ctx context.Context, accessToken, refreshToken string) error {
	var accessHash, refreshHash []byte
	if accessToken != "" {
		hash, err := auth.HashOpaqueToken(accessToken)
		if err == nil {
			accessHash = hash[:]
		}
	}
	if refreshToken != "" {
		hash, err := auth.HashOpaqueToken(refreshToken)
		if err == nil {
			refreshHash = hash[:]
		}
	}
	if len(accessHash) == 0 && len(refreshHash) == 0 {
		return nil
	}
	if err := manager.store.RevokeTokens(ctx, accessHash, refreshHash); err != nil {
		return fmt.Errorf("revoke session tokens: %w", err)
	}
	return nil
}

func (manager *SessionManager) List(ctx context.Context, userID string) ([]Session, error) {
	return manager.store.ListSessions(ctx, userID)
}

func (manager *SessionManager) RevokeDevice(ctx context.Context, userID, sessionID string) error {
	if userID == "" || sessionID == "" {
		return ErrNotFound
	}
	return manager.store.RevokeSession(ctx, userID, sessionID)
}
