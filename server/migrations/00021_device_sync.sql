-- +goose Up
-- When a device last fetched its rules (and which revision it holds) and last uploaded events,
-- shown in the device popup next to last_seen_at.
ALTER TABLE device ADD COLUMN last_rules_at TEXT;
ALTER TABLE device ADD COLUMN rules_revision INTEGER;
ALTER TABLE device ADD COLUMN last_upload_at TEXT;

-- +goose Down
ALTER TABLE device DROP COLUMN last_upload_at;
ALTER TABLE device DROP COLUMN rules_revision;
ALTER TABLE device DROP COLUMN last_rules_at;
