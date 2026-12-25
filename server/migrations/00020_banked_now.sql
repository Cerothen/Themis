-- +goose Up
-- How much of the time left on a device is banked time that the child set aside.
ALTER TABLE device_now ADD COLUMN banked_seconds INTEGER NOT NULL DEFAULT 0 CHECK (banked_seconds >= 0);

-- +goose Down
ALTER TABLE device_now DROP COLUMN banked_seconds;
