-- +goose Up
-- Holidays and other exception days, for every child (child_id NULL) or one child: run another
-- weekday's windows, or no limit / no access all day. Dates are the device's local dates.
CREATE TABLE day_exception (
    id         TEXT PRIMARY KEY,
    child_id   TEXT REFERENCES child(id) ON DELETE CASCADE,
    name       TEXT NOT NULL DEFAULT '',
    start_date TEXT NOT NULL CHECK (start_date GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
    end_date   TEXT NOT NULL CHECK (end_date GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]' AND end_date >= start_date),
    kind       TEXT NOT NULL CHECK (kind IN ('as_day', 'unlimited', 'no_access')),
    weekday    INTEGER NOT NULL DEFAULT 0 CHECK (weekday BETWEEN 0 AND 7),
    CHECK (kind <> 'as_day' OR weekday BETWEEN 1 AND 7)
);
CREATE INDEX day_exception_child ON day_exception(child_id, start_date);

-- +goose Down
DROP TABLE day_exception;
