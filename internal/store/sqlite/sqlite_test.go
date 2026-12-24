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

	assertMigrations(t, ctx, db)

	rows, err := db.sql.QueryContext(ctx, `
		SELECT name FROM sqlite_master
		WHERE type = 'table' AND name NOT LIKE 'sqlite_%'
		ORDER BY name`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		tables = append(tables, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	wantTables := []string{"api_tokens", "audit", "board_members", "boards", "card_assignees", "card_search", "card_search_config", "card_search_content", "card_search_data", "card_search_docsize", "card_search_idx", "card_tags", "cards", "checklist_items", "checklists", "comments", "field_defs", "field_values", "lists", "schema_migrations", "sessions", "tags", "users"}
	if !reflect.DeepEqual(tables, wantTables) {
		t.Fatalf("tables %v", tables)
	}

	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reopened.Close() })
	assertMigrations(t, ctx, reopened)
}

func assertMigrations(t *testing.T, ctx context.Context, db *DB) {
	t.Helper()
	rows, err := db.sql.QueryContext(ctx, `SELECT name FROM schema_migrations ORDER BY version`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	want := []string{"init", "users", "boards", "archive", "tags", "checklists", "comments", "epics_fields", "assignees"}
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("schema_migrations %v", names)
	}
}
