-- +goose Up
-- Which policies and windows applied to a child on a device and when, for the timeline in the usage
-- report. A policy still in force has no end; windows are written as far ahead as they are known.
CREATE TABLE rule_time (
    device_id     TEXT NOT NULL REFERENCES device(id) ON DELETE CASCADE,
    child_id      TEXT NOT NULL REFERENCES child(id) ON DELETE CASCADE,
    kind          TEXT NOT NULL CHECK (kind IN ('policy', 'window')),
    -- The policy's id, or the window as in the time ledger. Kept when the policy is deleted.
    ref           TEXT NOT NULL,
    name          TEXT NOT NULL DEFAULT '',
    -- The policy's place among the others.
    position      INTEGER NOT NULL DEFAULT 0,
    -- What a policy that applies only at times was triggered by; empty when it isn't known, null for others.
    triggers_json TEXT CHECK (triggers_json IS NULL OR json_valid(triggers_json)),
    mode          TEXT NOT NULL DEFAULT '' CHECK (mode IN ('', 'unlimited', 'time_limited', 'no_access', 'pause')),
    started_at    TEXT NOT NULL,
    ended_at      TEXT CHECK (ended_at > started_at),
    PRIMARY KEY (device_id, child_id, kind, ref, started_at)
);
CREATE INDEX rule_time_child ON rule_time (child_id, started_at);
CREATE INDEX rule_time_ended ON rule_time (ended_at);
-- Which triggers were met, as the device tells it.
ALTER TABLE device_now ADD COLUMN met_triggers TEXT NOT NULL DEFAULT '[]';

-- +goose Down
ALTER TABLE device_now DROP COLUMN met_triggers;
DROP TABLE rule_time;
