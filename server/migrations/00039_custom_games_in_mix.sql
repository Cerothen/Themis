-- +goose Up
-- Custom games join the earning question mix as type 'custom:<id>', like built-in games. Carry
-- over the weights set on the old per-child custom game settings (weights were 1..10 there, the
-- mix takes 1..100; the same number keeps them as common as a built-in game at that weight).
INSERT OR IGNORE INTO earning_question_type (child_id, type, weight)
    SELECT c.child_id, 'custom:' || c.game_id, c.weight FROM child_custom_game c
    WHERE c.weight > 0 AND EXISTS (SELECT 1 FROM earning_config e WHERE e.child_id = c.child_id);

-- +goose Down
DELETE FROM earning_question_type WHERE type LIKE 'custom:%';
