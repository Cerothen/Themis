-- +goose Up
-- The version the installed server brings, as opposed to those of earlier servers (own stays 1 there).
ALTER TABLE custom_game_version ADD COLUMN shipped INTEGER NOT NULL DEFAULT 0 CHECK (shipped IN (0, 1));
-- When a parent deleted it. The row stays while played rounds refer to it; its files are gone.
ALTER TABLE custom_game_version ADD COLUMN deleted_at TEXT NOT NULL DEFAULT '';

-- +goose Down
DELETE FROM custom_game_session WHERE EXISTS (SELECT 1 FROM custom_game_version v
    WHERE v.game_id = custom_game_session.game_id AND v.version = custom_game_session.version AND v.deleted_at <> '');
DELETE FROM custom_game_version WHERE deleted_at <> '';
ALTER TABLE custom_game_version DROP COLUMN deleted_at;
ALTER TABLE custom_game_version DROP COLUMN shipped;
