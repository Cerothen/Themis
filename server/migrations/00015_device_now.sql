-- +goose Up
-- What a tablet is doing right now: who uses it, the rules state and time left. One row per device,
-- replaced whenever the tablet reports a change.
CREATE TABLE device_now (
    device_id         TEXT PRIMARY KEY REFERENCES device(id) ON DELETE CASCADE,
    child_id          TEXT REFERENCES child(id) ON DELETE SET NULL,
    state             TEXT NOT NULL CHECK (state IN ('screen_off', 'choose_child', 'no_rules', 'paused', 'locked', 'limited', 'unlimited')),
    remaining_seconds INTEGER CHECK (remaining_seconds >= 0),
    package_name      TEXT NOT NULL DEFAULT '',
    reported_at       TEXT NOT NULL
);
CREATE INDEX device_now_child ON device_now (child_id, reported_at);

-- +goose Down
DROP TABLE device_now;
