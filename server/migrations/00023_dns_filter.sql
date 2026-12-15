-- +goose Up
-- Per-device network settings: the on-device DNS filter (a local VPN) and whether Android's
-- always-on lockdown keeps traffic off the network while it is down.
CREATE TABLE device_network (
    device_id  TEXT PRIMARY KEY REFERENCES device(id) ON DELETE CASCADE,
    dns_filter INTEGER NOT NULL DEFAULT 0 CHECK (dns_filter IN (0, 1)),
    lockdown   INTEGER NOT NULL DEFAULT 0 CHECK (lockdown IN (0, 1))
);

-- Domains blocked or allowed by the DNS filter, for every child (child_id NULL) or one child.
-- A domain matches itself and its subdomains; allow wins over block.
CREATE TABLE domain_rule (
    child_id TEXT REFERENCES child(id) ON DELETE CASCADE,
    domain   TEXT NOT NULL CHECK (domain <> ''),
    action   TEXT NOT NULL CHECK (action IN ('block', 'allow'))
);
CREATE UNIQUE INDEX domain_rule_key ON domain_rule(ifnull(child_id, ''), domain);

-- Domains looked up through the filter, per child and local day (absolute totals the device
-- re-sends). Kept 30 days.
CREATE TABLE dns_daily (
    device_id TEXT NOT NULL REFERENCES device(id) ON DELETE CASCADE,
    child_id  TEXT NOT NULL REFERENCES child(id) ON DELETE CASCADE,
    day       TEXT NOT NULL CHECK (day GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
    domain    TEXT NOT NULL CHECK (domain <> ''),
    queries   INTEGER NOT NULL CHECK (queries >= 0),
    blocked   INTEGER NOT NULL CHECK (blocked >= 0),
    PRIMARY KEY (device_id, child_id, day, domain)
);
CREATE INDEX dns_daily_child_day ON dns_daily (child_id, day);

-- +goose Down
DROP TABLE dns_daily;
DROP TABLE domain_rule;
DROP TABLE device_network;
