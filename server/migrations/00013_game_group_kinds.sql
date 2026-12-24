-- +goose Up
-- Whether the active version of a game is made for fun (kind ARCADE) and not for learning.
ALTER TABLE game ADD COLUMN arcade INTEGER NOT NULL DEFAULT 0 CHECK (arcade IN (0, 1));
UPDATE game SET arcade = 1 WHERE 'ARCADE' = (
    SELECT json_extract(v.manifest_json, '$.kind') FROM custom_game_version v JOIN custom_game c ON c.id = v.game_id
    WHERE c.id = game.custom_game_id AND v.deleted_at = ''
    ORDER BY v.version = c.active_version DESC, v.shipped DESC, v.own DESC, v.uploaded_at DESC, v.rowid DESC LIMIT 1);

-- New games join a group by kind. A group that took every new game takes both.
DROP TRIGGER game_auto_add;
ALTER TABLE game_group ADD COLUMN auto_add_arcade INTEGER NOT NULL DEFAULT 0 CHECK (auto_add_arcade IN (0, 1));
ALTER TABLE game_group ADD COLUMN auto_add_education INTEGER NOT NULL DEFAULT 0 CHECK (auto_add_education IN (0, 1));
UPDATE game_group SET auto_add_arcade = auto_add, auto_add_education = auto_add;
ALTER TABLE game_group DROP COLUMN auto_add;

-- A game's row is made once, by a server release or by its first upload; later versions keep it.
-- +goose StatementBegin
CREATE TRIGGER game_auto_add AFTER INSERT ON game
BEGIN
    INSERT INTO game_group_member (group_id, game_id, position)
    SELECT g.id, NEW.id, (SELECT COALESCE(MAX(m.position) + 1, 0) FROM game_group_member m WHERE m.group_id = g.id)
    FROM game_group g WHERE CASE WHEN NEW.arcade THEN g.auto_add_arcade ELSE g.auto_add_education END;
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER game_auto_add;
ALTER TABLE game_group ADD COLUMN auto_add INTEGER NOT NULL DEFAULT 0 CHECK (auto_add IN (0, 1));
UPDATE game_group SET auto_add = auto_add_arcade AND auto_add_education;
ALTER TABLE game_group DROP COLUMN auto_add_education;
ALTER TABLE game_group DROP COLUMN auto_add_arcade;
ALTER TABLE game DROP COLUMN arcade;
-- +goose StatementBegin
CREATE TRIGGER game_auto_add AFTER INSERT ON game
BEGIN
    INSERT INTO game_group_member (group_id, game_id, position)
    SELECT g.id, NEW.id, (SELECT COALESCE(MAX(m.position) + 1, 0) FROM game_group_member m WHERE m.group_id = g.id)
    FROM game_group g WHERE g.auto_add = 1;
END;
-- +goose StatementEnd
