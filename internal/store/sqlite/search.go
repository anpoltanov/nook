package sqlite

import (
	"context"
	"database/sql"
	"strings"
	"unicode"

	"github.com/anpoltanov/nook/internal/store"
)

func foldYo(s string) string {
	return strings.NewReplacer("ё", "е", "Ё", "е").Replace(s)
}

func (db *DB) rebuildSearch(ctx context.Context) error {
	return db.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM card_search`); err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, `SELECT id FROM cards`)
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
		for _, id := range ids {
			if err := indexCard(ctx, tx, id); err != nil {
				return err
			}
		}
		return nil
	})
}

func indexCard(ctx context.Context, tx *sql.Tx, cardID int64) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM card_search WHERE card_id = ?`, cardID); err != nil {
		return err
	}
	var boardID int64
	var title, body string
	err := tx.QueryRowContext(ctx, `SELECT board_id, title, body_md FROM cards WHERE id = ?`, cardID).Scan(&boardID, &title, &body)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, `SELECT body FROM comments WHERE card_id = ? ORDER BY id`, cardID)
	if err != nil {
		return err
	}
	defer rows.Close()
	var comments []string
	for rows.Next() {
		var text string
		if err := rows.Scan(&text); err != nil {
			return err
		}
		comments = append(comments, text)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO card_search (title, body, comments, card_id, board_id)
		VALUES (?, ?, ?, ?, ?)`,
		foldYo(title), foldYo(body), foldYo(strings.Join(comments, "\n")), cardID, boardID)
	return err
}

func (db *DB) SearchBoard(ctx context.Context, userID, boardID int64, query string) ([]int64, error) {
	match := ftsQuery(query)
	if match == "" {
		return []int64{}, nil
	}
	var ids []int64
	err := db.tx(ctx, func(tx *sql.Tx) error {
		if _, err := memberRole(ctx, tx, boardID, userID); err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, `
			SELECT card_id FROM card_search
			WHERE board_id = ? AND card_search MATCH ?
			ORDER BY card_id`, boardID, match)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				return err
			}
			ids = append(ids, id)
		}
		return rows.Err()
	})
	if ids == nil {
		ids = []int64{}
	}
	return ids, err
}

func ftsQuery(raw string) string {
	var tokens []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() == 0 {
			return
		}
		tokens = append(tokens, `"`+strings.ReplaceAll(foldYo(cur.String()), `"`, ``)+`"`)
		cur.Reset()
	}
	for _, r := range raw {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			cur.WriteRune(r)
			continue
		}
		flush()
	}
	flush()
	return strings.Join(tokens, " ")
}

func requireCommenterRole(ctx context.Context, tx *sql.Tx, boardID, userID int64) error {
	role, err := memberRole(ctx, tx, boardID, userID)
	if err != nil {
		return err
	}
	if role != "owner" && role != "editor" && role != "commenter" {
		return store.ErrForbidden
	}
	return nil
}
