package sqlite

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"
)

func TestSplitSQL(t *testing.T) {
	got := splitSQL("-- comment\nSELECT 1;\nSELECT 'a;b';\n")
	want := []string{"SELECT 1", "SELECT 'a;b'"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("split %#v", got)
	}
	if stmts := splitSQL("-- only a comment\n"); len(stmts) != 0 {
		t.Fatalf("empty migration produced %#v", stmts)
	}
	if stmts := splitSQL("SELECT 1"); len(stmts) != 1 || stmts[0] != "SELECT 1" {
		t.Fatalf("statement without semicolon %#v", stmts)
	}
}

func TestOpenWALAndEmptyMigration(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "kanban.db")

	db, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}

	var mode string
	if err := db.sql.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&mode); err != nil {
		t.Fatal(err)
	}
	if mode != "wal" {
		t.Fatalf("journal_mode %q", mode)
	}

	var timeout int
	if err := db.sql.QueryRowContext(ctx, "PRAGMA busy_timeout").Scan(&timeout); err != nil {
		t.Fatal(err)
	}
	if timeout != int(busyTimeout.Milliseconds()) {
		t.Fatalf("busy_timeout %d", timeout)
	}

	var fk int
	if err := db.sql.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&fk); err != nil {
		t.Fatal(err)
	}
	if fk != 1 {
		t.Fatalf("foreign_keys %d", fk)
	}

	assertOneMigration(t, ctx, db)

	var tables int
	err = db.sql.QueryRowContext(ctx, `
		SELECT count(*) FROM sqlite_master
		WHERE type = 'table' AND name NOT LIKE 'sqlite_%'`).Scan(&tables)
	if err != nil {
		t.Fatal(err)
	}
	if tables != 1 {
		t.Fatalf("tables %d, want only schema_migrations", tables)
	}

	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reopened.Close() })
	assertOneMigration(t, ctx, reopened)
}

func assertOneMigration(t *testing.T, ctx context.Context, db *DB) {
	t.Helper()
	var n int
	var name string
	err := db.sql.QueryRowContext(ctx, `SELECT count(*), coalesce(min(name), '') FROM schema_migrations`).Scan(&n, &name)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 || name != "init" {
		t.Fatalf("schema_migrations count %d name %q", n, name)
	}
}
