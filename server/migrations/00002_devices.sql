-- +goose Up
CREATE TABLE device (
    id            TEXT PRIMARY KEY,
    name          TEXT NOT NULL,
    platform      TEXT NOT NULL DEFAULT 'android',
    model         TEXT NOT NULL DEFAULT '',
    manufacturer  TEXT NOT NULL DEFAULT '',
    os_version    TEXT NOT NULL DEFAULT '',
    sdk           INTEGER NOT NULL DEFAULT 0,
    app_version   TEXT NOT NULL DEFAULT '',
    control_tier  TEXT NOT NULL DEFAULT 'notify',
    public_key    BLOB NOT NULL,
    timezone      TEXT NOT NULL DEFAULT '',
    battery       INTEGER,
    last_seen_at  TEXT,
    enrolled_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    preset_json   TEXT NOT NULL DEFAULT '{}'
);

CREATE TABLE enrollment_token (
    id          TEXT PRIMARY KEY,
    token_hash  BLOB NOT NULL UNIQUE,
    created_by  TEXT NOT NULL,
    expires_at  TEXT NOT NULL,
    used_at     TEXT,
    device_id   TEXT,
    preset_json TEXT NOT NULL DEFAULT '{}'
);

CREATE TABLE device_challenge (
    device_id  TEXT NOT NULL REFERENCES device(id) ON DELETE CASCADE,
    nonce      TEXT NOT NULL PRIMARY KEY,
    expires_at TEXT NOT NULL
);

CREATE TABLE device_token (
    token_hash BLOB PRIMARY KEY,
    device_id  TEXT NOT NULL REFERENCES device(id) ON DELETE CASCADE,
    expires_at TEXT NOT NULL
);
CREATE INDEX device_token_device ON device_token(device_id);

CREATE TABLE device_capability (
    device_id  TEXT NOT NULL REFERENCES device(id) ON DELETE CASCADE,
    feature_id TEXT NOT NULL,
    available  INTEGER NOT NULL,
    reason     TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (device_id, feature_id)
);

CREATE TABLE device_command (
    id           TEXT PRIMARY KEY,
    device_id    TEXT NOT NULL REFERENCES device(id) ON DELETE CASCADE,
    kind         TEXT NOT NULL,
    payload_json TEXT NOT NULL DEFAULT '{}',
    created_by   TEXT NOT NULL,
    created_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    delivered_at TEXT,
    acked_at     TEXT,
    status       TEXT NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'delivered', 'done', 'failed', 'cancelled')),
    result_json  TEXT NOT NULL DEFAULT '{}'
);
CREATE INDEX device_command_pending ON device_command(device_id, status);

-- +goose Down
DROP TABLE device_command;
DROP TABLE device_capability;
DROP TABLE device_token;
DROP TABLE device_challenge;
DROP TABLE enrollment_token;
DROP TABLE device;
