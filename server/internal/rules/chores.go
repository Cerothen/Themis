package rules

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Cerothen/themis/server/internal/ids"
)

// Chore is a task a child ticks off on the tablet for bonus minutes.
type Chore struct {
	ID      string  `json:"id,omitempty" required:"false" doc:"Empty for a new chore"`
	Name    string  `json:"name" minLength:"1" maxLength:"80"`
	Minutes float64 `json:"minutes" minimum:"0.25" maximum:"240" multipleOf:"0.25" doc:"Bonus once a guardian checks it"`
	Days    []int   `json:"days" maxItems:"7" doc:"Weekdays it is on, 1 = Monday ... 7 = Sunday; empty = every day"`
}

func daysMask(days []int) (int, error) {
	m := 0
	for _, d := range days {
		if d < 1 || d > 7 {
			return 0, fmt.Errorf("%w: weekday %d", ErrInvalid, d)
		}
		m |= 1 << (d - 1)
	}
	if m == 127 {
		m = 0
	}
	return m, nil
}

func maskDays(m int) []int {
	out := []int{}
	for d := 1; d <= 7; d++ {
		if m&(1<<(d-1)) != 0 {
			out = append(out, d)
		}
	}
	return out
}

// Chores lists a child's chores in order.
func (s *Service) Chores(ctx context.Context, childID string) ([]Chore, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, name, seconds, days FROM chore WHERE child_id = ? ORDER BY position, created_at`, childID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Chore{}
	for rows.Next() {
		var c Chore
		var secs, mask int
		if err := rows.Scan(&c.ID, &c.Name, &secs, &mask); err != nil {
			return nil, err
		}
		c.Minutes, c.Days = float64(secs)/60, maskDays(mask)
		out = append(out, c)
	}
	return out, rows.Err()
}

// SetChores replaces a child's chores. Items with the id of an existing chore keep it (and
// its history); others are new; chores left out are deleted.
func (s *Service) SetChores(ctx context.Context, childID string, list []Chore) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	keep := []any{childID}
	marks := []string{}
	for i, c := range list {
		name := strings.TrimSpace(c.Name)
		if name == "" {
			return fmt.Errorf("%w: a chore needs a name", ErrInvalid)
		}
		secs := int(c.Minutes * 60)
		if secs < 15 || secs > 14400 || secs%15 != 0 {
			return fmt.Errorf("%w: minutes must be 0.25 to 240 in quarter minutes", ErrInvalid)
		}
		mask, err := daysMask(c.Days)
		if err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `UPDATE chore SET name = ?, seconds = ?, days = ?, position = ? WHERE id = ? AND child_id = ?`,
			name, secs, mask, i, c.ID, childID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			c.ID = ids.New()
			if _, err := tx.ExecContext(ctx, `INSERT INTO chore (id, child_id, name, seconds, days, position) VALUES (?, ?, ?, ?, ?, ?)`,
				c.ID, childID, name, secs, mask, i); err != nil {
				return err
			}
		}
		keep = append(keep, c.ID)
		marks = append(marks, "?")
	}
	q := `DELETE FROM chore WHERE child_id = ?`
	if len(marks) > 0 {
		q += ` AND id NOT IN (` + strings.Join(marks, ",") + `)`
	}
	if _, err := tx.ExecContext(ctx, q, keep...); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return s.bump(ctx)
}

// ChoreCheck is a chore a child said they did on one day.
type ChoreCheck struct {
	ID         string  `json:"id"`
	ChoreID    string  `json:"choreId"`
	ChoreName  string  `json:"choreName"`
	ChildID    string  `json:"childId"`
	ChildName  string  `json:"childName"`
	DeviceID   string  `json:"deviceId,omitempty"`
	DeviceName string  `json:"deviceName,omitempty"`
	Minutes    float64 `json:"minutes"`
	Day        string  `json:"day" doc:"The tablet's local date"`
	Status     string  `json:"status" enum:"pending,approved,denied"`
	DecidedAt  string  `json:"decidedAt,omitempty"`
	CreatedAt  string  `json:"createdAt" format:"date-time"`
}

const checkCols = `d.id, c.id, c.name, k.id, k.name, coalesce(d.device_id, ''), coalesce(v.name, ''), c.seconds, d.day, d.status,
	coalesce(d.decided_at, ''), d.created_at
	FROM chore_done d JOIN chore c ON c.id = d.chore_id JOIN child k ON k.id = c.child_id LEFT JOIN device v ON v.id = d.device_id`

func scanCheck(sc interface{ Scan(...any) error }) (*ChoreCheck, error) {
	var c ChoreCheck
	var secs int
	err := sc.Scan(&c.ID, &c.ChoreID, &c.ChoreName, &c.ChildID, &c.ChildName, &c.DeviceID, &c.DeviceName, &secs, &c.Day, &c.Status, &c.DecidedAt, &c.CreatedAt)
	c.Minutes = float64(secs) / 60
	return &c, err
}

// ChoreCheck returns one tick.
func (s *Service) ChoreCheck(ctx context.Context, id string) (*ChoreCheck, error) {
	c, err := scanCheck(s.DB.QueryRowContext(ctx, `SELECT `+checkCols+` WHERE d.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return c, err
}

// MarkChoreDone records that a child did a chore on day (the tablet's local date). Doing it
// again the same day returns the existing tick.
func (s *Service) MarkChoreDone(ctx context.Context, deviceID, childID, choreID, day string) (*ChoreCheck, error) {
	if _, err := time.Parse("2006-01-02", day); err != nil {
		return nil, invalid("day must be YYYY-MM-DD")
	}
	var owner string
	if err := s.DB.QueryRowContext(ctx, `SELECT child_id FROM chore WHERE id = ?`, choreID).Scan(&owner); err != nil || owner != childID {
		return nil, invalid("unknown chore for this child")
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO chore_done (id, chore_id, device_id, day) VALUES (?, ?, ?, ?) ON CONFLICT (chore_id, day) DO NOTHING`,
		ids.New(), choreID, deviceID, day); err != nil {
		return nil, err
	}
	c, err := scanCheck(s.DB.QueryRowContext(ctx, `SELECT `+checkCols+` WHERE d.chore_id = ? AND d.day = ?`, choreID, day))
	return c, err
}

// ChoreChecks lists ticks, newest first: pending ones, or every one of the last week with all.
func (s *Service) ChoreChecks(ctx context.Context, all bool, kids Kids) ([]ChoreCheck, error) {
	cond := `d.status = 'pending'`
	if all {
		cond = `d.created_at >= '` + time.Now().AddDate(0, 0, -7).UTC().Format("2006-01-02") + `'`
	}
	arg := kids.arg()
	rows, err := s.DB.QueryContext(ctx, `SELECT `+checkCols+` WHERE `+cond+` AND (? IS NULL OR k.id IN (SELECT value FROM json_each(?)))
		ORDER BY d.created_at DESC LIMIT 200`, arg, arg)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ChoreCheck{}
	for rows.Next() {
		c, err := scanCheck(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *c)
	}
	return out, rows.Err()
}

// ChoresDoneOn returns the status of each of a child's chores ticked on day.
func (s *Service) ChoresDoneOn(ctx context.Context, childID, day string) (map[string]string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT d.chore_id, d.status FROM chore_done d JOIN chore c ON c.id = d.chore_id
		WHERE c.child_id = ? AND d.day = ?`, childID, day)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var id, st string
		if err := rows.Scan(&id, &st); err != nil {
			return nil, err
		}
		out[id] = st
	}
	return out, rows.Err()
}

// DecideChore approves or denies a pending tick.
func (s *Service) DecideChore(ctx context.Context, id, guardianID string, approve bool) (*ChoreCheck, error) {
	st := map[bool]string{true: "approved", false: "denied"}[approve]
	res, err := s.DB.ExecContext(ctx, `UPDATE chore_done SET status = ?, decided_by = (SELECT id FROM guardian WHERE id = ?), decided_at = ?
		WHERE id = ? AND status = 'pending'`, st, guardianID, time.Now().UTC().Format("2006-01-02T15:04:05.000Z"), id)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		if _, err := s.ChoreCheck(ctx, id); err != nil {
			return nil, err
		}
		return nil, ErrDecided
	}
	return s.ChoreCheck(ctx, id)
}
