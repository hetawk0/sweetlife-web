package config

import "testing"

func TestLoadUsesPlatformPortAndDatabaseURL(t *testing.T) {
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
	t.Setenv("API_ADDR", "")
	t.Setenv("PORT", "")
	t.Setenv("API_PORT", "99999")

	if _, err := Load(); err == nil {
		t.Fatal("expected invalid port to be rejected")
	}
}

func TestLoadDefaultsToDevelopmentPort(t *testing.T) {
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
	t.Setenv("API_ADDR", "")
	t.Setenv("PORT", "")
	t.Setenv("API_PORT", "")
	t.Setenv("EKDSEND_API_KEY", " test-key ")
	t.Setenv("EKDSEND_API_URL", " https://mail.example.test/api/v1 ")
	t.Setenv("EKDSEND_FROM", " Sweet Life <mail@example.test> ")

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

func TestLoadRejectsNonHTTPSApplicationOrigin(t *testing.T) {
	t.Setenv("API_ADDR", "")
	t.Setenv("PORT", "")
	t.Setenv("API_PORT", "")
	t.Setenv("APP_BASE_URL", "http://sweetlife.ekddigital.com")

	if _, err := Load(); err == nil {
		t.Fatal("expected insecure public application origin to be rejected")
	}
}
