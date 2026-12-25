-- +goose Up
-- A permission group names the devices its device permissions are about, as it did its children.
CREATE TABLE group_device (
    group_id  TEXT NOT NULL REFERENCES perm_group(id) ON DELETE CASCADE,
    device_id TEXT NOT NULL REFERENCES device(id) ON DELETE CASCADE,
    PRIMARY KEY (group_id, device_id)
);
CREATE INDEX group_device_device ON group_device (device_id);

-- Until now a group's children stood for the devices they use.
INSERT INTO group_device (group_id, device_id)
    SELECT DISTINCT gc.group_id, d.id FROM group_child gc
    JOIN device_assignment_child a ON a.child_id = gc.child_id
    JOIN device d ON d.id = a.device_id AND d.parent_id IS NULL;

-- Until now a rule of one group was also about the children of the person's other groups. The
-- rest gives everyone the access that they had.
CREATE TEMP TABLE reach_child AS SELECT DISTINCT ug.user_id, g.child_id FROM user_group ug JOIN group_child g ON g.group_id = ug.group_id;
CREATE TEMP TABLE reach_device AS SELECT DISTINCT ug.user_id, g.device_id FROM user_group ug JOIN group_device g ON g.group_id = ug.group_id;

-- A group with rules gets the children and devices that all its members see anyway.
INSERT OR IGNORE INTO group_child (group_id, child_id)
    SELECT ug.group_id, r.child_id FROM user_group ug JOIN reach_child r ON r.user_id = ug.user_id
    WHERE EXISTS (SELECT 1 FROM perm_group_rule x WHERE x.group_id = ug.group_id)
    AND NOT EXISTS (SELECT 1 FROM user_group m WHERE m.group_id = ug.group_id
        AND NOT EXISTS (SELECT 1 FROM reach_child x WHERE x.user_id = m.user_id AND x.child_id = r.child_id));
INSERT OR IGNORE INTO group_device (group_id, device_id)
    SELECT ug.group_id, r.device_id FROM user_group ug JOIN reach_device r ON r.user_id = ug.user_id
    WHERE EXISTS (SELECT 1 FROM perm_group_rule x WHERE x.group_id = ug.group_id)
    AND NOT EXISTS (SELECT 1 FROM user_group m WHERE m.group_id = ug.group_id
        AND NOT EXISTS (SELECT 1 FROM reach_device x WHERE x.user_id = m.user_id AND x.device_id = r.device_id));

CREATE TEMP TABLE scoped_rule AS SELECT group_id, permission, effect,
    permission NOT LIKE 'devices.%' AND permission <> 'screenshots.delete' AS child FROM perm_group_rule
    WHERE permission IN ('children.view', 'children.edit', 'children.time', 'chores.manage', 'requests.decide', 'reports.view', 'screenshots.delete')
    OR (permission LIKE 'devices.%' AND permission <> 'devices.enroll');

-- Whoever shares a group with people who see less gets a group of their own, checked first. With
-- a group that follows the identity provider it only denies, or leaving that group would not end
-- what it allowed.
CREATE TEMP TABLE own_group AS SELECT u.id AS user_id, lower(hex(randomblob(16))) AS group_id, u.name,
    EXISTS (SELECT 1 FROM user_group ug JOIN perm_group g ON g.id = ug.group_id WHERE ug.user_id = u.id AND g.idp_claim <> '') AS synced
    FROM user u WHERE u.is_admin = 0 AND (
        EXISTS (SELECT 1 FROM user_group ug JOIN scoped_rule s ON s.group_id = ug.group_id AND s.child JOIN reach_child r ON r.user_id = u.id
            WHERE ug.user_id = u.id AND NOT EXISTS (SELECT 1 FROM group_child x WHERE x.group_id = ug.group_id AND x.child_id = r.child_id))
        OR EXISTS (SELECT 1 FROM user_group ug JOIN scoped_rule s ON s.group_id = ug.group_id AND NOT s.child JOIN reach_device r ON r.user_id = u.id
            WHERE ug.user_id = u.id AND NOT EXISTS (SELECT 1 FROM group_device x WHERE x.group_id = ug.group_id AND x.device_id = r.device_id)));
INSERT INTO perm_group (id, name, note) SELECT group_id, substr('Access of ' || name, 1, 120),
    'Made by an update, so that this person keeps the access they had when each group''s permissions came to be only about its own children and devices.' FROM own_group;
INSERT INTO perm_group_rule (group_id, permission, effect)
    SELECT group_id, permission, effect FROM (
        SELECT o.group_id, o.synced, s.permission, s.effect,
            row_number() OVER (PARTITION BY o.user_id, s.permission ORDER BY ug.position, ug.group_id) AS n
        FROM own_group o JOIN user_group ug ON ug.user_id = o.user_id JOIN scoped_rule s ON s.group_id = ug.group_id)
    WHERE n = 1 AND (effect = 'deny' OR NOT synced);
INSERT INTO group_child (group_id, child_id) SELECT o.group_id, r.child_id FROM own_group o JOIN reach_child r ON r.user_id = o.user_id;
INSERT INTO group_device (group_id, device_id) SELECT o.group_id, r.device_id FROM own_group o JOIN reach_device r ON r.user_id = o.user_id;
UPDATE user_group SET position = position + 1 WHERE user_id IN (SELECT user_id FROM own_group);
INSERT INTO user_group (user_id, group_id, position) SELECT user_id, group_id, 0 FROM own_group;

DROP TABLE own_group;
DROP TABLE scoped_rule;
DROP TABLE reach_device;
DROP TABLE reach_child;

-- +goose Down
DROP TABLE group_device;
