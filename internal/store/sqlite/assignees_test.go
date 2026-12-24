package sqlite

import (
	"context"
	"errors"
	"testing"

	"github.com/anpoltanov/nook/internal/store"
)

func TestAssigneesOnCards(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	owner := makeUser(t, db, "andrey", true)
	editor := makeUser(t, db, "mira", false)
	outsider := makeUser(t, db, "lev", false)
	ownerActor := store.Actor{UserID: owner.ID}
	editorActor := store.Actor{UserID: editor.ID}
	tokenActor := store.Actor{UserID: editor.ID, TokenPrefix: "tok_"}

	board, err := db.CreateBoard(ctx, ownerActor, "Home")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.AddMember(ctx, ownerActor, board.ID, "mira", "editor"); err != nil {
		t.Fatal(err)
	}
	column, _, err := db.AddColumn(ctx, ownerActor, board.ID, "Inbox")
	if err != nil {
		t.Fatal(err)
	}

	card, _, err := db.CreateCard(ctx, ownerActor, store.NewCard{
		BoardID: board.ID, ListID: column.ID, Title: "Lamp", AssigneeIDs: []int64{owner.ID, editor.ID},
	})
	if err != nil || len(card.Assignees) != 2 {
		t.Fatalf("create %+v %v", card.Assignees, err)
	}
	if _, _, err := db.CreateCard(ctx, ownerActor, store.NewCard{
		BoardID: board.ID, ListID: column.ID, Title: "Nope", AssigneeIDs: []int64{outsider.ID},
	}); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("outsider %v", err)
	}

	cleared, _, err := db.UpdateCard(ctx, tokenActor, card.ID, store.CardPatch{
		Version: card.Version, AssigneesSet: true, AssigneeIDs: []int64{editor.ID},
	})
	if err != nil || len(cleared.Assignees) != 1 || cleared.Assignees[0].UserID != editor.ID {
		t.Fatalf("token assign %+v %v", cleared.Assignees, err)
	}
	empty, _, err := db.UpdateCard(ctx, editorActor, cleared.ID, store.CardPatch{
		Version: cleared.Version, AssigneesSet: true, AssigneeIDs: []int64{},
	})
	if err != nil || len(empty.Assignees) != 0 {
		t.Fatalf("clear %+v %v", empty.Assignees, err)
	}

	view, err := db.LoadBoard(ctx, board.ID, editor.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range view.Columns[0].Cards {
		if item.ID == card.ID && len(item.Assignees) != 0 {
			t.Fatalf("loaded %+v", item.Assignees)
		}
	}

	if _, _, err := db.ArchiveCard(ctx, tokenActor, card.ID, true); !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("token archive %v", err)
	}
	if _, _, err := db.DeleteCard(ctx, tokenActor, card.ID); !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("token delete %v", err)
	}
}
