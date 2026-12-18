package sqlite

import (
	"context"
	"errors"
	"testing"

	"github.com/anpoltanov/nook/internal/store"
)

func TestArchiveAndDelete(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	owner := makeUser(t, db, "andrey", true)
	editor := makeUser(t, db, "mira", false)
	viewer := makeUser(t, db, "lev", false)
	outsider := makeUser(t, db, "noa", true)
	ownerActor := store.Actor{UserID: owner.ID}
	editorActor := store.Actor{UserID: editor.ID}
	viewerActor := store.Actor{UserID: viewer.ID}
	tokenActor := store.Actor{UserID: owner.ID, TokenPrefix: "tok_"}
	adminActor := store.Actor{UserID: outsider.ID, IsAdmin: true}

	board, err := db.CreateBoard(ctx, ownerActor, "Home")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.AddMember(ctx, ownerActor, board.ID, "mira", "editor"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.AddMember(ctx, ownerActor, board.ID, "lev", "viewer"); err != nil {
		t.Fatal(err)
	}
	column, _, err := db.AddColumn(ctx, ownerActor, board.ID, "Inbox")
	if err != nil {
		t.Fatal(err)
	}
	card, _, err := db.CreateCard(ctx, ownerActor, store.NewCard{BoardID: board.ID, ListID: column.ID, Title: "Lamp"})
	if err != nil {
		t.Fatal(err)
	}

	if _, _, err := db.ArchiveCard(ctx, tokenActor, card.ID, true); !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("token archive %v", err)
	}
	if _, _, err := db.DeleteCard(ctx, tokenActor, card.ID); !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("token delete %v", err)
	}
	if _, _, err := db.ArchiveCard(ctx, viewerActor, card.ID, true); !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("viewer archive %v", err)
	}
	if _, _, err := db.ArchiveCard(ctx, editorActor, card.ID, true); err != nil {
		t.Fatal(err)
	}
	view, err := db.LoadBoard(ctx, board.ID, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Columns[0].Cards) != 0 || len(view.ArchivedCards) != 1 || view.ArchivedCards[0].Title != "Lamp" {
		t.Fatalf("archived view %+v", view.Columns[0].Cards)
	}
	if _, _, err := db.DeleteCard(ctx, editorActor, card.ID); !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("editor delete %v", err)
	}
	if _, _, err := db.DeleteCard(ctx, ownerActor, card.ID); err != nil {
		t.Fatal(err)
	}
	view, err = db.LoadBoard(ctx, board.ID, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.ArchivedCards) != 0 {
		t.Fatalf("card still archived %+v", view.ArchivedCards)
	}

	if _, err := db.ArchiveBoard(ctx, editorActor, board.ID, true); !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("editor archive board %v", err)
	}
	if _, err := db.ArchiveBoard(ctx, tokenActor, board.ID, true); !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("token archive board %v", err)
	}
	if _, err := db.ArchiveBoard(ctx, ownerActor, board.ID, true); err != nil {
		t.Fatal(err)
	}
	listed, err := db.ListBoards(ctx, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 1 || !listed[0].Archived {
		t.Fatalf("list %+v", listed)
	}
	if _, err := db.ArchiveBoard(ctx, adminActor, board.ID, false); err != nil {
		t.Fatal(err)
	}
	if err := db.DeleteBoard(ctx, tokenActor, board.ID); !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("token delete board %v", err)
	}
	if err := db.DeleteBoard(ctx, editorActor, board.ID); !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("editor delete board %v", err)
	}
	if err := db.DeleteBoard(ctx, adminActor, board.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.LoadBoard(ctx, board.ID, owner.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("deleted board %v", err)
	}
}

func TestDeleteUserKeepsCards(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	owner := makeUser(t, db, "andrey", true)
	other := makeUser(t, db, "mira", false)
	board, err := db.CreateBoard(ctx, store.Actor{UserID: other.ID}, "Desk")
	if err != nil {
		t.Fatal(err)
	}
	column, _, err := db.AddColumn(ctx, store.Actor{UserID: other.ID}, board.ID, "Now")
	if err != nil {
		t.Fatal(err)
	}
	card, _, err := db.CreateCard(ctx, store.Actor{UserID: other.ID}, store.NewCard{BoardID: board.ID, ListID: column.ID, Title: "Keep"})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.DeleteUser(ctx, store.Actor{UserID: owner.ID, IsAdmin: true}, other.ID); !errors.Is(err, store.ErrLastOwner) {
		t.Fatalf("sole owner %v", err)
	}
	if _, _, err := db.AddMember(ctx, store.Actor{UserID: other.ID}, board.ID, "andrey", "owner"); err != nil {
		t.Fatal(err)
	}
	if err := db.DeleteUser(ctx, store.Actor{UserID: owner.ID, IsAdmin: true}, other.ID); err != nil {
		t.Fatal(err)
	}
	view, err := db.LoadBoard(ctx, board.ID, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Columns) != 1 || len(view.Columns[0].Cards) != 1 || view.Columns[0].Cards[0].ID != card.ID {
		t.Fatalf("card lost %+v", view.Columns)
	}
	if view.Columns[0].Cards[0].CreatedBy != owner.ID {
		t.Fatalf("created_by %d", view.Columns[0].Cards[0].CreatedBy)
	}
}
