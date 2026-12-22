-- +goose Up
-- The version of a game that devices get. Empty: the newest.
ALTER TABLE custom_game ADD COLUMN active_version TEXT NOT NULL DEFAULT '';
-- Versions that came with a server release, as opposed to uploaded ones.
ALTER TABLE custom_game_version ADD COLUMN own INTEGER NOT NULL DEFAULT 0 CHECK (own IN (0, 1));
UPDATE custom_game_version SET own = 1 WHERE game_id LIKE 'builtin-%';

-- +goose Down
ALTER TABLE custom_game_version DROP COLUMN own;
ALTER TABLE custom_game DROP COLUMN active_version;
