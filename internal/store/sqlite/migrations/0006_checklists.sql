CREATE TABLE checklists (
    id INTEGER PRIMARY KEY,
    card_id INTEGER NOT NULL REFERENCES cards(id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    position TEXT NOT NULL
);

CREATE INDEX checklists_card_id ON checklists(card_id, position);

CREATE TABLE checklist_items (
    id INTEGER PRIMARY KEY,
    checklist_id INTEGER NOT NULL REFERENCES checklists(id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    done INTEGER NOT NULL DEFAULT 0 CHECK (done IN (0, 1)),
    position TEXT NOT NULL
);

CREATE INDEX checklist_items_checklist_id ON checklist_items(checklist_id, position);
