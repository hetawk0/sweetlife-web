package db

import (
	"testing"
	"testing/fstest"
)

func TestLoadMigrationsSortsVersionsAndSkipsNonSQLFiles(t *testing.T) {
	t.Parallel()

	files := fstest.MapFS{
		"migrations/0002_products.sql": &fstest.MapFile{Data: []byte("CREATE TABLE products (id uuid);")},
		"migrations/0001_identity.sql": &fstest.MapFile{Data: []byte("CREATE TABLE users (id uuid);")},
		"migrations/README.md":         &fstest.MapFile{Data: []byte("Migrations are ordered by version.")},
	}

	migrations, err := loadMigrations(files)
	if err != nil {
		t.Fatalf("load migrations: %v", err)
	}
	if len(migrations) != 2 {
		t.Fatalf("expected 2 SQL migrations, got %d", len(migrations))
	}
	if migrations[0].version != "0001_identity.sql" || migrations[1].version != "0002_products.sql" {
		t.Fatalf("migrations are not in version order: %#v", migrations)
	}
}

func TestLoadMigrationsRejectsEmptyMigration(t *testing.T) {
	t.Parallel()

	files := fstest.MapFS{
		"migrations/0001_empty.sql": &fstest.MapFile{Data: []byte(" \n\t")},
	}
	if _, err := loadMigrations(files); err == nil {
		t.Fatal("expected empty migration to be rejected")
	}
}
