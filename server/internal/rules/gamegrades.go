package rules

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
)

// CustomPrefix starts the type of an uploaded custom game: "custom:" + its package id.
const CustomPrefix = "custom:"

// Grades are the school grades a child can be in, in order.
var Grades = []string{"JK", "SK", "1", "2", "3", "4", "5", "6", "7", "8"}

// GameGrade is how one earning game behaves for every child in one grade. It applies on top of
// each child's question mix: a game off here is never asked in that grade, the weight multiplies
// the child's weight, and LevelShift plays the game at an easier (-) or harder (+) grade's level.
type GameGrade struct {
	Type       string `json:"type" doc:"Question type, as in Earning.questionTypes, or custom: + a custom game's id"`
	Source     string `json:"source,omitempty" enum:"builtin,custom" readOnly:"true" doc:"Built into the app, or an uploaded custom game"`
	Label      string `json:"label,omitempty" doc:"Custom games: the name from the newest package"`
	Supported  bool   `json:"supported" required:"false" readOnly:"true" doc:"False for grades a custom game's package does not support; those cells are never played"`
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
	rows.Close()
	customs, err := s.customGames(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]GameGrade, 0, (len(QuestionTypes)+len(customs))*len(Grades))
	add := func(t, source, label string, supports func(string) bool) {
		for _, gr := range Grades {
			g, ok := saved[[2]string{t, gr}]
			if !ok {
				g = GameGrade{Type: t, Grade: gr, Enabled: true, Weight: 1}
			}
			g.Source, g.Label, g.Supported = source, label, supports(gr)
			out = append(out, g)
		}
	}
	for _, t := range QuestionTypes {
		add(t, "builtin", "", func(string) bool { return true })
	}
	for _, c := range customs {
		add(CustomPrefix+c.id, "custom", c.name, func(g string) bool { return slices.Contains(c.grades, g) })
	}
	return out, nil
}

type customGameInfo struct {
	id, name string
	grades   []string // as in Grades
}

// customGames lists uploaded custom games that earn time, with the name and grades of their
// newest package. Arcade games (ARCADE_REWARD) are left out: they never earn time.
func (s *Service) customGames(ctx context.Context) ([]customGameInfo, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT v.game_id, v.manifest_json FROM custom_game_version v
		WHERE v.rowid = (SELECT x.rowid FROM custom_game_version x WHERE x.game_id = v.game_id ORDER BY x.uploaded_at DESC, x.rowid DESC LIMIT 1)
		ORDER BY v.game_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []customGameInfo{}
	for rows.Next() {
		var id, mj string
		if err := rows.Scan(&id, &mj); err != nil {
			return nil, err
		}
		var m struct {
			Name    string   `json:"name"`
			Grades  []string `json:"supportedGrades"`
			Strands []string `json:"curriculumStrands"`
		}
		_ = json.Unmarshal([]byte(mj), &m)
		if slices.Contains(m.Strands, "ARCADE_REWARD") {
			continue
		}
		c := customGameInfo{id: id, name: m.Name}
		for _, g := range m.Grades {
			c.grades = append(c.grades, strings.TrimPrefix(g, "G")) // package grades are JK, SK, G1..G8
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// SetGameGrades saves changed cells. Cells left out keep their value; a cell set back to the
// defaults is removed.
func (s *Service) SetGameGrades(ctx context.Context, items []GameGrade) error {
	var customs []customGameInfo
	for _, g := range items {
		if id, ok := strings.CutPrefix(g.Type, CustomPrefix); ok {
			if customs == nil {
				var err error
				if customs, err = s.customGames(ctx); err != nil {
					return err
				}
			}
			if !slices.ContainsFunc(customs, func(c customGameInfo) bool { return c.id == id }) {
				return invalid("unknown custom game %q", id)
			}
		} else if !slices.Contains(QuestionTypes, g.Type) {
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
