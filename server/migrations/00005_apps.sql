-- +goose Up
-- Catalogue of apps seen on any device, and what each device has installed.
CREATE TABLE app (
    package_name TEXT PRIMARY KEY CHECK (package_name <> ''),
    label        TEXT NOT NULL DEFAULT '',
    is_system    INTEGER NOT NULL DEFAULT 0 CHECK (is_system IN (0, 1)),
    updated_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

CREATE TABLE device_app (
    device_id    TEXT NOT NULL REFERENCES device(id) ON DELETE CASCADE,
    package_name TEXT NOT NULL REFERENCES app(package_name) ON DELETE CASCADE,
    version      TEXT NOT NULL DEFAULT '',
    launchable   INTEGER NOT NULL DEFAULT 1 CHECK (launchable IN (0, 1)),
    PRIMARY KEY (device_id, package_name)
);
CREATE INDEX device_app_package ON device_app(package_name);

-- +goose Down
DROP TABLE device_app;
DROP TABLE app;
