-- +goose Up
-- Pages a child opened in a browser, read from the address bar by the accessibility service. Kept 30 days.
CREATE TABLE web_visit (
    id          TEXT PRIMARY KEY,
    child_id    TEXT NOT NULL REFERENCES child(id) ON DELETE CASCADE,
    device_id   TEXT REFERENCES device(id) ON DELETE SET NULL,
    device_seq  INTEGER NOT NULL,
    url         TEXT NOT NULL CHECK (url <> ''),
    host        TEXT NOT NULL CHECK (host <> ''),
    browser     TEXT NOT NULL DEFAULT '',
    visited_at  TEXT NOT NULL,
    UNIQUE (device_id, device_seq)
);
CREATE INDEX web_visit_child_time ON web_visit (child_id, visited_at);
CREATE INDEX web_visit_time ON web_visit (visited_at);

-- +goose Down
DROP TABLE web_visit;
