package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/anpoltanov/nook/internal/store"
)

func (db *DB) LinkCard(ctx context.Context, actor store.Actor, cardID int64, parentID *int64) (store.Card, int64, error) {
	var out store.Card
	var version int64
	err := db.tx(ctx, func(tx *sql.Tx) error {
		current, boardID, err := lockCard(ctx, tx, cardID, actor.UserID)
		if err != nil {
			return err
		}
		want := int64(0)
		if parentID != nil {
			want = *parentID
		}
		notify, err := setParent(ctx, tx, actor, current, want)
		if err != nil {
			return err
		}
		now := formatTime(time.Now())
		if _, err := tx.ExecContext(ctx, `
			UPDATE cards SET version = version + 1, updated_at = ? WHERE id = ?`, now, cardID); err != nil {
			return err
		}
		out, err = loadCardRow(ctx, tx, cardID)
		if err != nil {
			return err
		}
		if err := hydrateCard(ctx, tx, &out); err != nil {
			return err
		}
		out.NotifyIDs = notify
		version, err = bumpBoard(ctx, tx, boardID)
		if err != nil {
			return err
		}
		if err := bumpOtherBoards(ctx, tx, boardID, notify); err != nil {
			return err
		}
		return writeAudit(ctx, tx, actor, "link_card", &cardID)
	})
	return out, version, err
}

func setEpic(ctx context.Context, tx *sql.Tx, card store.Card, epic bool) error {
	if epic {
		if card.ParentID != 0 {
			return store.ErrValidation
		}
		_, err := tx.ExecContext(ctx, `UPDATE cards SET is_epic = 1 WHERE id = ?`, card.ID)
		return err
	}
	var kids int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM cards WHERE parent_id = ?`, card.ID).Scan(&kids); err != nil {
		return err
	}
	if kids > 0 {
		return store.ErrConflict
	}
	_, err := tx.ExecContext(ctx, `UPDATE cards SET is_epic = 0 WHERE id = ?`, card.ID)
	return err
}

func setParent(ctx context.Context, tx *sql.Tx, actor store.Actor, child store.Card, parentID int64) ([]int64, error) {
	var notify []int64
	if child.ParentID != 0 && child.ParentID != parentID {
		var oldBoard int64
		err := tx.QueryRowContext(ctx, `SELECT board_id FROM cards WHERE id = ?`, child.ParentID).Scan(&oldBoard)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		if err == nil {
			notify = appendBoard(notify, oldBoard)
		}
	}
	if parentID == 0 {
		_, err := tx.ExecContext(ctx, `UPDATE cards SET parent_id = NULL WHERE id = ?`, child.ID)
		return notify, err
	}
	if parentID == child.ID {
		return nil, store.ErrValidation
	}
	if child.IsEpic {
		return nil, store.ErrValidation
	}
	var parent store.Card
	var epic int
	err := tx.QueryRowContext(ctx, `SELECT board_id, is_epic FROM cards WHERE id = ?`, parentID).Scan(&parent.BoardID, &epic)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if epic != 1 {
		return nil, store.ErrValidation
	}
	if _, err := memberRole(ctx, tx, parent.BoardID, actor.UserID); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE cards SET parent_id = ? WHERE id = ?`, parentID, child.ID); err != nil {
		return nil, err
	}
	return appendBoard(notify, parent.BoardID), nil
}

func bumpOtherBoards(ctx context.Context, tx *sql.Tx, home int64, boards []int64) error {
	for _, id := range boards {
		if id == 0 || id == home {
			continue
		}
		if _, err := bumpBoard(ctx, tx, id); err != nil {
			return err
		}
	}
	return nil
}

func appendBoard(ids []int64, id int64) []int64 {
	if id == 0 {
		return ids
	}
	for _, have := range ids {
		if have == id {
			return ids
		}
	}
	return append(ids, id)
}

func loadVisibleEpics(ctx context.Context, q queryer, userID int64) ([]store.EpicSummary, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT c.id, c.board_id, b.title, c.title,
			(SELECT count(*) FROM cards ch WHERE ch.parent_id = c.id),
			(SELECT count(*) FROM cards ch WHERE ch.parent_id = c.id AND ch.done = 1)
		FROM cards c
		JOIN boards b ON b.id = c.board_id
		JOIN board_members m ON m.board_id = c.board_id AND m.user_id = ?
		WHERE c.is_epic = 1 AND c.archived = 0
		ORDER BY b.title, c.title, c.id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []store.EpicSummary{}
	for rows.Next() {
		var e store.EpicSummary
		if err := rows.Scan(&e.ID, &e.BoardID, &e.BoardTitle, &e.Title, &e.ChildTotal, &e.ChildDone); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func attachChildren(ctx context.Context, q queryer, columns []store.Column, archived []store.Card) error {
	ids := epicIDs(columns, archived)
	if len(ids) == 0 {
		return nil
	}
	byParent, err := childrenByParent(ctx, q, ids)
	if err != nil {
		return err
	}
	applyChildren := func(card *store.Card) {
		if !card.IsEpic {
			if card.Children == nil {
				card.Children = []store.EpicChild{}
			}
			return
		}
		kids := byParent[card.ID]
		if kids == nil {
			kids = []store.EpicChild{}
		}
		card.Children = kids
		card.ChildTotal = len(kids)
		done := 0
		for _, kid := range kids {
			if kid.Done {
				done++
			}
		}
		card.ChildDone = done
	}
	for i := range columns {
		for j := range columns[i].Cards {
			applyChildren(&columns[i].Cards[j])
		}
	}
	for i := range archived {
		applyChildren(&archived[i])
	}
	return nil
}

func epicIDs(columns []store.Column, archived []store.Card) []int64 {
	var ids []int64
	add := func(card store.Card) {
		if card.IsEpic {
			ids = append(ids, card.ID)
		}
	}
	for _, col := range columns {
		for _, card := range col.Cards {
			add(card)
		}
	}
	for _, card := range archived {
		add(card)
	}
	return ids
}

func childrenByParent(ctx context.Context, q queryer, parents []int64) (map[int64][]store.EpicChild, error) {
	out := map[int64][]store.EpicChild{}
	if len(parents) == 0 {
		return out, nil
	}
	args := make([]any, len(parents))
	ph := make([]byte, 0, len(parents)*2)
	for i, id := range parents {
		args[i] = id
		if i > 0 {
			ph = append(ph, ',')
		}
		ph = append(ph, '?')
	}
	rows, err := q.QueryContext(ctx, `
		SELECT c.id, c.board_id, b.title, c.title, c.done, c.archived, c.parent_id
		FROM cards c
		JOIN boards b ON b.id = c.board_id
		WHERE c.parent_id IN (`+string(ph)+`)
		ORDER BY c.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var kid store.EpicChild
		var done, archived, parent int64
		if err := rows.Scan(&kid.ID, &kid.BoardID, &kid.BoardName, &kid.Title, &done, &archived, &parent); err != nil {
			return nil, err
		}
		kid.Done = done == 1
		kid.Archived = archived == 1
		out[parent] = append(out[parent], kid)
	}
	return out, rows.Err()
}

func childrenForCard(ctx context.Context, q queryer, cardID int64) ([]store.EpicChild, int, int, error) {
	by, err := childrenByParent(ctx, q, []int64{cardID})
	if err != nil {
		return nil, 0, 0, err
	}
	kids := by[cardID]
	if kids == nil {
		kids = []store.EpicChild{}
	}
	done := 0
	for _, kid := range kids {
		if kid.Done {
			done++
		}
	}
	return kids, done, len(kids), nil
}
