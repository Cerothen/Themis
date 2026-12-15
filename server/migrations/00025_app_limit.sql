-- +goose Up
-- Daily time limits per app or app group for one child, on top of the schedule. A limit on a
-- group counts the group's apps together. Days are the device's local days.
CREATE TABLE app_limit (
    child_id     TEXT NOT NULL REFERENCES child(id) ON DELETE CASCADE,
    package_name TEXT CHECK (package_name <> ''),
    group_id     TEXT REFERENCES app_group(id) ON DELETE CASCADE,
    minutes      INTEGER NOT NULL CHECK (minutes BETWEEN 0 AND 1440),
    CHECK ((package_name IS NULL) <> (group_id IS NULL))
);
CREATE UNIQUE INDEX app_limit_key ON app_limit(child_id, ifnull(package_name, ''), ifnull(group_id, ''));

-- +goose Down
DROP TABLE app_limit;
