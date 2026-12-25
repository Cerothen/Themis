-- +goose Up
-- What was used so far of the time that a device reports the rest of. NULL from apps that don't tell.
ALTER TABLE device_now ADD COLUMN used_seconds INTEGER CHECK (used_seconds >= 0);

-- +goose Down
ALTER TABLE device_now DROP COLUMN used_seconds;
