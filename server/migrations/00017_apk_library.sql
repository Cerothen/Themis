-- +goose Up
-- APKs a guardian uploaded to install on tablets (files in <dataDir>/media/apks/<id>.apk).
CREATE TABLE apk (
    id           TEXT PRIMARY KEY,
    package_name TEXT NOT NULL CHECK (package_name <> ''),
    label        TEXT NOT NULL DEFAULT '',
    version_code INTEGER NOT NULL,
    version_name TEXT NOT NULL DEFAULT '',
    min_sdk      INTEGER NOT NULL DEFAULT 0,
    sha256       TEXT NOT NULL,
    size         INTEGER NOT NULL CHECK (size > 0),
    uploaded_by  TEXT REFERENCES guardian(id) ON DELETE SET NULL,
    uploaded_at  TEXT NOT NULL,
    UNIQUE (package_name, version_code)
);

-- +goose Down
DROP TABLE apk;
