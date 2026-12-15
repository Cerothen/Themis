-- +goose Up
-- Read-aloud button on earning games that are not about reading. NULL: by grade (on for JK to 2).
ALTER TABLE earning_config ADD COLUMN read_aloud INTEGER CHECK (read_aloud IN (0, 1));

-- +goose Down
ALTER TABLE earning_config DROP COLUMN read_aloud;
