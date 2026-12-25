-- +goose Up
-- The picture a parent chose for a game. Without one the picture in its active version is shown.
CREATE TABLE custom_game_preview (
    game_id    TEXT PRIMARY KEY REFERENCES custom_game(id) ON DELETE CASCADE,
    jpeg       BLOB NOT NULL,
    sha256     TEXT NOT NULL CHECK (length(sha256) = 64),
    updated_at TEXT NOT NULL
);

-- +goose Down
DROP TABLE custom_game_preview;
