-- +goose Up
-- Apps never allowed, for every child (child_id NULL) or one child, whatever the schedule.
CREATE TABLE always_blocked (
    child_id     TEXT REFERENCES child(id) ON DELETE CASCADE,
    package_name TEXT NOT NULL CHECK (package_name <> '')
);
CREATE UNIQUE INDEX always_blocked_key ON always_blocked(ifnull(child_id, ''), package_name);

-- +goose Down
DROP TABLE always_blocked;
