-- +goose Up
-- Settings for everyone (every child and every device) that a child or a device can override.
-- One row per kind; the value is the same JSON the API takes. No row: built-in defaults.
CREATE TABLE global_setting (
    kind       TEXT PRIMARY KEY CHECK (kind IN ('earning', 'network')),
    value_json TEXT NOT NULL CHECK (json_valid(value_json)),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

-- App limits for everyone (child_id NULL); a child's own limit on the same app or group wins.
CREATE TABLE app_limit_new (
    child_id     TEXT REFERENCES child(id) ON DELETE CASCADE,
    package_name TEXT CHECK (package_name <> ''),
    group_id     TEXT REFERENCES app_group(id) ON DELETE CASCADE,
    minutes      INTEGER NOT NULL CHECK (minutes BETWEEN 0 AND 1440),
    CHECK ((package_name IS NULL) <> (group_id IS NULL))
);
INSERT INTO app_limit_new SELECT child_id, package_name, group_id, minutes FROM app_limit;
DROP TABLE app_limit;
ALTER TABLE app_limit_new RENAME TO app_limit;
CREATE UNIQUE INDEX app_limit_key ON app_limit(ifnull(child_id, ''), ifnull(package_name, ''), ifnull(group_id, ''));

-- +goose Down
DELETE FROM app_limit WHERE child_id IS NULL;
CREATE TABLE app_limit_old (
    child_id     TEXT NOT NULL REFERENCES child(id) ON DELETE CASCADE,
    package_name TEXT CHECK (package_name <> ''),
    group_id     TEXT REFERENCES app_group(id) ON DELETE CASCADE,
    minutes      INTEGER NOT NULL CHECK (minutes BETWEEN 0 AND 1440),
    CHECK ((package_name IS NULL) <> (group_id IS NULL))
);
INSERT INTO app_limit_old SELECT child_id, package_name, group_id, minutes FROM app_limit;
DROP TABLE app_limit;
ALTER TABLE app_limit_old RENAME TO app_limit;
CREATE UNIQUE INDEX app_limit_key ON app_limit(child_id, ifnull(package_name, ''), ifnull(group_id, ''));
DROP TABLE global_setting;
