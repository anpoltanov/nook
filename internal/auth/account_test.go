package auth

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/anpoltanov/nook/internal/store"
	"github.com/anpoltanov/nook/internal/store/sqlite"
)

func TestNormalizeUsername(t *testing.T) {
	got, err := NormalizeUsername(" Andrey ")
	if err != nil || got != "andrey" {
		t.Fatalf("got %q err %v", got, err)
	}
	if _, err := NormalizeUsername("1andrey"); err == nil {
		t.Fatal("expected a letter at the start")
	}
	if _, err := NormalizeUsername("bad name"); err == nil {
		t.Fatal("expected a rejected space")
	}
}

func TestBootstrapOnce(t *testing.T) {
	st := openAuthDB(t)
	created, err := Bootstrap(context.Background(), st, BootstrapInput{
		Username: "andrey",
		Password: "a-long-secret",
		Locale:   "en",
		Timezone: "UTC",
	})
	if err != nil || !created {
		t.Fatalf("created %v err %v", created, err)
	}
	user, err := st.UserByUsername(context.Background(), "andrey")
	if err != nil {
		t.Fatal(err)
	}
	if !user.IsAdmin || user.PasswordHash == "" || user.PasswordHash == "a-long-secret" {
		t.Fatalf("user %+v", user)
	}
	again, err := Bootstrap(context.Background(), st, BootstrapInput{
		Username: "other",
		Password: "another-long-secret",
	})
	if err != nil || again {
		t.Fatalf("second created %v err %v", again, err)
	}
	n, err := st.CountUsers(context.Background())
	if err != nil || n != 1 {
		t.Fatalf("users %d err %v", n, err)
	}
}

func TestBootstrapRequiresBoth(t *testing.T) {
	st := openAuthDB(t)
	_, err := Bootstrap(context.Background(), st, BootstrapInput{Username: "andrey"})
	if err == nil {
		t.Fatal("expected missing password to fail")
	}
	_, err = Bootstrap(context.Background(), st, BootstrapInput{Password: "a-long-secret"})
	if err == nil {
		t.Fatal("expected missing username to fail")
	}
	created, err := Bootstrap(context.Background(), st, BootstrapInput{})
	if err != nil || created {
		t.Fatalf("empty bootstrap created %v err %v", created, err)
	}
}

func openAuthDB(t *testing.T) store.Store {
	t.Helper()
	db, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "kanban.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}
