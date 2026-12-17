package sqlite

import (
	"context"
	"errors"
	"testing"

	"github.com/anpoltanov/nook/internal/store"
)

func TestBoardCardsAndColumns(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	owner := makeUser(t, db, "andrey", true)
	editor := makeUser(t, db, "mira", false)
	viewer := makeUser(t, db, "lev", false)
	ownerActor := store.Actor{UserID: owner.ID}
	editorActor := store.Actor{UserID: editor.ID}
	viewerActor := store.Actor{UserID: viewer.ID}

	board, err := db.CreateBoard(ctx, ownerActor, "Home")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.LoadBoard(ctx, board.ID, editor.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("non-member %v", err)
	}
	if _, _, err := db.AddMember(ctx, ownerActor, board.ID, "mira", "editor"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.AddMember(ctx, ownerActor, board.ID, "lev", "viewer"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.AddColumn(ctx, viewerActor, board.ID, "Nope"); !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("viewer column %v", err)
	}

	inbox, _, err := db.AddColumn(ctx, editorActor, board.ID, "Inbox")
	if err != nil {
		t.Fatal(err)
	}
	later, _, err := db.AddColumn(ctx, ownerActor, board.ID, "Later")
	if err != nil {
		t.Fatal(err)
	}
	card, _, err := db.CreateCard(ctx, editorActor, store.NewCard{
		BoardID: board.ID, ListID: inbox.ID, Title: "Lamp", BodyMD: "replace it", Done: true, DueOn: "2026-12-01",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !card.Done {
		t.Fatal("done was not stored")
	}
	moved, _, err := db.MoveCard(ctx, editorActor, card.ID, later.ID, nil, card.Version)
	if err != nil {
		t.Fatal(err)
	}
	if !moved.Done || moved.ListID != later.ID || moved.DueOn != "2026-12-01" {
		t.Fatalf("move changed the card %+v", moved)
	}
	if _, _, err := db.UpdateCard(ctx, editorActor, card.ID, store.CardPatch{Version: card.Version}); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("stale version %v", err)
	}
	off := false
	cleared, _, err := db.UpdateCard(ctx, editorActor, card.ID, store.CardPatch{Version: moved.Version, Done: &off, DueSet: true})
	if err != nil {
		t.Fatal(err)
	}
	if cleared.Done || cleared.DueOn != "" {
		t.Fatalf("update %+v", cleared)
	}

	third, _, err := db.CreateCard(ctx, ownerActor, store.NewCard{BoardID: board.ID, ListID: later.ID, Title: "Second"})
	if err != nil {
		t.Fatal(err)
	}
	before := third.ID
	first, _, err := db.CreateCard(ctx, ownerActor, store.NewCard{BoardID: board.ID, ListID: later.ID, Title: "Third"})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.MoveCard(ctx, ownerActor, first.ID, later.ID, &before, first.Version); err != nil {
		t.Fatal(err)
	}
	view, err := db.LoadBoard(ctx, board.ID, viewer.ID)
	if err != nil {
		t.Fatal(err)
	}
	var titles []string
	for _, col := range view.Columns {
		if col.ID != later.ID {
			continue
		}
		for _, c := range col.Cards {
			titles = append(titles, c.Title)
		}
	}
	if len(titles) != 3 || titles[0] != "Lamp" || titles[1] != "Third" || titles[2] != "Second" {
		t.Fatalf("order %v", titles)
	}

	if _, _, err := db.RemoveColumn(ctx, ownerActor, later.ID, nil); !errors.As(err, new(*store.TargetRequiredError)) {
		t.Fatalf("target %v", err)
	}
	if _, _, err := db.RemoveColumn(ctx, ownerActor, inbox.ID, nil); err != nil {
		t.Fatalf("empty column %v", err)
	}
	if _, _, err := db.RemoveColumn(ctx, ownerActor, later.ID, nil); !errors.Is(err, store.ErrLastColumn) {
		t.Fatalf("last column %v", err)
	}

	tokenActor := store.Actor{UserID: owner.ID, TokenPrefix: "nok_abcdef12"}
	extra, _, err := db.AddColumn(ctx, tokenActor, board.ID, "Soon")
	if err != nil {
		t.Fatal(err)
	}
	var audits int
	if err := db.sql.QueryRowContext(ctx, `SELECT count(*) FROM audit WHERE token_prefix = ?`, "nok_abcdef12").Scan(&audits); err != nil {
		t.Fatal(err)
	}
	if audits != 1 {
		t.Fatalf("audits %d", audits)
	}
	if extra.Title != "Soon" {
		t.Fatal(extra.Title)
	}
	if _, _, err := db.UpdateMember(ctx, editorActor, board.ID, viewer.ID, "editor"); !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("editor changing members %v", err)
	}
}

func TestLeavingOwnerStillBumpsVersion(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	owner := makeUser(t, db, "andrey", true)
	other := makeUser(t, db, "kira", false)
	actor := store.Actor{UserID: owner.ID}
	board, err := db.CreateBoard(ctx, actor, "Home")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.AddMember(ctx, actor, board.ID, other.Username, "owner"); err != nil {
		t.Fatal(err)
	}
	version, err := db.RemoveMember(ctx, actor, board.ID, owner.ID)
	if err != nil || version < 1 {
		t.Fatalf("version %d err %v", version, err)
	}
}

func TestMoveBeforeSelfKeepsPosition(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	owner := makeUser(t, db, "andrey", true)
	actor := store.Actor{UserID: owner.ID}
	board, err := db.CreateBoard(ctx, actor, "Home")
	if err != nil {
		t.Fatal(err)
	}
	inbox, _, err := db.AddColumn(ctx, actor, board.ID, "Inbox")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.AddColumn(ctx, actor, board.ID, "Later"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.MoveColumn(ctx, actor, inbox.ID, &inbox.ID); err != nil {
		t.Fatal(err)
	}
	view, err := db.LoadBoard(ctx, board.ID, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Columns) != 2 || view.Columns[0].ID != inbox.ID || view.Columns[0].Position != inbox.Position {
		t.Fatalf("columns %+v", view.Columns)
	}
}

func makeUser(t *testing.T, db *DB, name string, admin bool) store.User {
	t.Helper()
	user, err := db.CreateUser(context.Background(), store.NewUser{
		Username: name, DisplayName: name, PasswordHash: "hash", IsAdmin: admin,
	})
	if err != nil {
		t.Fatal(err)
	}
	return user
}
