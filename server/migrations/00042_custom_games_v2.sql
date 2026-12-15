-- +goose Up
-- Custom game spec 2.0: graded results on sessions, saved game state per child, and each
-- child's accessibility preferences (passed to games).
ALTER TABLE custom_game_session ADD COLUMN score REAL;
ALTER TABLE custom_game_session ADD COLUMN max_score REAL;
ALTER TABLE custom_game_session ADD COLUMN stars INTEGER CHECK (stars IS NULL OR stars BETWEEN 0 AND 5);
ALTER TABLE custom_game_session ADD COLUMN duration_ms INTEGER CHECK (duration_ms IS NULL OR duration_ms >= 0);
ALTER TABLE custom_game_session ADD COLUMN telemetry_json TEXT NOT NULL DEFAULT '';

-- Saved state (unlocks, campaign progress) of one game for one child, shared by their devices.
CREATE TABLE custom_game_state (
    child_id   TEXT NOT NULL REFERENCES child (id) ON DELETE CASCADE,
    game_id    TEXT NOT NULL REFERENCES custom_game (id) ON DELETE CASCADE,
    state_json TEXT NOT NULL CHECK (length(state_json) <= 65536),
    updated_at TEXT NOT NULL,
    device_id  TEXT REFERENCES device (id) ON DELETE SET NULL,
    PRIMARY KEY (child_id, game_id)
);

ALTER TABLE child ADD COLUMN reduced_motion INTEGER NOT NULL DEFAULT 0;
ALTER TABLE child ADD COLUMN colorblind_mode INTEGER NOT NULL DEFAULT 0;
ALTER TABLE child ADD COLUMN high_contrast INTEGER NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE child DROP COLUMN high_contrast;
ALTER TABLE child DROP COLUMN colorblind_mode;
ALTER TABLE child DROP COLUMN reduced_motion;
DROP TABLE custom_game_state;
ALTER TABLE custom_game_session DROP COLUMN telemetry_json;
ALTER TABLE custom_game_session DROP COLUMN duration_ms;
ALTER TABLE custom_game_session DROP COLUMN stars;
ALTER TABLE custom_game_session DROP COLUMN max_score;
ALTER TABLE custom_game_session DROP COLUMN score;
