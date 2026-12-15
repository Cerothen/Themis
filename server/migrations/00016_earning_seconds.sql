-- +goose Up
-- Reward per correct answer in seconds, so it can be a quarter of a minute (15 s steps).
ALTER TABLE earning_config ADD COLUMN seconds_per_correct INTEGER NOT NULL DEFAULT 60
    CHECK (seconds_per_correct BETWEEN 15 AND 3600 AND seconds_per_correct % 15 = 0);
UPDATE earning_config SET seconds_per_correct = minutes_per_correct * 60;
ALTER TABLE earning_config DROP COLUMN minutes_per_correct;

-- +goose Down
ALTER TABLE earning_config ADD COLUMN minutes_per_correct INTEGER NOT NULL DEFAULT 1 CHECK (minutes_per_correct BETWEEN 1 AND 60);
UPDATE earning_config SET minutes_per_correct = max(1, seconds_per_correct / 60);
ALTER TABLE earning_config DROP COLUMN seconds_per_correct;
