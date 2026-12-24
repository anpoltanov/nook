package sqlite

import (
	"context"
	"errors"
	"testing"

	"github.com/anpoltanov/nook/internal/store"
)

func TestCommentsAndSearch(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	owner := makeUser(t, db, "andrey", true)
	commenter := makeUser(t, db, "lev", false)
	viewer := makeUser(t, db, "noa", false)
	ownerActor := store.Actor{UserID: owner.ID}
	commentActor := store.Actor{UserID: commenter.ID}
	viewerActor := store.Actor{UserID: viewer.ID}
	tokenActor := store.Actor{UserID: commenter.ID, TokenPrefix: "tok_"}

	board, err := db.CreateBoard(ctx, ownerActor, "Home")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.AddMember(ctx, ownerActor, board.ID, "lev", "commenter"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.AddMember(ctx, ownerActor, board.ID, "noa", "viewer"); err != nil {
		t.Fatal(err)
	}
	column, _, err := db.AddColumn(ctx, ownerActor, board.ID, "Inbox")
	if err != nil {
		t.Fatal(err)
	}
	card, _, err := db.CreateCard(ctx, ownerActor, store.NewCard{
		BoardID: board.ID, ListID: column.ID, Title: "Тёплый чай", BodyMD: "kettle",
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, _, err := db.CreateComment(ctx, viewerActor, card.ID, "no"); !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("viewer comment %v", err)
	}
	note, _, err := db.CreateComment(ctx, tokenActor, card.ID, "Ask @andrey about the **lamp**")
	if err != nil || note.Body == "" || note.Username != "lev" {
		t.Fatalf("token comment %+v %v", note, err)
	}
	edited, _, err := db.UpdateComment(ctx, commentActor, note.ID, "Ask @andrey about the lamp")
	if err != nil || edited.Body != "Ask @andrey about the lamp" {
		t.Fatalf("edit %+v %v", edited, err)
	}
	if _, _, err := db.UpdateComment(ctx, ownerActor, note.ID, "nope"); !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("other author edit %v", err)
	}
	if _, _, err := db.DeleteComment(ctx, tokenActor, note.ID); !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("token delete %v", err)
	}

	ids, err := db.SearchBoard(ctx, commenter.ID, board.ID, "теплый")
	if err != nil || len(ids) != 1 || ids[0] != card.ID {
		t.Fatalf("yo search %v %v", ids, err)
	}
	ids, err = db.SearchBoard(ctx, commenter.ID, board.ID, "lamp")
	if err != nil || len(ids) != 1 || ids[0] != card.ID {
		t.Fatalf("comment search %v %v", ids, err)
	}
	ids, err = db.SearchBoard(ctx, commenter.ID, board.ID, "kettle")
	if err != nil || len(ids) != 1 {
		t.Fatalf("body search %v %v", ids, err)
	}
	if _, err := db.SearchBoard(ctx, viewer.ID+99, board.ID, "lamp"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("stranger search %v", err)
	}
	if _, err := db.SearchBoard(ctx, viewer.ID+99, board.ID, "..."); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("stranger punctuation search %v", err)
	}
	empty, err := db.SearchBoard(ctx, commenter.ID, board.ID, "...")
	if err != nil || len(empty) != 0 {
		t.Fatalf("member punctuation search %v %v", empty, err)
	}

	second, _, err := db.CreateComment(ctx, ownerActor, card.ID, "second")
	if err != nil {
		t.Fatal(err)
	}
	listed, err := db.ListComments(ctx, owner.ID, card.ID)
	if err != nil || len(listed) != 2 || listed[0].ID != second.ID || listed[1].ID != note.ID {
		t.Fatalf("newest first %+v %v", listed, err)
	}

	if _, _, err := db.DeleteComment(ctx, ownerActor, note.ID); err != nil {
		t.Fatal(err)
	}
	ids, err = db.SearchBoard(ctx, owner.ID, board.ID, "lamp")
	if err != nil || len(ids) != 0 {
		t.Fatalf("deleted comment still indexed %v %v", ids, err)
	}
}
