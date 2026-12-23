-- +goose Up
-- The push app through which the server wakes the device.
ALTER TABLE device_app ADD COLUMN wakes INTEGER NOT NULL DEFAULT 0 CHECK (wakes IN (0, 1));

-- +goose Down
ALTER TABLE device_app DROP COLUMN wakes;
