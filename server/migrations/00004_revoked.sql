-- +goose Up
-- A round whose result doesn't count: the child only clicked through (docs/spec/earning.md).
ALTER TABLE custom_game_session ADD COLUMN revoked INTEGER NOT NULL DEFAULT 0 CHECK (revoked IN (0, 1));

-- Two more kinds: revoked takes earned time back from the bank, revoked_window from its window.
CREATE TABLE time_ledger_new (
    id          TEXT PRIMARY KEY,
    child_id    TEXT NOT NULL REFERENCES child(id) ON DELETE CASCADE,
    device_id   TEXT REFERENCES device(id) ON DELETE SET NULL,
    kind        TEXT NOT NULL CHECK (kind IN ('used', 'earned', 'banked', 'bank_spent', 'granted', 'expired', 'taken', 'chore', 'revoked', 'revoked_window')),
    seconds     INTEGER NOT NULL CHECK (seconds >= 0),
    window_ref  TEXT,
    occurred_at TEXT NOT NULL,
    device_seq  INTEGER,
    created_by  TEXT REFERENCES user(id) ON DELETE SET NULL,
    UNIQUE (device_id, device_seq)
);
INSERT INTO time_ledger_new (id, child_id, device_id, kind, seconds, window_ref, occurred_at, device_seq, created_by)
    SELECT id, child_id, device_id, kind, seconds, window_ref, occurred_at, device_seq, created_by FROM time_ledger;
DROP TABLE time_ledger;
ALTER TABLE time_ledger_new RENAME TO time_ledger;
CREATE INDEX time_ledger_child ON time_ledger (child_id, occurred_at);

-- +goose Down
CREATE TABLE time_ledger_old (
    id          TEXT PRIMARY KEY,
    child_id    TEXT NOT NULL REFERENCES child(id) ON DELETE CASCADE,
    device_id   TEXT REFERENCES device(id) ON DELETE SET NULL,
    kind        TEXT NOT NULL CHECK (kind IN ('used', 'earned', 'banked', 'bank_spent', 'granted', 'expired', 'taken', 'chore')),
    seconds     INTEGER NOT NULL CHECK (seconds >= 0),
    window_ref  TEXT,
    occurred_at TEXT NOT NULL,
    device_seq  INTEGER,
    created_by  TEXT REFERENCES user(id) ON DELETE SET NULL,
    UNIQUE (device_id, device_seq)
);
INSERT INTO time_ledger_old (id, child_id, device_id, kind, seconds, window_ref, occurred_at, device_seq, created_by)
    SELECT id, child_id, device_id, CASE kind WHEN 'revoked' THEN 'expired' WHEN 'revoked_window' THEN 'taken' ELSE kind END,
        seconds, window_ref, occurred_at, device_seq, created_by FROM time_ledger;
DROP TABLE time_ledger;
ALTER TABLE time_ledger_old RENAME TO time_ledger;
CREATE INDEX time_ledger_child ON time_ledger (child_id, occurred_at);
ALTER TABLE custom_game_session DROP COLUMN revoked;
