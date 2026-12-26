-- +goose Up
-- When a policy applies: a condition of triggers in JSON; null for always.
ALTER TABLE policy ADD COLUMN triggers_json TEXT NOT NULL DEFAULT 'null';
-- The ids of the policies with triggers that are met on a device now, as it last reported.
ALTER TABLE device_now ADD COLUMN active_policies TEXT NOT NULL DEFAULT '[]';

-- +goose Down
ALTER TABLE device_now DROP COLUMN active_policies;
ALTER TABLE policy DROP COLUMN triggers_json;
