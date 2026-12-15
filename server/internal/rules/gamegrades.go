package rules

import (
	"context"
	"slices"
)

// Grades are the school grades a child can be in, in order.
var Grades = []string{"JK", "SK", "1", "2", "3", "4", "5", "6", "7", "8"}

// GameGrade is how one earning game behaves for every child in one grade. It applies on top of
// each child's question mix: a game off here is never asked in that grade, the weight multiplies
// the child's weight, and LevelShift plays the game at an easier (-) or harder (+) grade's level.
type GameGrade struct {
	Type       string `json:"type" doc:"Question type, as in Earning.questionTypes"`
	Grade      string `json:"grade" enum:"JK,SK,1,2,3,4,5,6,7,8"`
	Enabled    bool   `json:"enabled"`
	Weight     int    `json:"weight" minimum:"1" maximum:"10" doc:"Multiplies the child's weight for this game"`
	LevelShift int    `json:"levelShift" minimum:"-2" maximum:"2" doc:"Play at this many grades below (-) or above (+); clamped to JK and 8"`
}

func (g GameGrade) isDefault() bool { return g.Enabled && g.Weight == 1 && g.LevelShift == 0 }

// GameGrades returns the full matrix: every game in every grade, with defaults filled in.
func (s *Service) GameGrades(ctx context.Context) ([]GameGrade, error) {
	saved := map[[2]string]GameGrade{}
	rows, err := s.DB.QueryContext(ctx, `SELECT type, grade, enabled, weight, level_shift FROM game_grade`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var g GameGrade
		if err := rows.Scan(&g.Type, &g.Grade, &g.Enabled, &g.Weight, &g.LevelShift); err != nil {
			return nil, err
		}
		saved[[2]string{g.Type, g.Grade}] = g
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]GameGrade, 0, len(QuestionTypes)*len(Grades))
	for _, t := range QuestionTypes {
		for _, gr := range Grades {
			g, ok := saved[[2]string{t, gr}]
			if !ok {
				g = GameGrade{Type: t, Grade: gr, Enabled: true, Weight: 1}
			}
			out = append(out, g)
		}
	}
	return out, nil
}

// SetGameGrades saves changed cells. Cells left out keep their value; a cell set back to the
// defaults is removed.
func (s *Service) SetGameGrades(ctx context.Context, items []GameGrade) error {
	for _, g := range items {
		if !slices.Contains(QuestionTypes, g.Type) {
			return invalid("unknown question type %q", g.Type)
		}
		if !slices.Contains(Grades, g.Grade) {
			return invalid("unknown grade %q", g.Grade)
		}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, g := range items {
		if g.isDefault() {
			if _, err := tx.ExecContext(ctx, `DELETE FROM game_grade WHERE type = ? AND grade = ?`, g.Type, g.Grade); err != nil {
				return err
			}
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO game_grade (type, grade, enabled, weight, level_shift) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (type, grade) DO UPDATE SET enabled = excluded.enabled, weight = excluded.weight, level_shift = excluded.level_shift`,
			g.Type, g.Grade, g.Enabled, g.Weight, g.LevelShift); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return s.bump(ctx)
}

// bundleGameGrade mirrors GameGrade in agents/android/domain Rules.kt. Only cells that differ
// from the defaults are sent.
type bundleGameGrade struct {
	Type       string `json:"type"`
	Grade      string `json:"grade"`
	Enabled    bool   `json:"enabled"`
	Weight     int    `json:"weight"`
	LevelShift int    `json:"level_shift"`
}

func (s *Service) bundleGameGrades(ctx context.Context) ([]bundleGameGrade, error) {
	all, err := s.GameGrades(ctx)
	if err != nil {
		return nil, err
	}
	out := []bundleGameGrade{}
	for _, g := range all {
		if !g.isDefault() {
			out = append(out, bundleGameGrade{g.Type, g.Grade, g.Enabled, g.Weight, g.LevelShift})
		}
	}
	return out, nil
}
