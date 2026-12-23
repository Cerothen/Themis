-- +goose Up
-- Games that are new to the server join the group by themselves.
ALTER TABLE game_group ADD COLUMN auto_add INTEGER NOT NULL DEFAULT 0 CHECK (auto_add IN (0, 1));

-- A game's row is made once, by a server release or by its first upload; later versions keep it.
-- +goose StatementBegin
CREATE TRIGGER game_auto_add AFTER INSERT ON game
BEGIN
    INSERT INTO game_group_member (group_id, game_id, position)
    SELECT g.id, NEW.id, (SELECT COALESCE(MAX(m.position) + 1, 0) FROM game_group_member m WHERE m.group_id = g.id)
    FROM game_group g WHERE g.auto_add = 1;
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER game_auto_add;
ALTER TABLE game_group DROP COLUMN auto_add;
