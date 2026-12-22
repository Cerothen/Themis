-- Themis schema, clean-slate refactor (replaces migrations 1 to 43).
-- Generated once from a template; edit here directly from now on.
-- Every editable item carries the common columns name, note, color,
-- created_at, updated_at, created_by, updated_by (internal/entity.Meta).

-- +goose Up

-- ============================================================ access
CREATE TABLE user (
    id            TEXT PRIMARY KEY,
    name       TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 120),
    note       TEXT NOT NULL DEFAULT '' CHECK (length(note) <= 4000),
    color TEXT NOT NULL DEFAULT '' CHECK (color = '' OR color GLOB '#[0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F]'),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    created_by TEXT REFERENCES user(id) ON DELETE SET NULL,
    updated_by TEXT REFERENCES user(id) ON DELETE SET NULL,
    username      TEXT NOT NULL DEFAULT '',
    email         TEXT NOT NULL DEFAULT '',
    is_admin INTEGER NOT NULL DEFAULT 0 CHECK (is_admin IN (0, 1)),
    disabled INTEGER NOT NULL DEFAULT 0 CHECK (disabled IN (0, 1)),
    theme         TEXT NOT NULL DEFAULT '',
    language      TEXT NOT NULL DEFAULT '',
    timezone      TEXT NOT NULL DEFAULT '',
    date_format   TEXT NOT NULL DEFAULT '',
    last_login_at TEXT
);
CREATE UNIQUE INDEX user_username ON user (username) WHERE username <> '';

CREATE TABLE user_identity (
    user_id       TEXT NOT NULL REFERENCES user(id) ON DELETE CASCADE,
    provider      TEXT NOT NULL CHECK (provider IN ('builtin', 'oidc', 'forward')),
    issuer        TEXT NOT NULL DEFAULT '',
    subject       TEXT NOT NULL CHECK (subject <> ''),
    email         TEXT NOT NULL DEFAULT '',
    password_hash TEXT NOT NULL DEFAULT '',
    created_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    last_used_at  TEXT,
    PRIMARY KEY (provider, issuer, subject),
    CHECK ((provider = 'builtin') = (password_hash <> ''))
);
CREATE INDEX user_identity_user ON user_identity (user_id);

CREATE TABLE perm_group (
    id        TEXT PRIMARY KEY,
    name       TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 120),
    note       TEXT NOT NULL DEFAULT '' CHECK (length(note) <= 4000),
    color TEXT NOT NULL DEFAULT '' CHECK (color = '' OR color GLOB '#[0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F]'),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    created_by TEXT REFERENCES user(id) ON DELETE SET NULL,
    updated_by TEXT REFERENCES user(id) ON DELETE SET NULL,
    idp_claim TEXT NOT NULL DEFAULT ''
);

CREATE TABLE perm_group_rule (
    group_id   TEXT NOT NULL REFERENCES perm_group(id) ON DELETE CASCADE,
    permission TEXT NOT NULL CHECK (permission <> ''),
    effect     TEXT NOT NULL CHECK (effect IN ('allow', 'deny')),
    PRIMARY KEY (group_id, permission)
);

-- A user's groups in order; the first allow or deny wins.
CREATE TABLE user_group (
    user_id  TEXT NOT NULL REFERENCES user(id) ON DELETE CASCADE,
    group_id TEXT NOT NULL REFERENCES perm_group(id) ON DELETE CASCADE,
    position INTEGER NOT NULL CHECK (position >= 0),
    PRIMARY KEY (user_id, group_id)
);

CREATE TABLE group_child (
    group_id TEXT NOT NULL REFERENCES perm_group(id) ON DELETE CASCADE,
    child_id TEXT NOT NULL REFERENCES child(id) ON DELETE CASCADE,
    PRIMARY KEY (group_id, child_id)
);
CREATE INDEX group_child_child ON group_child (child_id);

CREATE TABLE personal_token (
    id               TEXT PRIMARY KEY,
    user_id          TEXT NOT NULL REFERENCES user(id) ON DELETE CASCADE,
    name             TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 120),
    token_hash       BLOB NOT NULL UNIQUE,
    permissions_json TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(permissions_json)),
    expires_at       TEXT,
    last_used_at     TEXT,
    revoked_at       TEXT,
    created_at       TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

-- scs session store.
CREATE TABLE sessions (
    token  TEXT PRIMARY KEY,
    data   BLOB NOT NULL,
    expiry REAL NOT NULL
);
CREATE INDEX sessions_expiry ON sessions (expiry);

-- Signed-in sessions per user, for the Sessions list and sign-out.
CREATE TABLE user_session (
    id           TEXT PRIMARY KEY,
    user_id      TEXT NOT NULL REFERENCES user(id) ON DELETE CASCADE,
    token_hash   BLOB NOT NULL UNIQUE,
    provider     TEXT NOT NULL DEFAULT '',
    user_agent   TEXT NOT NULL DEFAULT '',
    address      TEXT NOT NULL DEFAULT '',
    created_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    last_seen_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

-- Login throttling per account or address.
CREATE TABLE login_attempt (
    key          TEXT PRIMARY KEY,
    failures     INTEGER NOT NULL DEFAULT 0 CHECK (failures >= 0),
    locked_until TEXT,
    updated_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

-- ============================================================ primaries
CREATE TABLE child (
    id                  TEXT PRIMARY KEY,
    name       TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 120),
    note       TEXT NOT NULL DEFAULT '' CHECK (length(note) <= 4000),
    color TEXT NOT NULL DEFAULT '' CHECK (color = '' OR color GLOB '#[0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F]'),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    created_by TEXT REFERENCES user(id) ON DELETE SET NULL,
    updated_by TEXT REFERENCES user(id) ON DELETE SET NULL,
    grade               TEXT NOT NULL DEFAULT '' CHECK (grade IN ('', 'JK', 'SK', '1', '2', '3', '4', '5', '6', '7', '8')),
    birth_year          INTEGER CHECK (birth_year IS NULL OR birth_year BETWEEN 1900 AND 2200),
    avatar_kind         TEXT NOT NULL DEFAULT 'symbol' CHECK (avatar_kind IN ('symbol', 'png')),
    avatar_symbol       TEXT NOT NULL DEFAULT '',
    earning_override_id TEXT REFERENCES earning(id) ON DELETE SET NULL,
    reduced_motion INTEGER NOT NULL DEFAULT 0 CHECK (reduced_motion IN (0, 1)),
    colorblind_mode INTEGER NOT NULL DEFAULT 0 CHECK (colorblind_mode IN (0, 1)),
    high_contrast INTEGER NOT NULL DEFAULT 0 CHECK (high_contrast IN (0, 1))
);

CREATE TABLE child_avatar (
    child_id   TEXT PRIMARY KEY REFERENCES child(id) ON DELETE CASCADE,
    png        BLOB NOT NULL CHECK (length(png) > 0),
    sha256     TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

-- Sign-in on shared devices; only salted hashes (symbol id, pattern dot sequence).
CREATE TABLE child_credential (
    child_id    TEXT PRIMARY KEY REFERENCES child(id) ON DELETE CASCADE,
    kind        TEXT NOT NULL CHECK (kind IN ('none', 'pin', 'password', 'symbol', 'pattern')),
    secret_hash TEXT NOT NULL DEFAULT '' CHECK ((kind = 'none') = (secret_hash = '')),
    updated_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

CREATE TABLE device (
    id               TEXT PRIMARY KEY,
    name       TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 120),
    note       TEXT NOT NULL DEFAULT '' CHECK (length(note) <= 4000),
    color TEXT NOT NULL DEFAULT '' CHECK (color = '' OR color GLOB '#[0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F]'),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    created_by TEXT REFERENCES user(id) ON DELETE SET NULL,
    updated_by TEXT REFERENCES user(id) ON DELETE SET NULL,
    os               TEXT NOT NULL CHECK (os IN ('android', 'ios', 'windows', 'macos')),
    model            TEXT NOT NULL DEFAULT '',
    manufacturer     TEXT NOT NULL DEFAULT '',
    os_version       TEXT NOT NULL DEFAULT '',
    sdk              INTEGER NOT NULL DEFAULT 0,
    agent_version    TEXT NOT NULL DEFAULT '',
    debug_build      INTEGER NOT NULL DEFAULT 0 CHECK (debug_build IN (0, 1)),
    -- Certificate (hex SHA-256) the installed app is signed with; updates need the same one.
    signed_by        TEXT NOT NULL DEFAULT '',
    -- Chrome version of the web view that runs games, 0 when unknown.
    web_engine       INTEGER NOT NULL DEFAULT 0,
    control_tier     TEXT NOT NULL DEFAULT 'notify',
    public_key       BLOB NOT NULL,
    timezone         TEXT NOT NULL DEFAULT '',
    battery          INTEGER CHECK (battery IS NULL OR battery BETWEEN 0 AND 100),
    phone_number     TEXT NOT NULL DEFAULT '',
    info_json        TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(info_json)),
    -- Set for the app in another user account of a device: the device, and the account's key on it.
    parent_id        TEXT REFERENCES device(id) ON DELETE CASCADE,
    user_key         TEXT NOT NULL DEFAULT '',
    preset_json      TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(preset_json)),
    agent_package_id TEXT REFERENCES agent_package(id) ON DELETE SET NULL,
    enrolled_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    last_seen_at     TEXT,
    -- When the device said it would check in again; silence until then is normal.
    next_checkin_at  TEXT,
    last_rules_at    TEXT,
    rules_revision   INTEGER,
    last_upload_at   TEXT,
    silent_since     TEXT
);
CREATE INDEX device_os ON device (os);
CREATE UNIQUE INDEX device_account ON device (parent_id, user_key) WHERE parent_id IS NOT NULL;

-- User accounts a device reported, and what a parent chose for each.
CREATE TABLE device_user (
    device_id TEXT NOT NULL REFERENCES device(id) ON DELETE CASCADE,
    key       TEXT NOT NULL CHECK (key <> ''),
    name      TEXT NOT NULL DEFAULT '',
    kind      TEXT NOT NULL CHECK (kind IN ('main', 'user', 'admin', 'guest', 'restricted')),
    managed   INTEGER NOT NULL DEFAULT 0 CHECK (managed IN (0, 1)),
    child_id  TEXT REFERENCES child(id) ON DELETE SET NULL,
    -- No rules in this account: a parent's own on a shared computer.
    exempt    INTEGER NOT NULL DEFAULT 0 CHECK (exempt IN (0, 1)),
    -- Only these apps (and the system's own) are allowed in this account.
    software_group_id TEXT REFERENCES software_group(id) ON DELETE SET NULL,
    PRIMARY KEY (device_id, key)
);
CREATE INDEX device_user_child ON device_user (child_id);
CREATE INDEX device_user_software ON device_user (software_group_id);

CREATE TABLE device_assignment (
    device_id        TEXT PRIMARY KEY REFERENCES device(id) ON DELETE CASCADE,
    login_mode       TEXT NOT NULL DEFAULT 'default_child' CHECK (login_mode IN ('default_child', 'ask')),
    default_child_id TEXT REFERENCES child(id) ON DELETE SET NULL
);

CREATE TABLE device_assignment_child (
    device_id TEXT NOT NULL REFERENCES device_assignment(device_id) ON DELETE CASCADE,
    child_id  TEXT NOT NULL REFERENCES child(id) ON DELETE CASCADE,
    PRIMARY KEY (device_id, child_id)
);
CREATE INDEX device_assignment_child_child ON device_assignment_child (child_id);

CREATE TABLE device_capability (
    device_id  TEXT NOT NULL REFERENCES device(id) ON DELETE CASCADE,
    feature_id TEXT NOT NULL,
    available INTEGER NOT NULL DEFAULT 0 CHECK (available IN (0, 1)),
    reason     TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (device_id, feature_id)
);

CREATE TABLE device_challenge (
    nonce      TEXT PRIMARY KEY,
    device_id  TEXT NOT NULL REFERENCES device(id) ON DELETE CASCADE,
    expires_at TEXT NOT NULL
);

CREATE TABLE device_command (
    id           TEXT PRIMARY KEY,
    device_id    TEXT NOT NULL REFERENCES device(id) ON DELETE CASCADE,
    kind         TEXT NOT NULL,
    payload_json TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(payload_json)),
    created_by   TEXT REFERENCES user(id) ON DELETE SET NULL,
    created_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    delivered_at TEXT,
    acked_at     TEXT,
    status       TEXT NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'delivered', 'done', 'failed', 'cancelled')),
    result_json  TEXT NOT NULL DEFAULT '{}'
);
CREATE INDEX device_command_device ON device_command (device_id, status);

-- Newest fix only; history is in location_point.
CREATE TABLE device_location (
    device_id   TEXT PRIMARY KEY REFERENCES device(id) ON DELETE CASCADE,
    lat         REAL NOT NULL CHECK (lat BETWEEN -90 AND 90),
    lon         REAL NOT NULL CHECK (lon BETWEEN -180 AND 180),
    accuracy_m  REAL,
    provider    TEXT NOT NULL DEFAULT '',
    located_at  TEXT NOT NULL,
    received_at TEXT NOT NULL
);

-- Only the device's own WireGuard config; network mode is a policy setting.
CREATE TABLE device_network (
    device_id        TEXT PRIMARY KEY REFERENCES device(id) ON DELETE CASCADE,
    wireguard_sealed BLOB,
    updated_at       TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

CREATE TABLE device_now (
    device_id         TEXT PRIMARY KEY REFERENCES device(id) ON DELETE CASCADE,
    child_id          TEXT REFERENCES child(id) ON DELETE SET NULL,
    state             TEXT NOT NULL CHECK (state IN ('screen_off', 'choose_child', 'no_rules', 'paused', 'locked', 'limited', 'unlimited', 'released')),
    remaining_seconds INTEGER CHECK (remaining_seconds >= 0),
    package_name      TEXT NOT NULL DEFAULT '',
    reported_at       TEXT NOT NULL
);

CREATE TABLE device_override_pin (
    device_id     TEXT PRIMARY KEY REFERENCES device(id) ON DELETE CASCADE,
    pin_encrypted BLOB NOT NULL,
    pin_hash      TEXT NOT NULL,
    rotated_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

CREATE TABLE device_token (
    token_hash BLOB PRIMARY KEY,
    device_id  TEXT NOT NULL REFERENCES device(id) ON DELETE CASCADE,
    expires_at TEXT NOT NULL
);

CREATE TABLE device_wake (
    device_id  TEXT PRIMARY KEY REFERENCES device(id) ON DELETE CASCADE,
    kind       TEXT NOT NULL CHECK (kind IN ('fcm', 'unifiedpush')),
    target     TEXT NOT NULL CHECK (length(target) BETWEEN 1 AND 4096),
    p256dh     TEXT NOT NULL DEFAULT '',
    auth       TEXT NOT NULL DEFAULT '',
    updated_at TEXT NOT NULL,
    last_ok_at TEXT,
    last_error TEXT NOT NULL DEFAULT ''
);

CREATE TABLE enrollment_token (
    id          TEXT PRIMARY KEY,
    token_hash  BLOB NOT NULL UNIQUE,
    os          TEXT NOT NULL DEFAULT 'android' CHECK (os IN ('android', 'ios', 'windows', 'macos')),
    created_by  TEXT REFERENCES user(id) ON DELETE SET NULL,
    expires_at  TEXT NOT NULL,
    used_at     TEXT,
    device_id   TEXT REFERENCES device(id) ON DELETE SET NULL,
    parent_id   TEXT REFERENCES device(id) ON DELETE CASCADE, -- a ticket for another account of this device
    preset_json TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(preset_json))
);

-- Device certificates from the internal CA. No FK to device: a force-deleted
-- device keeps its certificate so it can ask to reconnect.
CREATE TABLE device_cert (
    serial      TEXT PRIMARY KEY,
    device_id   TEXT NOT NULL,
    fingerprint TEXT NOT NULL UNIQUE,
    not_before  TEXT NOT NULL,
    not_after   TEXT NOT NULL,
    revoked_at  TEXT,
    reason      TEXT NOT NULL DEFAULT '',
    created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);
CREATE INDEX device_cert_device ON device_cert (device_id);

CREATE TABLE reconnect_request (
    id            TEXT PRIMARY KEY,
    device_id     TEXT NOT NULL,
    fingerprint   TEXT NOT NULL,
    name          TEXT NOT NULL DEFAULT '',
    model         TEXT NOT NULL DEFAULT '',
    os            TEXT NOT NULL CHECK (os IN ('android', 'ios', 'windows', 'macos')),
    agent_version TEXT NOT NULL DEFAULT '',
    first_seen_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    last_seen_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    status        TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected')),
    decided_by    TEXT REFERENCES user(id) ON DELETE SET NULL,
    decided_at    TEXT
);
CREATE UNIQUE INDEX reconnect_request_pending ON reconnect_request (device_id) WHERE status = 'pending';

-- ============================================================ policies
CREATE TABLE policy (
    id            TEXT PRIMARY KEY,
    name       TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 120),
    note       TEXT NOT NULL DEFAULT '' CHECK (length(note) <= 4000),
    color TEXT NOT NULL DEFAULT '' CHECK (color = '' OR color GLOB '#[0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F]'),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    created_by TEXT REFERENCES user(id) ON DELETE SET NULL,
    updated_by TEXT REFERENCES user(id) ON DELETE SET NULL,
    kind          TEXT NOT NULL CHECK (kind IN ('child', 'device')),
    os            TEXT CHECK (os IS NULL OR os IN ('android', 'ios', 'windows', 'macos')),
    is_default INTEGER NOT NULL DEFAULT 0 CHECK (is_default IN (0, 1)),
    settings_json TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(settings_json) AND json_type(settings_json) = 'object'),
    CHECK ((kind = 'child') = (os IS NULL)),
    CHECK (is_default = 0 OR kind = 'device')
);
CREATE UNIQUE INDEX policy_default_os ON policy (os) WHERE is_default = 1;

-- The undeletable Default Device Policies.
-- +goose StatementBegin
CREATE TRIGGER policy_default_keep BEFORE DELETE ON policy
WHEN OLD.is_default = 1
BEGIN
    SELECT RAISE(ABORT, 'default policy cannot be deleted');
END;
-- +goose StatementEnd

-- Ordered policies of a child or a device (exactly one owner); top = position 0.
-- Default policies are never linked: they always end the chain.
CREATE TABLE policy_link (
    policy_id TEXT NOT NULL REFERENCES policy(id) ON DELETE CASCADE,
    child_id  TEXT REFERENCES child(id) ON DELETE CASCADE,
    device_id TEXT REFERENCES device(id) ON DELETE CASCADE,
    position  INTEGER NOT NULL CHECK (position >= 0),
    CHECK ((child_id IS NULL) <> (device_id IS NULL))
);
CREATE UNIQUE INDEX policy_link_child ON policy_link (child_id, policy_id) WHERE child_id IS NOT NULL;
CREATE UNIQUE INDEX policy_link_device ON policy_link (device_id, policy_id) WHERE device_id IS NOT NULL;
CREATE INDEX policy_link_policy ON policy_link (policy_id);

-- +goose StatementBegin
CREATE TRIGGER policy_link_kind BEFORE INSERT ON policy_link
BEGIN
    SELECT RAISE(ABORT, 'policy kind does not match its owner')
    WHERE (SELECT kind FROM policy WHERE id = NEW.policy_id) <> CASE WHEN NEW.child_id IS NOT NULL THEN 'child' ELSE 'device' END
       OR (SELECT is_default FROM policy WHERE id = NEW.policy_id) = 1
       OR (NEW.device_id IS NOT NULL AND (SELECT os FROM policy WHERE id = NEW.policy_id) <> (SELECT os FROM device WHERE id = NEW.device_id));
END;
-- +goose StatementEnd

-- Building blocks linked into a policy, ordered per kind; first match wins.
CREATE TABLE policy_item (
    policy_id         TEXT NOT NULL REFERENCES policy(id) ON DELETE CASCADE,
    kind              TEXT NOT NULL CHECK (kind IN ('software', 'hardware', 'wifi', 'schedule', 'domain', 'phone', 'place')),
    position          INTEGER NOT NULL CHECK (position >= 0),
    software_group_id TEXT REFERENCES software_group(id) ON DELETE CASCADE,
    hardware_group_id TEXT REFERENCES hardware_group(id) ON DELETE CASCADE,
    wifi_group_id     TEXT REFERENCES wifi_group(id) ON DELETE CASCADE,
    schedule_id       TEXT REFERENCES schedule(id) ON DELETE CASCADE,
    domain_group_id   TEXT REFERENCES domain_group(id) ON DELETE CASCADE,
    phone_group_id    TEXT REFERENCES phone_group(id) ON DELETE CASCADE,
    place_id          TEXT REFERENCES place(id) ON DELETE CASCADE,
    action            TEXT NOT NULL DEFAULT '',
    limit_minutes     INTEGER NOT NULL DEFAULT 0 CHECK (limit_minutes BETWEEN 0 AND 1440),
    PRIMARY KEY (policy_id, kind, position),
    CHECK ((software_group_id IS NOT NULL) + (hardware_group_id IS NOT NULL) + (wifi_group_id IS NOT NULL) + (schedule_id IS NOT NULL)
         + (domain_group_id IS NOT NULL) + (phone_group_id IS NOT NULL) + (place_id IS NOT NULL) = 1),
    CHECK (CASE kind
        WHEN 'software' THEN software_group_id IS NOT NULL AND action IN ('allow', 'deny', 'limit')
        WHEN 'hardware' THEN hardware_group_id IS NOT NULL AND action = ''
        WHEN 'wifi'     THEN wifi_group_id IS NOT NULL AND action = ''
        WHEN 'schedule' THEN schedule_id IS NOT NULL AND action = ''
        WHEN 'domain'   THEN domain_group_id IS NOT NULL AND action IN ('allow', 'deny')
        WHEN 'phone'    THEN phone_group_id IS NOT NULL AND action IN ('allow', 'deny')
        WHEN 'place'    THEN place_id IS NOT NULL AND action IN ('arrive', 'leave', 'both')
    END),
    CHECK (action = 'limit' OR limit_minutes = 0)
);
CREATE UNIQUE INDEX policy_item_software_group_id ON policy_item (software_group_id, policy_id) WHERE software_group_id IS NOT NULL;
CREATE UNIQUE INDEX policy_item_hardware_group_id ON policy_item (hardware_group_id, policy_id) WHERE hardware_group_id IS NOT NULL;
CREATE UNIQUE INDEX policy_item_wifi_group_id ON policy_item (wifi_group_id, policy_id) WHERE wifi_group_id IS NOT NULL;
CREATE UNIQUE INDEX policy_item_schedule_id ON policy_item (schedule_id, policy_id) WHERE schedule_id IS NOT NULL;
CREATE UNIQUE INDEX policy_item_domain_group_id ON policy_item (domain_group_id, policy_id) WHERE domain_group_id IS NOT NULL;
CREATE UNIQUE INDEX policy_item_phone_group_id ON policy_item (phone_group_id, policy_id) WHERE phone_group_id IS NOT NULL;
CREATE UNIQUE INDEX policy_item_place_id ON policy_item (place_id, policy_id) WHERE place_id IS NOT NULL;

-- ============================================================ primitives
CREATE TABLE software_group (
    id TEXT PRIMARY KEY,
    name       TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 120),
    note       TEXT NOT NULL DEFAULT '' CHECK (length(note) <= 4000),
    color TEXT NOT NULL DEFAULT '' CHECK (color = '' OR color GLOB '#[0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F]'),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    created_by TEXT REFERENCES user(id) ON DELETE SET NULL,
    updated_by TEXT REFERENCES user(id) ON DELETE SET NULL,
    os TEXT NOT NULL CHECK (os IN ('android', 'ios', 'windows', 'macos'))
);

CREATE TABLE software_group_member (
    group_id     TEXT NOT NULL REFERENCES software_group(id) ON DELETE CASCADE,
    package_name TEXT NOT NULL CHECK (package_name <> ''),
    PRIMARY KEY (group_id, package_name)
);

CREATE TABLE hardware_group (
    id TEXT PRIMARY KEY,
    name       TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 120),
    note       TEXT NOT NULL DEFAULT '' CHECK (length(note) <= 4000),
    color TEXT NOT NULL DEFAULT '' CHECK (color = '' OR color GLOB '#[0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F]'),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    created_by TEXT REFERENCES user(id) ON DELETE SET NULL,
    updated_by TEXT REFERENCES user(id) ON DELETE SET NULL,
    os TEXT NOT NULL CHECK (os IN ('android', 'ios', 'windows', 'macos'))
);

CREATE TABLE hardware_group_item (
    group_id   TEXT NOT NULL REFERENCES hardware_group(id) ON DELETE CASCADE,
    feature_id TEXT NOT NULL CHECK (feature_id <> ''),
    action     TEXT NOT NULL CHECK (action IN ('allow', 'block')),
    PRIMARY KEY (group_id, feature_id)
);

CREATE TABLE wifi_group (
    id TEXT PRIMARY KEY,
    name       TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 120),
    note       TEXT NOT NULL DEFAULT '' CHECK (length(note) <= 4000),
    color TEXT NOT NULL DEFAULT '' CHECK (color = '' OR color GLOB '#[0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F]'),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    created_by TEXT REFERENCES user(id) ON DELETE SET NULL,
    updated_by TEXT REFERENCES user(id) ON DELETE SET NULL
);

CREATE TABLE wifi_network (
    group_id        TEXT NOT NULL REFERENCES wifi_group(id) ON DELETE CASCADE,
    position        INTEGER NOT NULL CHECK (position >= 0),
    ssid            TEXT NOT NULL CHECK (length(ssid) BETWEEN 1 AND 32),
    action          TEXT NOT NULL CHECK (action IN ('add', 'allow', 'block')),
    security        TEXT NOT NULL DEFAULT 'wpa2' CHECK (security IN ('open', 'wpa2', 'wpa3', 'wpa2_wpa3')),
    password_sealed BLOB,
    hidden INTEGER NOT NULL DEFAULT 0 CHECK (hidden IN (0, 1)),
    auto_join INTEGER NOT NULL DEFAULT 1 CHECK (auto_join IN (0, 1)),
    PRIMARY KEY (group_id, position),
    UNIQUE (group_id, ssid),
    CHECK (action = 'add' OR password_sealed IS NULL)
);

CREATE TABLE schedule (
    id TEXT PRIMARY KEY,
    name       TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 120),
    note       TEXT NOT NULL DEFAULT '' CHECK (length(note) <= 4000),
    color TEXT NOT NULL DEFAULT '' CHECK (color = '' OR color GLOB '#[0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F]'),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    created_by TEXT REFERENCES user(id) ON DELETE SET NULL,
    updated_by TEXT REFERENCES user(id) ON DELETE SET NULL
);

-- Window modes: unlimited, time_limited, no_access. Earning ("can earn time
-- with questions") works on unlimited and time_limited and always pays into
-- the child's bank; banked time can be spent only in time_limited windows.
CREATE TABLE schedule_window (
    schedule_id       TEXT NOT NULL REFERENCES schedule(id) ON DELETE CASCADE,
    position          INTEGER NOT NULL CHECK (position >= 0),
    days_mask         INTEGER NOT NULL CHECK (days_mask BETWEEN 1 AND 127),
    start_local       TEXT NOT NULL CHECK (start_local GLOB '[0-2][0-9]:[0-5][0-9]' AND start_local < '24:00'),
    end_local         TEXT NOT NULL CHECK (end_local GLOB '[0-2][0-9]:[0-5][0-9]' AND end_local <= '24:00'),
    mode              TEXT NOT NULL CHECK (mode IN ('unlimited', 'time_limited', 'no_access')),
    limit_minutes     INTEGER NOT NULL DEFAULT 0 CHECK (limit_minutes BETWEEN 0 AND 1440),
    earning_allowed INTEGER NOT NULL DEFAULT 0 CHECK (earning_allowed IN (0, 1)),
    earning_id        TEXT REFERENCES earning(id),
    allow_bank INTEGER NOT NULL DEFAULT 0 CHECK (allow_bank IN (0, 1)),
    lock_status_bar INTEGER NOT NULL DEFAULT 0 CHECK (lock_status_bar IN (0, 1)),
    software_group_id TEXT REFERENCES software_group(id) ON DELETE SET NULL,
    PRIMARY KEY (schedule_id, position),
    CHECK (mode = 'time_limited' OR limit_minutes = 0),
    CHECK (mode <> 'no_access' OR earning_allowed = 0),
    CHECK (mode = 'time_limited' OR allow_bank = 0),
    CHECK (earning_allowed = 0 OR earning_id IS NOT NULL),
    CHECK (earning_allowed = 1 OR earning_id IS NULL),
    CHECK (lock_status_bar = 0 OR mode = 'no_access')
);
CREATE INDEX schedule_window_earning ON schedule_window (earning_id) WHERE earning_id IS NOT NULL;

CREATE TABLE holiday (
    id         TEXT PRIMARY KEY,
    name       TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 120),
    note       TEXT NOT NULL DEFAULT '' CHECK (length(note) <= 4000),
    color TEXT NOT NULL DEFAULT '' CHECK (color = '' OR color GLOB '#[0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F]'),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    created_by TEXT REFERENCES user(id) ON DELETE SET NULL,
    updated_by TEXT REFERENCES user(id) ON DELETE SET NULL,
    start_date TEXT NOT NULL CHECK (start_date GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
    end_date TEXT NOT NULL CHECK (end_date GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
    behavior   TEXT NOT NULL CHECK (behavior IN ('as_day', 'unlimited', 'no_access')),
    weekday    INTEGER NOT NULL DEFAULT 0 CHECK (weekday BETWEEN 0 AND 7),
    CHECK (end_date >= start_date),
    CHECK ((behavior = 'as_day') = (weekday BETWEEN 1 AND 7))
);

-- Holidays of a schedule, ordered; the first covering a date wins.
CREATE TABLE schedule_holiday (
    schedule_id TEXT NOT NULL REFERENCES schedule(id) ON DELETE CASCADE,
    holiday_id  TEXT NOT NULL REFERENCES holiday(id) ON DELETE CASCADE,
    position    INTEGER NOT NULL CHECK (position >= 0),
    PRIMARY KEY (schedule_id, holiday_id)
);
CREATE INDEX schedule_holiday_holiday ON schedule_holiday (holiday_id);

CREATE TABLE domain_group (
    id                TEXT PRIMARY KEY,
    name       TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 120),
    note       TEXT NOT NULL DEFAULT '' CHECK (length(note) <= 4000),
    color TEXT NOT NULL DEFAULT '' CHECK (color = '' OR color GLOB '#[0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F]'),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    created_by TEXT REFERENCES user(id) ON DELETE SET NULL,
    updated_by TEXT REFERENCES user(id) ON DELETE SET NULL,
    source_url        TEXT NOT NULL DEFAULT '',
    source_format     TEXT NOT NULL DEFAULT 'plain' CHECK (source_format IN ('hosts', 'adblock', 'plain')),
    refresh_hours     INTEGER NOT NULL DEFAULT 24 CHECK (refresh_hours BETWEEN 1 AND 720),
    last_refreshed_at TEXT,
    last_error        TEXT NOT NULL DEFAULT '',
    source_hash       TEXT NOT NULL DEFAULT ''
);

CREATE TABLE domain_group_entry (
    group_id    TEXT NOT NULL REFERENCES domain_group(id) ON DELETE CASCADE,
    domain      TEXT NOT NULL CHECK (domain <> ''),
    from_source INTEGER NOT NULL DEFAULT 0 CHECK (from_source IN (0, 1)),
    PRIMARY KEY (group_id, domain)
) WITHOUT ROWID;

CREATE TABLE phone_group (
    id TEXT PRIMARY KEY,
    name       TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 120),
    note       TEXT NOT NULL DEFAULT '' CHECK (length(note) <= 4000),
    color TEXT NOT NULL DEFAULT '' CHECK (color = '' OR color GLOB '#[0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F]'),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    created_by TEXT REFERENCES user(id) ON DELETE SET NULL,
    updated_by TEXT REFERENCES user(id) ON DELETE SET NULL
);

CREATE TABLE phone_group_entry (
    group_id TEXT NOT NULL REFERENCES phone_group(id) ON DELETE CASCADE,
    number   TEXT NOT NULL CHECK (number <> ''),
    label    TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (group_id, number)
);

CREATE TABLE place (
    id       TEXT PRIMARY KEY,
    name       TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 120),
    note       TEXT NOT NULL DEFAULT '' CHECK (length(note) <= 4000),
    color TEXT NOT NULL DEFAULT '' CHECK (color = '' OR color GLOB '#[0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F]'),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    created_by TEXT REFERENCES user(id) ON DELETE SET NULL,
    updated_by TEXT REFERENCES user(id) ON DELETE SET NULL,
    address  TEXT NOT NULL DEFAULT '',
    lat      REAL NOT NULL CHECK (lat BETWEEN -90 AND 90),
    lon      REAL NOT NULL CHECK (lon BETWEEN -180 AND 180),
    radius_m INTEGER NOT NULL DEFAULT 150 CHECK (radius_m BETWEEN 50 AND 5000)
);

-- ============================================================ learning
CREATE TABLE custom_game (
    id           TEXT PRIMARY KEY CHECK (length(id) BETWEEN 1 AND 64),
    created_at   TEXT NOT NULL,
    -- What a parent decided about the permissions its versions ask for: {"camera": true, "internet:example.org": false}.
    allowed_json TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(allowed_json))
);

CREATE TABLE custom_game_version (
    game_id       TEXT NOT NULL REFERENCES custom_game(id) ON DELETE CASCADE,
    version       TEXT NOT NULL CHECK (length(version) BETWEEN 1 AND 32),
    package_hash  TEXT NOT NULL CHECK (length(package_hash) = 64),
    size          INTEGER NOT NULL,
    unpacked_size INTEGER NOT NULL,
    files         INTEGER NOT NULL,
    manifest_json TEXT NOT NULL,
    uploaded_at   TEXT NOT NULL,
    uploaded_by   TEXT REFERENCES user(id) ON DELETE SET NULL,
    PRIMARY KEY (game_id, version)
);

CREATE TABLE custom_game_state (
    child_id   TEXT NOT NULL REFERENCES child(id) ON DELETE CASCADE,
    game_id    TEXT NOT NULL REFERENCES custom_game(id) ON DELETE CASCADE,
    state_json TEXT NOT NULL CHECK (length(state_json) <= 65536),
    updated_at TEXT NOT NULL,
    device_id  TEXT REFERENCES device(id) ON DELETE SET NULL,
    PRIMARY KEY (child_id, game_id)
);

CREATE TABLE custom_game_session (
    id                TEXT PRIMARY KEY,
    child_id          TEXT REFERENCES child(id) ON DELETE CASCADE,
    device_id         TEXT REFERENCES device(id) ON DELETE SET NULL,
    game_id           TEXT NOT NULL,
    version           TEXT NOT NULL,
    package_hash      TEXT NOT NULL,
    grade             TEXT NOT NULL,
    seed              TEXT NOT NULL CHECK (length(seed) BETWEEN 1 AND 20),
    settings_json     TEXT NOT NULL,
    replay_state_json TEXT NOT NULL DEFAULT '',
    passed INTEGER NOT NULL DEFAULT 0 CHECK (passed IN (0, 1)),
    skipped INTEGER NOT NULL DEFAULT 0 CHECK (skipped IN (0, 1) AND NOT (skipped AND passed)),
    arcade INTEGER NOT NULL DEFAULT 0 CHECK (arcade IN (0, 1)),
    awarded_seconds   INTEGER NOT NULL DEFAULT 0,
    score             REAL,
    max_score         REAL,
    stars             INTEGER CHECK (stars IS NULL OR stars BETWEEN 0 AND 5),
    duration_ms       INTEGER CHECK (duration_ms IS NULL OR duration_ms >= 0),
    telemetry_json    TEXT NOT NULL DEFAULT '',
    played_at         TEXT NOT NULL,
    received_at       TEXT NOT NULL,
    FOREIGN KEY (game_id, version) REFERENCES custom_game_version(game_id, version) ON DELETE RESTRICT
);
CREATE INDEX custom_game_session_child ON custom_game_session (child_id, played_at);

-- Every game: native (agent-only), built-in (seeded from shared/games/registry.yaml) or custom.
CREATE TABLE game (
    id             TEXT PRIMARY KEY,
    name       TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 120),
    note       TEXT NOT NULL DEFAULT '' CHECK (length(note) <= 4000),
    color TEXT NOT NULL DEFAULT '' CHECK (color = '' OR color GLOB '#[0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F]'),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    created_by TEXT REFERENCES user(id) ON DELETE SET NULL,
    updated_by TEXT REFERENCES user(id) ON DELETE SET NULL,
    type           TEXT NOT NULL CHECK (type IN ('native', 'builtin', 'custom')),
    key            TEXT NOT NULL UNIQUE CHECK (key <> ''),
    category       TEXT NOT NULL DEFAULT '',
    grade_min      INTEGER NOT NULL DEFAULT -1 CHECK (grade_min BETWEEN -1 AND 8),
    grade_max      INTEGER NOT NULL DEFAULT 8 CHECK (grade_max BETWEEN grade_min AND 8),
    custom_game_id TEXT REFERENCES custom_game(id) ON DELETE CASCADE,
    -- Skipping this game costs none of an earning profile's skips.
    free_skips     INTEGER NOT NULL DEFAULT 0 CHECK (free_skips IN (0, 1)),
    -- Values for the fields of the manifest's settingsSchema.
    settings_json  TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(settings_json)),
    CHECK (type <> 'custom' OR custom_game_id IS NOT NULL)
);

CREATE TABLE game_group (
    id TEXT PRIMARY KEY,
    name       TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 120),
    note       TEXT NOT NULL DEFAULT '' CHECK (length(note) <= 4000),
    color TEXT NOT NULL DEFAULT '' CHECK (color = '' OR color GLOB '#[0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F]'),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    created_by TEXT REFERENCES user(id) ON DELETE SET NULL,
    updated_by TEXT REFERENCES user(id) ON DELETE SET NULL
);

CREATE TABLE game_group_member (
    group_id TEXT NOT NULL REFERENCES game_group(id) ON DELETE CASCADE,
    game_id  TEXT NOT NULL REFERENCES game(id) ON DELETE CASCADE,
    position INTEGER NOT NULL CHECK (position >= 0),
    PRIMARY KEY (group_id, game_id)
);

CREATE TABLE earning (
    id                     TEXT PRIMARY KEY,
    name       TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 120),
    note       TEXT NOT NULL DEFAULT '' CHECK (length(note) <= 4000),
    color TEXT NOT NULL DEFAULT '' CHECK (color = '' OR color GLOB '#[0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F]'),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    created_by TEXT REFERENCES user(id) ON DELETE SET NULL,
    updated_by TEXT REFERENCES user(id) ON DELETE SET NULL,
    seconds_per_correct    INTEGER NOT NULL DEFAULT 60 CHECK (seconds_per_correct BETWEEN 15 AND 3600 AND seconds_per_correct % 15 = 0),
    max_minutes_per_window INTEGER NOT NULL DEFAULT 30 CHECK (max_minutes_per_window BETWEEN 1 AND 600),
    skips                  INTEGER NOT NULL DEFAULT 3 CHECK (skips BETWEEN 0 AND 50),
    skip_window_minutes    INTEGER NOT NULL DEFAULT 60 CHECK (skip_window_minutes BETWEEN 1 AND 1440),
    min_seconds            INTEGER NOT NULL DEFAULT 3 CHECK (min_seconds BETWEEN 0 AND 120),
    bankable INTEGER NOT NULL DEFAULT 1 CHECK (bankable IN (0, 1)),
    time_multiplier_pct    INTEGER NOT NULL DEFAULT 100 CHECK (time_multiplier_pct IN (25, 50, 100, 200)),
    arcade_to_learning INTEGER NOT NULL DEFAULT 0 CHECK (arcade_to_learning IN (0, 1))
);

-- Deleting an Earning turns earning off on the windows that used it.
-- +goose StatementBegin
CREATE TRIGGER earning_unlink BEFORE DELETE ON earning
BEGIN
    UPDATE schedule_window SET earning_allowed = 0, earning_id = NULL WHERE earning_id = OLD.id;
END;
-- +goose StatementEnd

CREATE TABLE earning_item (
    earning_id    TEXT NOT NULL REFERENCES earning(id) ON DELETE CASCADE,
    position      INTEGER NOT NULL CHECK (position >= 0),
    game_id       TEXT REFERENCES game(id) ON DELETE CASCADE,
    game_group_id TEXT REFERENCES game_group(id) ON DELETE CASCADE,
    weight        INTEGER NOT NULL DEFAULT 1 CHECK (weight BETWEEN 1 AND 10),
    grade_offset  INTEGER NOT NULL DEFAULT 0 CHECK (grade_offset BETWEEN -2 AND 2),
    PRIMARY KEY (earning_id, position),
    CHECK ((game_id IS NULL) <> (game_group_id IS NULL))
);

-- Free-time games of a child, ordered.
CREATE TABLE child_arcade (
    child_id      TEXT NOT NULL REFERENCES child(id) ON DELETE CASCADE,
    position      INTEGER NOT NULL CHECK (position >= 0),
    game_id       TEXT REFERENCES game(id) ON DELETE CASCADE,
    game_group_id TEXT REFERENCES game_group(id) ON DELETE CASCADE,
    PRIMARY KEY (child_id, position),
    CHECK ((game_id IS NULL) <> (game_group_id IS NULL))
);

CREATE TABLE chore (
    id             TEXT PRIMARY KEY,
    name       TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 120),
    note       TEXT NOT NULL DEFAULT '' CHECK (length(note) <= 4000),
    color TEXT NOT NULL DEFAULT '' CHECK (color = '' OR color GLOB '#[0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F]'),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    created_by TEXT REFERENCES user(id) ON DELETE SET NULL,
    updated_by TEXT REFERENCES user(id) ON DELETE SET NULL,
    reward_seconds INTEGER NOT NULL CHECK (reward_seconds BETWEEN 15 AND 14400 AND reward_seconds % 15 = 0),
    days           INTEGER NOT NULL DEFAULT 127 CHECK (days BETWEEN 0 AND 127),
    kind           TEXT NOT NULL DEFAULT 'repeat' CHECK (kind IN ('repeat', 'once')),
    expires_at     TEXT,
    CHECK (kind = 'once' OR expires_at IS NULL)
);

CREATE TABLE chore_child (
    chore_id TEXT NOT NULL REFERENCES chore(id) ON DELETE CASCADE,
    child_id TEXT NOT NULL REFERENCES child(id) ON DELETE CASCADE,
    PRIMARY KEY (chore_id, child_id)
);
CREATE INDEX chore_child_child ON chore_child (child_id);

CREATE TABLE chore_done (
    id         TEXT PRIMARY KEY,
    chore_id   TEXT NOT NULL REFERENCES chore(id) ON DELETE CASCADE,
    child_id   TEXT NOT NULL REFERENCES child(id) ON DELETE CASCADE,
    device_id  TEXT REFERENCES device(id) ON DELETE SET NULL,
    day        TEXT NOT NULL,
    status     TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'denied')),
    decided_by TEXT REFERENCES user(id) ON DELETE SET NULL,
    decided_at TEXT,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    UNIQUE (chore_id, child_id, day)
);

-- ============================================================ time
CREATE TABLE temp_window (
    id              TEXT PRIMARY KEY CHECK (length(id) BETWEEN 1 AND 64),
    child_id        TEXT NOT NULL REFERENCES child(id) ON DELETE CASCADE,
    mode            TEXT NOT NULL CHECK (mode IN ('unlimited', 'time_limited', 'no_access', 'pause')),
    limit_minutes   INTEGER NOT NULL DEFAULT 0 CHECK (limit_minutes BETWEEN 0 AND 1440),
    earning_allowed INTEGER NOT NULL DEFAULT 0 CHECK (earning_allowed IN (0, 1)),
    allow_bank INTEGER NOT NULL DEFAULT 0 CHECK (allow_bank IN (0, 1)),
    starts_at       TEXT NOT NULL,
    ends_at         TEXT NOT NULL,
    created_by      TEXT REFERENCES user(id) ON DELETE SET NULL,
    device_id       TEXT REFERENCES device(id) ON DELETE SET NULL,
    created_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    CHECK (ends_at > starts_at),
    CHECK (mode IN ('unlimited', 'time_limited') OR earning_allowed = 0),
    CHECK (mode = 'time_limited' OR allow_bank = 0)
);
CREATE INDEX temp_window_child ON temp_window (child_id, ends_at);

CREATE TABLE time_ledger (
    id          TEXT PRIMARY KEY,
    child_id    TEXT NOT NULL REFERENCES child(id) ON DELETE CASCADE,
    device_id   TEXT REFERENCES device(id) ON DELETE SET NULL,
    kind        TEXT NOT NULL CHECK (kind IN ('used', 'earned', 'banked', 'bank_spent', 'granted', 'expired', 'taken', 'chore')),
    seconds     INTEGER NOT NULL CHECK (seconds >= 0),
    window_ref  TEXT,
    occurred_at TEXT NOT NULL,
    device_seq  INTEGER,
    created_by  TEXT REFERENCES user(id) ON DELETE SET NULL,
    UNIQUE (device_id, device_seq)
);
CREATE INDEX time_ledger_child ON time_ledger (child_id, occurred_at);

CREATE TABLE time_request (
    id              TEXT PRIMARY KEY,
    child_id        TEXT NOT NULL REFERENCES child(id) ON DELETE CASCADE,
    device_id       TEXT REFERENCES device(id) ON DELETE SET NULL,
    minutes         INTEGER NOT NULL CHECK (minutes BETWEEN 1 AND 240),
    reason          TEXT NOT NULL DEFAULT '',
    status          TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'denied')),
    granted_minutes INTEGER NOT NULL DEFAULT 0 CHECK (granted_minutes >= 0),
    decided_by      TEXT REFERENCES user(id) ON DELETE SET NULL,
    decided_at      TEXT,
    created_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

CREATE TABLE app_request (
    id                TEXT PRIMARY KEY,
    child_id          TEXT NOT NULL REFERENCES child(id) ON DELETE CASCADE,
    device_id         TEXT REFERENCES device(id) ON DELETE SET NULL,
    package_name      TEXT NOT NULL CHECK (package_name <> ''),
    label             TEXT NOT NULL DEFAULT '',
    status            TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'denied')),
    software_group_id TEXT REFERENCES software_group(id) ON DELETE SET NULL,
    decided_by        TEXT REFERENCES user(id) ON DELETE SET NULL,
    decided_at        TEXT,
    created_at        TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

-- ============================================================ apps
CREATE TABLE app (
    package_name TEXT PRIMARY KEY CHECK (package_name <> ''),
    label        TEXT NOT NULL DEFAULT '',
    is_system INTEGER NOT NULL DEFAULT 0 CHECK (is_system IN (0, 1)),
    updated_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

CREATE TABLE app_icon (
    package_name TEXT PRIMARY KEY REFERENCES app(package_name) ON DELETE CASCADE,
    png          BLOB NOT NULL CHECK (length(png) > 0),
    updated_at   TEXT NOT NULL
);

CREATE TABLE device_app (
    device_id    TEXT NOT NULL REFERENCES device(id) ON DELETE CASCADE,
    package_name TEXT NOT NULL REFERENCES app(package_name) ON DELETE CASCADE,
    version      TEXT NOT NULL DEFAULT '',
    launchable INTEGER NOT NULL DEFAULT 1 CHECK (launchable IN (0, 1)),
    PRIMARY KEY (device_id, package_name)
);

-- Agent installers served by /app and /app/{os}.
CREATE TABLE agent_package (
    id           TEXT PRIMARY KEY,
    name       TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 120),
    note       TEXT NOT NULL DEFAULT '' CHECK (length(note) <= 4000),
    color TEXT NOT NULL DEFAULT '' CHECK (color = '' OR color GLOB '#[0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F]'),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    created_by TEXT REFERENCES user(id) ON DELETE SET NULL,
    updated_by TEXT REFERENCES user(id) ON DELETE SET NULL,
    os           TEXT NOT NULL CHECK (os IN ('android', 'ios', 'windows', 'macos')),
    version      TEXT NOT NULL CHECK (version <> ''),
    package_name TEXT NOT NULL DEFAULT '',
    version_code INTEGER NOT NULL DEFAULT 0,
    min_sdk      INTEGER NOT NULL DEFAULT 0,
    sha256       TEXT NOT NULL CHECK (length(sha256) = 64),
    size         INTEGER NOT NULL CHECK (size > 0),
    -- Certificate (hex SHA-256) the app was signed with, for systems the server signs for.
    signed_by    TEXT NOT NULL DEFAULT '',
    is_default INTEGER NOT NULL DEFAULT 0 CHECK (is_default IN (0, 1))
);
CREATE UNIQUE INDEX agent_package_default ON agent_package (os) WHERE is_default = 1;

-- ============================================================ ops
CREATE TABLE notify_target (
    id            TEXT PRIMARY KEY,
    name       TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 120),
    note       TEXT NOT NULL DEFAULT '' CHECK (length(note) <= 4000),
    color TEXT NOT NULL DEFAULT '' CHECK (color = '' OR color GLOB '#[0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F]'),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    created_by TEXT REFERENCES user(id) ON DELETE SET NULL,
    updated_by TEXT REFERENCES user(id) ON DELETE SET NULL,
    owner_user_id TEXT REFERENCES user(id) ON DELETE CASCADE,
    service       TEXT NOT NULL CHECK (service <> ''),
    config_sealed BLOB NOT NULL,
    events_json   TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(events_json)),
    enabled INTEGER NOT NULL DEFAULT 1 CHECK (enabled IN (0, 1)),
    quiet_start   TEXT NOT NULL DEFAULT '' CHECK (quiet_start = '' OR quiet_start GLOB '[0-2][0-9]:[0-5][0-9]'),
    quiet_end     TEXT NOT NULL DEFAULT '' CHECK (quiet_end = '' OR quiet_end GLOB '[0-2][0-9]:[0-5][0-9]'),
    language      TEXT NOT NULL DEFAULT '' CHECK (language IN ('', 'en', 'fr', 'de', 'it')),
    min_urgency   TEXT NOT NULL DEFAULT 'low' CHECK (min_urgency IN ('low', 'normal', 'high')),
    last_ok_at    TEXT,
    last_error    TEXT NOT NULL DEFAULT ''
);

-- Edit locks: one holder per item, renewed while the editor is active.
CREATE TABLE edit_lock (
    entity_type TEXT NOT NULL,
    entity_id   TEXT NOT NULL,
    user_id     TEXT NOT NULL REFERENCES user(id) ON DELETE CASCADE,
    session_id  TEXT NOT NULL,
    acquired_at TEXT NOT NULL,
    expires_at  TEXT NOT NULL,
    PRIMARY KEY (entity_type, entity_id)
) WITHOUT ROWID;

-- Days each data kind is kept; 0 = forever.
CREATE TABLE retention (
    kind       TEXT PRIMARY KEY,
    days       INTEGER NOT NULL CHECK (days >= 0),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    updated_by TEXT REFERENCES user(id) ON DELETE SET NULL
);

-- Server settings edited in the web UI (key/value).
CREATE TABLE setting (
    key        TEXT PRIMARY KEY,
    value_json TEXT NOT NULL CHECK (json_valid(value_json)),
    updated_by TEXT REFERENCES user(id) ON DELETE SET NULL,
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);

CREATE TABLE rules_revision (
    id       INTEGER PRIMARY KEY CHECK (id = 1),
    revision INTEGER NOT NULL
);
INSERT INTO rules_revision (id, revision) VALUES (1, 1);

CREATE TABLE backup_run (
    id          TEXT PRIMARY KEY,
    started_at  TEXT NOT NULL,
    finished_at TEXT,
    scheduled INTEGER NOT NULL DEFAULT 0 CHECK (scheduled IN (0, 1)),
    ok INTEGER NOT NULL DEFAULT 0 CHECK (ok IN (0, 1)),
    path        TEXT NOT NULL DEFAULT '',
    size        INTEGER NOT NULL DEFAULT 0,
    error       TEXT NOT NULL DEFAULT ''
);

CREATE TABLE file_transfer (
    id           TEXT PRIMARY KEY,
    device_id    TEXT NOT NULL REFERENCES device(id) ON DELETE CASCADE,
    direction    TEXT NOT NULL CHECK (direction IN ('download', 'upload')),
    path         TEXT NOT NULL CHECK (path <> ''),
    size         INTEGER NOT NULL DEFAULT 0 CHECK (size >= 0),
    received     INTEGER NOT NULL DEFAULT 0 CHECK (received >= 0),
    sha256       TEXT NOT NULL DEFAULT '',
    status       TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'transferring', 'done', 'failed', 'expired')),
    error        TEXT NOT NULL DEFAULT '',
    requested_by TEXT REFERENCES user(id) ON DELETE SET NULL,
    created_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    expires_at   TEXT NOT NULL
);

-- ============================================================ history
CREATE TABLE audit_log (
    id           TEXT PRIMARY KEY,
    actor_kind   TEXT NOT NULL,
    actor_id     TEXT NOT NULL,
    action       TEXT NOT NULL,
    target       TEXT NOT NULL DEFAULT '',
    details_json TEXT NOT NULL DEFAULT '{}',
    at           TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);
CREATE INDEX audit_log_at ON audit_log (at);

CREATE TABLE usage_daily (
    device_id    TEXT NOT NULL REFERENCES device(id) ON DELETE CASCADE,
    child_id     TEXT NOT NULL REFERENCES child(id) ON DELETE CASCADE,
    day TEXT NOT NULL CHECK (day GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
    package_name TEXT NOT NULL CHECK (package_name <> ''),
    seconds      INTEGER NOT NULL CHECK (seconds >= 0),
    PRIMARY KEY (device_id, child_id, day, package_name)
);
CREATE INDEX usage_daily_day ON usage_daily (day);

CREATE TABLE dns_daily (
    device_id TEXT NOT NULL REFERENCES device(id) ON DELETE CASCADE,
    child_id  TEXT NOT NULL REFERENCES child(id) ON DELETE CASCADE,
    day TEXT NOT NULL CHECK (day GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
    domain    TEXT NOT NULL CHECK (domain <> ''),
    app       TEXT NOT NULL DEFAULT '',
    queries   INTEGER NOT NULL CHECK (queries >= 0),
    blocked   INTEGER NOT NULL CHECK (blocked >= 0),
    PRIMARY KEY (device_id, child_id, day, domain, app)
);
CREATE INDEX dns_daily_day ON dns_daily (day);

CREATE TABLE dns_hidden (
    pattern TEXT PRIMARY KEY CHECK (pattern <> '')
);

CREATE TABLE web_visit (
    id         TEXT PRIMARY KEY,
    child_id   TEXT NOT NULL REFERENCES child(id) ON DELETE CASCADE,
    device_id  TEXT REFERENCES device(id) ON DELETE SET NULL,
    device_seq INTEGER NOT NULL,
    url        TEXT NOT NULL CHECK (url <> ''),
    host       TEXT NOT NULL CHECK (host <> ''),
    browser    TEXT NOT NULL DEFAULT '',
    visited_at TEXT NOT NULL,
    UNIQUE (device_id, device_seq)
);
CREATE INDEX web_visit_child_time ON web_visit (child_id, visited_at);
CREATE INDEX web_visit_time ON web_visit (visited_at);

CREATE TABLE call_log (
    id             TEXT PRIMARY KEY,
    device_id      TEXT NOT NULL REFERENCES device(id) ON DELETE CASCADE,
    device_call_id INTEGER NOT NULL,
    child_id       TEXT REFERENCES child(id) ON DELETE SET NULL,
    number         TEXT NOT NULL DEFAULT '',
    direction      TEXT NOT NULL CHECK (direction IN ('incoming', 'outgoing', 'missed', 'rejected', 'blocked')),
    started_at     TEXT NOT NULL,
    duration_s     INTEGER NOT NULL DEFAULT 0 CHECK (duration_s >= 0),
    emergency INTEGER NOT NULL DEFAULT 0 CHECK (emergency IN (0, 1)),
    UNIQUE (device_id, device_call_id)
);
CREATE INDEX call_log_started ON call_log (started_at);

CREATE TABLE screenshot (
    id           TEXT PRIMARY KEY,
    device_id    TEXT NOT NULL REFERENCES device(id) ON DELETE CASCADE,
    command_id   TEXT REFERENCES device_command(id) ON DELETE SET NULL,
    requested_by TEXT REFERENCES user(id) ON DELETE SET NULL,
    taken_at     TEXT NOT NULL,
    content_type TEXT NOT NULL,
    size         INTEGER NOT NULL
);
CREATE INDEX screenshot_taken ON screenshot (taken_at);

CREATE TABLE location_point (
    id         TEXT PRIMARY KEY,
    device_id  TEXT NOT NULL REFERENCES device(id) ON DELETE CASCADE,
    child_id   TEXT REFERENCES child(id) ON DELETE SET NULL,
    lat        REAL NOT NULL CHECK (lat BETWEEN -90 AND 90),
    lon        REAL NOT NULL CHECK (lon BETWEEN -180 AND 180),
    accuracy_m REAL,
    at         TEXT NOT NULL
);
CREATE INDEX location_point_device ON location_point (device_id, at);

CREATE TABLE place_event (
    id        TEXT PRIMARY KEY,
    place_id  TEXT NOT NULL REFERENCES place(id) ON DELETE CASCADE,
    device_id TEXT NOT NULL REFERENCES device(id) ON DELETE CASCADE,
    child_id  TEXT REFERENCES child(id) ON DELETE SET NULL,
    kind      TEXT NOT NULL CHECK (kind IN ('arrive', 'leave')),
    at        TEXT NOT NULL
);
CREATE INDEX place_event_at ON place_event (at);

-- +goose Down
SELECT RAISE(ABORT, 'the initial schema cannot be rolled back');
