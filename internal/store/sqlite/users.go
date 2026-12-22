package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/anpoltanov/nook/internal/store"
)

func (db *DB) CreateUser(ctx context.Context, in store.NewUser) (store.User, error) {
	return db.insertUser(ctx, in, false)
}

func (db *DB) CreateFirstUser(ctx context.Context, in store.NewUser) (store.User, error) {
	return db.insertUser(ctx, in, true)
}

func (db *DB) insertUser(ctx context.Context, in store.NewUser, firstOnly bool) (store.User, error) {
	var out store.User
	err := db.tx(ctx, func(tx *sql.Tx) error {
		if firstOnly {
			var n int
			if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM users`).Scan(&n); err != nil {
				return err
			}
			if n > 0 {
				return store.ErrConflict
			}
		}
		user, err := insertUserRow(ctx, tx, in)
		if err != nil {
			return err
		}
		out = user
		return nil
	})
	if isUnique(err) {
		return store.User{}, store.ErrConflict
	}
	return out, err
}

func insertUserRow(ctx context.Context, tx *sql.Tx, in store.NewUser) (store.User, error) {
	now := formatTime(time.Now())
	theme := in.Theme
	if theme == "" {
		theme = "auto"
	}
	locale := in.Locale
	if locale == "" {
		locale = "en"
	}
	zone := in.Timezone
	if zone == "" {
		zone = "UTC"
	}
	row := tx.QueryRowContext(ctx, `
		INSERT INTO users (
			username, display_name, email, password_hash, locale, timezone, theme,
			is_admin, disabled, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0, ?, ?)
		RETURNING id, username, display_name, email, locale, timezone, theme,
			is_admin, disabled, auth_version, created_at, updated_at`,
		in.Username, in.DisplayName, in.Email, in.PasswordHash, locale, zone, theme,
		boolInt(in.IsAdmin), now, now,
	)
	user, err := scanUser(row, false)
	if err != nil {
		return store.User{}, err
	}
	return user, nil
}

func (db *DB) UserByID(ctx context.Context, id int64) (store.User, error) {
	row := db.sql.QueryRowContext(ctx, userSelect+` WHERE id = ?`, id)
	return scanUserErr(row, false)
}

func (db *DB) UserByUsername(ctx context.Context, username string) (store.User, error) {
	row := db.sql.QueryRowContext(ctx, userSelectHash+` WHERE username = ?`, username)
	return scanUserErr(row, true)
}

func (db *DB) CountUsers(ctx context.Context) (int, error) {
	var n int
	err := db.sql.QueryRowContext(ctx, `SELECT count(*) FROM users`).Scan(&n)
	return n, err
}

func (db *DB) ListUsers(ctx context.Context) ([]store.User, error) {
	rows, err := db.sql.QueryContext(ctx, userSelect+` ORDER BY username`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []store.User
	for rows.Next() {
		u, err := scanUser(rows, false)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	if out == nil {
		out = []store.User{}
	}
	return out, rows.Err()
}

func (db *DB) UpdateUser(ctx context.Context, id int64, patch store.UserPatch) (store.User, error) {
	var out store.User
	err := db.tx(ctx, func(tx *sql.Tx) error {
		current, err := scanUserErr(tx.QueryRowContext(ctx, userSelect+` WHERE id = ?`, id), false)
		if err != nil {
			return err
		}
		isAdmin := current.IsAdmin
		disabled := current.Disabled
		if patch.IsAdmin != nil {
			isAdmin = *patch.IsAdmin
		}
		if patch.Disabled != nil {
			disabled = *patch.Disabled
		}
		founding, err := foundingID(ctx, tx)
		if err != nil {
			return err
		}
		demote := patch.IsAdmin != nil && !*patch.IsAdmin
		disable := patch.Disabled != nil && *patch.Disabled
		if id == founding && (demote || disable) {
			return store.ErrFirstAdmin
		}
		if current.IsAdmin && !current.Disabled && (!isAdmin || disabled) {
			var others int
			if err := tx.QueryRowContext(ctx, `
				SELECT count(*) FROM users
				WHERE is_admin = 1 AND disabled = 0 AND id <> ?`, id).Scan(&others); err != nil {
				return err
			}
			if others == 0 {
				return store.ErrLastAdmin
			}
		}
		sets := []string{"updated_at = ?"}
		args := []any{formatTime(time.Now())}
		if patch.DisplayName != nil {
			sets = append(sets, "display_name = ?")
			args = append(args, *patch.DisplayName)
		}
		if patch.Email != nil {
			sets = append(sets, "email = ?")
			args = append(args, *patch.Email)
		}
		if patch.Locale != nil {
			sets = append(sets, "locale = ?")
			args = append(args, *patch.Locale)
		}
		if patch.Timezone != nil {
			sets = append(sets, "timezone = ?")
			args = append(args, *patch.Timezone)
		}
		if patch.Theme != nil {
			sets = append(sets, "theme = ?")
			args = append(args, *patch.Theme)
		}
		if patch.IsAdmin != nil {
			sets = append(sets, "is_admin = ?")
			args = append(args, boolInt(*patch.IsAdmin))
		}
		if patch.Disabled != nil {
			sets = append(sets, "disabled = ?")
			args = append(args, boolInt(*patch.Disabled))
		}
		args = append(args, id)
		res, err := tx.ExecContext(ctx, `UPDATE users SET `+strings.Join(sets, ", ")+` WHERE id = ?`, args...)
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
		out, err = scanUserErr(tx.QueryRowContext(ctx, userSelect+` WHERE id = ?`, id), false)
		return err
	})
	return out, err
}

func (db *DB) DeleteUser(ctx context.Context, actor store.Actor, id int64) error {
	return db.tx(ctx, func(tx *sql.Tx) error {
		if _, err := scanUserErr(tx.QueryRowContext(ctx, userSelect+` WHERE id = ?`, id), false); err != nil {
			return err
		}
		founding, err := foundingID(ctx, tx)
		if err != nil {
			return err
		}
		if id == founding {
			return store.ErrFirstAdmin
		}
		var admins int
		if err := tx.QueryRowContext(ctx, `
			SELECT count(*) FROM users
			WHERE is_admin = 1 AND disabled = 0 AND id <> ?`, id).Scan(&admins); err != nil {
			return err
		}
		var selfAdmin, selfDisabled int
		if err := tx.QueryRowContext(ctx, `
			SELECT is_admin, disabled FROM users WHERE id = ?`, id).Scan(&selfAdmin, &selfDisabled); err != nil {
			return err
		}
		if selfAdmin == 1 && selfDisabled == 0 && admins == 0 {
			return store.ErrLastAdmin
		}
		var sole int
		if err := tx.QueryRowContext(ctx, `
			SELECT count(*) FROM board_members mine
			WHERE mine.user_id = ? AND mine.role = 'owner'
			AND (
				SELECT count(*) FROM board_members other
				WHERE other.board_id = mine.board_id AND other.role = 'owner' AND other.user_id <> mine.user_id
			) = 0`, id).Scan(&sole); err != nil {
			return err
		}
		if sole > 0 {
			return store.ErrLastOwner
		}
		keeper := actor.UserID
		if keeper == 0 || keeper == id {
			var other sql.NullInt64
			if err := tx.QueryRowContext(ctx, `SELECT MIN(id) FROM users WHERE id <> ?`, id).Scan(&other); err != nil {
				return err
			}
			if !other.Valid {
				return store.ErrLastAdmin
			}
			keeper = other.Int64
		}
		if _, err := tx.ExecContext(ctx, `UPDATE cards SET created_by = ? WHERE created_by = ?`, keeper, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE comments SET user_id = ? WHERE user_id = ?`, keeper, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE audit SET user_id = ? WHERE user_id = ?`, keeper, id); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, id)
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

func foundingID(ctx context.Context, tx *sql.Tx) (int64, error) {
	var id sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT MIN(id) FROM users`).Scan(&id); err != nil {
		return 0, err
	}
	if !id.Valid {
		return 0, nil
	}
	return id.Int64, nil
}

func (db *DB) ReplacePassword(ctx context.Context, userID int64, hash, keepSessionHash string) error {
	return db.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `
			UPDATE users SET password_hash = ?, updated_at = ? WHERE id = ?`,
			hash, formatTime(time.Now()), userID)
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
		if keepSessionHash == "" {
			if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, userID); err != nil {
				return err
			}
		} else if _, err := tx.ExecContext(ctx, `
			DELETE FROM sessions WHERE user_id = ? AND token_hash <> ?`, userID, keepSessionHash); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `DELETE FROM api_tokens WHERE user_id = ?`, userID); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE users SET auth_version = auth_version + 1 WHERE id = ?`, userID)
		return err
	})
}

func (db *DB) SetPasswordHash(ctx context.Context, id int64, hash string) error {
	res, err := db.sql.ExecContext(ctx, `
		UPDATE users SET password_hash = ?, updated_at = ? WHERE id = ?`,
		hash, formatTime(time.Now()), id)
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

const userCols = `id, username, display_name, email, locale, timezone, theme, is_admin, disabled, auth_version, created_at, updated_at`

const userSelect = `SELECT ` + userCols + ` FROM users`

const userSelectHash = `SELECT ` + userCols + `, password_hash FROM users`

type scanner interface {
	Scan(dest ...any) error
}

func scanUser(row scanner, withHash bool) (store.User, error) {
	var u store.User
	var admin, disabled int
	var created, updated string
	dest := []any{
		&u.ID, &u.Username, &u.DisplayName, &u.Email, &u.Locale, &u.Timezone, &u.Theme,
		&admin, &disabled, &u.AuthVersion, &created, &updated,
	}
	if withHash {
		dest = append(dest, &u.PasswordHash)
	}
	if err := row.Scan(dest...); err != nil {
		return store.User{}, err
	}
	u.IsAdmin = admin == 1
	u.Disabled = disabled == 1
	var err error
	if u.CreatedAt, err = parseTime(created); err != nil {
		return store.User{}, fmt.Errorf("user created_at: %w", err)
	}
	if u.UpdatedAt, err = parseTime(updated); err != nil {
		return store.User{}, fmt.Errorf("user updated_at: %w", err)
	}
	return u, nil
}

func scanUserErr(row scanner, withHash bool) (store.User, error) {
	u, err := scanUser(row, withHash)
	if errors.Is(err, sql.ErrNoRows) {
		return store.User{}, store.ErrNotFound
	}
	return u, err
}

func sameAuthVersion(ctx context.Context, tx *sql.Tx, userID, want int64) error {
	var got int64
	err := tx.QueryRowContext(ctx, `SELECT auth_version FROM users WHERE id = ?`, userID).Scan(&got)
	if errors.Is(err, sql.ErrNoRows) {
		return store.ErrNotFound
	}
	if err != nil {
		return err
	}
	if got != want {
		return store.ErrConflict
	}
	return nil
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func isUnique(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed")
}

func (db *DB) tx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := db.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}
