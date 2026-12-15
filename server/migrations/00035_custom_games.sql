-- +goose Up
-- Custom HTML5 game packages (.tar) uploaded by admins. See docs/spec/custom-games.md.
CREATE TABLE custom_game (
    id         TEXT PRIMARY KEY CHECK (length(id) BETWEEN 1 AND 64),
    created_at TEXT NOT NULL
);

-- Every uploaded version is kept while a session refers to it, so old sessions can be replayed.
CREATE TABLE custom_game_version (
    game_id        TEXT NOT NULL REFERENCES custom_game (id) ON DELETE CASCADE,
    version        TEXT NOT NULL CHECK (length(version) BETWEEN 1 AND 32),
    package_hash   TEXT NOT NULL CHECK (length(package_hash) = 64),
    size           INTEGER NOT NULL,
    unpacked_size  INTEGER NOT NULL,
    files          INTEGER NOT NULL,
    manifest_json  TEXT NOT NULL,
    uploaded_at    TEXT NOT NULL,
    uploaded_by    TEXT REFERENCES guardian (id) ON DELETE SET NULL,
    PRIMARY KEY (game_id, version)
);

-- Per-child settings: weight in the earning mix (0 = off), rate limit and the game's own settings.
CREATE TABLE child_custom_game (
    child_id      TEXT NOT NULL REFERENCES child (id) ON DELETE CASCADE,
    game_id       TEXT NOT NULL REFERENCES custom_game (id) ON DELETE CASCADE,
    weight        INTEGER NOT NULL DEFAULT 1 CHECK (weight BETWEEN 0 AND 10),
    min_seconds   INTEGER NOT NULL DEFAULT 10 CHECK (min_seconds BETWEEN 3 AND 600),
    settings_json TEXT NOT NULL DEFAULT '{}',
    PRIMARY KEY (child_id, game_id)
);

-- One played puzzle: the full replay tuple. RESTRICT keeps referenced versions from being deleted.
CREATE TABLE custom_game_session (
    id                TEXT PRIMARY KEY,
    child_id          TEXT REFERENCES child (id) ON DELETE CASCADE,
    device_id         TEXT REFERENCES device (id) ON DELETE SET NULL,
    game_id           TEXT NOT NULL,
    version           TEXT NOT NULL,
    package_hash      TEXT NOT NULL,
    grade             TEXT NOT NULL,
    seed              TEXT NOT NULL CHECK (length(seed) BETWEEN 1 AND 20),
    settings_json     TEXT NOT NULL,
    replay_state_json TEXT NOT NULL DEFAULT '',
    passed            INTEGER NOT NULL,
    awarded_seconds   INTEGER NOT NULL DEFAULT 0,
    played_at         TEXT NOT NULL,
    received_at       TEXT NOT NULL,
    FOREIGN KEY (game_id, version) REFERENCES custom_game_version (game_id, version) ON DELETE RESTRICT
);
CREATE INDEX custom_game_session_child ON custom_game_session (child_id, played_at);
CREATE INDEX custom_game_session_version ON custom_game_session (game_id, version);

-- +goose Down
DROP TABLE custom_game_session;
DROP TABLE child_custom_game;
DROP TABLE custom_game_version;
DROP TABLE custom_game;
