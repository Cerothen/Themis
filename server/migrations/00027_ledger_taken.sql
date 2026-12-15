-- +goose Up
-- A guardian can take time away from a child's current window: ledger kind 'taken'.
-- No table references time_ledger, so it is rebuilt with the wider CHECK.
CREATE TABLE time_ledger_new (
    id          TEXT PRIMARY KEY,
    child_id    TEXT NOT NULL REFERENCES child(id) ON DELETE CASCADE,
    device_id   TEXT REFERENCES device(id) ON DELETE SET NULL,
    kind        TEXT NOT NULL CHECK (kind IN ('used', 'earned', 'banked', 'bank_spent', 'granted', 'expired', 'taken')),
    seconds     INTEGER NOT NULL CHECK (seconds >= 0),
    window_ref  TEXT,
    occurred_at TEXT NOT NULL,
    device_seq  INTEGER,
    UNIQUE (device_id, device_seq)
);
INSERT INTO time_ledger_new SELECT * FROM time_ledger;
DROP TABLE time_ledger;
ALTER TABLE time_ledger_new RENAME TO time_ledger;
CREATE INDEX time_ledger_child ON time_ledger(child_id, occurred_at);

-- +goose Down
DELETE FROM time_ledger WHERE kind = 'taken';
CREATE TABLE time_ledger_old (
    id          TEXT PRIMARY KEY,
    child_id    TEXT NOT NULL REFERENCES child(id) ON DELETE CASCADE,
    device_id   TEXT REFERENCES device(id) ON DELETE SET NULL,
    kind        TEXT NOT NULL CHECK (kind IN ('used', 'earned', 'banked', 'bank_spent', 'granted', 'expired')),
    seconds     INTEGER NOT NULL CHECK (seconds >= 0),
    window_ref  TEXT,
    occurred_at TEXT NOT NULL,
    device_seq  INTEGER,
    UNIQUE (device_id, device_seq)
);
INSERT INTO time_ledger_old SELECT * FROM time_ledger;
DROP TABLE time_ledger;
ALTER TABLE time_ledger_old RENAME TO time_ledger;
CREATE INDEX time_ledger_child ON time_ledger(child_id, occurred_at);
