package sqlite

import (
	"context"
	"errors"
	"testing"

	"github.com/anpoltanov/nook/internal/store"
)

func TestTagsOnCards(t *testing.T) {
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

	if _, _, err := db.CreateTag(ctx, viewerActor, board.ID, "Bug", store.TagPalette[0]); !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("viewer create %v", err)
	}
	lilac, _, err := db.CreateTag(ctx, editorActor, board.ID, "Bug", store.TagPalette[0])
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.CreateTag(ctx, ownerActor, board.ID, "bug", store.TagPalette[1]); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("duplicate %v", err)
	}
	if _, _, err := db.CreateTag(ctx, ownerActor, board.ID, "Nope", "#ff0000"); !errors.Is(err, store.ErrValidation) {
		t.Fatalf("color %v", err)
	}
	clay, _, err := db.CreateTag(ctx, tokenActor, board.ID, "Soon", store.TagPalette[1])
	if err != nil {
		t.Fatal(err)
	}
	renamed, _, err := db.UpdateTag(ctx, tokenActor, clay.ID, strPtr("Waiting"), nil)
	if err != nil || renamed.Name != "Waiting" || renamed.Color != clay.Color {
		t.Fatalf("rename %+v %v", renamed, err)
	}
	recolored, _, err := db.UpdateTag(ctx, tokenActor, clay.ID, nil, strPtr(store.TagPalette[2]))
	if err != nil || recolored.Color != store.TagPalette[2] {
		t.Fatalf("recolor %+v %v", recolored, err)
	}
	if _, _, err := db.DeleteTag(ctx, tokenActor, clay.ID); !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("token delete %v", err)
	}

	otherBoard, err := db.CreateBoard(ctx, ownerActor, "Away")
	if err != nil {
		t.Fatal(err)
	}
	foreign, _, err := db.CreateTag(ctx, ownerActor, otherBoard.ID, "Foreign", store.TagPalette[3])
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.CreateCard(ctx, editorActor, store.NewCard{
		BoardID: board.ID, ListID: column.ID, Title: "Bad", TagIDs: []int64{foreign.ID},
	}); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("foreign tag %v", err)
	}

	card, _, err := db.CreateCard(ctx, editorActor, store.NewCard{
		BoardID: board.ID, ListID: column.ID, Title: "Lamp", TagIDs: []int64{lilac.ID, recolored.ID, lilac.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(card.Tags) != 2 {
		t.Fatalf("created tags %+v", card.Tags)
	}
	bare, _, err := db.CreateCard(ctx, editorActor, store.NewCard{BoardID: board.ID, ListID: column.ID, Title: "Plain"})
	if err != nil {
		t.Fatal(err)
	}
	if len(bare.Tags) != 0 {
		t.Fatalf("plain tags %+v", bare.Tags)
	}

	view, err := db.LoadBoard(ctx, board.ID, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Tags) != 2 {
		t.Fatalf("board tags %+v", view.Tags)
	}
	var tagged, plain store.Card
	for _, item := range view.Columns[0].Cards {
		switch item.Title {
		case "Lamp":
			tagged = item
		case "Plain":
			plain = item
		}
	}
	if len(tagged.Tags) != 2 || len(plain.Tags) != 0 {
		t.Fatalf("loaded tagged=%+v plain=%+v", tagged.Tags, plain.Tags)
	}

	cleared, _, err := db.UpdateCard(ctx, tokenActor, card.ID, store.CardPatch{
		Version: card.Version, TagsSet: true, TagIDs: []int64{lilac.ID},
	})
	if err != nil || len(cleared.Tags) != 1 || cleared.Tags[0].ID != lilac.ID {
		t.Fatalf("assign %+v %v", cleared.Tags, err)
	}
	archived, _, err := db.ArchiveCard(ctx, ownerActor, cleared.ID, true)
	if err != nil || len(archived.Tags) != 1 || archived.Tags[0].ID != lilac.ID {
		t.Fatalf("archive kept tags %+v %v", archived.Tags, err)
	}
	if _, _, err := db.ArchiveCard(ctx, ownerActor, cleared.ID, false); err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.DeleteTag(ctx, ownerActor, lilac.ID); err != nil {
		t.Fatal(err)
	}
	view, err = db.LoadBoard(ctx, board.ID, editor.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Tags) != 1 || view.Tags[0].ID != recolored.ID {
		t.Fatalf("after delete %+v", view.Tags)
	}
	for _, item := range view.Columns[0].Cards {
		if item.ID == card.ID && len(item.Tags) != 0 {
			t.Fatalf("card kept a deleted tag %+v", item.Tags)
		}
	}
}

func strPtr(s string) *string { return &s }
