-- +goose Up
CREATE TABLE screenshot (
    id           TEXT PRIMARY KEY,
    device_id    TEXT NOT NULL REFERENCES device(id) ON DELETE CASCADE,
    command_id   TEXT REFERENCES device_command(id) ON DELETE SET NULL,
    requested_by TEXT REFERENCES guardian(id) ON DELETE SET NULL,
    taken_at     TEXT NOT NULL,
    content_type TEXT NOT NULL,
    size         INTEGER NOT NULL
);
CREATE INDEX screenshot_device ON screenshot(device_id, taken_at);
CREATE INDEX screenshot_taken ON screenshot(taken_at);

-- +goose Down
DROP TABLE screenshot;
