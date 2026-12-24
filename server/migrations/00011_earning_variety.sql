-- +goose Up
-- How much less likely a game gets each time it comes up, and after how many questions without it that is forgotten.
ALTER TABLE earning ADD COLUMN repeat_penalty_pct INTEGER NOT NULL DEFAULT 10 CHECK (repeat_penalty_pct BETWEEN 0 AND 90);
ALTER TABLE earning ADD COLUMN repeat_forget_after INTEGER NOT NULL DEFAULT 15 CHECK (repeat_forget_after BETWEEN 1 AND 100);

-- +goose Down
ALTER TABLE earning DROP COLUMN repeat_forget_after;
ALTER TABLE earning DROP COLUMN repeat_penalty_pct;
