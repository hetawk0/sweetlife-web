package db

import (
	"io/fs"
	"testing"
)

func TestMigrationsIncludeIdentitySchema(t *testing.T) {
	t.Parallel()

	if _, err := fs.Stat(Migrations(), "migrations/0001_identity_and_companies.sql"); err != nil {
		t.Fatalf("expected identity migration to be embedded: %v", err)
	}
}

func TestMigrationsIncludeAuthAndInvitationSchema(t *testing.T) {
	t.Parallel()

	if _, err := fs.Stat(Migrations(), "migrations/0002_auth_sessions_and_invites.sql"); err != nil {
		t.Fatalf("expected authentication migration to be embedded: %v", err)
	}
}

func TestMigrationsIncludeAuthChallengesAndNotifications(t *testing.T) {
	t.Parallel()

	if _, err := fs.Stat(Migrations(), "migrations/0003_auth_challenges_and_notifications.sql"); err != nil {
		t.Fatalf("expected authentication challenge and notification migration to be embedded: %v", err)
	}
}

func TestMigrationsIncludeBusinessSetup(t *testing.T) {
	t.Parallel()

	if _, err := fs.Stat(Migrations(), "migrations/0009_business_setup.sql"); err != nil {
		t.Fatalf("expected business setup migration to be embedded: %v", err)
	}
}

func TestMigrationsIncludeAccountingLedger(t *testing.T) {
	t.Parallel()

	if _, err := fs.Stat(Migrations(), "migrations/0010_accounting_ledger.sql"); err != nil {
		t.Fatalf("expected accounting ledger migration to be embedded: %v", err)
	}
}

func TestMigrationsIncludeBusinessContacts(t *testing.T) {
	t.Parallel()

	if _, err := fs.Stat(Migrations(), "migrations/0017_business_contacts.sql"); err != nil {
		t.Fatalf("expected business contacts migration to be embedded: %v", err)
	}
}

func TestMigrationsIncludeMemberPasswordPolicy(t *testing.T) {
	t.Parallel()

	if _, err := fs.Stat(Migrations(), "migrations/0018_member_admin_password_policy.sql"); err != nil {
		t.Fatalf("expected member password policy migration to be embedded: %v", err)
	}
}
