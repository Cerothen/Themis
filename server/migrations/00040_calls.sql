-- +goose Up
-- Phone calls: the device's own number, the call log, and who may call or be called.
ALTER TABLE device ADD COLUMN phone_number TEXT NOT NULL DEFAULT '';

-- Call rules for everyone (child_id NULL) or one child. A child's row replaces everyone's
-- (one owner); numbers from both lists apply, the child's entry winning for the same number.
CREATE TABLE call_policy (
    child_id          TEXT REFERENCES child(id) ON DELETE CASCADE,
    restrict_incoming INTEGER NOT NULL DEFAULT 0 CHECK (restrict_incoming IN (0, 1)),
    restrict_outgoing INTEGER NOT NULL DEFAULT 0 CHECK (restrict_outgoing IN (0, 1)),
    all_calls         TEXT NOT NULL DEFAULT 'both' CHECK (all_calls IN ('both', 'incoming', 'outgoing', 'none')),
    unknown_calls     TEXT NOT NULL DEFAULT 'both' CHECK (unknown_calls IN ('both', 'incoming', 'outgoing', 'none')),
    updated_at        TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);
CREATE UNIQUE INDEX call_policy_owner ON call_policy(ifnull(child_id, ''));

CREATE TABLE call_number (
    child_id TEXT REFERENCES child(id) ON DELETE CASCADE,
    number   TEXT NOT NULL CHECK (number <> ''),
    label    TEXT NOT NULL DEFAULT '',
    allow    TEXT NOT NULL CHECK (allow IN ('both', 'incoming', 'outgoing', 'none'))
);
CREATE UNIQUE INDEX call_number_key ON call_number(ifnull(child_id, ''), number);

CREATE TABLE call_log (
    id             TEXT PRIMARY KEY,
    device_id      TEXT NOT NULL REFERENCES device(id) ON DELETE CASCADE,
    device_call_id INTEGER NOT NULL,
    child_id       TEXT REFERENCES child(id) ON DELETE SET NULL,
    number         TEXT NOT NULL DEFAULT '',
    direction      TEXT NOT NULL CHECK (direction IN ('incoming', 'outgoing', 'missed', 'rejected', 'blocked')),
    started_at     TEXT NOT NULL,
    duration_s     INTEGER NOT NULL DEFAULT 0 CHECK (duration_s >= 0),
    emergency      INTEGER NOT NULL DEFAULT 0 CHECK (emergency IN (0, 1)),
    UNIQUE (device_id, device_call_id)
);
CREATE INDEX call_log_started ON call_log(started_at);

-- +goose Down
DROP TABLE call_log;
DROP TABLE call_number;
DROP TABLE call_policy;
ALTER TABLE device DROP COLUMN phone_number;
