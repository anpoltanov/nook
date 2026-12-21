package sqlite

import (
	"context"
	"errors"
	"testing"

	"github.com/anpoltanov/nook/internal/store"
)

func TestChecklists(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	owner := makeUser(t, db, "andrey", true)
	editor := makeUser(t, db, "mira", false)
	commenter := makeUser(t, db, "lev", false)
	viewer := makeUser(t, db, "noa", false)
	ownerActor := store.Actor{UserID: owner.ID}
	editorActor := store.Actor{UserID: editor.ID}
	commentActor := store.Actor{UserID: commenter.ID}
	viewerActor := store.Actor{UserID: viewer.ID}
	tokenActor := store.Actor{UserID: editor.ID, TokenPrefix: "tok_"}

	board, err := db.CreateBoard(ctx, ownerActor, "Home")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.AddMember(ctx, ownerActor, board.ID, "mira", "editor"); err != nil {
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
	card, _, err := db.CreateCard(ctx, ownerActor, store.NewCard{BoardID: board.ID, ListID: column.ID, Title: "Lamp", Done: true})
	if err != nil {
		t.Fatal(err)
	}

	if _, _, err := db.CreateChecklist(ctx, commentActor, card.ID, "Pack"); !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("commenter create %v", err)
	}
	if _, _, err := db.CreateChecklist(ctx, viewerActor, card.ID, "Pack"); !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("viewer create %v", err)
	}
	if _, _, err := db.CreateChecklist(ctx, editorActor, card.ID, "  "); !errors.Is(err, store.ErrValidation) {
		t.Fatalf("blank title %v", err)
	}

	pack, _, err := db.CreateChecklist(ctx, tokenActor, card.ID, "Pack")
	if err != nil {
		t.Fatal(err)
	}
	other, _, err := db.CreateChecklist(ctx, editorActor, card.ID, "Buy")
	if err != nil {
		t.Fatal(err)
	}
	renamed, _, err := db.UpdateChecklist(ctx, tokenActor, pack.ID, "Packed")
	if err != nil || renamed.Title != "Packed" {
		t.Fatalf("rename %+v %v", renamed, err)
	}
	lamp, _, err := db.CreateChecklistItem(ctx, tokenActor, pack.ID, "Lamp")
	if err != nil {
		t.Fatal(err)
	}
	cord, _, err := db.CreateChecklistItem(ctx, editorActor, pack.ID, "Cord")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.CreateChecklistItem(ctx, commentActor, pack.ID, "Nope"); !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("commenter item %v", err)
	}

	ticked, _, err := db.UpdateChecklistItem(ctx, commentActor, lamp.ID, nil, boolPtr(true))
	if err != nil || !ticked.Done || ticked.Title != "Lamp" {
		t.Fatalf("tick %+v %v", ticked, err)
	}
	if _, _, err := db.UpdateChecklistItem(ctx, viewerActor, cord.ID, nil, boolPtr(true)); !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("viewer tick %v", err)
	}
	if _, _, err := db.UpdateChecklistItem(ctx, commentActor, cord.ID, strPtr("Cable"), nil); !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("commenter rename %v", err)
	}
	edited, _, err := db.UpdateChecklistItem(ctx, tokenActor, cord.ID, strPtr("Cable"), boolPtr(true))
	if err != nil || edited.Title != "Cable" || !edited.Done {
		t.Fatalf("token edit %+v %v", edited, err)
	}
	again, _, err := db.UpdateChecklist(ctx, editorActor, pack.ID, "Packed")
	if err != nil || again.Title != "Packed" || len(again.Items) != 2 || again.Items[1].Title != "Cable" {
		t.Fatalf("rename keeps items %+v %v", again, err)
	}
	saved, _, err := db.UpdateCard(ctx, editorActor, card.ID, store.CardPatch{Title: strPtr("Lantern"), Version: card.Version})
	if err != nil || saved.Title != "Lantern" || len(saved.Checklists) != 2 || len(saved.Checklists[0].Items) != 2 {
		t.Fatalf("card save keeps lists %+v %v", saved.Checklists, err)
	}
	moved, _, err := db.MoveCard(ctx, editorActor, card.ID, column.ID, nil, saved.Version)
	if err != nil || len(moved.Checklists) != 2 {
		t.Fatalf("move keeps lists %+v %v", moved.Checklists, err)
	}
	archived, _, err := db.ArchiveCard(ctx, ownerActor, card.ID, true)
	if err != nil || len(archived.Checklists) != 2 {
		t.Fatalf("archive keeps lists %+v %v", archived.Checklists, err)
	}
	if _, _, err := db.ArchiveCard(ctx, ownerActor, card.ID, false); err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.DeleteChecklistItem(ctx, tokenActor, cord.ID); !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("token delete item %v", err)
	}
	if _, _, err := db.DeleteChecklist(ctx, tokenActor, other.ID); !errors.Is(err, store.ErrForbidden) {
		t.Fatalf("token delete list %v", err)
	}

	view, err := db.LoadBoard(ctx, board.ID, commenter.ID)
	if err != nil {
		t.Fatal(err)
	}
	loaded := view.Columns[0].Cards[0]
	if !loaded.Done || len(loaded.Checklists) != 2 {
		t.Fatalf("loaded %+v done %v", loaded.Checklists, loaded.Done)
	}
	if loaded.Checklists[0].Title != "Packed" || len(loaded.Checklists[0].Items) != 2 {
		t.Fatalf("first list %+v", loaded.Checklists[0])
	}
	if !loaded.Checklists[0].Items[0].Done || loaded.Checklists[0].Items[1].Title != "Cable" {
		t.Fatalf("items %+v", loaded.Checklists[0].Items)
	}
	if loaded.Checklists[1].Title != "Buy" || len(loaded.Checklists[1].Items) != 0 {
		t.Fatalf("second list %+v", loaded.Checklists[1])
	}

	if _, _, err := db.DeleteChecklistItem(ctx, ownerActor, cord.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.DeleteChecklist(ctx, editorActor, other.ID); err != nil {
		t.Fatal(err)
	}
	view, err = db.LoadBoard(ctx, board.ID, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	left := view.Columns[0].Cards[0].Checklists
	if len(left) != 1 || len(left[0].Items) != 1 || left[0].Items[0].Title != "Lamp" {
		t.Fatalf("after delete %+v", left)
	}
}

func boolPtr(v bool) *bool { return &v }
