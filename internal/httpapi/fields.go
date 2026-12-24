package httpapi

import (
	"net/http"

	"github.com/anpoltanov/nook/internal/live"
	"github.com/anpoltanov/nook/internal/store"
)

func (s *server) createField(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, true)
	if !ok {
		return
	}
	boardID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var body struct {
		Name    string   `json:"name"`
		Kind    string   `json:"kind"`
		Options []string `json:"options"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	name, ok := cleanText(body.Name, 80)
	if !ok {
		writeFieldError(w, "name")
		return
	}
	if !store.AllowedFieldKind(body.Kind) {
		writeFieldError(w, "kind")
		return
	}
	def, version, err := s.st.CreateField(r.Context(), actorOf(p), boardID, name, body.Kind, body.Options)
	if s.writeStoreErr(w, r, err) {
		return
	}
	s.publishBoard(boardID, version)
	writeJSON(w, http.StatusCreated, fieldDefJSON(def))
}

func (s *server) updateField(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, true)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var body struct {
		Name    *string   `json:"name"`
		Options *[]string `json:"options"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.Name == nil && body.Options == nil {
		writeError(w, http.StatusBadRequest, "validation")
		return
	}
	if body.Name != nil {
		name, ok := cleanText(*body.Name, 80)
		if !ok {
			writeFieldError(w, "name")
			return
		}
		body.Name = &name
	}
	var options []string
	if body.Options != nil {
		options = *body.Options
	}
	def, version, err := s.st.UpdateField(r.Context(), actorOf(p), id, body.Name, options)
	if s.writeStoreErr(w, r, err) {
		return
	}
	s.publishBoard(def.BoardID, version)
	writeJSON(w, http.StatusOK, fieldDefJSON(def))
}

func (s *server) deleteField(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, true)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	boardID, version, err := s.st.DeleteField(r.Context(), actorOf(p), id)
	if s.writeStoreErr(w, r, err) {
		return
	}
	s.hub.Publish(live.Event{Version: version, Type: "board.updated", BoardID: boardID})
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) linkCard(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, true)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var body struct {
		ParentID *int64 `json:"parent_id"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.ParentID != nil && *body.ParentID < 1 {
		writeFieldError(w, "parent_id")
		return
	}
	card, version, err := s.st.LinkCard(r.Context(), actorOf(p), id, body.ParentID)
	if s.writeStoreErr(w, r, err) {
		return
	}
	s.publishCard(card, version, "card.updated")
	writeJSON(w, http.StatusOK, cardJSON(card, s.mentionNames(r, card.BoardID, p.User.ID)))
}

type fieldDefBody struct {
	ID      int64    `json:"id"`
	Name    string   `json:"name"`
	Kind    string   `json:"kind"`
	Options []string `json:"options"`
}

type fieldValueBody struct {
	FieldID int64 `json:"field_id"`
	Value   any   `json:"value"`
}

type epicChildBody struct {
	ID        int64  `json:"id"`
	BoardID   int64  `json:"board_id"`
	BoardName string `json:"board_title"`
	Title     string `json:"title"`
	Done      bool   `json:"done"`
	Archived  bool   `json:"archived"`
}

type epicSummaryBody struct {
	ID         int64  `json:"id"`
	BoardID    int64  `json:"board_id"`
	BoardTitle string `json:"board_title"`
	Title      string `json:"title"`
	ChildDone  int    `json:"child_done"`
	ChildTotal int    `json:"child_total"`
}

func fieldDefJSON(def store.FieldDef) fieldDefBody {
	opts := def.Options
	if opts == nil {
		opts = []string{}
	}
	return fieldDefBody{ID: def.ID, Name: def.Name, Kind: def.Kind, Options: opts}
}

func fieldDefsJSON(defs []store.FieldDef) []fieldDefBody {
	out := make([]fieldDefBody, 0, len(defs))
	for _, def := range defs {
		out = append(out, fieldDefJSON(def))
	}
	return out
}

func fieldValuesJSON(values []store.FieldValue) []fieldValueBody {
	out := make([]fieldValueBody, 0, len(values))
	for _, item := range values {
		out = append(out, fieldValueBody{FieldID: item.FieldID, Value: item.Value})
	}
	return out
}

func storeFields(values []fieldValueBody) []store.FieldValue {
	out := make([]store.FieldValue, 0, len(values))
	for _, item := range values {
		out = append(out, store.FieldValue{FieldID: item.FieldID, Value: item.Value})
	}
	return out
}

func epicChildrenJSON(kids []store.EpicChild) []epicChildBody {
	out := make([]epicChildBody, 0, len(kids))
	for _, kid := range kids {
		out = append(out, epicChildBody{
			ID: kid.ID, BoardID: kid.BoardID, BoardName: kid.BoardName,
			Title: kid.Title, Done: kid.Done, Archived: kid.Archived,
		})
	}
	return out
}

func epicSummariesJSON(epics []store.EpicSummary) []epicSummaryBody {
	out := make([]epicSummaryBody, 0, len(epics))
	for _, epic := range epics {
		out = append(out, epicSummaryBody{
			ID: epic.ID, BoardID: epic.BoardID, BoardTitle: epic.BoardTitle,
			Title: epic.Title, ChildDone: epic.ChildDone, ChildTotal: epic.ChildTotal,
		})
	}
	return out
}
