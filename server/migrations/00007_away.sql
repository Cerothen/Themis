-- +goose Up
-- Another user account of the device is on its screen.
ALTER TABLE device_now ADD COLUMN away INTEGER NOT NULL DEFAULT 0 CHECK (away IN (0, 1));

-- +goose Down
ALTER TABLE device_now DROP COLUMN away;
