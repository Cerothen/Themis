-- +goose Up
CREATE TABLE child (
    id         TEXT PRIMARY KEY,
    name       TEXT NOT NULL,
    grade      TEXT NOT NULL DEFAULT '',
    birth_year INTEGER,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

-- A schedule and its windows are edited and sent as one document, so the windows are kept
-- as JSON (the rules bundle's window objects).
CREATE TABLE schedule (
    id           TEXT PRIMARY KEY,
    child_id     TEXT NOT NULL REFERENCES child(id) ON DELETE CASCADE,
    name         TEXT NOT NULL DEFAULT '',
    priority     INTEGER NOT NULL DEFAULT 0,
    enabled      INTEGER NOT NULL DEFAULT 1,
    windows_json TEXT NOT NULL DEFAULT '[]'
);
CREATE INDEX schedule_child ON schedule(child_id);

CREATE TABLE app_group (
    id            TEXT PRIMARY KEY,
    child_id      TEXT REFERENCES child(id) ON DELETE CASCADE,
    name          TEXT NOT NULL,
    packages_json TEXT NOT NULL DEFAULT '[]'
);

-- child_id '' means every child.
CREATE TABLE always_allowed (
    child_id     TEXT NOT NULL,
    package_name TEXT NOT NULL,
    PRIMARY KEY (child_id, package_name)
);

CREATE TABLE device_assignment (
    device_id        TEXT PRIMARY KEY REFERENCES device(id) ON DELETE CASCADE,
    login_mode       TEXT NOT NULL DEFAULT 'default_child' CHECK (login_mode IN ('default_child', 'ask')),
    default_child_id TEXT REFERENCES child(id) ON DELETE SET NULL,
    child_ids_json   TEXT NOT NULL DEFAULT '[]'
);

CREATE TABLE device_override_pin (
    device_id     TEXT PRIMARY KEY REFERENCES device(id) ON DELETE CASCADE,
    pin_encrypted BLOB NOT NULL,
    pin_hash      TEXT NOT NULL,
    rotated_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

CREATE TABLE time_ledger (
    id          TEXT PRIMARY KEY,
    child_id    TEXT NOT NULL,
    device_id   TEXT NOT NULL,
    kind        TEXT NOT NULL CHECK (kind IN ('used', 'earned', 'banked', 'bank_spent', 'granted', 'expired')),
    seconds     INTEGER NOT NULL CHECK (seconds >= 0),
    window_ref  TEXT,
    occurred_at TEXT NOT NULL,
    device_seq  INTEGER,
    UNIQUE (device_id, device_seq)
);
CREATE INDEX time_ledger_child ON time_ledger(child_id, occurred_at);

-- One counter for every rules change; devices compare it with the bundle they hold.
CREATE TABLE rules_revision (
    id       INTEGER PRIMARY KEY CHECK (id = 1),
    revision INTEGER NOT NULL
);
INSERT INTO rules_revision (id, revision) VALUES (1, 1);

-- +goose Down
DROP TABLE rules_revision;
DROP TABLE time_ledger;
DROP TABLE device_override_pin;
DROP TABLE device_assignment;
DROP TABLE always_allowed;
DROP TABLE app_group;
DROP TABLE schedule;
DROP TABLE child;
