-- +goose Up
-- How a child proves who they are on a shared tablet ("ask" login mode).
CREATE TABLE child_credential (
    child_id    TEXT PRIMARY KEY REFERENCES child(id) ON DELETE CASCADE,
    kind        TEXT NOT NULL CHECK (kind IN ('none', 'pin', 'password')),
    secret_hash TEXT NOT NULL DEFAULT '' CHECK ((kind = 'none') = (secret_hash = ''))
);

-- +goose Down
DROP TABLE child_credential;
