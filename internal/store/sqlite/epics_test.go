package sqlite

import (
	"context"
	"errors"
	"testing"

	"github.com/anpoltanov/nook/internal/store"
)

func TestEpicLinks(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	owner := makeUser(t, db, "andrey", true)
	editor := makeUser(t, db, "mira", false)
	viewer := makeUser(t, db, "lev", false)
	ownerActor := store.Actor{UserID: owner.ID}
	editorActor := store.Actor{UserID: editor.ID}
	viewerActor := store.Actor{UserID: viewer.ID}
	tokenActor := store.Actor{UserID: editor.ID, TokenPrefix: "tok_"}

	home, err := db.CreateBoard(ctx, ownerActor, "Home")
	if err != nil {
		t.Fatal(err)
	}
	other, err := db.CreateBoard(ctx, ownerActor, "Other")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.AddMember(ctx, ownerActor, home.ID, "mira", "editor"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.AddMember(ctx, ownerActor, other.ID, "mira", "editor"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.AddMember(ctx, ownerActor, home.ID, "lev", "viewer"); err != nil {
		t.Fatal(err)
	}
	inbox, _, err := db.AddColumn(ctx, ownerActor, home.ID, "Inbox")
	if err != nil {
		t.Fatal(err)
	}
	later, _, err := db.AddColumn(ctx, ownerActor, other.ID, "Later")
	if err != nil {
		t.Fatal(err)
	}

	epic, _, err := db.CreateCard(ctx, ownerActor, store.NewCard{BoardID: home.ID, ListID: inbox.ID, Title: "Kitchen", IsEpic: true})
	if err != nil || !epic.IsEpic {
		t.Fatalf("epic %+v %v", epic, err)
	}
	child, _, err := db.CreateCard(ctx, tokenActor, store.NewCard{BoardID: other.ID, ListID: later.ID, Title: "Paint", ParentID: epic.ID})
	if err != nil || child.ParentID != epic.ID || child.IsEpic {
		t.Fatalf("child %+v %v", child, err)
	}
	if _, _, err := db.CreateCard(ctx, ownerActor, store.NewCard{BoardID: home.ID, ListID: inbox.ID, Title: "Nope", IsEpic: true, ParentID: epic.ID}); !errors.Is(err, store.ErrValidation) {
		t.Fatalf("epic child %v", err)
	}
	if _, _, err := db.LinkCard(ctx, viewerActor, child.ID, &epic.ID); !errors.Is(err, store.ErrForbidden) && !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("viewer link %v", err)
	}

	view, err := db.LoadBoard(ctx, home.ID, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	var loaded store.Card
	for _, col := range view.Columns {
		for _, card := range col.Cards {
			if card.ID == epic.ID {
				loaded = card
			}
		}
	}
	if loaded.ChildTotal != 1 || loaded.ChildDone != 0 || len(loaded.Children) != 1 || loaded.Children[0].Title != "Paint" {
		t.Fatalf("epic view %+v", loaded)
	}

	done := true
	child, _, err = db.UpdateCard(ctx, editorActor, child.ID, store.CardPatch{Version: child.Version, Done: &done})
	if err != nil {
		t.Fatal(err)
	}
	view, err = db.LoadBoard(ctx, home.ID, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, col := range view.Columns {
		for _, card := range col.Cards {
			if card.ID == epic.ID {
				loaded = card
			}
		}
	}
	if loaded.ChildDone != 1 || loaded.ChildTotal != 1 {
		t.Fatalf("done count %+v", loaded)
	}

	if _, _, err := db.UpdateCard(ctx, ownerActor, child.ID, store.CardPatch{Version: child.Version, IsEpic: boolPtr(true)}); !errors.Is(err, store.ErrValidation) {
		t.Fatalf("child as epic %v", err)
	}
	if _, _, err := db.LinkCard(ctx, ownerActor, epic.ID, &child.ID); !errors.Is(err, store.ErrValidation) {
		t.Fatalf("epic as child %v", err)
	}

	cleared, _, err := db.LinkCard(ctx, tokenActor, child.ID, nil)
	if err != nil || cleared.ParentID != 0 {
		t.Fatalf("unlink %+v %v", cleared, err)
	}
	view, err = db.LoadBoard(ctx, home.ID, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, col := range view.Columns {
		for _, card := range col.Cards {
			if card.ID == epic.ID && card.ChildTotal != 0 {
				t.Fatalf("still linked %+v", card)
			}
		}
	}
}
