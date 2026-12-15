-- +goose Up
-- A child's profile picture: a 256 x 256 PNG made by the server from the uploaded image.
CREATE TABLE child_avatar (
    child_id   TEXT PRIMARY KEY REFERENCES child (id) ON DELETE CASCADE,
    png        BLOB NOT NULL,
    sha256     TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

-- +goose Down
DROP TABLE child_avatar;
