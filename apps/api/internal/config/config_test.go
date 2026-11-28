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

	cfg, err := Load()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if cfg.Address != ":3001" {
		t.Fatalf("expected default address :3001, got %q", cfg.Address)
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
