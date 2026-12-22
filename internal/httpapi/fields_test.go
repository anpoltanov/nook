package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/anpoltanov/nook/internal/auth"
)

func TestEpicsAndFieldsAPI(t *testing.T) {
	h := testAPI(t, Options{Passwords: auth.FastParams()})
	c := &api{h: h}
	if rec := c.call(http.MethodPost, "/api/v1/setup", map[string]string{
		"username": "andrey", "password": "a-long-secret",
	}, ""); rec.Code != http.StatusCreated {
		t.Fatalf("setup %d %s", rec.Code, rec.Body.String())
	}
	rec := c.call(http.MethodPost, "/api/v1/boards", map[string]string{"title": "Home"}, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("board %d %s", rec.Code, rec.Body.String())
	}
	var board boardJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &board); err != nil {
		t.Fatal(err)
	}
	rec = c.call(http.MethodPost, "/api/v1/boards/"+jsonNumber(board.ID)+"/lists", map[string]string{"title": "Inbox"}, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("list %d %s", rec.Code, rec.Body.String())
	}
	var column columnBody
	if err := json.Unmarshal(rec.Body.Bytes(), &column); err != nil {
		t.Fatal(err)
	}

	rec = c.call(http.MethodPost, "/api/v1/boards/"+jsonNumber(board.ID)+"/fields", map[string]any{
		"name": "Room", "kind": "select", "options": []string{"Kitchen", "Bath"},
	}, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("field %d %s", rec.Code, rec.Body.String())
	}
	var def fieldDefBody
	if err := json.Unmarshal(rec.Body.Bytes(), &def); err != nil {
		t.Fatal(err)
	}

	rec = c.call(http.MethodPost, "/api/v1/me/tokens", map[string]string{"name": "owui"}, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("token %d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	bearer := &api{h: h}

	rec = bearer.call(http.MethodPost, "/api/v1/boards/"+jsonNumber(board.ID)+"/cards", map[string]any{
		"list_id": column.ID, "title": "Kitchen", "is_epic": true,
	}, "Bearer "+created.Token)
	if rec.Code != http.StatusCreated {
		t.Fatalf("epic %d %s", rec.Code, rec.Body.String())
	}
	var epic cardBody
	if err := json.Unmarshal(rec.Body.Bytes(), &epic); err != nil {
		t.Fatal(err)
	}
	if !epic.IsEpic {
		t.Fatalf("epic %+v", epic)
	}

	rec = bearer.call(http.MethodPost, "/api/v1/boards/"+jsonNumber(board.ID)+"/cards", map[string]any{
		"list_id": column.ID, "title": "Lamp", "parent_id": epic.ID,
		"fields": []map[string]any{{"field_id": def.ID, "value": "Kitchen"}},
	}, "Bearer "+created.Token)
	if rec.Code != http.StatusCreated {
		t.Fatalf("child %d %s", rec.Code, rec.Body.String())
	}
	var child cardBody
	if err := json.Unmarshal(rec.Body.Bytes(), &child); err != nil {
		t.Fatal(err)
	}
	if child.ParentID == nil || *child.ParentID != epic.ID || len(child.Fields) != 1 {
		t.Fatalf("child %+v", child)
	}

	rec = c.call(http.MethodGet, "/api/v1/boards/"+jsonNumber(board.ID), nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("load %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"child_total":1`) || !strings.Contains(rec.Body.String(), `"Kitchen"`) {
		t.Fatalf("board %s", rec.Body.String())
	}

	rec = bearer.call(http.MethodDelete, "/api/v1/fields/"+jsonNumber(def.ID), nil, "Bearer "+created.Token)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("token delete field %d %s", rec.Code, rec.Body.String())
	}
	rec = bearer.call(http.MethodPost, "/api/v1/cards/"+jsonNumber(child.ID)+"/archive", map[string]any{"archived": true}, "Bearer "+created.Token)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("token archive %d %s", rec.Code, rec.Body.String())
	}

	rec = bearer.call(http.MethodPost, "/api/v1/cards/"+jsonNumber(child.ID)+"/link", map[string]any{"parent_id": nil}, "Bearer "+created.Token)
	if rec.Code != http.StatusOK {
		t.Fatalf("unlink %d %s", rec.Code, rec.Body.String())
	}
}
