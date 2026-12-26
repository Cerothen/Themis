-- +goose Up
-- Each server gives the Android app a name of its own, and keeps the names it used before.
-- The app id a device reports; empty from apps that don't tell.
ALTER TABLE device ADD COLUMN package_name TEXT NOT NULL DEFAULT '';
-- The app was given root access.
ALTER TABLE device ADD COLUMN root INTEGER NOT NULL DEFAULT 0 CHECK (root IN (0, 1));
-- Why the device couldn't install the newest app, as it reported it; NULL when nothing is wrong.
ALTER TABLE device ADD COLUMN update_problem_json TEXT CHECK (update_problem_json IS NULL OR json_valid(update_problem_json));
-- Other apps of this kind on the device, which would work against ours.
ALTER TABLE device ADD COLUMN other_agents_json TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(other_agents_json));
-- Set while the app was let go but the device is to be set up again under the same record.
ALTER TABLE device ADD COLUMN released_at TEXT;
-- A ticket that sets this device up again instead of adding one.
ALTER TABLE enrollment_token ADD COLUMN again_id TEXT REFERENCES device(id) ON DELETE CASCADE;
-- Whoever hears about a device that lost control also hears what keeps its app from doing its work.
UPDATE notify_target SET events_json = json_insert(events_json, '$[#]', 'device.update_blocked', '$[#]', 'device.other_agent')
    WHERE EXISTS (SELECT 1 FROM json_each(events_json) WHERE value = 'device.tier_drop')
    AND NOT EXISTS (SELECT 1 FROM json_each(events_json) WHERE value = 'device.other_agent');

-- +goose Down
UPDATE notify_target SET events_json = (SELECT json_group_array(value) FROM json_each(events_json) WHERE value NOT IN ('device.update_blocked', 'device.other_agent'));
ALTER TABLE enrollment_token DROP COLUMN again_id;
ALTER TABLE device DROP COLUMN released_at;
ALTER TABLE device DROP COLUMN other_agents_json;
ALTER TABLE device DROP COLUMN update_problem_json;
ALTER TABLE device DROP COLUMN root;
ALTER TABLE device DROP COLUMN package_name;
