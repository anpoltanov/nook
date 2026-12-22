package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/anpoltanov/nook/internal/store"
)

func (db *DB) CreateField(ctx context.Context, actor store.Actor, boardID int64, name, kind string, options []string) (store.FieldDef, int64, error) {
	name, err := cleanLabel(name, 80)
	if err != nil {
		return store.FieldDef{}, 0, err
	}
	if !store.AllowedFieldKind(kind) {
		return store.FieldDef{}, 0, store.ErrValidation
	}
	options, err = cleanOptions(kind, options)
	if err != nil {
		return store.FieldDef{}, 0, err
	}
	raw, err := json.Marshal(options)
	if err != nil {
		return store.FieldDef{}, 0, err
	}
	var out store.FieldDef
	var version int64
	err = db.tx(ctx, func(tx *sql.Tx) error {
		if err := requireEditor(ctx, tx, boardID, actor.UserID); err != nil {
			return err
		}
		prev, err := lastPosition(ctx, tx, `SELECT position FROM field_defs WHERE board_id = ? ORDER BY position DESC LIMIT 1`, boardID)
		if err != nil {
			return err
		}
		pos, err := between(prev, "")
		if err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO field_defs (board_id, name, kind, options_json, position)
			VALUES (?, ?, ?, ?, ?) RETURNING id`,
			boardID, name, kind, string(raw), pos).Scan(&out.ID); err != nil {
			if isUnique(err) {
				return store.ErrConflict
			}
			return err
		}
		out.BoardID = boardID
		out.Name = name
		out.Kind = kind
		out.Options = options
		out.Position = pos
		version, err = bumpBoard(ctx, tx, boardID)
		if err != nil {
			return err
		}
		return writeAudit(ctx, tx, actor, "create_field", nil)
	})
	return out, version, err
}

func (db *DB) UpdateField(ctx context.Context, actor store.Actor, fieldID int64, name *string, options []string) (store.FieldDef, int64, error) {
	var out store.FieldDef
	var version int64
	err := db.tx(ctx, func(tx *sql.Tx) error {
		current, err := loadField(ctx, tx, fieldID)
		if err != nil {
			return err
		}
		if err := requireEditor(ctx, tx, current.BoardID, actor.UserID); err != nil {
			return err
		}
		if name != nil {
			cleaned, err := cleanLabel(*name, 80)
			if err != nil {
				return err
			}
			current.Name = cleaned
		}
		if options != nil {
			cleaned, err := cleanOptions(current.Kind, options)
			if err != nil {
				return err
			}
			current.Options = cleaned
		}
		raw, err := json.Marshal(current.Options)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE field_defs SET name = ?, options_json = ? WHERE id = ?`,
			current.Name, string(raw), fieldID); err != nil {
			if isUnique(err) {
				return store.ErrConflict
			}
			return err
		}
		out = current
		version, err = bumpBoard(ctx, tx, current.BoardID)
		if err != nil {
			return err
		}
		return writeAudit(ctx, tx, actor, "update_field", nil)
	})
	return out, version, err
}

func (db *DB) DeleteField(ctx context.Context, actor store.Actor, fieldID int64) (int64, int64, error) {
	if err := refuseToken(actor); err != nil {
		return 0, 0, err
	}
	var boardID, version int64
	err := db.tx(ctx, func(tx *sql.Tx) error {
		current, err := loadField(ctx, tx, fieldID)
		if err != nil {
			return err
		}
		if err := requireEditor(ctx, tx, current.BoardID, actor.UserID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM field_defs WHERE id = ?`, fieldID); err != nil {
			return err
		}
		boardID = current.BoardID
		version, err = bumpBoard(ctx, tx, boardID)
		if err != nil {
			return err
		}
		return writeAudit(ctx, tx, actor, "delete_field", nil)
	})
	return boardID, version, err
}

func loadField(ctx context.Context, tx *sql.Tx, fieldID int64) (store.FieldDef, error) {
	var def store.FieldDef
	var raw string
	err := tx.QueryRowContext(ctx, `
		SELECT id, board_id, name, kind, options_json, position FROM field_defs WHERE id = ?`, fieldID).
		Scan(&def.ID, &def.BoardID, &def.Name, &def.Kind, &raw, &def.Position)
	if errors.Is(err, sql.ErrNoRows) {
		return store.FieldDef{}, store.ErrNotFound
	}
	if err != nil {
		return store.FieldDef{}, err
	}
	def.Options, err = decodeOptions(raw)
	return def, err
}

func loadBoardFields(ctx context.Context, q queryer, boardID int64) ([]store.FieldDef, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT id, board_id, name, kind, options_json, position
		FROM field_defs WHERE board_id = ? ORDER BY position, id`, boardID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []store.FieldDef{}
	for rows.Next() {
		var def store.FieldDef
		var raw string
		if err := rows.Scan(&def.ID, &def.BoardID, &def.Name, &def.Kind, &raw, &def.Position); err != nil {
			return nil, err
		}
		def.Options, err = decodeOptions(raw)
		if err != nil {
			return nil, err
		}
		out = append(out, def)
	}
	return out, rows.Err()
}

func attachFields(ctx context.Context, q queryer, boardID int64, columns []store.Column, archived []store.Card) error {
	byCard, err := fieldValuesByCard(ctx, q, boardID)
	if err != nil {
		return err
	}
	for i := range columns {
		for j := range columns[i].Cards {
			columns[i].Cards[j].Fields = valuesOrEmpty(byCard[columns[i].Cards[j].ID])
		}
	}
	for i := range archived {
		archived[i].Fields = valuesOrEmpty(byCard[archived[i].ID])
	}
	return nil
}

func fieldValuesByCard(ctx context.Context, q queryer, boardID int64) (map[int64][]store.FieldValue, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT v.card_id, v.field_id, v.value_json
		FROM field_values v
		JOIN field_defs d ON d.id = v.field_id
		WHERE d.board_id = ?
		ORDER BY d.position, d.id`, boardID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64][]store.FieldValue{}
	for rows.Next() {
		var cardID, fieldID int64
		var raw string
		if err := rows.Scan(&cardID, &fieldID, &raw); err != nil {
			return nil, err
		}
		var value any
		if err := json.Unmarshal([]byte(raw), &value); err != nil {
			return nil, err
		}
		out[cardID] = append(out[cardID], store.FieldValue{FieldID: fieldID, Value: value})
	}
	return out, rows.Err()
}

func fieldsForCard(ctx context.Context, q queryer, cardID int64) ([]store.FieldValue, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT v.field_id, v.value_json
		FROM field_values v
		JOIN field_defs d ON d.id = v.field_id
		WHERE v.card_id = ?
		ORDER BY d.position, d.id`, cardID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []store.FieldValue{}
	for rows.Next() {
		var fieldID int64
		var raw string
		if err := rows.Scan(&fieldID, &raw); err != nil {
			return nil, err
		}
		var value any
		if err := json.Unmarshal([]byte(raw), &value); err != nil {
			return nil, err
		}
		out = append(out, store.FieldValue{FieldID: fieldID, Value: value})
	}
	return out, rows.Err()
}

func replaceFieldValues(ctx context.Context, tx *sql.Tx, boardID, cardID int64, values []store.FieldValue) error {
	defs, err := loadBoardFields(ctx, tx, boardID)
	if err != nil {
		return err
	}
	byID := map[int64]store.FieldDef{}
	for _, def := range defs {
		byID[def.ID] = def
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM field_values WHERE card_id = ?`, cardID); err != nil {
		return err
	}
	for _, item := range values {
		def, ok := byID[item.FieldID]
		if !ok {
			return store.ErrNotFound
		}
		raw, skip, err := encodeFieldValue(def, item.Value)
		if err != nil {
			return err
		}
		if skip {
			continue
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO field_values (card_id, field_id, value_json) VALUES (?, ?, ?)`,
			cardID, item.FieldID, raw); err != nil {
			return err
		}
	}
	return nil
}

func encodeFieldValue(def store.FieldDef, value any) (string, bool, error) {
	if value == nil {
		return "", true, nil
	}
	switch def.Kind {
	case "text":
		s, ok := value.(string)
		if !ok {
			return "", false, store.ErrValidation
		}
		s = strings.TrimSpace(s)
		if s == "" {
			return "", true, nil
		}
		if utf8.RuneCountInString(s) > 4000 {
			return "", false, store.ErrValidation
		}
		raw, err := json.Marshal(s)
		return string(raw), false, err
	case "number":
		n, ok := asNumber(value)
		if !ok {
			return "", false, store.ErrValidation
		}
		raw, err := json.Marshal(n)
		return string(raw), false, err
	case "date":
		s, ok := value.(string)
		if !ok {
			return "", false, store.ErrValidation
		}
		s = strings.TrimSpace(s)
		if s == "" {
			return "", true, nil
		}
		if _, err := time.Parse("2006-01-02", s); err != nil {
			return "", false, store.ErrValidation
		}
		raw, err := json.Marshal(s)
		return string(raw), false, err
	case "checkbox":
		b, ok := value.(bool)
		if !ok {
			return "", false, store.ErrValidation
		}
		raw, err := json.Marshal(b)
		return string(raw), false, err
	case "select":
		s, ok := value.(string)
		if !ok {
			return "", false, store.ErrValidation
		}
		s = strings.TrimSpace(s)
		if s == "" {
			return "", true, nil
		}
		allowed := false
		for _, opt := range def.Options {
			if opt == s {
				allowed = true
				break
			}
		}
		if !allowed {
			return "", false, store.ErrValidation
		}
		raw, err := json.Marshal(s)
		return string(raw), false, err
	default:
		return "", false, store.ErrValidation
	}
}

func asNumber(value any) (float64, bool) {
	switch n := value.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(n), 64)
		return f, err == nil
	default:
		return 0, false
	}
}

func cleanOptions(kind string, options []string) ([]string, error) {
	if kind != "select" {
		if len(options) > 0 {
			return nil, store.ErrValidation
		}
		return []string{}, nil
	}
	if len(options) == 0 {
		return nil, store.ErrValidation
	}
	out := make([]string, 0, len(options))
	seen := map[string]struct{}{}
	for _, opt := range options {
		item, err := cleanLabel(opt, 80)
		if err != nil {
			return nil, err
		}
		key := strings.ToLower(item)
		if _, ok := seen[key]; ok {
			return nil, store.ErrConflict
		}
		seen[key] = struct{}{}
		out = append(out, item)
	}
	return out, nil
}

func decodeOptions(raw string) ([]string, error) {
	if raw == "" {
		return []string{}, nil
	}
	var out []string
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []string{}
	}
	return out, nil
}

func valuesOrEmpty(values []store.FieldValue) []store.FieldValue {
	if values == nil {
		return []store.FieldValue{}
	}
	return values
}
