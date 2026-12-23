-- +goose Up
-- Why an app doesn't open on the device: a parent suspended it, the rules block it now, or it is switched off there.
ALTER TABLE device_app ADD COLUMN state TEXT NOT NULL DEFAULT '' CHECK (state IN ('', 'suspended', 'blocked', 'disabled'));

-- Installers a parent uploaded, to put on devices.
CREATE TABLE app_file (
    id           TEXT PRIMARY KEY,
    name         TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 120),
    created_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    created_by   TEXT REFERENCES user(id) ON DELETE SET NULL,
    os           TEXT NOT NULL CHECK (os IN ('android', 'windows')),
    file_name    TEXT NOT NULL CHECK (file_name <> ''),
    package_name TEXT NOT NULL DEFAULT '',
    version      TEXT NOT NULL DEFAULT '',
    version_code INTEGER NOT NULL DEFAULT 0,
    min_sdk      INTEGER NOT NULL DEFAULT 0,
    -- What makes a Windows installer ask no questions.
    arguments    TEXT NOT NULL DEFAULT '' CHECK (length(arguments) <= 500),
    sha256       TEXT NOT NULL CHECK (length(sha256) = 64),
    size         INTEGER NOT NULL CHECK (size > 0)
);

-- +goose Down
DROP TABLE app_file;
ALTER TABLE device_app DROP COLUMN state;
