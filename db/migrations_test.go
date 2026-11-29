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
