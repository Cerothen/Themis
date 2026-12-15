-- +goose Up
-- Foreground time per app, child and local day, as absolute totals the device re-sends.
-- Replaces the planned usage_interval/usage_daily pair. Kept 30 days.
CREATE TABLE usage_daily (
    device_id    TEXT NOT NULL REFERENCES device(id) ON DELETE CASCADE,
    child_id     TEXT NOT NULL REFERENCES child(id) ON DELETE CASCADE,
    day          TEXT NOT NULL CHECK (day GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
    package_name TEXT NOT NULL CHECK (package_name <> ''),
    seconds      INTEGER NOT NULL CHECK (seconds >= 0),
    PRIMARY KEY (device_id, child_id, day, package_name)
);
CREATE INDEX usage_daily_child_day ON usage_daily (child_id, day);

-- +goose Down
DROP TABLE usage_daily;
