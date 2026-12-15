package httpapi

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/anpoltanov/nook/internal/auth"
)

func TestBoardAPIAndEvents(t *testing.T) {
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
	rec = c.call(http.MethodPost, "/api/v1/boards/"+jsonNumber(board.ID)+"/lists", map[string]string{"title": "Later"}, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("list %d %s", rec.Code, rec.Body.String())
	}
	var later columnBody
	if err := json.Unmarshal(rec.Body.Bytes(), &later); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/v1/boards/"+jsonNumber(board.ID)+"/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, ck := range c.jar {
		req.AddCookie(ck)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	reader := bufio.NewReader(resp.Body)
	if err := waitForLine(reader, ": open"); err != nil {
		t.Fatal(err)
	}

	rec = c.call(http.MethodPost, "/api/v1/boards/"+jsonNumber(board.ID)+"/cards", map[string]any{
		"list_id": column.ID, "title": "Lamp", "body_md": "**heat** <script>alert(1)</script>", "done": true, "due_on": "2026-12-01",
	}, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("card %d %s", rec.Code, rec.Body.String())
	}
	var card cardBody
	if err := json.Unmarshal(rec.Body.Bytes(), &card); err != nil {
		t.Fatal(err)
	}
	if !card.Done || !strings.Contains(card.BodyHTML, "<strong>heat</strong>") || strings.Contains(card.BodyHTML, "<script") {
		t.Fatalf("card %+v", card)
	}
	if err := waitForLine(reader, "card.created"); err != nil {
		t.Fatal(err)
	}

	rec = c.call(http.MethodPost, "/api/v1/cards/"+jsonNumber(card.ID)+"/move", map[string]any{
		"list_id": later.ID, "version": card.Version,
	}, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("move %d %s", rec.Code, rec.Body.String())
	}
	var moved cardBody
	if err := json.Unmarshal(rec.Body.Bytes(), &moved); err != nil {
		t.Fatal(err)
	}
	if !moved.Done || moved.ListID != later.ID || moved.DueOn != "2026-12-01" {
		t.Fatalf("move changed the card %+v", moved)
	}

	rec = c.call(http.MethodPost, "/api/v1/lists/"+jsonNumber(column.ID)+"/remove", map[string]any{}, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("remove empty %d %s", rec.Code, rec.Body.String())
	}
	rec = c.call(http.MethodPost, "/api/v1/lists/"+jsonNumber(later.ID)+"/remove", map[string]any{}, "")
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "last_column") {
		t.Fatalf("remove %d %s", rec.Code, rec.Body.String())
	}

	rec = c.call(http.MethodPost, "/api/v1/preview/markdown", map[string]any{
		"source": "[x](javascript:alert(1))", "board_id": board.ID,
	}, "")
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "javascript:") {
		t.Fatalf("preview %d %s", rec.Code, rec.Body.String())
	}
}

func waitForLine(r *bufio.Reader, needle string) error {
	ch := make(chan string, 1)
	errCh := make(chan error, 1)
	go func() {
		for {
			line, err := r.ReadString('\n')
			if strings.Contains(line, needle) {
				ch <- line
				return
			}
			if err != nil {
				errCh <- err
				return
			}
		}
	}()
	select {
	case <-ch:
		return nil
	case err := <-errCh:
		return err
	case <-time.After(2 * time.Second):
		return context.DeadlineExceeded
	}
}
