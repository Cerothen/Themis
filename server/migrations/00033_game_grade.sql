-- +goose Up
-- Per game and grade earning controls, for every child in that grade. No row: on, weight 1, no shift.
CREATE TABLE game_grade (
    type        TEXT NOT NULL,
    grade       TEXT NOT NULL CHECK (grade IN ('JK', 'SK', '1', '2', '3', '4', '5', '6', '7', '8')),
    enabled     INTEGER NOT NULL DEFAULT 1 CHECK (enabled IN (0, 1)),
    weight      INTEGER NOT NULL DEFAULT 1 CHECK (weight BETWEEN 1 AND 10),
    level_shift INTEGER NOT NULL DEFAULT 0 CHECK (level_shift BETWEEN -2 AND 2),
    PRIMARY KEY (type, grade)
);

-- +goose Down
DROP TABLE game_grade;
