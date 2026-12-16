package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/anpoltanov/nook/internal/store"
)

func (db *DB) CreateSession(ctx context.Context, in store.NewSession) error {
	return db.tx(ctx, func(tx *sql.Tx) error {
		if err := sameAuthVersion(ctx, tx, in.UserID, in.AuthVersion); err != nil {
			return err
		}
		now := formatTime(time.Now())
		_, err := tx.ExecContext(ctx, `
			INSERT INTO sessions (token_hash, user_id, csrf, created_at, expires_at, last_seen_at)
			VALUES (?, ?, ?, ?, ?, ?)`,
			in.TokenHash, in.UserID, in.CSRF, now, formatTime(in.ExpiresAt), now,
		)
		if isUnique(err) {
			return store.ErrConflict
		}
		return err
	})
}

func (db *DB) LookupSession(ctx context.Context, tokenHash string) (store.Session, store.User, error) {
	row := db.sql.QueryRowContext(ctx, `
		SELECT s.token_hash, s.user_id, s.csrf, s.created_at, s.expires_at, s.last_seen_at,
			u.id, u.username, u.display_name, u.email, u.locale, u.timezone, u.theme,
			u.is_admin, u.disabled, u.auth_version, u.created_at, u.updated_at
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ?`, tokenHash)
	var sess store.Session
	var created, expires, seen string
	var u store.User
	var admin, disabled int
	var ucreated, uupdated string
	err := row.Scan(
		&sess.TokenHash, &sess.UserID, &sess.CSRF, &created, &expires, &seen,
		&u.ID, &u.Username, &u.DisplayName, &u.Email, &u.Locale, &u.Timezone, &u.Theme,
		&admin, &disabled, &u.AuthVersion, &ucreated, &uupdated,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return store.Session{}, store.User{}, store.ErrNotFound
	}
	if err != nil {
		return store.Session{}, store.User{}, err
	}
	var perr error
	if sess.CreatedAt, perr = parseTime(created); perr != nil {
		return store.Session{}, store.User{}, perr
	}
	if sess.ExpiresAt, perr = parseTime(expires); perr != nil {
		return store.Session{}, store.User{}, perr
	}
	if sess.LastSeenAt, perr = parseTime(seen); perr != nil {
		return store.Session{}, store.User{}, perr
	}
	u.IsAdmin = admin == 1
	u.Disabled = disabled == 1
	if u.CreatedAt, perr = parseTime(ucreated); perr != nil {
		return store.Session{}, store.User{}, perr
	}
	if u.UpdatedAt, perr = parseTime(uupdated); perr != nil {
		return store.Session{}, store.User{}, perr
	}
	if !sess.ExpiresAt.After(time.Now()) {
		_, _ = db.sql.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, tokenHash)
		return store.Session{}, store.User{}, store.ErrNotFound
	}
	if u.Disabled {
		return store.Session{}, store.User{}, store.ErrDisabled
	}
	return sess, u, nil
}

func (db *DB) DeleteSession(ctx context.Context, tokenHash string) error {
	_, err := db.sql.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, tokenHash)
	return err
}

func (db *DB) TouchSession(ctx context.Context, tokenHash string, seen, expires time.Time) error {
	_, err := db.sql.ExecContext(ctx, `
		UPDATE sessions SET last_seen_at = ?, expires_at = ? WHERE token_hash = ?`,
		formatTime(seen), formatTime(expires), tokenHash,
	)
	return err
}

func (db *DB) DeleteExpiredSessions(ctx context.Context, now time.Time) error {
	_, err := db.sql.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ?`, formatTime(now))
	return err
}
