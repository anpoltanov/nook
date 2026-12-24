package sqlite

import (
	"context"
	"errors"
	"testing"

	"github.com/anpoltanov/nook/internal/store"
)

func TestCustomFields(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	owner := makeUser(t, db, "andrey", true)
	editor := makeUser(t, db, "mira", false)
	viewer := makeUser(t, db, "lev", false)
	ownerActor := store.Actor{UserID: owner.ID}
	editorActor := store.Actor{UserID: editor.ID}
	viewerActor := store.Actor{UserID: viewer.ID}
	tokenActor := store.Actor{UserID: editor.ID, TokenPrefix: "tok_"}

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

	if _, _, err := db.CreateField(ctx, viewerActor, board.ID, "Size", "text", nil); !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("viewer field %v", err)
	}
	size, _, err := db.CreateField(ctx, tokenActor, board.ID, "Size", "text", nil)
	if err != nil || size.Kind != "text" {
		t.Fatalf("create text %+v %v", size, err)
	}
	room, _, err := db.CreateField(ctx, ownerActor, board.ID, "Room", "select", []string{"Kitchen", "Bath"})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.CreateField(ctx, ownerActor, board.ID, "When", "date", []string{"x"}); !errors.Is(err, store.ErrValidation) {
		t.Fatalf("date options %v", err)
	}
	when, _, err := db.CreateField(ctx, ownerActor, board.ID, "When", "date", nil)
	if err != nil {
		t.Fatal(err)
	}
	qty, _, err := db.CreateField(ctx, ownerActor, board.ID, "Qty", "number", nil)
	if err != nil {
		t.Fatal(err)
	}
	ok, _, err := db.CreateField(ctx, ownerActor, board.ID, "Paid", "checkbox", nil)
	if err != nil {
		t.Fatal(err)
	}

	card, _, err := db.CreateCard(ctx, editorActor, store.NewCard{
		BoardID: board.ID, ListID: column.ID, Title: "Lamp",
		Fields: []store.FieldValue{
			{FieldID: size.ID, Value: "large"},
			{FieldID: room.ID, Value: "Kitchen"},
			{FieldID: when.ID, Value: "2026-12-01"},
			{FieldID: qty.ID, Value: 2},
			{FieldID: ok.ID, Value: true},
		},
	})
	if err != nil || len(card.Fields) != 5 {
		t.Fatalf("card fields %+v %v", card.Fields, err)
	}

	if _, _, err := db.UpdateCard(ctx, editorActor, card.ID, store.CardPatch{
		Version: card.Version, FieldsSet: true,
		Fields: []store.FieldValue{{FieldID: room.ID, Value: "Garage"}},
	}); !errors.Is(err, store.ErrValidation) {
		t.Fatalf("bad select %v", err)
	}
	updated, _, err := db.UpdateCard(ctx, tokenActor, card.ID, store.CardPatch{
		Version: card.Version, FieldsSet: true,
		Fields: []store.FieldValue{
			{FieldID: size.ID, Value: "small"},
			{FieldID: room.ID, Value: "Bath"},
		},
	})
	if err != nil || len(updated.Fields) != 2 {
		t.Fatalf("replace %+v %v", updated.Fields, err)
	}

	if _, _, err := db.DeleteField(ctx, tokenActor, size.ID); !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("token delete %v", err)
	}
	if _, _, err := db.DeleteField(ctx, ownerActor, size.ID); err != nil {
		t.Fatal(err)
	}
	view, err := db.LoadBoard(ctx, board.ID, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Fields) != 4 {
		t.Fatalf("defs %+v", view.Fields)
	}
	got := view.Columns[0].Cards[0]
	if len(got.Fields) != 1 || got.Fields[0].FieldID != room.ID {
		t.Fatalf("values %+v", got.Fields)
	}
}
