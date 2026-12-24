package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/anpoltanov/nook/internal/store"
)

func (db *DB) ListComments(ctx context.Context, userID, cardID int64) ([]store.Comment, error) {
	var out []store.Comment
	err := db.tx(ctx, func(tx *sql.Tx) error {
		boardID, err := cardBoard(ctx, tx, cardID)
		if err != nil {
			return err
		}
		if _, err := memberRole(ctx, tx, boardID, userID); err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, `
			SELECT c.id, c.card_id, c.user_id, u.username, u.display_name, c.body, c.created_at, c.updated_at, COALESCE(c.external_ref, '')
			FROM comments c
			JOIN users u ON u.id = c.user_id
			WHERE c.card_id = ?
			ORDER BY c.id DESC`, cardID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			comment, err := scanComment(rows, boardID)
			if err != nil {
				return err
			}
			out = append(out, comment)
		}
		return rows.Err()
	})
	if out == nil {
		out = []store.Comment{}
	}
	return out, err
}

func (db *DB) CreateComment(ctx context.Context, actor store.Actor, cardID int64, body string) (store.Comment, int64, error) {
	body, err := cleanComment(body)
	if err != nil {
		return store.Comment{}, 0, err
	}
	var out store.Comment
	var version int64
	err = db.tx(ctx, func(tx *sql.Tx) error {
		boardID, err := cardBoard(ctx, tx, cardID)
		if err != nil {
			return err
		}
		if err := requireCommenterRole(ctx, tx, boardID, actor.UserID); err != nil {
			return err
		}
		now := formatTime(time.Now())
		var id int64
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO comments (card_id, user_id, body, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?)
			RETURNING id`, cardID, actor.UserID, body, now, now).Scan(&id); err != nil {
			return err
		}
		if err := indexCard(ctx, tx, cardID); err != nil {
			return err
		}
		out, err = loadComment(ctx, tx, id)
		if err != nil {
			return err
		}
		version, err = bumpBoard(ctx, tx, boardID)
		if err != nil {
			return err
		}
		return writeAudit(ctx, tx, actor, "create_comment", &cardID)
	})
	return out, version, err
}

func (db *DB) UpdateComment(ctx context.Context, actor store.Actor, commentID int64, body string) (store.Comment, int64, error) {
	body, err := cleanComment(body)
	if err != nil {
		return store.Comment{}, 0, err
	}
	var out store.Comment
	var version int64
	err = db.tx(ctx, func(tx *sql.Tx) error {
		current, err := loadComment(ctx, tx, commentID)
		if err != nil {
			return err
		}
		if err := requireCommenterRole(ctx, tx, current.BoardID, actor.UserID); err != nil {
			return err
		}
		if current.UserID != actor.UserID {
			return store.ErrForbidden
		}
		now := formatTime(time.Now())
		if _, err := tx.ExecContext(ctx, `UPDATE comments SET body = ?, updated_at = ? WHERE id = ?`, body, now, commentID); err != nil {
			return err
		}
		if err := indexCard(ctx, tx, current.CardID); err != nil {
			return err
		}
		out, err = loadComment(ctx, tx, commentID)
		if err != nil {
			return err
		}
		version, err = bumpBoard(ctx, tx, current.BoardID)
		if err != nil {
			return err
		}
		cardID := current.CardID
		return writeAudit(ctx, tx, actor, "update_comment", &cardID)
	})
	return out, version, err
}

func (db *DB) DeleteComment(ctx context.Context, actor store.Actor, commentID int64) (int64, int64, error) {
	if err := refuseToken(actor); err != nil {
		return 0, 0, err
	}
	var boardID, version int64
	err := db.tx(ctx, func(tx *sql.Tx) error {
		current, err := loadComment(ctx, tx, commentID)
		if err != nil {
			return err
		}
		boardID = current.BoardID
		role, err := memberRole(ctx, tx, boardID, actor.UserID)
		if err != nil {
			return err
		}
		if current.UserID != actor.UserID && role != "owner" {
			return store.ErrForbidden
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM comments WHERE id = ?`, commentID); err != nil {
			return err
		}
		if err := indexCard(ctx, tx, current.CardID); err != nil {
			return err
		}
		version, err = bumpBoard(ctx, tx, boardID)
		if err != nil {
			return err
		}
		cardID := current.CardID
		return writeAudit(ctx, tx, actor, "delete_comment", &cardID)
	})
	return boardID, version, err
}

func cleanComment(body string) (string, error) {
	body = strings.TrimSpace(body)
	if body == "" || utf8.RuneCountInString(body) > 100_000 {
		return "", store.ErrValidation
	}
	return body, nil
}

func loadComment(ctx context.Context, tx *sql.Tx, id int64) (store.Comment, error) {
	row := tx.QueryRowContext(ctx, `
		SELECT c.id, c.card_id, card.board_id, c.user_id, u.username, u.display_name, c.body, c.created_at, c.updated_at, COALESCE(c.external_ref, '')
		FROM comments c
		JOIN cards card ON card.id = c.card_id
		JOIN users u ON u.id = c.user_id
		WHERE c.id = ?`, id)
	var comment store.Comment
	var created, updated string
	err := row.Scan(&comment.ID, &comment.CardID, &comment.BoardID, &comment.UserID, &comment.Username, &comment.DisplayName, &comment.Body, &created, &updated, &comment.ExternalRef)
	if errors.Is(err, sql.ErrNoRows) {
		return store.Comment{}, store.ErrNotFound
	}
	if err != nil {
		return store.Comment{}, err
	}
	comment.CreatedAt, err = parseTime(created)
	if err != nil {
		return store.Comment{}, err
	}
	comment.UpdatedAt, err = parseTime(updated)
	return comment, err
}

type commentScanner interface {
	Scan(dest ...any) error
}

func scanComment(row commentScanner, boardID int64) (store.Comment, error) {
	var comment store.Comment
	var created, updated string
	if err := row.Scan(&comment.ID, &comment.CardID, &comment.UserID, &comment.Username, &comment.DisplayName, &comment.Body, &created, &updated, &comment.ExternalRef); err != nil {
		return store.Comment{}, err
	}
	comment.BoardID = boardID
	var err error
	comment.CreatedAt, err = parseTime(created)
	if err != nil {
		return store.Comment{}, err
	}
	comment.UpdatedAt, err = parseTime(updated)
	return comment, err
}
