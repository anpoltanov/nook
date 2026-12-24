package sqlite

import (
	"context"
	"database/sql"
	"strings"

	"github.com/anpoltanov/nook/internal/store"
)

func replaceCardAssignees(ctx context.Context, tx *sql.Tx, boardID, cardID int64, ids []int64) error {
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
	if len(clean) > 32 {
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
		query := `SELECT count(*) FROM board_members WHERE board_id = ? AND user_id IN (` + strings.Join(holders, ",") + `)`
		if err := tx.QueryRowContext(ctx, query, args...).Scan(&n); err != nil {
			return err
		}
		if n != len(clean) {
			return store.ErrNotFound
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM card_assignees WHERE card_id = ?`, cardID); err != nil {
		return err
	}
	for _, id := range clean {
		if _, err := tx.ExecContext(ctx, `INSERT INTO card_assignees (card_id, user_id) VALUES (?, ?)`, cardID, id); err != nil {
			return err
		}
	}
	return nil
}

func assigneesForCard(ctx context.Context, q queryer, cardID int64) ([]store.Member, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT u.id, u.username, u.display_name, COALESCE(bm.role, '')
		FROM card_assignees ca
		JOIN users u ON u.id = ca.user_id
		JOIN cards c ON c.id = ca.card_id
		LEFT JOIN board_members bm ON bm.board_id = c.board_id AND bm.user_id = u.id
		WHERE ca.card_id = ?
		ORDER BY u.display_name COLLATE NOCASE, u.id`, cardID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMembers(rows)
}

func attachAssignees(ctx context.Context, q queryer, boardID int64, columns []store.Column, archived []store.Card) error {
	rows, err := q.QueryContext(ctx, `
		SELECT ca.card_id, u.id, u.username, u.display_name, COALESCE(bm.role, '')
		FROM card_assignees ca
		JOIN users u ON u.id = ca.user_id
		JOIN cards c ON c.id = ca.card_id
		LEFT JOIN board_members bm ON bm.board_id = c.board_id AND bm.user_id = u.id
		WHERE c.board_id = ?
		ORDER BY u.display_name COLLATE NOCASE, u.id`, boardID)
	if err != nil {
		return err
	}
	defer rows.Close()
	byCard := map[int64][]store.Member{}
	for rows.Next() {
		var cardID int64
		var member store.Member
		if err := rows.Scan(&cardID, &member.UserID, &member.Username, &member.DisplayName, &member.Role); err != nil {
			return err
		}
		byCard[cardID] = append(byCard[cardID], member)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range columns {
		for j := range columns[i].Cards {
			columns[i].Cards[j].Assignees = membersOrEmpty(byCard[columns[i].Cards[j].ID])
		}
	}
	for i := range archived {
		archived[i].Assignees = membersOrEmpty(byCard[archived[i].ID])
	}
	return nil
}

func scanMembers(rows *sql.Rows) ([]store.Member, error) {
	out := []store.Member{}
	for rows.Next() {
		var member store.Member
		if err := rows.Scan(&member.UserID, &member.Username, &member.DisplayName, &member.Role); err != nil {
			return nil, err
		}
		out = append(out, member)
	}
	return out, rows.Err()
}

func membersOrEmpty(members []store.Member) []store.Member {
	if members == nil {
		return []store.Member{}
	}
	return members
}
