-- +goose Up
-- Software parents keep to put on devices: uploaded installers, and entries that name an app of a
-- store or a package manager. One copy of each software is the active one.
CREATE TABLE app_file_new (
    id           TEXT PRIMARY KEY,
    name         TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 120),
    created_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    created_by   TEXT REFERENCES user(id) ON DELETE SET NULL,
    os           TEXT NOT NULL CHECK (os IN ('android', 'ios', 'windows', 'macos')),
    source       TEXT NOT NULL DEFAULT 'file' CHECK (source <> ''),
    -- What the store or package manager calls it.
    store_id     TEXT NOT NULL DEFAULT '',
    file_name    TEXT NOT NULL DEFAULT '',
    -- The id that software groups and the lists of installed apps use.
    package_name TEXT NOT NULL DEFAULT '',
    version      TEXT NOT NULL DEFAULT '',
    version_code INTEGER NOT NULL DEFAULT 0,
    min_sdk      INTEGER NOT NULL DEFAULT 0,
    -- What makes a Windows installer ask no questions.
    arguments    TEXT NOT NULL DEFAULT '' CHECK (length(arguments) <= 500),
    sha256       TEXT NOT NULL DEFAULT '',
    size         INTEGER NOT NULL DEFAULT 0 CHECK (size >= 0),
    is_active    INTEGER NOT NULL DEFAULT 0 CHECK (is_active IN (0, 1)),
    CHECK (CASE source WHEN 'file' THEN file_name <> '' AND length(sha256) = 64 AND size > 0 ELSE store_id <> '' END)
);
INSERT INTO app_file_new (id, name, created_at, created_by, os, file_name, package_name, version, version_code, min_sdk, arguments, sha256, size)
    SELECT id, name, created_at, created_by, os, file_name, package_name, version, version_code, min_sdk, arguments, sha256, size FROM app_file;
DROP TABLE app_file;
ALTER TABLE app_file_new RENAME TO app_file;
UPDATE app_file SET is_active = 1 WHERE id IN (
    SELECT id FROM (SELECT id, row_number() OVER (PARTITION BY os, coalesce(nullif(lower(package_name), ''), lower(name)) ORDER BY version_code DESC, created_at DESC, id DESC) AS n FROM app_file) WHERE n = 1);
CREATE UNIQUE INDEX app_file_active ON app_file (os, coalesce(nullif(lower(package_name), ''), lower(name))) WHERE is_active = 1;

-- Software groups whose apps have to be on a device.
CREATE TABLE device_software (
    device_id         TEXT NOT NULL REFERENCES device(id) ON DELETE CASCADE,
    software_group_id TEXT NOT NULL REFERENCES software_group(id) ON DELETE CASCADE,
    PRIMARY KEY (device_id, software_group_id)
);
CREATE INDEX device_software_group ON device_software (software_group_id);

-- +goose Down
DROP TABLE device_software;
DROP INDEX app_file_active;
DELETE FROM app_file WHERE source <> 'file' OR os NOT IN ('android', 'windows');
CREATE TABLE app_file_old (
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
    arguments    TEXT NOT NULL DEFAULT '' CHECK (length(arguments) <= 500),
    sha256       TEXT NOT NULL CHECK (length(sha256) = 64),
    size         INTEGER NOT NULL CHECK (size > 0)
);
INSERT INTO app_file_old SELECT id, name, created_at, created_by, os, file_name, package_name, version, version_code, min_sdk, arguments, sha256, size FROM app_file;
DROP TABLE app_file;
ALTER TABLE app_file_old RENAME TO app_file;
