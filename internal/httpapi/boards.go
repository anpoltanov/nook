package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/anpoltanov/nook/internal/live"
	"github.com/anpoltanov/nook/internal/markdown"
	"github.com/anpoltanov/nook/internal/store"
)

func (s *server) listBoards(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, false)
	if !ok {
		return
	}
	boards, err := s.st.ListBoards(r.Context(), p.User.ID)
	if s.writeStoreErr(w, r, err) {
		return
	}
	out := make([]boardJSON, 0, len(boards))
	for _, b := range boards {
		out = append(out, boardJSON{ID: b.ID, Title: b.Title, Version: b.Version, Role: b.Role, Archived: b.Archived})
	}
	writeJSON(w, http.StatusOK, map[string]any{"boards": out})
}

func (s *server) createBoard(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, true)
	if !ok {
		return
	}
	var body struct {
		Title string `json:"title"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	title, ok := cleanText(body.Title, 120)
	if !ok {
		writeFieldError(w, "title")
		return
	}
	board, err := s.st.CreateBoard(r.Context(), actorOf(p), title)
	if s.writeStoreErr(w, r, err) {
		return
	}
	s.hub.Publish(live.Event{Version: board.Version, Type: "board.updated", BoardID: board.ID})
	writeJSON(w, http.StatusCreated, boardJSON{ID: board.ID, Title: board.Title, Version: board.Version, Role: board.Role})
}

func (s *server) getBoard(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, false)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	view, err := s.st.LoadBoard(r.Context(), id, p.User.ID)
	if s.writeStoreErr(w, r, err) {
		return
	}
	writeJSON(w, http.StatusOK, boardViewJSON(view))
}

func (s *server) patchBoard(w http.ResponseWriter, r *http.Request) {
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
	title, ok := cleanText(body.Title, 120)
	if !ok {
		writeFieldError(w, "title")
		return
	}
	board, err := s.st.UpdateBoard(r.Context(), actorOf(p), id, title)
	if s.writeStoreErr(w, r, err) {
		return
	}
	s.hub.Publish(live.Event{Version: board.Version, Type: "board.updated", BoardID: board.ID})
	writeJSON(w, http.StatusOK, boardJSON{ID: board.ID, Title: board.Title, Version: board.Version, Role: board.Role})
}

func (s *server) addMember(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, true)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var body struct {
		Username string `json:"username"`
		Role     string `json:"role"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	role, ok := cleanRole(body.Role)
	if !ok {
		writeFieldError(w, "role")
		return
	}
	member, version, err := s.st.AddMember(r.Context(), actorOf(p), id, strings.TrimSpace(body.Username), role)
	if s.writeStoreErr(w, r, err) {
		return
	}
	s.publishBoard(id, version)
	writeJSON(w, http.StatusCreated, memberJSON(member))
}

func (s *server) updateMember(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, true)
	if !ok {
		return
	}
	boardID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	userID, ok := pathID(w, r, "userID")
	if !ok {
		return
	}
	var body struct {
		Role string `json:"role"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	role, ok := cleanRole(body.Role)
	if !ok {
		writeFieldError(w, "role")
		return
	}
	member, version, err := s.st.UpdateMember(r.Context(), actorOf(p), boardID, userID, role)
	if s.writeStoreErr(w, r, err) {
		return
	}
	s.publishBoard(boardID, version)
	writeJSON(w, http.StatusOK, memberJSON(member))
}

func (s *server) removeMember(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, true)
	if !ok {
		return
	}
	boardID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	userID, ok := pathID(w, r, "userID")
	if !ok {
		return
	}
	version, err := s.st.RemoveMember(r.Context(), actorOf(p), boardID, userID)
	if s.writeStoreErr(w, r, err) {
		return
	}
	s.publishBoard(boardID, version)
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) addColumn(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, true)
	if !ok {
		return
	}
	boardID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var body struct {
		Title string `json:"title"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	title, ok := cleanText(body.Title, 80)
	if !ok {
		writeFieldError(w, "title")
		return
	}
	col, version, err := s.st.AddColumn(r.Context(), actorOf(p), boardID, title)
	if s.writeStoreErr(w, r, err) {
		return
	}
	s.hub.Publish(live.Event{Version: version, Type: "column.added", BoardID: boardID, ListID: col.ID})
	writeJSON(w, http.StatusCreated, columnJSON(col))
}

func (s *server) renameColumn(w http.ResponseWriter, r *http.Request) {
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
	title, ok := cleanText(body.Title, 80)
	if !ok {
		writeFieldError(w, "title")
		return
	}
	col, version, err := s.st.RenameColumn(r.Context(), actorOf(p), id, title)
	if s.writeStoreErr(w, r, err) {
		return
	}
	s.hub.Publish(live.Event{Version: version, Type: "column.updated", BoardID: col.BoardID, ListID: col.ID})
	writeJSON(w, http.StatusOK, columnJSON(col))
}

func (s *server) moveColumn(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, true)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var body struct {
		BeforeID *int64 `json:"before_id"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	boardID, version, err := s.st.MoveColumn(r.Context(), actorOf(p), id, body.BeforeID)
	if s.writeStoreErr(w, r, err) {
		return
	}
	s.hub.Publish(live.Event{Version: version, Type: "column.moved", BoardID: boardID, ListID: id})
	writeJSON(w, http.StatusOK, map[string]any{"version": version})
}

func (s *server) removeColumn(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, true)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var body struct {
		TargetID *int64 `json:"target_list_id"`
	}
	if r.ContentLength != 0 {
		if !readJSON(w, r, &body) {
			return
		}
	}
	boardID, version, err := s.st.RemoveColumn(r.Context(), actorOf(p), id, body.TargetID)
	if s.writeStoreErr(w, r, err) {
		return
	}
	s.hub.Publish(live.Event{Version: version, Type: "column.removed", BoardID: boardID, ListID: id})
	writeJSON(w, http.StatusOK, map[string]any{"version": version})
}

func (s *server) createCard(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, true)
	if !ok {
		return
	}
	boardID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var body struct {
		ListID      int64            `json:"list_id"`
		Title       string           `json:"title"`
		Body        string           `json:"body_md"`
		Done        bool             `json:"done"`
		DueOn       string           `json:"due_on"`
		TagIDs      []int64          `json:"tag_ids"`
		AssigneeIDs []int64          `json:"assignee_ids"`
		IsEpic      bool             `json:"is_epic"`
		ParentID    *int64           `json:"parent_id"`
		Fields      []fieldValueBody `json:"fields"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	title, ok := cleanText(body.Title, 200)
	if !ok {
		writeFieldError(w, "title")
		return
	}
	if len(body.Body) > 100_000 {
		writeFieldError(w, "body_md")
		return
	}
	due, ok := cleanDue(body.DueOn)
	if !ok {
		writeFieldError(w, "due_on")
		return
	}
	parentID := int64(0)
	if body.ParentID != nil {
		parentID = *body.ParentID
	}
	card, version, err := s.st.CreateCard(r.Context(), actorOf(p), store.NewCard{
		BoardID: boardID, ListID: body.ListID, Title: title, BodyMD: body.Body, Done: body.Done, DueOn: due,
		TagIDs: body.TagIDs, AssigneeIDs: body.AssigneeIDs, IsEpic: body.IsEpic, ParentID: parentID, Fields: storeFields(body.Fields),
	})
	if s.writeStoreErr(w, r, err) {
		return
	}
	s.publishCard(card, version, "card.created")
	names := s.mentionNames(r, boardID, p.User.ID)
	writeJSON(w, http.StatusCreated, cardJSON(card, names))
}

func (s *server) updateCard(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, true)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var body struct {
		Title       *string           `json:"title"`
		Body        *string           `json:"body_md"`
		Done        *bool             `json:"done"`
		DueOn       json.RawMessage   `json:"due_on"`
		Version     *int64            `json:"version"`
		TagIDs      *[]int64          `json:"tag_ids"`
		AssigneeIDs *[]int64          `json:"assignee_ids"`
		IsEpic      *bool             `json:"is_epic"`
		ParentID    json.RawMessage   `json:"parent_id"`
		Fields      *[]fieldValueBody `json:"fields"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.Version == nil {
		writeFieldError(w, "version")
		return
	}
	patch := store.CardPatch{Version: *body.Version, Done: body.Done, IsEpic: body.IsEpic}
	if body.TagIDs != nil {
		patch.TagsSet = true
		patch.TagIDs = *body.TagIDs
	}
	if body.AssigneeIDs != nil {
		patch.AssigneesSet = true
		patch.AssigneeIDs = *body.AssigneeIDs
	}
	if body.Fields != nil {
		patch.FieldsSet = true
		patch.Fields = storeFields(*body.Fields)
	}
	if body.ParentID != nil {
		patch.ParentSet = true
		if string(body.ParentID) != "null" {
			var parent int64
			if err := json.Unmarshal(body.ParentID, &parent); err != nil || parent < 1 {
				writeFieldError(w, "parent_id")
				return
			}
			patch.ParentID = parent
		}
	}
	if body.Title != nil {
		title, ok := cleanText(*body.Title, 200)
		if !ok {
			writeFieldError(w, "title")
			return
		}
		patch.Title = &title
	}
	if body.Body != nil {
		if len(*body.Body) > 100_000 {
			writeFieldError(w, "body_md")
			return
		}
		patch.BodyMD = body.Body
	}
	if body.DueOn != nil {
		patch.DueSet = true
		if string(body.DueOn) == "null" {
			patch.DueOn = ""
		} else {
			var raw string
			if err := json.Unmarshal(body.DueOn, &raw); err != nil {
				writeFieldError(w, "due_on")
				return
			}
			due, ok := cleanDue(raw)
			if !ok {
				writeFieldError(w, "due_on")
				return
			}
			patch.DueOn = due
		}
	}
	card, version, err := s.st.UpdateCard(r.Context(), actorOf(p), id, patch)
	if s.writeStoreErr(w, r, err) {
		return
	}
	s.publishCard(card, version, "card.updated")
	writeJSON(w, http.StatusOK, cardJSON(card, s.mentionNames(r, card.BoardID, p.User.ID)))
}

func (s *server) moveCard(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, true)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var body struct {
		ListID   int64  `json:"list_id"`
		BeforeID *int64 `json:"before_id"`
		Version  *int64 `json:"version"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.Version == nil || body.ListID < 1 {
		writeFieldError(w, "version")
		return
	}
	card, version, err := s.st.MoveCard(r.Context(), actorOf(p), id, body.ListID, body.BeforeID, *body.Version)
	if s.writeStoreErr(w, r, err) {
		return
	}
	s.publishCard(card, version, "card.moved")
	writeJSON(w, http.StatusOK, cardJSON(card, s.mentionNames(r, card.BoardID, p.User.ID)))
}

func (s *server) archiveBoard(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, true)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var body struct {
		Archived bool `json:"archived"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	version, err := s.st.ArchiveBoard(r.Context(), actorOf(p), id, body.Archived)
	if s.writeStoreErr(w, r, err) {
		return
	}
	s.publishBoard(id, version)
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) deleteBoard(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, true)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	if s.writeStoreErr(w, r, s.st.DeleteBoard(r.Context(), actorOf(p), id)) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) archiveCard(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, true)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var body struct {
		Archived bool `json:"archived"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	card, version, err := s.st.ArchiveCard(r.Context(), actorOf(p), id, body.Archived)
	if s.writeStoreErr(w, r, err) {
		return
	}
	s.publishCard(card, version, "card.updated")
	writeJSON(w, http.StatusOK, cardJSON(card, s.mentionNames(r, card.BoardID, p.User.ID)))
}

func (s *server) deleteCard(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, true)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	boardID, version, err := s.st.DeleteCard(r.Context(), actorOf(p), id)
	if s.writeStoreErr(w, r, err) {
		return
	}
	s.hub.Publish(live.Event{Version: version, Type: "card.updated", BoardID: boardID, CardID: id})
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) previewMarkdown(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, true)
	if !ok {
		return
	}
	var body struct {
		Source  string `json:"source"`
		BoardID *int64 `json:"board_id"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if len(body.Source) > 100_000 {
		writeFieldError(w, "source")
		return
	}
	var names map[string]string
	if body.BoardID != nil {
		names = s.mentionNames(r, *body.BoardID, p.User.ID)
		if names == nil {
			if _, _, err := s.st.BoardAccess(r.Context(), *body.BoardID, p.User.ID); s.writeStoreErr(w, r, err) {
				return
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]string{"html": markdown.Render(body.Source, names)})
}

func (s *server) mentionNames(r *http.Request, boardID, userID int64) map[string]string {
	members, err := s.st.Members(r.Context(), boardID, userID)
	if err != nil || len(members) == 0 {
		return nil
	}
	out := make(map[string]string, len(members))
	for _, m := range members {
		out[strings.ToLower(m.Username)] = m.Username
	}
	return out
}

func (s *server) publishBoard(boardID, version int64) {
	if version < 1 {
		return
	}
	s.hub.Publish(live.Event{Version: version, Type: "board.updated", BoardID: boardID})
}

func (s *server) publishCard(card store.Card, version int64, typ string) {
	s.hub.Publish(live.Event{Version: version, Type: typ, BoardID: card.BoardID, ListID: card.ListID, CardID: card.ID})
	for _, id := range card.NotifyIDs {
		if id != 0 && id != card.BoardID {
			s.publishBoard(id, version)
		}
	}
}

func actorOf(p principal) store.Actor {
	return store.Actor{UserID: p.User.ID, TokenPrefix: p.TokenPrefix, IsAdmin: p.User.IsAdmin}
}

func pathID(w http.ResponseWriter, r *http.Request, name string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusNotFound, "not_found")
		return 0, false
	}
	return id, true
}

func cleanText(raw string, max int) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" || utf8.RuneCountInString(s) > max {
		return "", false
	}
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return "", false
		}
	}
	return s, true
}

func cleanDue(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", true
	}
	if _, err := time.Parse("2006-01-02", raw); err != nil {
		return "", false
	}
	return raw, true
}

func cleanRole(raw string) (string, bool) {
	switch raw {
	case "owner", "editor", "commenter", "viewer":
		return raw, true
	default:
		return "", false
	}
}

type boardJSON struct {
	ID       int64  `json:"id"`
	Title    string `json:"title"`
	Version  int64  `json:"version"`
	Role     string `json:"role,omitempty"`
	Archived bool   `json:"archived"`
}

type memberJSONBody struct {
	UserID      int64  `json:"user_id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Role        string `json:"role"`
}

func memberJSON(m store.Member) memberJSONBody {
	return memberJSONBody{UserID: m.UserID, Username: m.Username, DisplayName: m.DisplayName, Role: m.Role}
}

type columnBody struct {
	ID       int64      `json:"id"`
	Title    string     `json:"title"`
	Position string     `json:"position"`
	Cards    []cardBody `json:"cards"`
}

func columnJSON(c store.Column) columnBody {
	return columnBody{ID: c.ID, Title: c.Title, Position: c.Position, Cards: []cardBody{}}
}

type cardBody struct {
	ID         int64            `json:"id"`
	ListID     int64            `json:"list_id"`
	ParentID   *int64           `json:"parent_id"`
	IsEpic     bool             `json:"is_epic"`
	Title      string           `json:"title"`
	BodyMD     string           `json:"body_md"`
	BodyHTML   string           `json:"body_html"`
	Done       bool             `json:"done"`
	DueOn      string           `json:"due_on"`
	Position   string           `json:"position"`
	Version    int64            `json:"version"`
	CreatedBy  int64            `json:"created_by"`
	Tags       []tagBody        `json:"tags"`
	Assignees  []memberJSONBody `json:"assignees"`
	Checklists []checklistBody  `json:"checklists"`
	Fields     []fieldValueBody `json:"fields"`
	Children   []epicChildBody  `json:"children"`
	ChildDone  int              `json:"child_done"`
	ChildTotal int              `json:"child_total"`
}

type tagBody struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

func assigneeJSONList(members []store.Member) []memberJSONBody {
	out := make([]memberJSONBody, 0, len(members))
	for _, m := range members {
		out = append(out, memberJSON(m))
	}
	return out
}

func tagJSONList(tags []store.Tag) []tagBody {
	out := make([]tagBody, 0, len(tags))
	for _, tag := range tags {
		out = append(out, tagBody{ID: tag.ID, Name: tag.Name, Color: tag.Color})
	}
	return out
}

func cardJSON(c store.Card, names map[string]string) cardBody {
	return cardBody{
		ID: c.ID, ListID: c.ListID, ParentID: parentPtr(c.ParentID), IsEpic: c.IsEpic,
		Title: c.Title, BodyMD: c.BodyMD,
		BodyHTML: markdown.Render(c.BodyMD, names), Done: c.Done, DueOn: c.DueOn,
		Position: c.Position, Version: c.Version, CreatedBy: c.CreatedBy,
		Tags: tagJSONList(c.Tags), Assignees: assigneeJSONList(c.Assignees), Checklists: checklistsJSON(c.Checklists),
		Fields: fieldValuesJSON(c.Fields), Children: epicChildrenJSON(c.Children),
		ChildDone: c.ChildDone, ChildTotal: c.ChildTotal,
	}
}

func parentPtr(id int64) *int64 {
	if id == 0 {
		return nil
	}
	return &id
}

type boardViewBody struct {
	ID            int64             `json:"id"`
	Title         string            `json:"title"`
	Version       int64             `json:"version"`
	Role          string            `json:"role"`
	Archived      bool              `json:"archived"`
	Members       []memberJSONBody  `json:"members"`
	Lists         []columnBody      `json:"lists"`
	ArchivedCards []cardBody        `json:"archived_cards"`
	Tags          []tagBody         `json:"tags"`
	Fields        []fieldDefBody    `json:"fields"`
	Epics         []epicSummaryBody `json:"epics"`
}

func boardViewJSON(view store.BoardView) boardViewBody {
	names := map[string]string{}
	members := make([]memberJSONBody, 0, len(view.Members))
	for _, m := range view.Members {
		members = append(members, memberJSON(m))
		names[strings.ToLower(m.Username)] = m.Username
	}
	lists := make([]columnBody, 0, len(view.Columns))
	for _, col := range view.Columns {
		cards := make([]cardBody, 0, len(col.Cards))
		for _, card := range col.Cards {
			cards = append(cards, cardJSON(card, names))
		}
		lists = append(lists, columnBody{ID: col.ID, Title: col.Title, Position: col.Position, Cards: cards})
	}
	archived := make([]cardBody, 0, len(view.ArchivedCards))
	for _, card := range view.ArchivedCards {
		archived = append(archived, cardJSON(card, names))
	}
	return boardViewBody{
		ID: view.ID, Title: view.Title, Version: view.Version, Role: view.Role, Archived: view.Archived,
		Members: members, Lists: lists, ArchivedCards: archived, Tags: tagJSONList(view.Tags),
		Fields: fieldDefsJSON(view.Fields), Epics: epicSummariesJSON(view.Epics),
	}
}
