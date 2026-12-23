-- +goose Up
-- What kind of app its maker says it is; empty when the system doesn't tell.
ALTER TABLE app ADD COLUMN category TEXT NOT NULL DEFAULT '' CHECK (category IN ('', 'game', 'audio', 'video', 'image', 'social', 'news', 'maps', 'productivity', 'accessibility'));

-- +goose Down
ALTER TABLE app DROP COLUMN category;
