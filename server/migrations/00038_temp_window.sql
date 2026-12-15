-- +goose Up
-- Temporary windows: start now, last a set time, and beat every schedule and exception day
-- while they run. mode 'pause' turns restrictions off altogether. Started from the web console
-- (guardian) or the tablet's admin menu (device; may be uploaded later if the tablet was offline).
CREATE TABLE temp_window (
    id             TEXT PRIMARY KEY CHECK (length(id) BETWEEN 1 AND 64),
    child_id       TEXT NOT NULL REFERENCES child(id) ON DELETE CASCADE,
    mode           TEXT NOT NULL CHECK (mode IN ('unlimited', 'fixed', 'flexible', 'no_access', 'pause')),
    limit_minutes  INTEGER NOT NULL DEFAULT 0 CHECK (limit_minutes BETWEEN 0 AND 1440),
    allow_earning  INTEGER NOT NULL DEFAULT 0 CHECK (allow_earning IN (0, 1)),
    starts_at      TEXT NOT NULL,
    ends_at        TEXT NOT NULL,
    created_at     TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    guardian_id    TEXT REFERENCES guardian(id) ON DELETE SET NULL,
    device_id      TEXT REFERENCES device(id) ON DELETE SET NULL,
    CHECK (ends_at > starts_at)
);
CREATE INDEX temp_window_child_end ON temp_window (child_id, ends_at);

-- +goose Down
DROP TABLE temp_window;
