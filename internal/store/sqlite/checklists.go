package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/anpoltanov/nook/internal/store"
)

func (db *DB) CreateChecklist(ctx context.Context, actor store.Actor, cardID int64, title string) (store.Checklist, int64, error) {
	title, err := cleanLabel(title, 200)
	if err != nil {
		return store.Checklist{}, 0, err
	}
	var out store.Checklist
	var version int64
	err = db.tx(ctx, func(tx *sql.Tx) error {
		boardID, err := cardBoard(ctx, tx, cardID)
		if err != nil {
			return err
		}
		if err := requireEditor(ctx, tx, boardID, actor.UserID); err != nil {
			return err
		}
		prev, err := lastPosition(ctx, tx, `SELECT position FROM checklists WHERE card_id = ? ORDER BY position DESC LIMIT 1`, cardID)
		if err != nil {
			return err
		}
		pos, err := between(prev, "")
		if err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO checklists (card_id, title, position) VALUES (?, ?, ?)
			RETURNING id`, cardID, title, pos).Scan(&out.ID); err != nil {
			return err
		}
		out.CardID = cardID
		out.BoardID = boardID
		out.Title = title
		out.Position = pos
		out.Items = []store.ChecklistItem{}
		version, err = bumpBoard(ctx, tx, boardID)
		if err != nil {
			return err
		}
		return writeAudit(ctx, tx, actor, "create_checklist", &cardID)
	})
	return out, version, err
}

func (db *DB) UpdateChecklist(ctx context.Context, actor store.Actor, checklistID int64, title string) (store.Checklist, int64, error) {
	title, err := cleanLabel(title, 200)
	if err != nil {
		return store.Checklist{}, 0, err
	}
	var out store.Checklist
	var version int64
	err = db.tx(ctx, func(tx *sql.Tx) error {
		current, boardID, err := loadChecklist(ctx, tx, checklistID)
		if err != nil {
			return err
		}
		if err := requireEditor(ctx, tx, boardID, actor.UserID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE checklists SET title = ? WHERE id = ?`, title, checklistID); err != nil {
			return err
		}
		current.Title = title
		current.BoardID = boardID
		out = current
		version, err = bumpBoard(ctx, tx, boardID)
		if err != nil {
			return err
		}
		cardID := current.CardID
		return writeAudit(ctx, tx, actor, "update_checklist", &cardID)
	})
	return out, version, err
}

func (db *DB) DeleteChecklist(ctx context.Context, actor store.Actor, checklistID int64) (int64, int64, error) {
	if err := refuseToken(actor); err != nil {
		return 0, 0, err
	}
	var boardID, version int64
	err := db.tx(ctx, func(tx *sql.Tx) error {
		current, found, err := loadChecklist(ctx, tx, checklistID)
		if err != nil {
			return err
		}
		boardID = found
		if err := requireEditor(ctx, tx, boardID, actor.UserID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM checklists WHERE id = ?`, checklistID); err != nil {
			return err
		}
		version, err = bumpBoard(ctx, tx, boardID)
		if err != nil {
			return err
		}
		cardID := current.CardID
		return writeAudit(ctx, tx, actor, "delete_checklist", &cardID)
	})
	return boardID, version, err
}

func (db *DB) CreateChecklistItem(ctx context.Context, actor store.Actor, checklistID int64, title string) (store.ChecklistItem, int64, error) {
	title, err := cleanLabel(title, 200)
	if err != nil {
		return store.ChecklistItem{}, 0, err
	}
	var out store.ChecklistItem
	var version int64
	err = db.tx(ctx, func(tx *sql.Tx) error {
		list, boardID, err := loadChecklist(ctx, tx, checklistID)
		if err != nil {
			return err
		}
		if err := requireEditor(ctx, tx, boardID, actor.UserID); err != nil {
			return err
		}
		prev, err := lastPosition(ctx, tx, `SELECT position FROM checklist_items WHERE checklist_id = ? ORDER BY position DESC LIMIT 1`, checklistID)
		if err != nil {
			return err
		}
		pos, err := between(prev, "")
		if err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO checklist_items (checklist_id, title, done, position) VALUES (?, ?, 0, ?)
			RETURNING id`, checklistID, title, pos).Scan(&out.ID); err != nil {
			return err
		}
		out.Title = title
		out.BoardID = boardID
		out.Position = pos
		version, err = bumpBoard(ctx, tx, boardID)
		if err != nil {
			return err
		}
		cardID := list.CardID
		return writeAudit(ctx, tx, actor, "create_checklist_item", &cardID)
	})
	return out, version, err
}

func (db *DB) UpdateChecklistItem(ctx context.Context, actor store.Actor, itemID int64, title *string, done *bool) (store.ChecklistItem, int64, error) {
	if title == nil && done == nil {
		return store.ChecklistItem{}, 0, store.ErrValidation
	}
	var nextTitle string
	if title != nil {
		cleaned, err := cleanLabel(*title, 200)
		if err != nil {
			return store.ChecklistItem{}, 0, err
		}
		nextTitle = cleaned
	}
	var out store.ChecklistItem
	var version int64
	err := db.tx(ctx, func(tx *sql.Tx) error {
		current, boardID, cardID, err := loadChecklistItem(ctx, tx, itemID)
		if err != nil {
			return err
		}
		if title != nil {
			if err := requireEditor(ctx, tx, boardID, actor.UserID); err != nil {
				return err
			}
			current.Title = nextTitle
		} else if err := requireCommenter(ctx, tx, boardID, actor.UserID); err != nil {
			return err
		}
		if done != nil {
			if title == nil {
				if err := requireCommenter(ctx, tx, boardID, actor.UserID); err != nil {
					return err
				}
			}
			current.Done = *done
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE checklist_items SET title = ?, done = ? WHERE id = ?`,
			current.Title, boolInt(current.Done), itemID); err != nil {
			return err
		}
		current.BoardID = boardID
		out = current
		version, err = bumpBoard(ctx, tx, boardID)
		if err != nil {
			return err
		}
		return writeAudit(ctx, tx, actor, "update_checklist_item", &cardID)
	})
	return out, version, err
}

func (db *DB) DeleteChecklistItem(ctx context.Context, actor store.Actor, itemID int64) (int64, int64, error) {
	if err := refuseToken(actor); err != nil {
		return 0, 0, err
	}
	var boardID, version int64
	err := db.tx(ctx, func(tx *sql.Tx) error {
		_, found, cardID, err := loadChecklistItem(ctx, tx, itemID)
		if err != nil {
			return err
		}
		boardID = found
		if err := requireEditor(ctx, tx, boardID, actor.UserID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM checklist_items WHERE id = ?`, itemID); err != nil {
			return err
		}
		version, err = bumpBoard(ctx, tx, boardID)
		if err != nil {
			return err
		}
		return writeAudit(ctx, tx, actor, "delete_checklist_item", &cardID)
	})
	return boardID, version, err
}

func cleanLabel(name string, max int) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > max {
		return "", store.ErrValidation
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return "", store.ErrValidation
		}
	}
	return name, nil
}

func cardBoard(ctx context.Context, tx *sql.Tx, cardID int64) (int64, error) {
	var boardID int64
	err := tx.QueryRowContext(ctx, `SELECT board_id FROM cards WHERE id = ?`, cardID).Scan(&boardID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, store.ErrNotFound
	}
	return boardID, err
}

func loadChecklist(ctx context.Context, tx *sql.Tx, checklistID int64) (store.Checklist, int64, error) {
	var list store.Checklist
	var boardID int64
	err := tx.QueryRowContext(ctx, `
		SELECT c.id, c.card_id, c.title, c.position, card.board_id
		FROM checklists c
		JOIN cards card ON card.id = c.card_id
		WHERE c.id = ?`, checklistID).Scan(&list.ID, &list.CardID, &list.Title, &list.Position, &boardID)
	if errors.Is(err, sql.ErrNoRows) {
		return store.Checklist{}, 0, store.ErrNotFound
	}
	if err != nil {
		return store.Checklist{}, 0, err
	}
	list.Items, err = itemsForChecklist(ctx, tx, checklistID)
	if err != nil {
		return store.Checklist{}, 0, err
	}
	return list, boardID, nil
}

func itemsForChecklist(ctx context.Context, q queryer, checklistID int64) ([]store.ChecklistItem, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT id, title, done, position
		FROM checklist_items
		WHERE checklist_id = ?
		ORDER BY position, id`, checklistID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []store.ChecklistItem{}
	for rows.Next() {
		var item store.ChecklistItem
		var done int
		if err := rows.Scan(&item.ID, &item.Title, &done, &item.Position); err != nil {
			return nil, err
		}
		item.Done = done == 1
		items = append(items, item)
	}
	return items, rows.Err()
}

func checklistsForCard(ctx context.Context, q queryer, cardID int64) ([]store.Checklist, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT id, card_id, title, position
		FROM checklists
		WHERE card_id = ?
		ORDER BY position, id`, cardID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var lists []store.Checklist
	for rows.Next() {
		var list store.Checklist
		if err := rows.Scan(&list.ID, &list.CardID, &list.Title, &list.Position); err != nil {
			return nil, err
		}
		lists = append(lists, list)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	for i := range lists {
		lists[i].Items, err = itemsForChecklist(ctx, q, lists[i].ID)
		if err != nil {
			return nil, err
		}
	}
	return listsOrEmpty(lists), nil
}

func loadChecklistItem(ctx context.Context, tx *sql.Tx, itemID int64) (store.ChecklistItem, int64, int64, error) {
	var item store.ChecklistItem
	var done int
	var boardID, cardID int64
	err := tx.QueryRowContext(ctx, `
		SELECT i.id, i.title, i.done, i.position, card.board_id, c.card_id
		FROM checklist_items i
		JOIN checklists c ON c.id = i.checklist_id
		JOIN cards card ON card.id = c.card_id
		WHERE i.id = ?`, itemID).Scan(&item.ID, &item.Title, &done, &item.Position, &boardID, &cardID)
	if errors.Is(err, sql.ErrNoRows) {
		return store.ChecklistItem{}, 0, 0, store.ErrNotFound
	}
	if err != nil {
		return store.ChecklistItem{}, 0, 0, err
	}
	item.Done = done == 1
	return item, boardID, cardID, nil
}

func requireCommenter(ctx context.Context, tx *sql.Tx, boardID, userID int64) error {
	role, err := memberRole(ctx, tx, boardID, userID)
	if err != nil {
		return err
	}
	if role != "owner" && role != "editor" && role != "commenter" {
		return store.ErrForbidden
	}
	return nil
}

func attachChecklists(ctx context.Context, q queryer, boardID int64, columns []store.Column, archived []store.Card) error {
	rows, err := q.QueryContext(ctx, `
		SELECT c.id, c.card_id, c.title, c.position
		FROM checklists c
		JOIN cards card ON card.id = c.card_id
		WHERE card.board_id = ?
		ORDER BY c.position, c.id`, boardID)
	if err != nil {
		return err
	}
	defer rows.Close()
	byCard := map[int64][]store.Checklist{}
	index := map[int64]int{}
	var order []int64
	for rows.Next() {
		var list store.Checklist
		if err := rows.Scan(&list.ID, &list.CardID, &list.Title, &list.Position); err != nil {
			return err
		}
		list.Items = []store.ChecklistItem{}
		lists := byCard[list.CardID]
		index[list.ID] = len(lists)
		byCard[list.CardID] = append(lists, list)
		order = append(order, list.ID)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(order) > 0 {
		itemRows, err := q.QueryContext(ctx, `
			SELECT i.checklist_id, i.id, i.title, i.done, i.position
			FROM checklist_items i
			JOIN checklists c ON c.id = i.checklist_id
			JOIN cards card ON card.id = c.card_id
			WHERE card.board_id = ?
			ORDER BY i.position, i.id`, boardID)
		if err != nil {
			return err
		}
		defer itemRows.Close()
		cardOf := map[int64]int64{}
		for cardID, lists := range byCard {
			for _, list := range lists {
				cardOf[list.ID] = cardID
			}
		}
		for itemRows.Next() {
			var checklistID int64
			var item store.ChecklistItem
			var done int
			if err := itemRows.Scan(&checklistID, &item.ID, &item.Title, &done, &item.Position); err != nil {
				return err
			}
			item.Done = done == 1
			cardID := cardOf[checklistID]
			lists := byCard[cardID]
			lists[index[checklistID]].Items = append(lists[index[checklistID]].Items, item)
			byCard[cardID] = lists
		}
		if err := itemRows.Err(); err != nil {
			return err
		}
	}
	for i := range columns {
		for j := range columns[i].Cards {
			columns[i].Cards[j].Checklists = listsOrEmpty(byCard[columns[i].Cards[j].ID])
		}
	}
	for i := range archived {
		archived[i].Checklists = listsOrEmpty(byCard[archived[i].ID])
	}
	return nil
}

func listsOrEmpty(lists []store.Checklist) []store.Checklist {
	if lists == nil {
		return []store.Checklist{}
	}
	for i := range lists {
		if lists[i].Items == nil {
			lists[i].Items = []store.ChecklistItem{}
		}
	}
	return lists
}
