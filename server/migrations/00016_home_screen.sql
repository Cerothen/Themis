-- +goose Up
-- Apps that can be the home screen of the device that has them.
ALTER TABLE device_app ADD COLUMN home INTEGER NOT NULL DEFAULT 0 CHECK (home IN (0, 1));
-- Whoever hears about a device that let go of its rules also hears that it went back to its own home screen.
UPDATE notify_target SET events_json = json_insert(events_json, '$[#]', 'device.home_failed')
    WHERE EXISTS (SELECT 1 FROM json_each(events_json) WHERE value = 'device.lockout_released')
    AND NOT EXISTS (SELECT 1 FROM json_each(events_json) WHERE value = 'device.home_failed');

-- +goose Down
UPDATE notify_target SET events_json = (SELECT json_group_array(value) FROM json_each(events_json) WHERE value <> 'device.home_failed');
ALTER TABLE device_app DROP COLUMN home;
