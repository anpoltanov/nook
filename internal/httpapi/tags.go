package httpapi

import (
	"net/http"
	"strings"

	"github.com/anpoltanov/nook/internal/live"
	"github.com/anpoltanov/nook/internal/store"
)

func (s *server) createTag(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, true)
	if !ok {
		return
	}
	boardID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var body struct {
		Name  string `json:"name"`
		Color string `json:"color"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	name, ok := cleanText(body.Name, 40)
	if !ok {
		writeFieldError(w, "name")
		return
	}
	color := strings.ToLower(strings.TrimSpace(body.Color))
	if !store.AllowedTagColor(color) {
		writeFieldError(w, "color")
		return
	}
	tag, version, err := s.st.CreateTag(r.Context(), actorOf(p), boardID, name, color)
	if s.writeStoreErr(w, r, err) {
		return
	}
	s.publishBoard(boardID, version)
	writeJSON(w, http.StatusCreated, tagBody{ID: tag.ID, Name: tag.Name, Color: tag.Color})
}

func (s *server) updateTag(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, true)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var body struct {
		Name  *string `json:"name"`
		Color *string `json:"color"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.Name == nil && body.Color == nil {
		writeError(w, http.StatusBadRequest, "validation")
		return
	}
	if body.Name != nil {
		name, ok := cleanText(*body.Name, 40)
		if !ok {
			writeFieldError(w, "name")
			return
		}
		body.Name = &name
	}
	if body.Color != nil {
		color := strings.ToLower(strings.TrimSpace(*body.Color))
		if !store.AllowedTagColor(color) {
			writeFieldError(w, "color")
			return
		}
		body.Color = &color
	}
	tag, version, err := s.st.UpdateTag(r.Context(), actorOf(p), id, body.Name, body.Color)
	if s.writeStoreErr(w, r, err) {
		return
	}
	s.publishBoard(tag.BoardID, version)
	writeJSON(w, http.StatusOK, tagBody{ID: tag.ID, Name: tag.Name, Color: tag.Color})
}

func (s *server) deleteTag(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, true)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	boardID, version, err := s.st.DeleteTag(r.Context(), actorOf(p), id)
	if s.writeStoreErr(w, r, err) {
		return
	}
	s.hub.Publish(live.Event{Version: version, Type: "board.updated", BoardID: boardID})
	w.WriteHeader(http.StatusNoContent)
}
