-- +goose NO TRANSACTION
-- +goose Up
-- A schedule can apply to several children. schedule is referenced by schedule_window, so it is
-- rebuilt with foreign keys off (a DROP would otherwise cascade to the windows).
PRAGMA foreign_keys = OFF;

-- +goose StatementBegin
BEGIN;
DROP INDEX schedule_child;
CREATE TABLE schedule_child (
    schedule_id TEXT NOT NULL REFERENCES schedule(id) ON DELETE CASCADE,
    child_id    TEXT NOT NULL REFERENCES child(id) ON DELETE CASCADE,
    PRIMARY KEY (schedule_id, child_id)
);
INSERT INTO schedule_child SELECT id, child_id FROM schedule;
CREATE INDEX schedule_child_child ON schedule_child(child_id);
CREATE TABLE schedule_new (
    id       TEXT PRIMARY KEY,
    name     TEXT NOT NULL DEFAULT '',
    priority INTEGER NOT NULL DEFAULT 0,
    enabled  INTEGER NOT NULL DEFAULT 1
);
INSERT INTO schedule_new SELECT id, name, priority, enabled FROM schedule;
DROP TABLE schedule;
ALTER TABLE schedule_new RENAME TO schedule;
-- A schedule left with no children is removed with it.
CREATE TRIGGER schedule_child_orphan AFTER DELETE ON schedule_child
WHEN NOT EXISTS (SELECT 1 FROM schedule_child WHERE schedule_id = OLD.schedule_id)
BEGIN
    DELETE FROM schedule WHERE id = OLD.schedule_id;
END;
COMMIT;
-- +goose StatementEnd

PRAGMA foreign_keys = ON;

-- +goose Down
PRAGMA foreign_keys = OFF;

-- +goose StatementBegin
BEGIN;
DROP TRIGGER schedule_child_orphan;
CREATE TABLE schedule_old (
    id       TEXT PRIMARY KEY,
    child_id TEXT NOT NULL REFERENCES child(id) ON DELETE CASCADE,
    name     TEXT NOT NULL DEFAULT '',
    priority INTEGER NOT NULL DEFAULT 0,
    enabled  INTEGER NOT NULL DEFAULT 1
);
INSERT INTO schedule_old SELECT s.id, (SELECT min(child_id) FROM schedule_child c WHERE c.schedule_id = s.id), s.name, s.priority, s.enabled
    FROM schedule s WHERE EXISTS (SELECT 1 FROM schedule_child c WHERE c.schedule_id = s.id);
DROP TABLE schedule_child;
DROP TABLE schedule;
ALTER TABLE schedule_old RENAME TO schedule;
CREATE INDEX schedule_child ON schedule(child_id);
COMMIT;
-- +goose StatementEnd

PRAGMA foreign_keys = ON;
