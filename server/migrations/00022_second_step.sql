-- +goose Up
-- A second step for people who sign in with a password: codes from an app, passkeys, and
-- recovery codes for the day neither is at hand.
ALTER TABLE user ADD COLUMN second_step INTEGER NOT NULL DEFAULT 0 CHECK (second_step IN (0, 1));

CREATE TABLE user_totp (
    user_id    TEXT PRIMARY KEY REFERENCES user(id) ON DELETE CASCADE,
    secret     BLOB NOT NULL, -- sealed
    last_step  INTEGER NOT NULL DEFAULT 0, -- the newest code that was used, so none works twice
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

CREATE TABLE user_passkey (
    id            TEXT PRIMARY KEY,
    user_id       TEXT NOT NULL REFERENCES user(id) ON DELETE CASCADE,
    name          TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 120),
    host          TEXT NOT NULL, -- passkeys belong to one web address
    credential_id BLOB NOT NULL UNIQUE,
    credential    TEXT NOT NULL CHECK (json_valid(credential)),
    created_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    last_used_at  TEXT
);
CREATE INDEX user_passkey_user ON user_passkey (user_id);

CREATE TABLE user_recovery_code (
    user_id   TEXT NOT NULL REFERENCES user(id) ON DELETE CASCADE,
    code_hash BLOB NOT NULL,
    used_at   TEXT,
    PRIMARY KEY (user_id, code_hash)
);

-- +goose Down
DROP TABLE user_recovery_code;
DROP TABLE user_passkey;
DROP TABLE user_totp;
ALTER TABLE user DROP COLUMN second_step;
