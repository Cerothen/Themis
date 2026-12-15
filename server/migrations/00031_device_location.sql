-- +goose Up
-- The latest location a tablet reported. Only the newest is kept: no location history.
CREATE TABLE device_location (
    device_id   TEXT PRIMARY KEY REFERENCES device (id) ON DELETE CASCADE,
    lat         REAL NOT NULL CHECK (lat BETWEEN -90 AND 90),
    lon         REAL NOT NULL CHECK (lon BETWEEN -180 AND 180),
    accuracy_m  REAL,
    provider    TEXT NOT NULL DEFAULT '',
    located_at  TEXT NOT NULL,
    received_at TEXT NOT NULL
);

-- +goose Down
DROP TABLE device_location;
