package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/anpoltanov/nook/internal/store"

	"roci.dev/fracdex"
)

func (db *DB) CreateBoard(ctx context.Context, actor store.Actor, title string) (store.Board, error) {
	var out store.Board
	err := db.tx(ctx, func(tx *sql.Tx) error {
		now := formatTime(time.Now())
		var id int64
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO boards (title, version, created_at) VALUES (?, 0, ?) RETURNING id`,
			title, now).Scan(&id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO board_members (board_id, user_id, role) VALUES (?, ?, 'owner')`,
			id, actor.UserID); err != nil {
			return err
		}
		if err := writeAudit(ctx, tx, actor, "create_board", nil); err != nil {
			return err
		}
		out = store.Board{ID: id, Title: title, Version: 0, Role: "owner"}
		return nil
	})
	return out, err
}

func (db *DB) ListBoards(ctx context.Context, userID int64) ([]store.Board, error) {
	rows, err := db.sql.QueryContext(ctx, `
		SELECT b.id, b.title, b.version, b.archived, m.role
		FROM boards b
		JOIN board_members m ON m.board_id = b.id AND m.user_id = ?
		ORDER BY b.id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []store.Board{}
	for rows.Next() {
		var b store.Board
		var archived int
		if err := rows.Scan(&b.ID, &b.Title, &b.Version, &archived, &b.Role); err != nil {
			return nil, err
		}
		b.Archived = archived == 1
		out = append(out, b)
	}
	return out, rows.Err()
}

func (db *DB) BoardAccess(ctx context.Context, boardID, userID int64) (string, int64, error) {
	var role string
	var version int64
	err := db.sql.QueryRowContext(ctx, `
		SELECT m.role, b.version
		FROM boards b
		JOIN board_members m ON m.board_id = b.id AND m.user_id = ?
		WHERE b.id = ?`, userID, boardID).Scan(&role, &version)
	if errors.Is(err, sql.ErrNoRows) {
		return "", 0, store.ErrNotFound
	}
	return role, version, err
}

func (db *DB) Members(ctx context.Context, boardID, userID int64) ([]store.Member, error) {
	if _, _, err := db.BoardAccess(ctx, boardID, userID); err != nil {
		return nil, err
	}
	return loadMembers(ctx, db.sql, boardID)
}

func (db *DB) LoadBoard(ctx context.Context, boardID, userID int64) (store.BoardView, error) {
	var view store.BoardView
	var archived int
	err := db.sql.QueryRowContext(ctx, `
		SELECT b.id, b.title, b.version, b.archived, m.role
		FROM boards b
		JOIN board_members m ON m.board_id = b.id AND m.user_id = ?
		WHERE b.id = ?`, userID, boardID).Scan(&view.ID, &view.Title, &view.Version, &archived, &view.Role)
	view.Archived = archived == 1
	if errors.Is(err, sql.ErrNoRows) {
		return store.BoardView{}, store.ErrNotFound
	}
	if err != nil {
		return store.BoardView{}, err
	}
	view.Members, err = loadMembers(ctx, db.sql, boardID)
	if err != nil {
		return store.BoardView{}, err
	}
	view.Columns, err = loadColumns(ctx, db.sql, boardID)
	if err != nil {
		return store.BoardView{}, err
	}
	view.ArchivedCards, err = loadArchivedCards(ctx, db.sql, boardID)
	if err != nil {
		return store.BoardView{}, err
	}
	view.Tags, err = loadBoardTags(ctx, db.sql, boardID)
	if err != nil {
		return store.BoardView{}, err
	}
	view.Fields, err = loadBoardFields(ctx, db.sql, boardID)
	if err != nil {
		return store.BoardView{}, err
	}
	view.Epics, err = loadVisibleEpics(ctx, db.sql, userID)
	if err != nil {
		return store.BoardView{}, err
	}
	byCard, err := loadCardTagMap(ctx, db.sql, boardID)
	if err != nil {
		return store.BoardView{}, err
	}
	for i := range view.Columns {
		for j := range view.Columns[i].Cards {
			view.Columns[i].Cards[j].Tags = tagsOrEmpty(byCard[view.Columns[i].Cards[j].ID])
		}
	}
	for i := range view.ArchivedCards {
		view.ArchivedCards[i].Tags = tagsOrEmpty(byCard[view.ArchivedCards[i].ID])
	}
	if err := attachChecklists(ctx, db.sql, boardID, view.Columns, view.ArchivedCards); err != nil {
		return store.BoardView{}, err
	}
	if err := attachFields(ctx, db.sql, boardID, view.Columns, view.ArchivedCards); err != nil {
		return store.BoardView{}, err
	}
	if err := attachChildren(ctx, db.sql, view.Columns, view.ArchivedCards); err != nil {
		return store.BoardView{}, err
	}
	if err := attachAssignees(ctx, db.sql, boardID, view.Columns, view.ArchivedCards); err != nil {
		return store.BoardView{}, err
	}
	return view, nil
}

func (db *DB) UpdateBoard(ctx context.Context, actor store.Actor, boardID int64, title string) (store.Board, error) {
	var out store.Board
	err := db.tx(ctx, func(tx *sql.Tx) error {
		role, err := memberRole(ctx, tx, boardID, actor.UserID)
		if err != nil {
			return err
		}
		if role != "owner" {
			return store.ErrForbidden
		}
		version, err := bumpBoard(ctx, tx, boardID)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE boards SET title = ? WHERE id = ?`, title, boardID); err != nil {
			return err
		}
		if err := writeAudit(ctx, tx, actor, "update_board", nil); err != nil {
			return err
		}
		out = store.Board{ID: boardID, Title: title, Version: version, Role: role}
		return nil
	})
	return out, err
}

func (db *DB) AddMember(ctx context.Context, actor store.Actor, boardID int64, username, role string) (store.Member, int64, error) {
	var out store.Member
	var version int64
	err := db.tx(ctx, func(tx *sql.Tx) error {
		if _, err := ownerRole(ctx, tx, boardID, actor.UserID); err != nil {
			return err
		}
		user, err := scanUserErr(tx.QueryRowContext(ctx, userSelect+` WHERE username = ?`, username), false)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO board_members (board_id, user_id, role) VALUES (?, ?, ?)`,
			boardID, user.ID, role); err != nil {
			if isUnique(err) {
				return store.ErrConflict
			}
			return err
		}
		version, err = bumpBoard(ctx, tx, boardID)
		if err != nil {
			return err
		}
		if err := writeAudit(ctx, tx, actor, "add_member", nil); err != nil {
			return err
		}
		out = store.Member{UserID: user.ID, Username: user.Username, DisplayName: user.DisplayName, Role: role}
		return nil
	})
	return out, version, err
}

func (db *DB) UpdateMember(ctx context.Context, actor store.Actor, boardID, userID int64, role string) (store.Member, int64, error) {
	var out store.Member
	var version int64
	err := db.tx(ctx, func(tx *sql.Tx) error {
		if _, err := ownerRole(ctx, tx, boardID, actor.UserID); err != nil {
			return err
		}
		var current string
		err := tx.QueryRowContext(ctx, `
			SELECT role FROM board_members WHERE board_id = ? AND user_id = ?`, boardID, userID).Scan(&current)
		if errors.Is(err, sql.ErrNoRows) {
			return store.ErrNotFound
		}
		if err != nil {
			return err
		}
		if current == "owner" && role != "owner" {
			if err := ensureOtherOwner(ctx, tx, boardID, userID); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE board_members SET role = ? WHERE board_id = ? AND user_id = ?`, role, boardID, userID); err != nil {
			return err
		}
		version, err = bumpBoard(ctx, tx, boardID)
		if err != nil {
			return err
		}
		if err := writeAudit(ctx, tx, actor, "update_member", nil); err != nil {
			return err
		}
		user, err := scanUserErr(tx.QueryRowContext(ctx, userSelect+` WHERE id = ?`, userID), false)
		if err != nil {
			return err
		}
		out = store.Member{UserID: user.ID, Username: user.Username, DisplayName: user.DisplayName, Role: role}
		return nil
	})
	return out, version, err
}

func (db *DB) RemoveMember(ctx context.Context, actor store.Actor, boardID, userID int64) (int64, error) {
	var version int64
	err := db.tx(ctx, func(tx *sql.Tx) error {
		if _, err := ownerRole(ctx, tx, boardID, actor.UserID); err != nil {
			return err
		}
		var role string
		err := tx.QueryRowContext(ctx, `
			SELECT role FROM board_members WHERE board_id = ? AND user_id = ?`, boardID, userID).Scan(&role)
		if errors.Is(err, sql.ErrNoRows) {
			return store.ErrNotFound
		}
		if err != nil {
			return err
		}
		if role == "owner" {
			if err := ensureOtherOwner(ctx, tx, boardID, userID); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `
			DELETE FROM board_members WHERE board_id = ? AND user_id = ?`, boardID, userID); err != nil {
			return err
		}
		version, err = bumpBoard(ctx, tx, boardID)
		if err != nil {
			return err
		}
		return writeAudit(ctx, tx, actor, "remove_member", nil)
	})
	return version, err
}

func (db *DB) AddColumn(ctx context.Context, actor store.Actor, boardID int64, title string) (store.Column, int64, error) {
	var col store.Column
	var version int64
	err := db.tx(ctx, func(tx *sql.Tx) error {
		if err := requireEditor(ctx, tx, boardID, actor.UserID); err != nil {
			return err
		}
		prev, err := lastPosition(ctx, tx, `SELECT position FROM lists WHERE board_id = ? ORDER BY position DESC LIMIT 1`, boardID)
		if err != nil {
			return err
		}
		pos, err := between(prev, "")
		if err != nil {
			return err
		}
		col = store.Column{BoardID: boardID, Title: title, Position: pos, Cards: []store.Card{}}
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO lists (board_id, title, position) VALUES (?, ?, ?) RETURNING id`,
			boardID, title, pos).Scan(&col.ID); err != nil {
			return err
		}
		version, err = bumpBoard(ctx, tx, boardID)
		if err != nil {
			return err
		}
		return writeAudit(ctx, tx, actor, "add_column", nil)
	})
	return col, version, err
}

func (db *DB) RenameColumn(ctx context.Context, actor store.Actor, columnID int64, title string) (store.Column, int64, error) {
	var col store.Column
	var version int64
	err := db.tx(ctx, func(tx *sql.Tx) error {
		boardID, err := columnBoard(ctx, tx, columnID, actor.UserID)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE lists SET title = ? WHERE id = ?`, title, columnID); err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, `SELECT id, board_id, title, position FROM lists WHERE id = ?`, columnID).
			Scan(&col.ID, &col.BoardID, &col.Title, &col.Position); err != nil {
			return err
		}
		col.Cards = []store.Card{}
		version, err = bumpBoard(ctx, tx, boardID)
		if err != nil {
			return err
		}
		return writeAudit(ctx, tx, actor, "rename_column", nil)
	})
	return col, version, err
}

func (db *DB) MoveColumn(ctx context.Context, actor store.Actor, columnID int64, beforeID *int64) (int64, int64, error) {
	var boardID, version int64
	err := db.tx(ctx, func(tx *sql.Tx) error {
		var err error
		boardID, err = columnBoard(ctx, tx, columnID, actor.UserID)
		if err != nil {
			return err
		}
		pos, err := columnPosition(ctx, tx, boardID, columnID, beforeID)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE lists SET position = ? WHERE id = ?`, pos, columnID); err != nil {
			return err
		}
		version, err = bumpBoard(ctx, tx, boardID)
		if err != nil {
			return err
		}
		return writeAudit(ctx, tx, actor, "move_column", nil)
	})
	return boardID, version, err
}

func (db *DB) RemoveColumn(ctx context.Context, actor store.Actor, columnID int64, targetID *int64) (int64, int64, error) {
	var boardID, version int64
	err := db.tx(ctx, func(tx *sql.Tx) error {
		var err error
		boardID, err = columnBoard(ctx, tx, columnID, actor.UserID)
		if err != nil {
			return err
		}
		var columns int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM lists WHERE board_id = ?`, boardID).Scan(&columns); err != nil {
			return err
		}
		if columns <= 1 {
			return store.ErrLastColumn
		}
		var cards int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM cards WHERE list_id = ?`, columnID).Scan(&cards); err != nil {
			return err
		}
		if cards > 0 {
			if targetID == nil || *targetID == columnID {
				return &store.TargetRequiredError{Cards: cards}
			}
			var targetBoard int64
			err := tx.QueryRowContext(ctx, `SELECT board_id FROM lists WHERE id = ?`, *targetID).Scan(&targetBoard)
			if errors.Is(err, sql.ErrNoRows) || (err == nil && targetBoard != boardID) {
				return store.ErrNotFound
			}
			if err != nil {
				return err
			}
			if err := moveCardsToEnd(ctx, tx, columnID, *targetID); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM lists WHERE id = ?`, columnID); err != nil {
			return err
		}
		version, err = bumpBoard(ctx, tx, boardID)
		if err != nil {
			return err
		}
		return writeAudit(ctx, tx, actor, "remove_column", nil)
	})
	return boardID, version, err
}

func (db *DB) CreateCard(ctx context.Context, actor store.Actor, in store.NewCard) (store.Card, int64, error) {
	var card store.Card
	var version int64
	err := db.tx(ctx, func(tx *sql.Tx) error {
		if err := requireEditor(ctx, tx, in.BoardID, actor.UserID); err != nil {
			return err
		}
		var listBoard int64
		err := tx.QueryRowContext(ctx, `SELECT board_id FROM lists WHERE id = ?`, in.ListID).Scan(&listBoard)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && listBoard != in.BoardID) {
			return store.ErrNotFound
		}
		if err != nil {
			return err
		}
		prev, err := lastPosition(ctx, tx, `SELECT position FROM cards WHERE list_id = ? ORDER BY position DESC LIMIT 1`, in.ListID)
		if err != nil {
			return err
		}
		pos, err := between(prev, "")
		if err != nil {
			return err
		}
		now := formatTime(time.Now())
		due := nullable(in.DueOn)
		card = store.Card{
			BoardID: in.BoardID, ListID: in.ListID, Title: in.Title, BodyMD: in.BodyMD,
			Done: in.Done, DueOn: in.DueOn, Position: pos, Version: 1, CreatedBy: actor.UserID,
			IsEpic: in.IsEpic, ParentID: in.ParentID,
		}
		if in.IsEpic && in.ParentID != 0 {
			return store.ErrValidation
		}
		var created, updated string
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO cards (
				board_id, list_id, parent_id, is_epic, title, body_md, done, due_on, position, version, created_by, created_at, updated_at
			) VALUES (?, ?, NULL, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?)
			RETURNING id, created_at, updated_at`,
			in.BoardID, in.ListID, boolInt(in.IsEpic), in.Title, in.BodyMD, boolInt(in.Done), due, pos, actor.UserID, now, now,
		).Scan(&card.ID, &created, &updated); err != nil {
			return err
		}
		if card.CreatedAt, err = parseTime(created); err != nil {
			return err
		}
		if card.UpdatedAt, err = parseTime(updated); err != nil {
			return err
		}
		if in.ParentID != 0 {
			notify, err := setParent(ctx, tx, actor, card, in.ParentID)
			if err != nil {
				return err
			}
			card.NotifyIDs = notify
			if err := bumpOtherBoards(ctx, tx, in.BoardID, notify); err != nil {
				return err
			}
		}
		if len(in.TagIDs) > 0 {
			if err := replaceCardTags(ctx, tx, in.BoardID, card.ID, in.TagIDs); err != nil {
				return err
			}
		}
		if len(in.AssigneeIDs) > 0 {
			if err := replaceCardAssignees(ctx, tx, in.BoardID, card.ID, in.AssigneeIDs); err != nil {
				return err
			}
		}
		if len(in.Fields) > 0 {
			if err := replaceFieldValues(ctx, tx, in.BoardID, card.ID, in.Fields); err != nil {
				return err
			}
		}
		if err := hydrateCard(ctx, tx, &card); err != nil {
			return err
		}
		if err := indexCard(ctx, tx, card.ID); err != nil {
			return err
		}
		version, err = bumpBoard(ctx, tx, in.BoardID)
		if err != nil {
			return err
		}
		id := card.ID
		return writeAudit(ctx, tx, actor, "create_card", &id)
	})
	return card, version, err
}

func (db *DB) UpdateCard(ctx context.Context, actor store.Actor, cardID int64, patch store.CardPatch) (store.Card, int64, error) {
	var card store.Card
	var version int64
	err := db.tx(ctx, func(tx *sql.Tx) error {
		current, boardID, err := lockCard(ctx, tx, cardID, actor.UserID)
		if err != nil {
			return err
		}
		if current.Version != patch.Version {
			return store.ErrConflict
		}
		if patch.Title != nil {
			current.Title = *patch.Title
		}
		if patch.BodyMD != nil {
			current.BodyMD = *patch.BodyMD
		}
		if patch.Done != nil {
			current.Done = *patch.Done
		}
		if patch.DueSet {
			current.DueOn = patch.DueOn
		}
		if patch.TagsSet {
			if err := replaceCardTags(ctx, tx, boardID, cardID, patch.TagIDs); err != nil {
				return err
			}
		}
		if patch.AssigneesSet {
			if err := replaceCardAssignees(ctx, tx, boardID, cardID, patch.AssigneeIDs); err != nil {
				return err
			}
		}
		var notify []int64
		if patch.ParentSet && patch.ParentID == 0 {
			notify, err = setParent(ctx, tx, actor, current, 0)
			if err != nil {
				return err
			}
			current.ParentID = 0
		}
		if patch.IsEpic != nil {
			if err := setEpic(ctx, tx, current, *patch.IsEpic); err != nil {
				return err
			}
			current.IsEpic = *patch.IsEpic
		}
		if patch.ParentSet && patch.ParentID != 0 {
			notify, err = setParent(ctx, tx, actor, current, patch.ParentID)
			if err != nil {
				return err
			}
			current.ParentID = patch.ParentID
		}
		if patch.FieldsSet {
			if err := replaceFieldValues(ctx, tx, boardID, cardID, patch.Fields); err != nil {
				return err
			}
		}
		now := formatTime(time.Now())
		res, err := tx.ExecContext(ctx, `
			UPDATE cards
			SET title = ?, body_md = ?, done = ?, due_on = ?, version = version + 1, updated_at = ?
			WHERE id = ? AND version = ?`,
			current.Title, current.BodyMD, boolInt(current.Done), nullable(current.DueOn), now, cardID, patch.Version)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			return store.ErrConflict
		}
		current.Version++
		current.UpdatedAt, err = parseTime(now)
		if err != nil {
			return err
		}
		card, err = loadCardRow(ctx, tx, cardID)
		if err != nil {
			return err
		}
		if err := hydrateCard(ctx, tx, &card); err != nil {
			return err
		}
		card.NotifyIDs = notify
		if current.ParentID != 0 {
			card.NotifyIDs = appendBoard(card.NotifyIDs, parentBoardID(ctx, tx, current.ParentID))
		}
		if err := indexCard(ctx, tx, cardID); err != nil {
			return err
		}
		version, err = bumpBoard(ctx, tx, boardID)
		if err != nil {
			return err
		}
		if err := bumpOtherBoards(ctx, tx, boardID, card.NotifyIDs); err != nil {
			return err
		}
		return writeAudit(ctx, tx, actor, "update_card", &cardID)
	})
	return card, version, err
}

func (db *DB) MoveCard(ctx context.Context, actor store.Actor, cardID, listID int64, beforeID *int64, version int64) (store.Card, int64, error) {
	var card store.Card
	var boardVersion int64
	err := db.tx(ctx, func(tx *sql.Tx) error {
		current, boardID, err := lockCard(ctx, tx, cardID, actor.UserID)
		if err != nil {
			return err
		}
		if current.Version != version {
			return store.ErrConflict
		}
		var listBoard int64
		err = tx.QueryRowContext(ctx, `SELECT board_id FROM lists WHERE id = ?`, listID).Scan(&listBoard)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && listBoard != boardID) {
			return store.ErrNotFound
		}
		if err != nil {
			return err
		}
		pos, err := cardPosition(ctx, tx, listID, cardID, beforeID)
		if err != nil {
			return err
		}
		now := formatTime(time.Now())
		res, err := tx.ExecContext(ctx, `
			UPDATE cards
			SET list_id = ?, position = ?, version = version + 1, updated_at = ?
			WHERE id = ? AND version = ?`,
			listID, pos, now, cardID, version)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			return store.ErrConflict
		}
		current.ListID = listID
		current.Position = pos
		current.Version++
		current.UpdatedAt, err = parseTime(now)
		if err != nil {
			return err
		}
		card = current
		if err := hydrateCard(ctx, tx, &card); err != nil {
			return err
		}
		boardVersion, err = bumpBoard(ctx, tx, boardID)
		if err != nil {
			return err
		}
		return writeAudit(ctx, tx, actor, "move_card", &cardID)
	})
	return card, boardVersion, err
}

type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func loadMembers(ctx context.Context, q queryer, boardID int64) ([]store.Member, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT u.id, u.username, u.display_name, m.role
		FROM board_members m
		JOIN users u ON u.id = m.user_id
		WHERE m.board_id = ?
		ORDER BY u.username`, boardID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []store.Member{}
	for rows.Next() {
		var m store.Member
		if err := rows.Scan(&m.UserID, &m.Username, &m.DisplayName, &m.Role); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func loadColumns(ctx context.Context, q queryer, boardID int64) ([]store.Column, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT id, board_id, title, position FROM lists WHERE board_id = ? ORDER BY position, id`, boardID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var cols []store.Column
	byID := map[int64]int{}
	for rows.Next() {
		var c store.Column
		if err := rows.Scan(&c.ID, &c.BoardID, &c.Title, &c.Position); err != nil {
			return nil, err
		}
		c.Cards = []store.Card{}
		byID[c.ID] = len(cols)
		cols = append(cols, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if cols == nil {
		cols = []store.Column{}
	}
	cards, err := q.QueryContext(ctx, `
		SELECT `+cardColumns+`
		FROM cards WHERE board_id = ? AND archived = 0 ORDER BY position, id`, boardID)
	if err != nil {
		return nil, err
	}
	defer cards.Close()
	for cards.Next() {
		card, err := scanCard(cards)
		if err != nil {
			return nil, err
		}
		idx, ok := byID[card.ListID]
		if !ok {
			continue
		}
		cols[idx].Cards = append(cols[idx].Cards, card)
	}
	return cols, cards.Err()
}

const cardColumns = `id, board_id, list_id, parent_id, is_epic, title, body_md, done, due_on, position, version, created_by, created_at, updated_at`

func scanCard(row scanner) (store.Card, error) {
	var c store.Card
	var done, epic int
	var due sql.NullString
	var parent sql.NullInt64
	var created, updated string
	if err := row.Scan(
		&c.ID, &c.BoardID, &c.ListID, &parent, &epic, &c.Title, &c.BodyMD, &done, &due, &c.Position, &c.Version, &c.CreatedBy, &created, &updated,
	); err != nil {
		return store.Card{}, err
	}
	if parent.Valid {
		c.ParentID = parent.Int64
	}
	c.IsEpic = epic == 1
	c.Done = done == 1
	if due.Valid {
		c.DueOn = due.String
	}
	var err error
	if c.CreatedAt, err = parseTime(created); err != nil {
		return store.Card{}, err
	}
	if c.UpdatedAt, err = parseTime(updated); err != nil {
		return store.Card{}, err
	}
	return c, nil
}

func memberRole(ctx context.Context, tx *sql.Tx, boardID, userID int64) (string, error) {
	var role string
	err := tx.QueryRowContext(ctx, `
		SELECT role FROM board_members WHERE board_id = ? AND user_id = ?`, boardID, userID).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return "", store.ErrNotFound
	}
	return role, err
}

func ownerRole(ctx context.Context, tx *sql.Tx, boardID, userID int64) (string, error) {
	role, err := memberRole(ctx, tx, boardID, userID)
	if err != nil {
		return "", err
	}
	if role != "owner" {
		return "", store.ErrForbidden
	}
	return role, nil
}

func requireEditor(ctx context.Context, tx *sql.Tx, boardID, userID int64) error {
	role, err := memberRole(ctx, tx, boardID, userID)
	if err != nil {
		return err
	}
	if role != "owner" && role != "editor" {
		return store.ErrForbidden
	}
	return nil
}

func columnBoard(ctx context.Context, tx *sql.Tx, columnID, userID int64) (int64, error) {
	var boardID int64
	var role string
	err := tx.QueryRowContext(ctx, `
		SELECT l.board_id, m.role
		FROM lists l
		JOIN board_members m ON m.board_id = l.board_id AND m.user_id = ?
		WHERE l.id = ?`, userID, columnID).Scan(&boardID, &role)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, store.ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	if role != "owner" && role != "editor" {
		return 0, store.ErrForbidden
	}
	return boardID, nil
}

func lockCard(ctx context.Context, tx *sql.Tx, cardID, userID int64) (store.Card, int64, error) {
	row := tx.QueryRowContext(ctx, `
		SELECT c.id, c.board_id, c.list_id, c.parent_id, c.is_epic, c.title, c.body_md, c.done, c.due_on, c.position, c.version,
			c.created_by, c.created_at, c.updated_at, m.role
		FROM cards c
		JOIN board_members m ON m.board_id = c.board_id AND m.user_id = ?
		WHERE c.id = ?`, userID, cardID)
	var c store.Card
	var done, epic int
	var due sql.NullString
	var parent sql.NullInt64
	var created, updated, role string
	err := row.Scan(
		&c.ID, &c.BoardID, &c.ListID, &parent, &epic, &c.Title, &c.BodyMD, &done, &due, &c.Position, &c.Version,
		&c.CreatedBy, &created, &updated, &role,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return store.Card{}, 0, store.ErrNotFound
	}
	if err != nil {
		return store.Card{}, 0, err
	}
	if role != "owner" && role != "editor" {
		return store.Card{}, 0, store.ErrForbidden
	}
	if parent.Valid {
		c.ParentID = parent.Int64
	}
	c.IsEpic = epic == 1
	c.Done = done == 1
	if due.Valid {
		c.DueOn = due.String
	}
	if c.CreatedAt, err = parseTime(created); err != nil {
		return store.Card{}, 0, err
	}
	if c.UpdatedAt, err = parseTime(updated); err != nil {
		return store.Card{}, 0, err
	}
	return c, c.BoardID, nil
}

func ensureOtherOwner(ctx context.Context, tx *sql.Tx, boardID, userID int64) error {
	var n int
	if err := tx.QueryRowContext(ctx, `
		SELECT count(*) FROM board_members
		WHERE board_id = ? AND role = 'owner' AND user_id <> ?`, boardID, userID).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return store.ErrLastOwner
	}
	return nil
}

func bumpBoard(ctx context.Context, tx *sql.Tx, boardID int64) (int64, error) {
	var version int64
	err := tx.QueryRowContext(ctx, `
		UPDATE boards SET version = version + 1 WHERE id = ? RETURNING version`, boardID).Scan(&version)
	return version, err
}

func writeAudit(ctx context.Context, tx *sql.Tx, actor store.Actor, action string, cardID *int64) error {
	if actor.TokenPrefix == "" {
		return nil
	}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO audit (user_id, token_prefix, action, card_id, created_at)
		VALUES (?, ?, ?, ?, ?)`,
		actor.UserID, actor.TokenPrefix, action, cardID, formatTime(time.Now()))
	return err
}

func lastPosition(ctx context.Context, tx *sql.Tx, query string, arg any) (string, error) {
	var pos string
	err := tx.QueryRowContext(ctx, query, arg).Scan(&pos)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return pos, err
}

func between(prev, next string) (string, error) {
	key, err := fracdex.KeyBetween(prev, next)
	if err != nil {
		return "", fmt.Errorf("position: %w", err)
	}
	return key, nil
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func columnPosition(ctx context.Context, tx *sql.Tx, boardID, columnID int64, beforeID *int64) (string, error) {
	return slot(ctx, tx, `
		SELECT position FROM lists WHERE board_id = ? AND id <> ? ORDER BY position DESC LIMIT 1`,
		`SELECT position FROM lists WHERE id = ? AND board_id = ? AND id <> ?`,
		`SELECT position FROM lists WHERE board_id = ? AND position < ? AND id <> ? ORDER BY position DESC LIMIT 1`,
		`SELECT position FROM lists WHERE id = ? AND board_id = ?`,
		boardID, columnID, beforeID)
}

func cardPosition(ctx context.Context, tx *sql.Tx, listID, cardID int64, beforeID *int64) (string, error) {
	return slot(ctx, tx, `
		SELECT position FROM cards WHERE list_id = ? AND id <> ? ORDER BY position DESC LIMIT 1`,
		`SELECT position FROM cards WHERE id = ? AND list_id = ? AND id <> ?`,
		`SELECT position FROM cards WHERE list_id = ? AND position < ? AND id <> ? ORDER BY position DESC LIMIT 1`,
		`SELECT position FROM cards WHERE id = ? AND list_id = ?`,
		listID, cardID, beforeID)
}

// slot finds a position before beforeID, or at the end when beforeID is nil.
// The end query takes (scope, self). The before query takes (before, scope, self).
// The previous query takes (scope, nextPosition, self).
func slot(ctx context.Context, tx *sql.Tx, endQuery, beforeQuery, prevQuery, selfQuery string, scope, self int64, beforeID *int64) (string, error) {
	if beforeID != nil && *beforeID == self {
		var pos string
		err := tx.QueryRowContext(ctx, selfQuery, self, scope).Scan(&pos)
		if err == nil {
			return pos, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return "", err
		}
		beforeID = nil
	}
	if beforeID == nil {
		var pos string
		err := tx.QueryRowContext(ctx, endQuery, scope, self).Scan(&pos)
		if errors.Is(err, sql.ErrNoRows) {
			return between("", "")
		}
		if err != nil {
			return "", err
		}
		return between(pos, "")
	}
	var next string
	err := tx.QueryRowContext(ctx, beforeQuery, *beforeID, scope, self).Scan(&next)
	if errors.Is(err, sql.ErrNoRows) {
		return "", store.ErrNotFound
	}
	if err != nil {
		return "", err
	}
	var prev string
	err = tx.QueryRowContext(ctx, prevQuery, scope, next, self).Scan(&prev)
	if errors.Is(err, sql.ErrNoRows) {
		prev = ""
		err = nil
	}
	if err != nil {
		return "", err
	}
	return between(prev, next)
}

func moveCardsToEnd(ctx context.Context, tx *sql.Tx, fromID, toID int64) error {
	rows, err := tx.QueryContext(ctx, `SELECT id FROM cards WHERE list_id = ? ORDER BY position, id`, fromID)
	if err != nil {
		return err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	var last string
	err = tx.QueryRowContext(ctx, `SELECT position FROM cards WHERE list_id = ? ORDER BY position DESC LIMIT 1`, toID).Scan(&last)
	if errors.Is(err, sql.ErrNoRows) {
		last = ""
		err = nil
	}
	if err != nil {
		return err
	}
	now := formatTime(time.Now())
	for _, id := range ids {
		key, err := between(last, "")
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE cards SET list_id = ?, position = ?, version = version + 1, updated_at = ? WHERE id = ?`,
			toID, key, now, id); err != nil {
			return err
		}
		last = key
	}
	return nil
}

func (db *DB) ArchiveCard(ctx context.Context, actor store.Actor, cardID int64, archived bool) (store.Card, int64, error) {
	if err := refuseToken(actor); err != nil {
		return store.Card{}, 0, err
	}
	var out store.Card
	var version int64
	err := db.tx(ctx, func(tx *sql.Tx) error {
		card, err := loadCardRow(ctx, tx, cardID)
		if err != nil {
			return err
		}
		if err := allowBoardAction(ctx, tx, actor, card.BoardID, false); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE cards SET archived = ?, updated_at = ? WHERE id = ?`,
			boolInt(archived), formatTime(time.Now()), cardID); err != nil {
			return err
		}
		version, err = bumpBoard(ctx, tx, card.BoardID)
		if err != nil {
			return err
		}
		if err := writeAudit(ctx, tx, actor, "archive_card", &card.ID); err != nil {
			return err
		}
		if err := hydrateCard(ctx, tx, &card); err != nil {
			return err
		}
		out = card
		return nil
	})
	return out, version, err
}

func (db *DB) DeleteCard(ctx context.Context, actor store.Actor, cardID int64) (int64, int64, error) {
	if err := refuseToken(actor); err != nil {
		return 0, 0, err
	}
	var boardID, version int64
	err := db.tx(ctx, func(tx *sql.Tx) error {
		card, err := loadCardRow(ctx, tx, cardID)
		if err != nil {
			return err
		}
		if err := allowBoardAction(ctx, tx, actor, card.BoardID, true); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM cards WHERE id = ?`, cardID); err != nil {
			return err
		}
		if err := indexCard(ctx, tx, cardID); err != nil {
			return err
		}
		version, err = bumpBoard(ctx, tx, card.BoardID)
		if err != nil {
			return err
		}
		if err := writeAudit(ctx, tx, actor, "delete_card", &card.ID); err != nil {
			return err
		}
		boardID = card.BoardID
		return nil
	})
	return boardID, version, err
}

func (db *DB) ArchiveBoard(ctx context.Context, actor store.Actor, boardID int64, archived bool) (int64, error) {
	if err := refuseToken(actor); err != nil {
		return 0, err
	}
	var version int64
	err := db.tx(ctx, func(tx *sql.Tx) error {
		if err := allowBoardAction(ctx, tx, actor, boardID, true); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `UPDATE boards SET archived = ? WHERE id = ?`, boolInt(archived), boardID)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			return store.ErrNotFound
		}
		version, err = bumpBoard(ctx, tx, boardID)
		if err != nil {
			return err
		}
		return writeAudit(ctx, tx, actor, "archive_board", nil)
	})
	return version, err
}

func (db *DB) DeleteBoard(ctx context.Context, actor store.Actor, boardID int64) error {
	if err := refuseToken(actor); err != nil {
		return err
	}
	return db.tx(ctx, func(tx *sql.Tx) error {
		if err := allowBoardAction(ctx, tx, actor, boardID, true); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `DELETE FROM boards WHERE id = ?`, boardID)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			return store.ErrNotFound
		}
		return nil
	})
}

func refuseToken(actor store.Actor) error {
	if actor.TokenPrefix != "" {
		return store.ErrForbidden
	}
	return nil
}

// allowBoardAction permits the instance admin, a board owner, and, when ownersOnly
// is false, an editor. Anyone else who is not a member gets ErrNotFound.
func allowBoardAction(ctx context.Context, tx *sql.Tx, actor store.Actor, boardID int64, ownersOnly bool) error {
	var exists int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM boards WHERE id = ?`, boardID).Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return store.ErrNotFound
	}
	if actor.IsAdmin {
		return nil
	}
	var role string
	err := tx.QueryRowContext(ctx, `
		SELECT role FROM board_members WHERE board_id = ? AND user_id = ?`, boardID, actor.UserID).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return store.ErrNotFound
	}
	if err != nil {
		return err
	}
	if role == "owner" || (!ownersOnly && role == "editor") {
		return nil
	}
	return store.ErrForbidden
}

func loadCardRow(ctx context.Context, tx *sql.Tx, cardID int64) (store.Card, error) {
	row := tx.QueryRowContext(ctx, `SELECT `+cardColumns+` FROM cards WHERE id = ?`, cardID)
	card, err := scanCard(row)
	if errors.Is(err, sql.ErrNoRows) {
		return store.Card{}, store.ErrNotFound
	}
	return card, err
}

func hydrateCard(ctx context.Context, q queryer, card *store.Card) error {
	var err error
	card.Tags, err = tagsForCard(ctx, q, card.ID)
	if err != nil {
		return err
	}
	card.Assignees, err = assigneesForCard(ctx, q, card.ID)
	if err != nil {
		return err
	}
	card.Checklists, err = checklistsForCard(ctx, q, card.ID)
	if err != nil {
		return err
	}
	card.Fields, err = fieldsForCard(ctx, q, card.ID)
	if err != nil {
		return err
	}
	if card.IsEpic {
		kids, done, total, err := childrenForCard(ctx, q, card.ID)
		if err != nil {
			return err
		}
		card.Children = kids
		card.ChildDone = done
		card.ChildTotal = total
	} else if card.Children == nil {
		card.Children = []store.EpicChild{}
	}
	return nil
}

func parentBoardID(ctx context.Context, tx *sql.Tx, parentID int64) int64 {
	if parentID == 0 {
		return 0
	}
	var boardID int64
	if err := tx.QueryRowContext(ctx, `SELECT board_id FROM cards WHERE id = ?`, parentID).Scan(&boardID); err != nil {
		return 0
	}
	return boardID
}

func loadArchivedCards(ctx context.Context, q queryer, boardID int64) ([]store.Card, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT `+cardColumns+`
		FROM cards WHERE board_id = ? AND archived = 1 ORDER BY updated_at, id`, boardID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []store.Card{}
	for rows.Next() {
		card, err := scanCard(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, card)
	}
	return out, rows.Err()
}
