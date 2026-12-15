-- +goose Up
-- Replace JSON id lists with related tables and add the missing foreign keys.
-- Tables that other tables reference are altered in place; leaf tables are rebuilt.

-- Schedule windows become rows. group_id uses the default NO ACTION, which SQLite checks at
-- the end of the statement, so deleting a child (cascading to its schedules and groups)
-- still works while deleting a group that a window uses is refused.
CREATE TABLE schedule_window (
    schedule_id     TEXT NOT NULL REFERENCES schedule(id) ON DELETE CASCADE,
    position        INTEGER NOT NULL CHECK (position >= 0),
    days_mask       INTEGER NOT NULL CHECK (days_mask BETWEEN 0 AND 127),
    start_local     TEXT NOT NULL CHECK (start_local GLOB '[0-2][0-9]:[0-5][0-9]'),
    end_local       TEXT NOT NULL CHECK (end_local GLOB '[0-2][0-9]:[0-5][0-9]'),
    mode            TEXT NOT NULL CHECK (mode IN ('unlimited', 'fixed', 'flexible', 'no_access')),
    limit_minutes   INTEGER NOT NULL DEFAULT 0 CHECK (limit_minutes BETWEEN 0 AND 1440),
    scope           TEXT NOT NULL DEFAULT 'device' CHECK (scope IN ('device', 'group')),
    group_id        TEXT REFERENCES app_group(id),
    allow_earning   INTEGER NOT NULL DEFAULT 0 CHECK (allow_earning IN (0, 1)),
    allow_bank      INTEGER NOT NULL DEFAULT 0 CHECK (allow_bank IN (0, 1)),
    lock_status_bar INTEGER NOT NULL DEFAULT 0 CHECK (lock_status_bar IN (0, 1)),
    PRIMARY KEY (schedule_id, position),
    CHECK ((scope = 'group') = (group_id IS NOT NULL)),
    CHECK (lock_status_bar = 0 OR mode = 'no_access')
);
CREATE INDEX schedule_window_group ON schedule_window(group_id);
INSERT INTO schedule_window
SELECT s.id, CAST(w.key AS INTEGER), json_extract(w.value, '$.days'), json_extract(w.value, '$.start'), json_extract(w.value, '$.end'),
       json_extract(w.value, '$.mode'), coalesce(json_extract(w.value, '$.limit_minutes'), 0), coalesce(json_extract(w.value, '$.scope'), 'device'),
       nullif(json_extract(w.value, '$.group_id'), ''), coalesce(json_extract(w.value, '$.allow_earning'), 0),
       coalesce(json_extract(w.value, '$.allow_bank'), 0), coalesce(json_extract(w.value, '$.lock_status_bar'), 0)
FROM schedule s, json_each(s.windows_json) w;
ALTER TABLE schedule DROP COLUMN windows_json;

CREATE TABLE app_group_member (
    group_id     TEXT NOT NULL REFERENCES app_group(id) ON DELETE CASCADE,
    package_name TEXT NOT NULL CHECK (package_name <> ''),
    PRIMARY KEY (group_id, package_name)
);
INSERT OR IGNORE INTO app_group_member SELECT g.id, p.value FROM app_group g, json_each(g.packages_json) p;
ALTER TABLE app_group DROP COLUMN packages_json;
CREATE INDEX app_group_child ON app_group(child_id);

CREATE TABLE device_assignment_child (
    device_id TEXT NOT NULL REFERENCES device_assignment(device_id) ON DELETE CASCADE,
    child_id  TEXT NOT NULL REFERENCES child(id) ON DELETE CASCADE,
    PRIMARY KEY (device_id, child_id)
);
CREATE INDEX device_assignment_child_child ON device_assignment_child(child_id);
INSERT OR IGNORE INTO device_assignment_child
SELECT a.device_id, c.value FROM device_assignment a, json_each(a.child_ids_json) c WHERE c.value IN (SELECT id FROM child);
ALTER TABLE device_assignment DROP COLUMN child_ids_json;

-- NULL child_id now means "every child" (was ''), so the child can be a real foreign key.
CREATE TABLE always_allowed_new (
    child_id     TEXT REFERENCES child(id) ON DELETE CASCADE,
    package_name TEXT NOT NULL CHECK (package_name <> '')
);
INSERT INTO always_allowed_new SELECT nullif(child_id, ''), package_name FROM always_allowed
    WHERE child_id = '' OR child_id IN (SELECT id FROM child);
DROP TABLE always_allowed;
ALTER TABLE always_allowed_new RENAME TO always_allowed;
CREATE UNIQUE INDEX always_allowed_key ON always_allowed(ifnull(child_id, ''), package_name);

-- Time history outlives the device that reported it, but not the child.
CREATE TABLE time_ledger_new (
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
INSERT INTO time_ledger_new SELECT * FROM time_ledger WHERE child_id IN (SELECT id FROM child);
DROP TABLE time_ledger;
ALTER TABLE time_ledger_new RENAME TO time_ledger;
CREATE INDEX time_ledger_child ON time_ledger(child_id, occurred_at);

CREATE TABLE enrollment_token_new (
    id          TEXT PRIMARY KEY,
    token_hash  BLOB NOT NULL UNIQUE,
    created_by  TEXT REFERENCES guardian(id) ON DELETE SET NULL,
    expires_at  TEXT NOT NULL,
    used_at     TEXT,
    device_id   TEXT REFERENCES device(id) ON DELETE SET NULL,
    preset_json TEXT NOT NULL DEFAULT '{}'
);
INSERT INTO enrollment_token_new
SELECT id, token_hash, (SELECT g.id FROM guardian g WHERE g.id = t.created_by), expires_at, used_at,
       (SELECT d.id FROM device d WHERE d.id = t.device_id), preset_json
FROM enrollment_token t;
DROP TABLE enrollment_token;
ALTER TABLE enrollment_token_new RENAME TO enrollment_token;

CREATE TABLE device_command_new (
    id           TEXT PRIMARY KEY,
    device_id    TEXT NOT NULL REFERENCES device(id) ON DELETE CASCADE,
    kind         TEXT NOT NULL,
    payload_json TEXT NOT NULL DEFAULT '{}',
    created_by   TEXT REFERENCES guardian(id) ON DELETE SET NULL,
    created_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    delivered_at TEXT,
    acked_at     TEXT,
    status       TEXT NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'delivered', 'done', 'failed', 'cancelled')),
    result_json  TEXT NOT NULL DEFAULT '{}'
);
INSERT INTO device_command_new
SELECT id, device_id, kind, payload_json, (SELECT g.id FROM guardian g WHERE g.id = c.created_by), created_at, delivered_at, acked_at, status, result_json
FROM device_command c;
DROP TABLE device_command;
ALTER TABLE device_command_new RENAME TO device_command;
CREATE INDEX device_command_pending ON device_command(device_id, status);

-- Foreign keys that go unindexed make cascades scan whole tables.
CREATE INDEX device_challenge_device ON device_challenge(device_id);
