package config

import (
	"encoding/base64"
	"strings"
	"testing"
)

func clearOptionalAuthConfig(t *testing.T) {
	t.Helper()
	t.Setenv("GOOGLE_CLIENT_ID", "")
	t.Setenv("GOOGLE_CLIENT_SECRET", "")
	t.Setenv("GOOGLE_OAUTH_CLIENT_ID", "")
	t.Setenv("GOOGLE_OAUTH_CLIENT_SECRET", "")
	t.Setenv("GOOGLE_OAUTH_REDIRECT_URL", "")
	t.Setenv("MFA_ENCRYPTION_KEY", "")
	t.Setenv("AUTH_RATE_LIMIT_KEY", "")
}

func TestLoadUsesPlatformPortAndDatabaseURL(t *testing.T) {
	clearOptionalAuthConfig(t)
	t.Setenv("API_ADDR", "")
	t.Setenv("PORT", "8088")
	t.Setenv("API_PORT", "3001")
	t.Setenv("DATABASE_URL", "postgres://example")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if cfg.Address != ":8088" || cfg.DatabaseURL != "postgres://example" {
		t.Fatalf("unexpected config: %#v", cfg)
	}
}

func TestLoadRejectsInvalidPort(t *testing.T) {
	clearOptionalAuthConfig(t)
	t.Setenv("API_ADDR", "")
	t.Setenv("PORT", "")
	t.Setenv("API_PORT", "99999")

	if _, err := Load(); err == nil {
		t.Fatal("expected invalid port to be rejected")
	}
}

func TestLoadDefaultsToDevelopmentPort(t *testing.T) {
	clearOptionalAuthConfig(t)
	t.Setenv("API_ADDR", "")
	t.Setenv("PORT", "")
	t.Setenv("API_PORT", "")
	t.Setenv("DATABASE_URL", "")
	t.Setenv("APP_BASE_URL", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if cfg.Address != ":3001" {
		t.Fatalf("expected default address :3001, got %q", cfg.Address)
	}
	if cfg.AppBaseURL != "https://sweetlife.ekddigital.com" {
		t.Fatalf("expected confirmed application origin, got %q", cfg.AppBaseURL)
	}
}

func TestLoadUsesExplicitAddress(t *testing.T) {
	clearOptionalAuthConfig(t)
	t.Setenv("API_ADDR", "127.0.0.1:4000")
	t.Setenv("PORT", "8088")
	t.Setenv("DATABASE_URL", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if cfg.Address != "127.0.0.1:4000" {
		t.Fatalf("expected explicit address, got %q", cfg.Address)
	}
}

func TestLoadReadsEKDSendSettings(t *testing.T) {
	clearOptionalAuthConfig(t)
	t.Setenv("API_ADDR", "")
	t.Setenv("PORT", "")
	t.Setenv("API_PORT", "")
	t.Setenv("EKDSEND_API_KEY", " test-key ")
	t.Setenv("EKDSEND_API_URL", " https://mail.example.test/api/v1 ")
	t.Setenv("EKDSEND_FROM", " Sweet Life <mail@example.test> ")
	t.Setenv("EMAIL_FROM", "Legacy <legacy@example.test>")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if cfg.EKDSendAPIKey != "test-key" ||
		cfg.EKDSendAPIURL != "https://mail.example.test/api/v1" ||
		cfg.EKDSendFrom != "Sweet Life <mail@example.test>" {
		t.Fatal("EKDSend configuration was not loaded and trimmed")
	}
}

func TestLoadReadsLegacyEmailFromSetting(t *testing.T) {
	clearOptionalAuthConfig(t)
	t.Setenv("API_ADDR", "")
	t.Setenv("PORT", "")
	t.Setenv("API_PORT", "")
	t.Setenv("EKDSEND_FROM", "")
	t.Setenv("EMAIL_FROM", " Sweet Life <mail@example.test> ")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if cfg.EKDSendFrom != "Sweet Life <mail@example.test>" {
		t.Fatalf("unexpected email sender: %q", cfg.EKDSendFrom)
	}
}

func TestLoadRejectsNonHTTPSApplicationOrigin(t *testing.T) {
	clearOptionalAuthConfig(t)
	t.Setenv("API_ADDR", "")
	t.Setenv("PORT", "")
	t.Setenv("API_PORT", "")
	t.Setenv("APP_BASE_URL", "http://sweetlife.ekddigital.com")

	if _, err := Load(); err == nil {
		t.Fatal("expected insecure public application origin to be rejected")
	}
}

func TestLoadConfiguresGoogleOAuthWithApplicationCallback(t *testing.T) {
	clearOptionalAuthConfig(t)
	t.Setenv("GOOGLE_OAUTH_CLIENT_ID", "client-id")
	t.Setenv("GOOGLE_OAUTH_CLIENT_SECRET", "client-secret")
	t.Setenv("MFA_ENCRYPTION_KEY", base64.RawStdEncoding.EncodeToString([]byte(strings.Repeat("k", 32))))

	cfg, err := Load()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if cfg.GoogleOAuthRedirectURL != "https://sweetlife.ekddigital.com/api/v1/auth/google_oauth2/callback" {
		t.Fatalf("unexpected OAuth callback URL: %q", cfg.GoogleOAuthRedirectURL)
	}
	if len(cfg.MFAEncryptionKey) != 32 {
		t.Fatalf("expected 32-byte MFA encryption key, got %d bytes", len(cfg.MFAEncryptionKey))
	}
}

func TestLoadAcceptsGoogleConsoleEnvironmentNames(t *testing.T) {
	clearOptionalAuthConfig(t)
	t.Setenv("GOOGLE_CLIENT_ID", "client-id")
	t.Setenv("GOOGLE_CLIENT_SECRET", "client-secret")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if cfg.GoogleOAuthClientID != "client-id" || cfg.GoogleOAuthClientSecret != "client-secret" {
		t.Fatal("Google credentials were not read from the documented environment names")
	}
	if cfg.GoogleOAuthRedirectURL != "https://sweetlife.ekddigital.com/api/v1/auth/google_oauth2/callback" {
		t.Fatalf("unexpected OAuth callback URL: %q", cfg.GoogleOAuthRedirectURL)
	}
}

func TestLoadAcceptsStandardBase64EncryptionKey(t *testing.T) {
	clearOptionalAuthConfig(t)
	key := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32)))
	t.Setenv("MFA_ENCRYPTION_KEY", key)
	t.Setenv("AUTH_RATE_LIMIT_KEY", key)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if len(cfg.MFAEncryptionKey) != 32 || len(cfg.AuthRateLimitKey) != 32 {
		t.Fatal("standard base64 keys should decode to 32 bytes")
	}
}

func TestLoadRejectsPartialOAuthCredentials(t *testing.T) {
	clearOptionalAuthConfig(t)
	t.Setenv("GOOGLE_OAUTH_CLIENT_ID", "client-id")

	if _, err := Load(); err == nil {
		t.Fatal("expected incomplete Google OAuth config to be rejected")
	}
}

func TestLoadRejectsOAuthCallbackOutsideApplicationOrigin(t *testing.T) {
	clearOptionalAuthConfig(t)
	t.Setenv("GOOGLE_OAUTH_CLIENT_ID", "client-id")
	t.Setenv("GOOGLE_OAUTH_CLIENT_SECRET", "client-secret")
	t.Setenv("GOOGLE_OAUTH_REDIRECT_URL", "https://attacker.example/api/v1/auth/google_oauth2/callback")

	if _, err := Load(); err == nil {
		t.Fatal("expected OAuth callback outside the application origin to be rejected")
	}
}

func TestLoadRejectsInvalidMFAEncryptionKey(t *testing.T) {
	clearOptionalAuthConfig(t)
	t.Setenv("MFA_ENCRYPTION_KEY", base64.RawStdEncoding.EncodeToString([]byte("too short")))

	if _, err := Load(); err == nil {
		t.Fatal("expected invalid MFA encryption key to be rejected")
	}
}

func TestLoadRejectsInvalidRateLimitKey(t *testing.T) {
	clearOptionalAuthConfig(t)
	t.Setenv("AUTH_RATE_LIMIT_KEY", base64.StdEncoding.EncodeToString([]byte("too short")))

	if _, err := Load(); err == nil {
		t.Fatal("expected invalid authentication rate limit key to be rejected")
	}
}
