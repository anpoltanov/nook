package sqlite

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/anpoltanov/nook/internal/store"
)

func TestUsersSessionsAndTokens(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)

	user, err := db.CreateUser(ctx, store.NewUser{
		Username:     "andrey",
		DisplayName:  "Andrey",
		Email:        "andrey@example.com",
		PasswordHash: "hash",
		Locale:       "ru",
		Timezone:     "Europe/Moscow",
		Theme:        "dark",
		IsAdmin:      true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if user.PasswordHash != "" {
		t.Fatal("create returned a password hash")
	}
	if _, err := db.CreateUser(ctx, store.NewUser{
		Username: "Andrey", DisplayName: "Other", PasswordHash: "hash",
	}); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("duplicate err %v", err)
	}

	loaded, err := db.UserByUsername(ctx, "ANDREY")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.PasswordHash != "hash" || loaded.Theme != "dark" || !loaded.IsAdmin {
		t.Fatalf("loaded %+v", loaded)
	}
	byID, err := db.UserByID(ctx, user.ID)
	if err != nil || byID.PasswordHash != "" {
		t.Fatalf("by id %+v err %v", byID, err)
	}

	exp := time.Now().Add(time.Hour)
	if err := db.CreateSession(ctx, store.NewSession{
		TokenHash: "sess", UserID: user.ID, CSRF: "csrf", ExpiresAt: exp, AuthVersion: user.AuthVersion,
	}); err != nil {
		t.Fatal(err)
	}
	sess, got, err := db.LookupSession(ctx, "sess")
	if err != nil || got.ID != user.ID || sess.CSRF != "csrf" || got.PasswordHash != "" {
		t.Fatalf("session %+v user %+v err %v", sess, got, err)
	}
	if err := db.CreateSession(ctx, store.NewSession{
		TokenHash: "old", UserID: user.ID, CSRF: "x", ExpiresAt: time.Now().Add(-time.Minute), AuthVersion: user.AuthVersion,
	}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.LookupSession(ctx, "old"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expired session err %v", err)
	}

	tok, err := db.CreateAPIToken(ctx, store.NewAPIToken{
		UserID: user.ID, Name: "owui", Prefix: "nok_abcd1234", TokenHash: "tokhash", AuthVersion: user.AuthVersion,
	})
	if err != nil {
		t.Fatal(err)
	}
	found, owner, err := db.LookupAPIToken(ctx, "tokhash")
	if err != nil || found.ID != tok.ID || owner.Username != "andrey" {
		t.Fatalf("token %+v owner %+v err %v", found, owner, err)
	}
	var stored string
	if err := db.sql.QueryRowContext(ctx, `SELECT token_hash FROM api_tokens WHERE id = ?`, tok.ID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored != "tokhash" {
		t.Fatalf("stored %q", stored)
	}
	if err := db.RevokeAPIToken(ctx, user.ID, tok.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.LookupAPIToken(ctx, "tokhash"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("revoked err %v", err)
	}

	if _, err := db.sql.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, user.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.LookupSession(ctx, "sess"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("cascade err %v", err)
	}
}

func TestCreateFirstUserOnce(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := db.CreateFirstUser(ctx, store.NewUser{
				Username: fmt.Sprintf("user%d", i), DisplayName: "User", PasswordHash: "hash",
			})
			errs <- err
		}(i)
	}
	wg.Wait()
	close(errs)
	var ok, conflict int
	for err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, store.ErrConflict):
			conflict++
		default:
			t.Fatal(err)
		}
	}
	if ok != 1 || conflict != 7 {
		t.Fatalf("ok %d conflict %d", ok, conflict)
	}
}

func TestFirstAdmin(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	admin, err := db.CreateUser(ctx, store.NewUser{Username: "andrey", DisplayName: "Andrey", PasswordHash: "h", IsAdmin: true})
	if err != nil {
		t.Fatal(err)
	}
	other, err := db.CreateUser(ctx, store.NewUser{Username: "mira", DisplayName: "Mira", PasswordHash: "h", IsAdmin: true})
	if err != nil {
		t.Fatal(err)
	}
	off := false
	disabled := true
	if _, err := db.UpdateUser(ctx, admin.ID, store.UserPatch{IsAdmin: &off}); !errors.Is(err, store.ErrFirstAdmin) {
		t.Fatalf("demote founding err %v", err)
	}
	if _, err := db.UpdateUser(ctx, admin.ID, store.UserPatch{Disabled: &disabled}); !errors.Is(err, store.ErrFirstAdmin) {
		t.Fatalf("disable founding err %v", err)
	}
	if err := db.DeleteUser(ctx, store.Actor{UserID: other.ID, IsAdmin: true}, admin.ID); !errors.Is(err, store.ErrFirstAdmin) {
		t.Fatalf("delete founding err %v", err)
	}
	updated, err := db.UpdateUser(ctx, other.ID, store.UserPatch{IsAdmin: &off})
	if err != nil || updated.IsAdmin {
		t.Fatalf("demote later admin %+v err %v", updated, err)
	}
	if err := db.DeleteUser(ctx, store.Actor{UserID: admin.ID, IsAdmin: true}, other.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.UserByID(ctx, other.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("deleted user %v", err)
	}
}

func TestLastAdmin(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	if _, err := db.CreateUser(ctx, store.NewUser{Username: "ada", DisplayName: "Ada", PasswordHash: "h"}); err != nil {
		t.Fatal(err)
	}
	first, err := db.CreateUser(ctx, store.NewUser{Username: "mira", DisplayName: "Mira", PasswordHash: "h", IsAdmin: true})
	if err != nil {
		t.Fatal(err)
	}
	second, err := db.CreateUser(ctx, store.NewUser{Username: "lev", DisplayName: "Lev", PasswordHash: "h", IsAdmin: true})
	if err != nil {
		t.Fatal(err)
	}
	off := false
	if _, err := db.UpdateUser(ctx, second.ID, store.UserPatch{IsAdmin: &off}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.UpdateUser(ctx, first.ID, store.UserPatch{IsAdmin: &off}); !errors.Is(err, store.ErrLastAdmin) {
		t.Fatalf("last admin err %v", err)
	}
}

func TestStaleAuthVersionCannotCreateSessionOrToken(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	user, err := db.CreateUser(ctx, store.NewUser{Username: "andrey", DisplayName: "Andrey", PasswordHash: "h"})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.ReplacePassword(ctx, user.ID, "new-hash", ""); err != nil {
		t.Fatal(err)
	}
	err = db.CreateSession(ctx, store.NewSession{
		TokenHash: "sess", UserID: user.ID, CSRF: "csrf", ExpiresAt: time.Now().Add(time.Hour), AuthVersion: user.AuthVersion,
	})
	if !errors.Is(err, store.ErrConflict) {
		t.Fatalf("session err %v", err)
	}
	_, err = db.CreateAPIToken(ctx, store.NewAPIToken{
		UserID: user.ID, Name: "owui", Prefix: "nok_abcd1234", TokenHash: "tok", AuthVersion: user.AuthVersion,
	})
	if !errors.Is(err, store.ErrConflict) {
		t.Fatalf("token err %v", err)
	}
}

func openTestDB(t *testing.T) *DB {
	t.Helper()
	db, err := Open(context.Background(), filepath.Join(t.TempDir(), "kanban.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}
