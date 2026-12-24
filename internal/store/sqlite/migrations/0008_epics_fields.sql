-- Epic links: one parent marked epic, children one step deep, possibly on another board.
-- Import later stores a Wekan parent id in parent_id.
ALTER TABLE cards ADD COLUMN parent_id INTEGER REFERENCES cards(id) ON DELETE SET NULL;
ALTER TABLE cards ADD COLUMN is_epic INTEGER NOT NULL DEFAULT 0 CHECK (is_epic IN (0, 1));

CREATE INDEX cards_parent_id ON cards(parent_id);

-- Board field definitions, valued on the card. Import later maps Wekan custom fields.
CREATE TABLE field_defs (
    id INTEGER PRIMARY KEY,
    board_id INTEGER NOT NULL REFERENCES boards(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('text', 'number', 'date', 'checkbox', 'select')),
    options_json TEXT NOT NULL DEFAULT '[]',
    position TEXT NOT NULL,
    UNIQUE (board_id, name COLLATE NOCASE)
);

CREATE INDEX field_defs_board ON field_defs(board_id, position, id);

CREATE TABLE field_values (
    card_id INTEGER NOT NULL REFERENCES cards(id) ON DELETE CASCADE,
    field_id INTEGER NOT NULL REFERENCES field_defs(id) ON DELETE CASCADE,
    value_json TEXT NOT NULL,
    PRIMARY KEY (card_id, field_id)
);
