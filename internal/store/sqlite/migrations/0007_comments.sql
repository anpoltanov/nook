-- Old pastel fills were too close together. Map each stored color onto the
-- more distinct palette. Tags created later must use the new fills.
UPDATE tags SET color = '#c4b5fd' WHERE color = '#e4e1f8';
UPDATE tags SET color = '#f5b5a8' WHERE color = '#f8e3df';
UPDATE tags SET color = '#9ed9b4' WHERE color = '#d9f0e4';
UPDATE tags SET color = '#efd27a' WHERE color = '#f8efd2';
UPDATE tags SET color = '#9ec9f2' WHERE color = '#d9e7f8';
UPDATE tags SET color = '#efb3dc' WHERE color = '#f6e1ef';
UPDATE tags SET color = '#8fd9d2' WHERE color = '#d7f1ee';
UPDATE tags SET color = '#f0c48a' WHERE color = '#f4e6d2';

CREATE TABLE comments (
    id INTEGER PRIMARY KEY,
    card_id INTEGER NOT NULL REFERENCES cards(id) ON DELETE CASCADE,
    user_id INTEGER NOT NULL REFERENCES users(id),
    body TEXT NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    external_ref TEXT
);

CREATE INDEX comments_card_id ON comments(card_id, id);
CREATE UNIQUE INDEX comments_external_ref ON comments(external_ref) WHERE external_ref IS NOT NULL;

-- unicode61 folds case. ё is folded to е in the indexed text, not in the stored comment.
CREATE VIRTUAL TABLE card_search USING fts5(
    title,
    body,
    comments,
    card_id UNINDEXED,
    board_id UNINDEXED,
    tokenize = 'unicode61'
);
