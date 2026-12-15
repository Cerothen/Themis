package rules

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"slices"
	"strings"
)

// QuestionTypes are the generators the device has (agents/android/domain questions).
var QuestionTypes = []string{"arithmetic", "missing_number", "patterns", "fractions", "word_problems", "spelling", "measurement", "shapes", "matching", "word_search", "balance", "coding", "money", "symmetry", "word_forge", "rotation", "map_grid", "cannon", "potion", "timing", "logic", "bolts", "sentences", "lab", "tracing", "data_bars", "food_chain", "circuit", "tangram"}

// QuestionWeight is how often one question type comes up relative to the others.
type QuestionWeight struct {
	Type   string `json:"type" minLength:"1" maxLength:"80" doc:"A built-in question type (see QuestionTypes in GET /api/v1/game-grades) or custom: + an uploaded custom game's id"`
	Weight int    `json:"weight" minimum:"1" maximum:"100"`
}

// Earning is how a child earns minutes in flexible windows that allow earning.
type Earning struct {
	MinutesPerCorrect     float64          `json:"minutesPerCorrect" minimum:"0.25" maximum:"60" multipleOf:"0.25" doc:"In quarter minutes (15 s steps)"`
	MaxMinutesPerBlock    int              `json:"maxMinutesPerBlock" minimum:"1" maximum:"600" doc:"Most minutes earned in one window"`
	SkipsPerWindow        int              `json:"skipsPerWindow" minimum:"0" maximum:"50" doc:"Questions the child may skip per skipWindowMinutes"`
	SkipWindowMinutes     int              `json:"skipWindowMinutes" minimum:"1" maximum:"1440"`
	MinSecondsPerQuestion int              `json:"minSecondsPerQuestion" minimum:"0" maximum:"120" doc:"Faster answers earn nothing"`
	Bankable              bool             `json:"bankable" doc:"Unused earned minutes are saved for later windows that allow the bank"`
	QuestionTypes         []QuestionWeight `json:"questionTypes" minItems:"1"`
	ReadAloud             *bool            `json:"readAloud,omitempty" required:"false" doc:"Show a read-aloud button on games that are not about reading. Unset: on for JK to grade 2, off for 3 to 8"`
	Inherited             bool             `json:"inherited,omitempty" required:"false" readOnly:"true" doc:"The child has no settings of their own: these are everyone's"`
}

// secondsPerCorrect is the reward in seconds, rounded to 15 s steps.
func (e *Earning) secondsPerCorrect() int {
	return max(15, int(math.Round(e.MinutesPerCorrect*4))*15)
}

// DefaultEarning applies to a child with no saved settings.
func DefaultEarning() Earning {
	e := Earning{MinutesPerCorrect: 1, MaxMinutesPerBlock: 30, SkipsPerWindow: 3, SkipWindowMinutes: 60, MinSecondsPerQuestion: 3}
	for _, t := range QuestionTypes {
		e.QuestionTypes = append(e.QuestionTypes, QuestionWeight{t, 1})
	}
	return e
}

// Earning returns a child's settings, or the defaults.
func (s *Service) Earning(ctx context.Context, childID string) (*Earning, error) {
	if _, err := s.Child(ctx, childID); err != nil {
		return nil, err
	}
	g, err := s.GlobalEarning(ctx)
	if err != nil {
		return nil, err
	}
	e := DefaultEarning()
	var secs int
	err = s.DB.QueryRowContext(ctx, `SELECT seconds_per_correct, max_minutes_per_block, skips_per_window, skip_window_minutes,
		min_seconds_per_question, bankable, read_aloud FROM earning_config WHERE child_id = ?`, childID).
		Scan(&secs, &e.MaxMinutesPerBlock, &e.SkipsPerWindow, &e.SkipWindowMinutes, &e.MinSecondsPerQuestion, &e.Bankable, &e.ReadAloud)
	if errors.Is(err, sql.ErrNoRows) {
		g.Inherited = true
		return g, nil
	}
	if err != nil {
		return nil, err
	}
	e.MinutesPerCorrect = float64(secs) / 60
	rows, err := s.DB.QueryContext(ctx, `SELECT type, weight FROM earning_question_type WHERE child_id = ? ORDER BY type`, childID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	e.QuestionTypes = []QuestionWeight{}
	for rows.Next() {
		var q QuestionWeight
		if err := rows.Scan(&q.Type, &q.Weight); err != nil {
			return nil, err
		}
		e.QuestionTypes = append(e.QuestionTypes, q)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	customs, err := s.customGames(ctx)
	if err != nil {
		return nil, err
	}
	e.QuestionTypes = keepKnownTypes(e.QuestionTypes, customs)
	return &e, nil
}

// SetEarning replaces a child's settings.
func (s *Service) SetEarning(ctx context.Context, childID string, e *Earning) error {
	if _, err := s.Child(ctx, childID); err != nil {
		return err
	}
	if err := s.checkEarning(ctx, e); err != nil {
		return err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO earning_config (child_id, seconds_per_correct, max_minutes_per_block, skips_per_window,
		skip_window_minutes, min_seconds_per_question, bankable, read_aloud) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (child_id) DO UPDATE SET seconds_per_correct = excluded.seconds_per_correct,
		max_minutes_per_block = excluded.max_minutes_per_block, skips_per_window = excluded.skips_per_window,
		skip_window_minutes = excluded.skip_window_minutes, min_seconds_per_question = excluded.min_seconds_per_question,
		bankable = excluded.bankable, read_aloud = excluded.read_aloud`,
		childID, e.secondsPerCorrect(), e.MaxMinutesPerBlock, e.SkipsPerWindow, e.SkipWindowMinutes, e.MinSecondsPerQuestion, e.Bankable, e.ReadAloud); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM earning_question_type WHERE child_id = ?`, childID); err != nil {
		return err
	}
	for _, q := range e.QuestionTypes {
		if _, err := tx.ExecContext(ctx, `INSERT INTO earning_question_type (child_id, type, weight) VALUES (?, ?, ?)`, childID, q.Type, q.Weight); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return s.bump(ctx)
}

func (s *Service) checkEarning(ctx context.Context, e *Earning) error {
	if len(e.QuestionTypes) == 0 {
		return invalid("choose at least one question type")
	}
	customs, err := s.customGames(ctx)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, q := range e.QuestionTypes {
		if id, ok := strings.CutPrefix(q.Type, CustomPrefix); ok {
			if !slices.ContainsFunc(customs, func(c customGameInfo) bool { return c.id == id }) {
				return invalid("unknown custom game %q", id)
			}
		} else if !slices.Contains(QuestionTypes, q.Type) {
			return invalid("unknown question type %q", q.Type)
		}
		if seen[q.Type] {
			return invalid("question type %q listed twice", q.Type)
		}
		seen[q.Type] = true
	}
	return nil
}

// bundleEarning mirrors EarningConfig in agents/android/domain Rules.kt.
type bundleEarning struct {
	Grade                 string         `json:"grade"`
	MinutesPerCorrect     int            `json:"minutes_per_correct"` // whole minutes, for tablet apps before seconds_per_correct
	SecondsPerCorrect     int            `json:"seconds_per_correct"`
	MaxMinutesPerBlock    int            `json:"max_minutes_per_block"`
	SkipsPerWindow        int            `json:"skips_per_window"`
	SkipWindowMinutes     int            `json:"skip_window_minutes"`
	MinSecondsPerQuestion int            `json:"min_seconds_per_question"`
	Bankable              bool           `json:"bankable"`
	QuestionTypes         map[string]int `json:"question_types"`
	ReadAloud             *bool          `json:"read_aloud,omitempty"` // nil: the tablet decides by grade
}

func toBundleEarning(grade string, e *Earning) *bundleEarning {
	if grade == "" {
		grade = "1"
	}
	b := &bundleEarning{grade, max(1, e.secondsPerCorrect()/60), e.secondsPerCorrect(), e.MaxMinutesPerBlock, e.SkipsPerWindow, e.SkipWindowMinutes,
		e.MinSecondsPerQuestion, e.Bankable, map[string]int{}, e.ReadAloud}
	for _, q := range e.QuestionTypes {
		b.QuestionTypes[q.Type] = q.Weight
	}
	return b
}
