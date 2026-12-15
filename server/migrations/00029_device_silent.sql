-- +goose Up
-- Set when admins were told a tablet went quiet; cleared when it is heard from again.
ALTER TABLE device ADD COLUMN silent_since TEXT;

-- +goose Down
ALTER TABLE device DROP COLUMN silent_since;
