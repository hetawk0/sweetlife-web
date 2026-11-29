package auth

import (
	"context"
	"net/url"
	"strings"
	"testing"
)

func TestGoogleOAuthBeginUsesStatePKCEAndNonce(t *testing.T) {
	t.Parallel()

	oauth, err := NewGoogleOAuth(GoogleOAuthConfig{
		ClientID:     "client-id",
		ClientSecret: "client-secret",
		RedirectURL:  "https://sweetlife.example/api/v1/auth/google_oauth2/callback",
	})
	if err != nil {
		t.Fatalf("create Google OAuth client: %v", err)
	}

	attempt, err := oauth.Begin()
	if err != nil {
		t.Fatalf("begin OAuth: %v", err)
	}
	parsed, err := url.Parse(attempt.AuthorizationURL)
	if err != nil {
		t.Fatalf("parse authorization URL: %v", err)
	}
	query := parsed.Query()
	if parsed.Host != "accounts.google.com" || query.Get("client_id") != "client-id" ||
		query.Get("redirect_uri") != "https://sweetlife.example/api/v1/auth/google_oauth2/callback" ||
		query.Get("response_type") != "code" || query.Get("code_challenge_method") != "S256" {
		t.Fatalf("authorization URL is missing OAuth/PKCE parameters: %s", attempt.AuthorizationURL)
	}
	if attempt.State == "" || query.Get("state") != attempt.State ||
		attempt.Verifier == "" || attempt.Nonce == "" || query.Get("nonce") != attempt.Nonce {
		t.Fatal("OAuth state, verifier, or nonce is missing")
	}
	if strings.Contains(attempt.AuthorizationURL, attempt.Verifier) {
		t.Fatal("PKCE verifier must not be sent in the authorization URL")
	}
}

func TestGoogleOAuthRejectsIncompleteConfiguration(t *testing.T) {
	t.Parallel()

	if _, err := NewGoogleOAuth(GoogleOAuthConfig{}); err == nil {
		t.Fatal("expected incomplete OAuth config to be rejected")
	}
}

func TestGoogleOAuthCompleteRejectsInvalidStateBeforeNetworkRequest(t *testing.T) {
	t.Parallel()

	oauth, err := NewGoogleOAuth(GoogleOAuthConfig{
		ClientID:     "client-id",
		ClientSecret: "client-secret",
		RedirectURL:  "https://sweetlife.example/api/v1/auth/google_oauth2/callback",
	})
	if err != nil {
		t.Fatalf("create Google OAuth client: %v", err)
	}
	if _, err := oauth.Complete(context.Background(), "attacker", "expected", "code", "verifier", "nonce"); err == nil {
		t.Fatal("expected mismatched state to be rejected")
	}
}
