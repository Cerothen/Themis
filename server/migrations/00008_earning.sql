-- +goose Up
-- How a child earns minutes by answering questions (docs/spec/earning.md). A child without a
-- row uses the defaults. The grade comes from child.grade.
CREATE TABLE earning_config (
    child_id                 TEXT PRIMARY KEY REFERENCES child(id) ON DELETE CASCADE,
    minutes_per_correct      INTEGER NOT NULL DEFAULT 1  CHECK (minutes_per_correct BETWEEN 1 AND 60),
    max_minutes_per_block    INTEGER NOT NULL DEFAULT 30 CHECK (max_minutes_per_block BETWEEN 1 AND 600),
    skips_per_window         INTEGER NOT NULL DEFAULT 3  CHECK (skips_per_window BETWEEN 0 AND 50),
    skip_window_minutes      INTEGER NOT NULL DEFAULT 60 CHECK (skip_window_minutes BETWEEN 1 AND 1440),
    min_seconds_per_question INTEGER NOT NULL DEFAULT 3  CHECK (min_seconds_per_question BETWEEN 0 AND 120),
    bankable                 INTEGER NOT NULL DEFAULT 0  CHECK (bankable IN (0, 1))
);

-- Which question types a child gets, and how often relative to each other.
CREATE TABLE earning_question_type (
    child_id TEXT NOT NULL REFERENCES earning_config(child_id) ON DELETE CASCADE,
    type     TEXT NOT NULL,
    weight   INTEGER NOT NULL CHECK (weight BETWEEN 1 AND 100),
    PRIMARY KEY (child_id, type)
);

-- +goose Down
DROP TABLE earning_question_type;
DROP TABLE earning_config;
