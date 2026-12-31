-- +goose Up
-- Made up to show how things look; no app will ever connect as it.
ALTER TABLE device ADD COLUMN example INTEGER NOT NULL DEFAULT 0 CHECK (example IN (0, 1));
-- The first setup is for new servers only.
INSERT INTO setting (key, value_json) SELECT 'setup', '{"state":"done"}'
WHERE EXISTS (SELECT 1 FROM user) OR EXISTS (SELECT 1 FROM child) OR EXISTS (SELECT 1 FROM device);

-- +goose Down
DELETE FROM setting WHERE key = 'setup';
ALTER TABLE device DROP COLUMN example;
