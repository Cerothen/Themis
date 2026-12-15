-- +goose Up
-- "Ask for more time": a child asks on a tablet, a guardian approves or denies.
CREATE TABLE time_request (
    id              TEXT PRIMARY KEY,
    child_id        TEXT NOT NULL REFERENCES child(id) ON DELETE CASCADE,
    device_id       TEXT NOT NULL REFERENCES device(id) ON DELETE CASCADE,
    minutes         INTEGER NOT NULL CHECK (minutes BETWEEN 5 AND 240),
    reason          TEXT NOT NULL DEFAULT '',
    status          TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'denied')),
    granted_minutes INTEGER NOT NULL DEFAULT 0 CHECK (granted_minutes >= 0),
    decided_by      TEXT REFERENCES guardian(id) ON DELETE SET NULL,
    decided_at      TEXT,
    created_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);
CREATE INDEX time_request_status ON time_request (status, created_at);

-- +goose Down
DROP TABLE time_request;
