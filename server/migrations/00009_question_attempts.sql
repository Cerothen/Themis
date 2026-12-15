-- +goose Up
-- Every earning question a child answered or skipped, for the learning report. Kept 30 days.
CREATE TABLE question_attempt (
    id               TEXT PRIMARY KEY,
    child_id         TEXT NOT NULL REFERENCES child(id) ON DELETE CASCADE,
    device_id        TEXT REFERENCES device(id) ON DELETE SET NULL,
    device_seq       INTEGER NOT NULL,
    type             TEXT NOT NULL,
    grade            TEXT NOT NULL,
    seed             INTEGER NOT NULL,
    prompt           TEXT NOT NULL,
    expected         TEXT NOT NULL,
    given            TEXT NOT NULL DEFAULT '',
    outcome          TEXT NOT NULL CHECK (outcome IN ('correct', 'wrong', 'skipped')),
    credited_seconds INTEGER NOT NULL DEFAULT 0 CHECK (credited_seconds >= 0),
    answer_ms        INTEGER NOT NULL DEFAULT 0 CHECK (answer_ms >= 0),
    answered_at      TEXT NOT NULL,
    UNIQUE (device_id, device_seq)
);
CREATE INDEX question_attempt_child_time ON question_attempt (child_id, answered_at);
CREATE INDEX question_attempt_time ON question_attempt (answered_at);

-- +goose Down
DROP TABLE question_attempt;
