package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/anpoltanov/nook/internal/store"
)

func (db *DB) CreateTag(ctx context.Context, actor store.Actor, boardID int64, name, color string) (store.Tag, int64, error) {
	name, color, err := cleanTag(name, color)
	if err != nil {
		return store.Tag{}, 0, err
	}
	var out store.Tag
	var version int64
	err = db.tx(ctx, func(tx *sql.Tx) error {
		if err := requireEditor(ctx, tx, boardID, actor.UserID); err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO tags (board_id, name, color) VALUES (?, ?, ?)
			RETURNING id`, boardID, name, color).Scan(&out.ID); err != nil {
			if isUnique(err) {
				return store.ErrConflict
			}
			return err
		}
		out.BoardID = boardID
		out.Name = name
		out.Color = color
		version, err = bumpBoard(ctx, tx, boardID)
		if err != nil {
			return err
		}
		return writeAudit(ctx, tx, actor, "create_tag", nil)
	})
	return out, version, err
}

func (db *DB) UpdateTag(ctx context.Context, actor store.Actor, tagID int64, name, color *string) (store.Tag, int64, error) {
	var out store.Tag
	var version int64
	err := db.tx(ctx, func(tx *sql.Tx) error {
		current, err := loadTag(ctx, tx, tagID)
		if err != nil {
			return err
		}
		if err := requireEditor(ctx, tx, current.BoardID, actor.UserID); err != nil {
			return err
		}
		nextName, nextColor := current.Name, current.Color
		if name != nil {
			cleaned, _, err := cleanTag(*name, current.Color)
			if err != nil {
				return err
			}
			nextName = cleaned
		}
		if color != nil {
			if !store.AllowedTagColor(*color) {
				return store.ErrValidation
			}
			nextColor = *color
		}
		if _, err := tx.ExecContext(ctx, `UPDATE tags SET name = ?, color = ? WHERE id = ?`, nextName, nextColor, tagID); err != nil {
			if isUnique(err) {
				return store.ErrConflict
			}
			return err
		}
		current.Name = nextName
		current.Color = nextColor
		out = current
		version, err = bumpBoard(ctx, tx, current.BoardID)
		if err != nil {
			return err
		}
		return writeAudit(ctx, tx, actor, "update_tag", nil)
	})
	return out, version, err
}

func (db *DB) DeleteTag(ctx context.Context, actor store.Actor, tagID int64) (int64, int64, error) {
	if err := refuseToken(actor); err != nil {
		return 0, 0, err
	}
	var boardID, version int64
	err := db.tx(ctx, func(tx *sql.Tx) error {
		current, err := loadTag(ctx, tx, tagID)
		if err != nil {
			return err
		}
		if err := requireEditor(ctx, tx, current.BoardID, actor.UserID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM tags WHERE id = ?`, tagID); err != nil {
			return err
		}
		boardID = current.BoardID
		version, err = bumpBoard(ctx, tx, current.BoardID)
		if err != nil {
			return err
		}
		return writeAudit(ctx, tx, actor, "delete_tag", nil)
	})
	return boardID, version, err
}

func cleanTag(name, color string) (string, string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 40 {
		return "", "", store.ErrValidation
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return "", "", store.ErrValidation
		}
	}
	if !store.AllowedTagColor(color) {
		return "", "", store.ErrValidation
	}
	return name, color, nil
}

func loadTag(ctx context.Context, tx *sql.Tx, tagID int64) (store.Tag, error) {
	var tag store.Tag
	err := tx.QueryRowContext(ctx, `SELECT id, board_id, name, color FROM tags WHERE id = ?`, tagID).
		Scan(&tag.ID, &tag.BoardID, &tag.Name, &tag.Color)
	if errors.Is(err, sql.ErrNoRows) {
		return store.Tag{}, store.ErrNotFound
	}
	return tag, err
}

func replaceCardTags(ctx context.Context, tx *sql.Tx, boardID, cardID int64, ids []int64) error {
	seen := map[int64]struct{}{}
	clean := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id < 1 {
			return store.ErrValidation
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		clean = append(clean, id)
	}
	if len(clean) > 24 {
		return store.ErrValidation
	}
	if len(clean) > 0 {
		args := make([]any, 0, len(clean)+1)
		args = append(args, boardID)
		holders := make([]string, len(clean))
		for i, id := range clean {
			holders[i] = "?"
			args = append(args, id)
		}
		var n int
		query := `SELECT count(*) FROM tags WHERE board_id = ? AND id IN (` + strings.Join(holders, ",") + `)`
		if err := tx.QueryRowContext(ctx, query, args...).Scan(&n); err != nil {
			return err
		}
		if n != len(clean) {
			return store.ErrNotFound
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM card_tags WHERE card_id = ?`, cardID); err != nil {
		return err
	}
	for _, id := range clean {
		if _, err := tx.ExecContext(ctx, `INSERT INTO card_tags (card_id, tag_id) VALUES (?, ?)`, cardID, id); err != nil {
			return err
		}
	}
	return nil
}

func tagsForCard(ctx context.Context, q queryer, cardID int64) ([]store.Tag, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT t.id, t.board_id, t.name, t.color
		FROM card_tags ct
		JOIN tags t ON t.id = ct.tag_id
		WHERE ct.card_id = ?
		ORDER BY t.name COLLATE NOCASE, t.id`, cardID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanTags(rows)
}

func loadBoardTags(ctx context.Context, q queryer, boardID int64) ([]store.Tag, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT id, board_id, name, color FROM tags
		WHERE board_id = ?
		ORDER BY name COLLATE NOCASE, id`, boardID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanTags(rows)
}

func loadCardTagMap(ctx context.Context, q queryer, boardID int64) (map[int64][]store.Tag, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT ct.card_id, t.id, t.board_id, t.name, t.color
		FROM card_tags ct
		JOIN tags t ON t.id = ct.tag_id
		WHERE t.board_id = ?
		ORDER BY t.name COLLATE NOCASE, t.id`, boardID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64][]store.Tag{}
	for rows.Next() {
		var cardID int64
		var tag store.Tag
		if err := rows.Scan(&cardID, &tag.ID, &tag.BoardID, &tag.Name, &tag.Color); err != nil {
			return nil, err
		}
		out[cardID] = append(out[cardID], tag)
	}
	return out, rows.Err()
}

func scanTags(rows *sql.Rows) ([]store.Tag, error) {
	out := []store.Tag{}
	for rows.Next() {
		var tag store.Tag
		if err := rows.Scan(&tag.ID, &tag.BoardID, &tag.Name, &tag.Color); err != nil {
			return nil, err
		}
		out = append(out, tag)
	}
	return out, rows.Err()
}

func tagsOrEmpty(tags []store.Tag) []store.Tag {
	if tags == nil {
		return []store.Tag{}
	}
	return tags
}
