-- +goose Up
-- The app keeps a log that it can send. Before this only debug builds did.
ALTER TABLE device ADD COLUMN keeps_log INTEGER NOT NULL DEFAULT 0 CHECK (keeps_log IN (0, 1));
UPDATE device SET keeps_log = debug_build;

-- +goose Down
ALTER TABLE device DROP COLUMN keeps_log;
