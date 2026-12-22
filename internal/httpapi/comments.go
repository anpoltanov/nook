package httpapi

import (
	"net/http"
	"time"

	"github.com/anpoltanov/nook/internal/markdown"
	"github.com/anpoltanov/nook/internal/store"
)

func (s *server) listComments(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, false)
	if !ok {
		return
	}
	cardID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	comments, err := s.st.ListComments(r.Context(), p.User.ID, cardID)
	if s.writeStoreErr(w, r, err) {
		return
	}
	var names map[string]string
	if len(comments) > 0 {
		names = s.mentionNames(r, comments[0].BoardID, p.User.ID)
	}
	out := make([]commentBody, 0, len(comments))
	for _, comment := range comments {
		out = append(out, commentJSON(comment, names))
	}
	writeJSON(w, http.StatusOK, map[string]any{"comments": out})
}

func (s *server) createComment(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, true)
	if !ok {
		return
	}
	cardID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var body struct {
		Body string `json:"body"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if len(body.Body) > 100_000 {
		writeFieldError(w, "body")
		return
	}
	comment, version, err := s.st.CreateComment(r.Context(), actorOf(p), cardID, body.Body)
	if s.writeStoreErr(w, r, err) {
		return
	}
	s.publishBoard(comment.BoardID, version)
	writeJSON(w, http.StatusCreated, commentJSON(comment, s.mentionNames(r, comment.BoardID, p.User.ID)))
}

func (s *server) updateComment(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, true)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var body struct {
		Body string `json:"body"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if len(body.Body) > 100_000 {
		writeFieldError(w, "body")
		return
	}
	comment, version, err := s.st.UpdateComment(r.Context(), actorOf(p), id, body.Body)
	if s.writeStoreErr(w, r, err) {
		return
	}
	s.publishBoard(comment.BoardID, version)
	writeJSON(w, http.StatusOK, commentJSON(comment, s.mentionNames(r, comment.BoardID, p.User.ID)))
}

func (s *server) deleteComment(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, true)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	boardID, version, err := s.st.DeleteComment(r.Context(), actorOf(p), id)
	if s.writeStoreErr(w, r, err) {
		return
	}
	s.publishBoard(boardID, version)
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) searchBoard(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, false)
	if !ok {
		return
	}
	boardID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	ids, err := s.st.SearchBoard(r.Context(), p.User.ID, boardID, r.URL.Query().Get("q"))
	if s.writeStoreErr(w, r, err) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"card_ids": ids})
}

type commentBody struct {
	ID          int64  `json:"id"`
	CardID      int64  `json:"card_id"`
	UserID      int64  `json:"user_id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Body        string `json:"body"`
	BodyHTML    string `json:"body_html"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
}

func commentJSON(comment store.Comment, names map[string]string) commentBody {
	return commentBody{
		ID: comment.ID, CardID: comment.CardID, UserID: comment.UserID,
		Username: comment.Username, DisplayName: comment.DisplayName,
		Body: comment.Body, BodyHTML: markdown.Render(comment.Body, names),
		CreatedAt: comment.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt: comment.UpdatedAt.UTC().Format(time.RFC3339),
	}
}
