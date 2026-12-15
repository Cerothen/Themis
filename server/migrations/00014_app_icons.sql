-- +goose Up
-- Launcher icons, one per app (PNG, at most 64 KiB), uploaded by the first device that has the app.
CREATE TABLE app_icon (
    package_name TEXT PRIMARY KEY REFERENCES app(package_name) ON DELETE CASCADE,
    png          BLOB NOT NULL CHECK (length(png) > 0),
    updated_at   TEXT NOT NULL
);

-- +goose Down
DROP TABLE app_icon;
