-- +goose Up
-- Chores a child can tick off on the tablet for bonus minutes once a guardian checks them.
-- days is a weekday bitmask (bit 0 = Monday ... bit 6 = Sunday); 0 means every day.
CREATE TABLE chore (
    id         TEXT PRIMARY KEY,
    child_id   TEXT NOT NULL REFERENCES child(id) ON DELETE CASCADE,
    name       TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 80),
    seconds    INTEGER NOT NULL CHECK (seconds BETWEEN 15 AND 14400 AND seconds % 15 = 0),
    days       INTEGER NOT NULL DEFAULT 0 CHECK (days BETWEEN 0 AND 127),
    position   INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);
CREATE INDEX chore_child ON chore(child_id, position);

-- One tick per chore and local day. A decision grants the bonus on the tablet that reported it.
CREATE TABLE chore_done (
    id         TEXT PRIMARY KEY,
    chore_id   TEXT NOT NULL REFERENCES chore(id) ON DELETE CASCADE,
    device_id  TEXT REFERENCES device(id) ON DELETE SET NULL,
    day        TEXT NOT NULL,
    status     TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'denied')),
    decided_by TEXT REFERENCES guardian(id) ON DELETE SET NULL,
    decided_at TEXT,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    UNIQUE (chore_id, day)
);
CREATE INDEX chore_done_status ON chore_done(status, created_at);

-- +goose Down
DROP TABLE chore_done;
DROP TABLE chore;
