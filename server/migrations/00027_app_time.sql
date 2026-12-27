-- +goose Up
-- When an app was in front, for the timeline in the usage report. The device sends the span it is
-- in again as it grows. usage_daily stays the source of every total: apps from before this only send that.
CREATE TABLE app_time (
    device_id    TEXT NOT NULL REFERENCES device(id) ON DELETE CASCADE,
    child_id     TEXT NOT NULL REFERENCES child(id) ON DELETE CASCADE,
    package_name TEXT NOT NULL CHECK (package_name <> ''),
    started_at   TEXT NOT NULL,
    ended_at     TEXT NOT NULL CHECK (ended_at > started_at),
    -- The child's time was running.
    counted      INTEGER NOT NULL CHECK (counted IN (0, 1)),
    PRIMARY KEY (device_id, child_id, started_at, package_name)
);
CREATE INDEX app_time_child ON app_time (child_id, started_at);
CREATE INDEX app_time_started ON app_time (started_at);

-- +goose Down
DROP TABLE app_time;
