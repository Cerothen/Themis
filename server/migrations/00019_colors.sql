-- +goose Up
-- A colour per child and per guardian (#rrggbb), to tell them apart in the web app.
ALTER TABLE child ADD COLUMN color TEXT NOT NULL DEFAULT '' CHECK (color = '' OR color GLOB '#[0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F]');
ALTER TABLE guardian ADD COLUMN color TEXT NOT NULL DEFAULT '' CHECK (color = '' OR color GLOB '#[0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F]');

-- +goose Down
ALTER TABLE guardian DROP COLUMN color;
ALTER TABLE child DROP COLUMN color;
