package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/anpoltanov/nook/internal/store"
)

func (db *DB) CreateAPIToken(ctx context.Context, in store.NewAPIToken) (store.APIToken, error) {
	var tok store.APIToken
	err := db.tx(ctx, func(tx *sql.Tx) error {
		if err := sameAuthVersion(ctx, tx, in.UserID, in.AuthVersion); err != nil {
			return err
		}
		now := formatTime(time.Now())
		row := tx.QueryRowContext(ctx, `
			INSERT INTO api_tokens (user_id, name, prefix, token_hash, created_at)
			VALUES (?, ?, ?, ?, ?)
			RETURNING id, user_id, name, prefix, created_at, last_used_at`,
			in.UserID, in.Name, in.Prefix, in.TokenHash, now,
		)
		scanned, err := scanToken(row)
		if isUnique(err) {
			return store.ErrConflict
		}
		if err != nil {
			return err
		}
		tok = scanned
		return nil
	})
	return tok, err
}

func (db *DB) ListAPITokens(ctx context.Context, userID int64) ([]store.APIToken, error) {
	rows, err := db.sql.QueryContext(ctx, `
		SELECT id, user_id, name, prefix, created_at, last_used_at
		FROM api_tokens WHERE user_id = ? ORDER BY id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []store.APIToken{}
	for rows.Next() {
		tok, err := scanToken(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, tok)
	}
	return out, rows.Err()
}

func (db *DB) LookupAPIToken(ctx context.Context, tokenHash string) (store.APIToken, store.User, error) {
	row := db.sql.QueryRowContext(ctx, `
		SELECT t.id, t.user_id, t.name, t.prefix, t.created_at, t.last_used_at,
			u.id, u.username, u.display_name, u.email, u.locale, u.timezone, u.theme,
			u.is_admin, u.disabled, u.auth_version, u.created_at, u.updated_at
		FROM api_tokens t
		JOIN users u ON u.id = t.user_id
		WHERE t.token_hash = ?`, tokenHash)
	var tok store.APIToken
	var created string
	var last sql.NullString
	var u store.User
	var admin, disabled int
	var ucreated, uupdated string
	err := row.Scan(
		&tok.ID, &tok.UserID, &tok.Name, &tok.Prefix, &created, &last,
		&u.ID, &u.Username, &u.DisplayName, &u.Email, &u.Locale, &u.Timezone, &u.Theme,
		&admin, &disabled, &u.AuthVersion, &ucreated, &uupdated,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return store.APIToken{}, store.User{}, store.ErrNotFound
	}
	if err != nil {
		return store.APIToken{}, store.User{}, err
	}
	var perr error
	if tok.CreatedAt, perr = parseTime(created); perr != nil {
		return store.APIToken{}, store.User{}, perr
	}
	if last.Valid {
		t, err := parseTime(last.String)
		if err != nil {
			return store.APIToken{}, store.User{}, err
		}
		tok.LastUsedAt = &t
	}
	u.IsAdmin = admin == 1
	u.Disabled = disabled == 1
	if u.CreatedAt, perr = parseTime(ucreated); perr != nil {
		return store.APIToken{}, store.User{}, perr
	}
	if u.UpdatedAt, perr = parseTime(uupdated); perr != nil {
		return store.APIToken{}, store.User{}, perr
	}
	if u.Disabled {
		return store.APIToken{}, store.User{}, store.ErrDisabled
	}
	return tok, u, nil
}

func (db *DB) RevokeAPIToken(ctx context.Context, userID, id int64) error {
	res, err := db.sql.ExecContext(ctx, `DELETE FROM api_tokens WHERE id = ? AND user_id = ?`, id, userID)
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
}

func (db *DB) TouchAPIToken(ctx context.Context, id int64, seen time.Time) error {
	_, err := db.sql.ExecContext(ctx, `UPDATE api_tokens SET last_used_at = ? WHERE id = ?`, formatTime(seen), id)
	return err
}

func scanToken(row scanner) (store.APIToken, error) {
	var tok store.APIToken
	var created string
	var last sql.NullString
	if err := row.Scan(&tok.ID, &tok.UserID, &tok.Name, &tok.Prefix, &created, &last); err != nil {
		return store.APIToken{}, err
	}
	var err error
	if tok.CreatedAt, err = parseTime(created); err != nil {
		return store.APIToken{}, err
	}
	if last.Valid {
		t, err := parseTime(last.String)
		if err != nil {
			return store.APIToken{}, err
		}
		tok.LastUsedAt = &t
	}
	return tok, nil
}
