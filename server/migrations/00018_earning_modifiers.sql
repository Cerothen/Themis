-- +goose Up
-- A linked game or game group can leave its weight and level shift to the entries below it (NULL), and
-- can make a right answer worth more or less time.
CREATE TABLE earning_item_new (
    earning_id          TEXT NOT NULL REFERENCES earning(id) ON DELETE CASCADE,
    position            INTEGER NOT NULL CHECK (position >= 0),
    game_id             TEXT REFERENCES game(id) ON DELETE CASCADE,
    game_group_id       TEXT REFERENCES game_group(id) ON DELETE CASCADE,
    weight              INTEGER CHECK (weight BETWEEN 1 AND 10),
    grade_offset        INTEGER CHECK (grade_offset BETWEEN -2 AND 2),
    time_multiplier_pct INTEGER CHECK (time_multiplier_pct BETWEEN 25 AND 1000 AND time_multiplier_pct % 25 = 0),
    PRIMARY KEY (earning_id, position),
    CHECK ((game_id IS NULL) <> (game_group_id IS NULL))
);
INSERT INTO earning_item_new (earning_id, position, game_id, game_group_id, weight, grade_offset)
    SELECT earning_id, position, game_id, game_group_id, weight, grade_offset FROM earning_item;
DROP TABLE earning_item;
ALTER TABLE earning_item_new RENAME TO earning_item;

-- +goose Down
CREATE TABLE earning_item_old (
    earning_id    TEXT NOT NULL REFERENCES earning(id) ON DELETE CASCADE,
    position      INTEGER NOT NULL CHECK (position >= 0),
    game_id       TEXT REFERENCES game(id) ON DELETE CASCADE,
    game_group_id TEXT REFERENCES game_group(id) ON DELETE CASCADE,
    weight        INTEGER NOT NULL DEFAULT 1 CHECK (weight BETWEEN 1 AND 10),
    grade_offset  INTEGER NOT NULL DEFAULT 0 CHECK (grade_offset BETWEEN -2 AND 2),
    PRIMARY KEY (earning_id, position),
    CHECK ((game_id IS NULL) <> (game_group_id IS NULL))
);
INSERT INTO earning_item_old (earning_id, position, game_id, game_group_id, weight, grade_offset)
    SELECT earning_id, position, game_id, game_group_id, COALESCE(weight, 1), COALESCE(grade_offset, 0) FROM earning_item;
DROP TABLE earning_item;
ALTER TABLE earning_item_old RENAME TO earning_item;
