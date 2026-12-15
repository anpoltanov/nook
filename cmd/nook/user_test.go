package main

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/anpoltanov/nook/internal/config"
	"github.com/anpoltanov/nook/internal/store/sqlite"
)

func TestUserAddAndPassword(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{DataDir: dir, DefaultLocale: "en", DefaultTimezone: "UTC"}
	t.Setenv("NOOK_PASSWORD", "a-long-secret")
	if err := userCommand(cfg, []string{"add", "Andrey", "--admin", "--display-name", "Andrey"}); err != nil {
		t.Fatal(err)
	}
	if err := userCommand(cfg, []string{"add", "andrey"}); err == nil {
		t.Fatal("expected a duplicate username to fail")
	}

	db, err := sqlite.Open(context.Background(), filepath.Join(dir, "kanban.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	user, err := db.UserByUsername(context.Background(), "andrey")
	if err != nil {
		t.Fatal(err)
	}
	if !user.IsAdmin || user.DisplayName != "Andrey" {
		t.Fatalf("user %+v", user)
	}
	first := user.PasswordHash

	t.Setenv("NOOK_PASSWORD", "another-long-secret")
	if err := userCommand(cfg, []string{"password", "andrey"}); err != nil {
		t.Fatal(err)
	}
	user, err = db.UserByUsername(context.Background(), "andrey")
	if err != nil {
		t.Fatal(err)
	}
	if user.PasswordHash == first || user.PasswordHash == "another-long-secret" {
		t.Fatal("password hash was not replaced")
	}
}

func TestUserAddRequiresPassword(t *testing.T) {
	cfg := config.Config{DataDir: t.TempDir(), DefaultLocale: "en", DefaultTimezone: "UTC"}
	t.Setenv("NOOK_PASSWORD", "")
	err := userCommand(cfg, []string{"add", "andrey", "--admin"})
	if err == nil {
		t.Fatal("expected a missing password to fail")
	}
}
