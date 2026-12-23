-- +goose Up
-- Whether the device answers when it is woken, and what its push app is.
ALTER TABLE device_wake ADD COLUMN sent_at TEXT;
ALTER TABLE device_wake ADD COLUMN answered INTEGER CHECK (answered IN (0, 1));
ALTER TABLE device_wake ADD COLUMN missed INTEGER NOT NULL DEFAULT 0 CHECK (missed >= 0);
ALTER TABLE device_wake ADD COLUMN app TEXT NOT NULL DEFAULT '';
ALTER TABLE device_wake ADD COLUMN app_limited INTEGER NOT NULL DEFAULT 0 CHECK (app_limited IN (0, 1));

-- +goose Down
ALTER TABLE device_wake DROP COLUMN app_limited;
ALTER TABLE device_wake DROP COLUMN app;
ALTER TABLE device_wake DROP COLUMN missed;
ALTER TABLE device_wake DROP COLUMN answered;
ALTER TABLE device_wake DROP COLUMN sent_at;
