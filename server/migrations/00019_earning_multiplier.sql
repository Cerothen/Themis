-- +goose Up
-- The time per right answer says it all, so a profile's own multiplier goes into it (in steps of 15 s, as
-- before) and children earn what they did.
UPDATE earning SET seconds_per_correct = MIN(3600, MAX(15, CAST(ROUND(seconds_per_correct * time_multiplier_pct / 1500.0) AS INTEGER) * 15)) WHERE time_multiplier_pct <> 100;
ALTER TABLE earning DROP COLUMN time_multiplier_pct;

-- +goose Down
ALTER TABLE earning ADD COLUMN time_multiplier_pct INTEGER NOT NULL DEFAULT 100 CHECK (time_multiplier_pct IN (25, 50, 100, 200));
