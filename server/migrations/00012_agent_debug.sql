-- +goose Up
-- Whether an app is a debug build; NULL until the server has looked into the file.
ALTER TABLE agent_package ADD COLUMN debug INTEGER CHECK (debug IN (0, 1));

-- +goose Down
ALTER TABLE agent_package DROP COLUMN debug;
