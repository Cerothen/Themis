-- +goose Up
-- Software can be open while the schedule gives time ('schedule') or at any time ('allow'). Until now
-- there was only the second, though parents took it for the first, so groups set to it follow the
-- schedule from here on.
CREATE TABLE policy_item_new (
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
        WHEN 'software' THEN software_group_id IS NOT NULL AND action IN ('schedule', 'allow', 'deny', 'limit')
        WHEN 'hardware' THEN hardware_group_id IS NOT NULL AND action = ''
        WHEN 'wifi'     THEN wifi_group_id IS NOT NULL AND action = ''
        WHEN 'schedule' THEN schedule_id IS NOT NULL AND action = ''
        WHEN 'domain'   THEN domain_group_id IS NOT NULL AND action IN ('allow', 'deny')
        WHEN 'phone'    THEN phone_group_id IS NOT NULL AND action IN ('allow', 'deny')
        WHEN 'place'    THEN place_id IS NOT NULL AND action IN ('arrive', 'leave', 'both')
    END),
    CHECK (action = 'limit' OR limit_minutes = 0)
);
INSERT INTO policy_item_new (policy_id, kind, position, software_group_id, hardware_group_id, wifi_group_id, schedule_id, domain_group_id, phone_group_id, place_id, action, limit_minutes)
    SELECT policy_id, kind, position, software_group_id, hardware_group_id, wifi_group_id, schedule_id, domain_group_id, phone_group_id, place_id, CASE WHEN kind = 'software' AND action = 'allow' THEN 'schedule' ELSE action END, limit_minutes FROM policy_item;
DROP TABLE policy_item;
ALTER TABLE policy_item_new RENAME TO policy_item;
CREATE UNIQUE INDEX policy_item_software_group_id ON policy_item (software_group_id, policy_id) WHERE software_group_id IS NOT NULL;
CREATE UNIQUE INDEX policy_item_hardware_group_id ON policy_item (hardware_group_id, policy_id) WHERE hardware_group_id IS NOT NULL;
CREATE UNIQUE INDEX policy_item_wifi_group_id ON policy_item (wifi_group_id, policy_id) WHERE wifi_group_id IS NOT NULL;
CREATE UNIQUE INDEX policy_item_schedule_id ON policy_item (schedule_id, policy_id) WHERE schedule_id IS NOT NULL;
CREATE UNIQUE INDEX policy_item_domain_group_id ON policy_item (domain_group_id, policy_id) WHERE domain_group_id IS NOT NULL;
CREATE UNIQUE INDEX policy_item_phone_group_id ON policy_item (phone_group_id, policy_id) WHERE phone_group_id IS NOT NULL;
CREATE UNIQUE INDEX policy_item_place_id ON policy_item (place_id, policy_id) WHERE place_id IS NOT NULL;

-- +goose Down
CREATE TABLE policy_item_old (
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
INSERT INTO policy_item_old (policy_id, kind, position, software_group_id, hardware_group_id, wifi_group_id, schedule_id, domain_group_id, phone_group_id, place_id, action, limit_minutes)
    SELECT policy_id, kind, position, software_group_id, hardware_group_id, wifi_group_id, schedule_id, domain_group_id, phone_group_id, place_id, CASE WHEN kind = 'software' AND action = 'schedule' THEN 'allow' ELSE action END, limit_minutes FROM policy_item;
DROP TABLE policy_item;
ALTER TABLE policy_item_old RENAME TO policy_item;
CREATE UNIQUE INDEX policy_item_software_group_id ON policy_item (software_group_id, policy_id) WHERE software_group_id IS NOT NULL;
CREATE UNIQUE INDEX policy_item_hardware_group_id ON policy_item (hardware_group_id, policy_id) WHERE hardware_group_id IS NOT NULL;
CREATE UNIQUE INDEX policy_item_wifi_group_id ON policy_item (wifi_group_id, policy_id) WHERE wifi_group_id IS NOT NULL;
CREATE UNIQUE INDEX policy_item_schedule_id ON policy_item (schedule_id, policy_id) WHERE schedule_id IS NOT NULL;
CREATE UNIQUE INDEX policy_item_domain_group_id ON policy_item (domain_group_id, policy_id) WHERE domain_group_id IS NOT NULL;
CREATE UNIQUE INDEX policy_item_phone_group_id ON policy_item (phone_group_id, policy_id) WHERE phone_group_id IS NOT NULL;
CREATE UNIQUE INDEX policy_item_place_id ON policy_item (place_id, policy_id) WHERE place_id IS NOT NULL;
