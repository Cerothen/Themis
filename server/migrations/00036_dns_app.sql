-- +goose Up
-- Domains looked up per app: the app (package name) that asked, '' when the tablet could not tell
-- (before Android 10). The key gains the app, so the table is rebuilt.
CREATE TABLE dns_daily_new (
    device_id TEXT NOT NULL REFERENCES device(id) ON DELETE CASCADE,
    child_id  TEXT NOT NULL REFERENCES child(id) ON DELETE CASCADE,
    day       TEXT NOT NULL CHECK (day GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
    domain    TEXT NOT NULL CHECK (domain <> ''),
    app       TEXT NOT NULL DEFAULT '',
    queries   INTEGER NOT NULL CHECK (queries >= 0),
    blocked   INTEGER NOT NULL CHECK (blocked >= 0),
    PRIMARY KEY (device_id, child_id, day, domain, app)
);
INSERT INTO dns_daily_new (device_id, child_id, day, domain, queries, blocked)
    SELECT device_id, child_id, day, domain, queries, blocked FROM dns_daily;
DROP TABLE dns_daily;
ALTER TABLE dns_daily_new RENAME TO dns_daily;
CREATE INDEX dns_daily_child_day ON dns_daily (child_id, day);

-- Patterns of domains left out of the domain report (they are still counted and filtered).
-- `*` matches any run of characters; `*.example.com` also matches example.com itself.
CREATE TABLE dns_hidden (
    pattern TEXT PRIMARY KEY CHECK (pattern <> '')
);

-- +goose Down
DROP TABLE dns_hidden;
DELETE FROM dns_daily WHERE app <> '';
CREATE TABLE dns_daily_old (
    device_id TEXT NOT NULL REFERENCES device(id) ON DELETE CASCADE,
    child_id  TEXT NOT NULL REFERENCES child(id) ON DELETE CASCADE,
    day       TEXT NOT NULL CHECK (day GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
    domain    TEXT NOT NULL CHECK (domain <> ''),
    queries   INTEGER NOT NULL CHECK (queries >= 0),
    blocked   INTEGER NOT NULL CHECK (blocked >= 0),
    PRIMARY KEY (device_id, child_id, day, domain)
);
INSERT INTO dns_daily_old SELECT device_id, child_id, day, domain, queries, blocked FROM dns_daily;
DROP TABLE dns_daily;
ALTER TABLE dns_daily_old RENAME TO dns_daily;
CREATE INDEX dns_daily_child_day ON dns_daily (child_id, day);
