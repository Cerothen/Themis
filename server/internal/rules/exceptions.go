package rules

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/Cerothen/themis/server/internal/ids"
)

// DayException is a holiday or other exception day range.
type DayException struct {
	ID      string `json:"id" readOnly:"true"`
	ChildID string `json:"childId,omitempty" doc:"Empty for every child"`
	Name    string `json:"name" maxLength:"100"`
	Start   string `json:"start" format:"date" doc:"First local date"`
	End     string `json:"end" format:"date" doc:"Last local date (inclusive)"`
	Kind    string `json:"kind" enum:"as_day,unlimited,no_access" doc:"as_day runs another weekday's windows; unlimited or no_access apply all day"`
	Weekday int    `json:"weekday,omitempty" minimum:"0" maximum:"7" doc:"For as_day: 1 = Monday … 7 = Sunday"`
}

func (e *DayException) clean() error {
	e.Name = strings.TrimSpace(e.Name)
	for _, d := range []string{e.Start, e.End} {
		if _, err := time.Parse("2006-01-02", d); err != nil {
			return invalid("dates must be YYYY-MM-DD")
		}
	}
	if e.End < e.Start {
		return invalid("the last day is before the first")
	}
	if e.Kind == "as_day" && (e.Weekday < 1 || e.Weekday > 7) {
		return invalid("pick which weekday's rules to use")
	}
	if e.Kind != "as_day" {
		e.Weekday = 0
	}
	return nil
}

const exceptionCols = `id, ifnull(child_id, ''), name, start_date, end_date, kind, weekday`

func scanException(r interface{ Scan(...any) error }) (DayException, error) {
	var e DayException
	err := r.Scan(&e.ID, &e.ChildID, &e.Name, &e.Start, &e.End, &e.Kind, &e.Weekday)
	return e, err
}

// DayExceptions lists exceptions for the given children (nil = all) plus every-child ones,
// oldest first, leaving out those that ended before since ("" keeps all).
func (s *Service) DayExceptions(ctx context.Context, kids Kids, since string) ([]DayException, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+exceptionCols+` FROM day_exception
		WHERE (child_id IS NULL OR ? IS NULL OR child_id IN (SELECT value FROM json_each(?))) AND end_date >= ?
		ORDER BY start_date, child_id IS NOT NULL, id`, kids.arg(), kids.arg(), since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DayException{}
	for rows.Next() {
		e, err := scanException(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// DayException returns one exception.
func (s *Service) DayException(ctx context.Context, id string) (*DayException, error) {
	e, err := scanException(s.DB.QueryRowContext(ctx, `SELECT `+exceptionCols+` FROM day_exception WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &e, err
}

// SaveDayException creates (empty ID) or replaces an exception.
func (s *Service) SaveDayException(ctx context.Context, e *DayException) error {
	if err := e.clean(); err != nil {
		return err
	}
	if e.ChildID != "" {
		if _, err := s.Child(ctx, e.ChildID); err != nil {
			return err
		}
	}
	if e.ID == "" {
		e.ID = ids.New()
		if _, err := s.DB.ExecContext(ctx, `INSERT INTO day_exception (id, child_id, name, start_date, end_date, kind, weekday) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			e.ID, nullable(e.ChildID), e.Name, e.Start, e.End, e.Kind, e.Weekday); err != nil {
			return err
		}
	} else if err := affected(s.DB.ExecContext(ctx, `UPDATE day_exception SET child_id = ?, name = ?, start_date = ?, end_date = ?, kind = ?, weekday = ? WHERE id = ?`,
		nullable(e.ChildID), e.Name, e.Start, e.End, e.Kind, e.Weekday, e.ID)); err != nil {
		return err
	}
	return s.bump(ctx)
}

// DeleteDayException removes an exception.
func (s *Service) DeleteDayException(ctx context.Context, id string) error {
	if err := affected(s.DB.ExecContext(ctx, `DELETE FROM day_exception WHERE id = ?`, id)); err != nil {
		return err
	}
	return s.bump(ctx)
}
