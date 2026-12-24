package httpapi

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/anpoltanov/nook/internal/auth"
)

func TestAssigneesAPI(t *testing.T) {
	h := testAPI(t, Options{Passwords: auth.FastParams()})
	c := &api{h: h}
	if rec := c.call(http.MethodPost, "/api/v1/setup", map[string]string{
		"username": "andrey", "password": "a-long-secret",
	}, ""); rec.Code != http.StatusCreated {
		t.Fatalf("setup %d %s", rec.Code, rec.Body.String())
	}
	rec := c.call(http.MethodGet, "/api/v1/me", nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("me %d", rec.Code)
	}
	var me struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &me); err != nil {
		t.Fatal(err)
	}
	rec = c.call(http.MethodPost, "/api/v1/boards", map[string]string{"title": "Home"}, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("board %d %s", rec.Code, rec.Body.String())
	}
	var board boardJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &board); err != nil {
		t.Fatal(err)
	}
	rec = c.call(http.MethodPost, "/api/v1/boards/"+jsonNumber(board.ID)+"/lists", map[string]string{"title": "Inbox"}, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("list %d", rec.Code)
	}
	var column columnBody
	if err := json.Unmarshal(rec.Body.Bytes(), &column); err != nil {
		t.Fatal(err)
	}

	rec = c.call(http.MethodPost, "/api/v1/me/tokens", map[string]string{"name": "owui"}, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("token %d", rec.Code)
	}
	var created struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	bearer := &api{h: h}

	rec = bearer.call(http.MethodPost, "/api/v1/boards/"+jsonNumber(board.ID)+"/cards", map[string]any{
		"list_id": column.ID, "title": "Lamp", "assignee_ids": []int64{me.ID},
	}, "Bearer "+created.Token)
	if rec.Code != http.StatusCreated {
		t.Fatalf("card %d %s", rec.Code, rec.Body.String())
	}
	var card cardBody
	if err := json.Unmarshal(rec.Body.Bytes(), &card); err != nil {
		t.Fatal(err)
	}
	if len(card.Assignees) != 1 || card.Assignees[0].UserID != me.ID {
		t.Fatalf("assignees %+v", card.Assignees)
	}

	rec = bearer.call(http.MethodPatch, "/api/v1/cards/"+jsonNumber(card.ID), map[string]any{
		"version": card.Version, "assignee_ids": []int64{},
	}, "Bearer "+created.Token)
	if rec.Code != http.StatusOK {
		t.Fatalf("clear %d %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &card); err != nil {
		t.Fatal(err)
	}
	if len(card.Assignees) != 0 {
		t.Fatalf("cleared %+v", card.Assignees)
	}

	rec = bearer.call(http.MethodDelete, "/api/v1/cards/"+jsonNumber(card.ID), nil, "Bearer "+created.Token)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("token delete %d", rec.Code)
	}
	rec = bearer.call(http.MethodPost, "/api/v1/cards/"+jsonNumber(card.ID)+"/archive", map[string]any{
		"archived": true,
	}, "Bearer "+created.Token)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("token archive %d", rec.Code)
	}
}
