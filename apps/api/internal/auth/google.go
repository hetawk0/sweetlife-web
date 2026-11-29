package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

const googleIssuer = "https://accounts.google.com"

type GoogleOAuthConfig struct {
	ClientID     string
	ClientSecret string
	RedirectURL  string
}

type OAuthAttempt struct {
	State            string
	Verifier         string
	Nonce            string
	AuthorizationURL string
}

type GoogleIdentity struct {
	Subject       string
	Email         string
	EmailVerified bool
	Name          string
}

type GoogleOAuth struct {
	config   oauth2.Config
	client   *http.Client
	mu       sync.Mutex
	provider *oidc.Provider
}

func NewGoogleOAuth(cfg GoogleOAuthConfig) (*GoogleOAuth, error) {
	if strings.TrimSpace(cfg.ClientID) == "" || strings.TrimSpace(cfg.ClientSecret) == "" ||
		strings.TrimSpace(cfg.RedirectURL) == "" {
		return nil, errors.New("Google OAuth configuration is incomplete")
	}

	return &GoogleOAuth{
		config: oauth2.Config{
			ClientID:     cfg.ClientID,
			ClientSecret: cfg.ClientSecret,
			RedirectURL:  cfg.RedirectURL,
			Scopes:       []string{oidc.ScopeOpenID, "email", "profile"},
			Endpoint: oauth2.Endpoint{
				AuthURL:  "https://accounts.google.com/o/oauth2/v2/auth",
				TokenURL: "https://oauth2.googleapis.com/token",
			},
		},
		client: &http.Client{Timeout: 10 * time.Second},
	}, nil
}

func (g *GoogleOAuth) Begin() (OAuthAttempt, error) {
	state, _, err := NewOpaqueToken()
	if err != nil {
		return OAuthAttempt{}, err
	}
	verifierBytes := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, verifierBytes); err != nil {
		return OAuthAttempt{}, fmt.Errorf("generate OAuth PKCE verifier: %w", err)
	}
	verifier := base64.RawURLEncoding.EncodeToString(verifierBytes)

	nonce, _, err := NewOpaqueToken()
	if err != nil {
		return OAuthAttempt{}, err
	}
	authorizationURL := g.config.AuthCodeURL(
		state,
		oauth2.S256ChallengeOption(verifier),
		oidc.Nonce(nonce),
	)
	return OAuthAttempt{
		State:            state,
		Verifier:         verifier,
		Nonce:            nonce,
		AuthorizationURL: authorizationURL,
	}, nil
}

func (g *GoogleOAuth) Complete(
	ctx context.Context,
	state, expectedState, code, verifier, nonce string,
) (GoogleIdentity, error) {
	if len(state) == 0 || len(expectedState) == 0 ||
		subtle.ConstantTimeCompare([]byte(state), []byte(expectedState)) != 1 {
		return GoogleIdentity{}, errors.New("invalid OAuth state")
	}
	if code == "" || verifier == "" || nonce == "" {
		return GoogleIdentity{}, errors.New("OAuth callback is incomplete")
	}

	provider, err := g.oidcProvider(ctx)
	if err != nil {
		return GoogleIdentity{}, fmt.Errorf("load Google OIDC provider: %w", err)
	}
	oauthConfig := g.config
	oauthConfig.Endpoint = provider.Endpoint()
	ctx = context.WithValue(ctx, oauth2.HTTPClient, g.client)
	token, err := oauthConfig.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return GoogleIdentity{}, errors.New("Google authorization code exchange failed")
	}
	rawIDToken, ok := token.Extra("id_token").(string)
	if !ok || rawIDToken == "" {
		return GoogleIdentity{}, errors.New("Google response did not contain an identity token")
	}

	idToken, err := provider.Verifier(&oidc.Config{ClientID: g.config.ClientID}).Verify(ctx, rawIDToken)
	if err != nil {
		return GoogleIdentity{}, errors.New("Google identity token is invalid")
	}
	if subtle.ConstantTimeCompare([]byte(idToken.Nonce), []byte(nonce)) != 1 {
		return GoogleIdentity{}, errors.New("Google identity token nonce is invalid")
	}

	var claims struct {
		Subject       string `json:"sub"`
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
		Name          string `json:"name"`
	}
	if err := idToken.Claims(&claims); err != nil {
		return GoogleIdentity{}, errors.New("Google identity claims are invalid")
	}
	if claims.Subject == "" || claims.Email == "" || !claims.EmailVerified {
		return GoogleIdentity{}, errors.New("Google account must have a verified email")
	}
	return GoogleIdentity{
		Subject:       claims.Subject,
		Email:         strings.ToLower(strings.TrimSpace(claims.Email)),
		EmailVerified: claims.EmailVerified,
		Name:          strings.TrimSpace(claims.Name),
	}, nil
}

func (g *GoogleOAuth) oidcProvider(ctx context.Context) (*oidc.Provider, error) {
	g.mu.Lock()
	if g.provider != nil {
		provider := g.provider
		g.mu.Unlock()
		return provider, nil
	}
	g.mu.Unlock()

	discoveryCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	discoveryCtx = context.WithValue(discoveryCtx, oauth2.HTTPClient, g.client)
	provider, err := oidc.NewProvider(discoveryCtx, googleIssuer)
	if err != nil {
		return nil, err
	}

	g.mu.Lock()
	if g.provider == nil {
		g.provider = provider
	}
	provider = g.provider
	g.mu.Unlock()
	return provider, nil
}
