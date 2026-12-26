-- +goose Up
-- How loud the rules let a device get on the output in use, in percent, and whether that is
-- headphones. NULL from apps that don't tell.
ALTER TABLE device_now ADD COLUMN volume_max INTEGER CHECK (volume_max BETWEEN 0 AND 100);
ALTER TABLE device_now ADD COLUMN headphones INTEGER NOT NULL DEFAULT 0 CHECK (headphones IN (0, 1));

-- +goose Down
ALTER TABLE device_now DROP COLUMN headphones;
ALTER TABLE device_now DROP COLUMN volume_max;
