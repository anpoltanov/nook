package httpapi

import (
	"net/http"

	"github.com/anpoltanov/nook/internal/live"
	"github.com/anpoltanov/nook/internal/store"
)

func (s *server) createChecklist(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, true)
	if !ok {
		return
	}
	cardID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var body struct {
		Title string `json:"title"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	title, ok := cleanText(body.Title, 200)
	if !ok {
		writeFieldError(w, "title")
		return
	}
	list, version, err := s.st.CreateChecklist(r.Context(), actorOf(p), cardID, title)
	if s.writeStoreErr(w, r, err) {
		return
	}
	s.publishBoard(list.BoardID, version)
	writeJSON(w, http.StatusCreated, checklistJSON(list))
}

func (s *server) updateChecklist(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, true)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var body struct {
		Title string `json:"title"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	title, ok := cleanText(body.Title, 200)
	if !ok {
		writeFieldError(w, "title")
		return
	}
	list, version, err := s.st.UpdateChecklist(r.Context(), actorOf(p), id, title)
	if s.writeStoreErr(w, r, err) {
		return
	}
	s.publishBoard(list.BoardID, version)
	writeJSON(w, http.StatusOK, checklistJSON(list))
}

func (s *server) deleteChecklist(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, true)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	boardID, version, err := s.st.DeleteChecklist(r.Context(), actorOf(p), id)
	if s.writeStoreErr(w, r, err) {
		return
	}
	s.hub.Publish(live.Event{Version: version, Type: "board.updated", BoardID: boardID})
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) createChecklistItem(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, true)
	if !ok {
		return
	}
	checklistID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var body struct {
		Title string `json:"title"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	title, ok := cleanText(body.Title, 200)
	if !ok {
		writeFieldError(w, "title")
		return
	}
	item, version, err := s.st.CreateChecklistItem(r.Context(), actorOf(p), checklistID, title)
	if s.writeStoreErr(w, r, err) {
		return
	}
	s.publishBoard(item.BoardID, version)
	writeJSON(w, http.StatusCreated, checklistItemJSON(item))
}

func (s *server) updateChecklistItem(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, true)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var body struct {
		Title *string `json:"title"`
		Done  *bool   `json:"done"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.Title == nil && body.Done == nil {
		writeError(w, http.StatusBadRequest, "validation")
		return
	}
	if body.Title != nil {
		title, ok := cleanText(*body.Title, 200)
		if !ok {
			writeFieldError(w, "title")
			return
		}
		body.Title = &title
	}
	item, version, err := s.st.UpdateChecklistItem(r.Context(), actorOf(p), id, body.Title, body.Done)
	if s.writeStoreErr(w, r, err) {
		return
	}
	s.publishBoard(item.BoardID, version)
	writeJSON(w, http.StatusOK, checklistItemJSON(item))
}

func (s *server) deleteChecklistItem(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, true)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	boardID, version, err := s.st.DeleteChecklistItem(r.Context(), actorOf(p), id)
	if s.writeStoreErr(w, r, err) {
		return
	}
	s.hub.Publish(live.Event{Version: version, Type: "board.updated", BoardID: boardID})
	w.WriteHeader(http.StatusNoContent)
}

func checklistJSON(list store.Checklist) checklistBody {
	return checklistBody{
		ID: list.ID, Title: list.Title, Position: list.Position, Items: checklistItemsJSON(list.Items),
	}
}

func checklistItemJSON(item store.ChecklistItem) checklistItemBody {
	return checklistItemBody{ID: item.ID, Title: item.Title, Done: item.Done, Position: item.Position}
}

type checklistBody struct {
	ID       int64               `json:"id"`
	Title    string              `json:"title"`
	Position string              `json:"position"`
	Items    []checklistItemBody `json:"items"`
}

type checklistItemBody struct {
	ID       int64  `json:"id"`
	Title    string `json:"title"`
	Done     bool   `json:"done"`
	Position string `json:"position"`
}

func checklistItemsJSON(items []store.ChecklistItem) []checklistItemBody {
	out := make([]checklistItemBody, 0, len(items))
	for _, item := range items {
		out = append(out, checklistItemJSON(item))
	}
	return out
}

func checklistsJSON(lists []store.Checklist) []checklistBody {
	out := make([]checklistBody, 0, len(lists))
	for _, list := range lists {
		out = append(out, checklistJSON(list))
	}
	return out
}
