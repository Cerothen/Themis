-- +goose Up
-- Which children a non-admin guardian looks after. Admins see every child; other roles see only
-- their linked children (and nothing when they have none).
CREATE TABLE guardian_child (
    guardian_id TEXT NOT NULL REFERENCES guardian(id) ON DELETE CASCADE,
    child_id    TEXT NOT NULL REFERENCES child(id) ON DELETE CASCADE,
    PRIMARY KEY (guardian_id, child_id)
);
CREATE INDEX guardian_child_child ON guardian_child(child_id);

-- +goose Down
DROP TABLE guardian_child;
