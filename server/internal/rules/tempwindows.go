package rules

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"

	"github.com/Cerothen/themis/server/internal/ids"
)

// TempWindowModes are what a temporary window allows; pause turns restrictions off altogether.
var TempWindowModes = []string{"unlimited", "fixed", "flexible", "no_access", "pause"}

// TempWindow starts now, runs for a set time and beats every schedule and exception day.
type TempWindow struct {
	ID           string    `json:"id"`
	ChildID      string    `json:"childId"`
	Mode         string    `json:"mode" enum:"unlimited,fixed,flexible,no_access,pause"`
	LimitMinutes int       `json:"limitMinutes" doc:"Fixed and flexible: minutes the child may use in the window"`
	AllowEarning bool      `json:"allowEarning" doc:"Flexible: the child may earn more minutes"`
	StartsAt     time.Time `json:"startsAt"`
	EndsAt       time.Time `json:"endsAt"`
	CreatedAt    time.Time `json:"createdAt"`
	Source       string    `json:"source" enum:"web,device" doc:"Started in the web console or from the tablet's admin menu"`
	DeviceID     string    `json:"deviceId,omitempty"`
	DeviceName   string    `json:"deviceName,omitempty"`
}

// NewTempWindow is what a guardian starts.
type NewTempWindow struct {
	Mode         string `json:"mode" enum:"unlimited,fixed,flexible,no_access,pause"`
	Minutes      int    `json:"minutes" minimum:"1" maximum:"10080" doc:"How long it runs, from now"`
	LimitMinutes int    `json:"limitMinutes,omitempty" minimum:"0" maximum:"1440"`
	AllowEarning bool   `json:"allowEarning,omitempty"`
}

const tempCols = `t.id, t.child_id, t.mode, t.limit_minutes, t.allow_earning, t.starts_at, t.ends_at, t.created_at,
	ifnull(t.device_id, ''), ifnull(d.name, '')`

func scanTemp(r interface{ Scan(...any) error }) (TempWindow, error) {
	var w TempWindow
	var st, en, cr string
	err := r.Scan(&w.ID, &w.ChildID, &w.Mode, &w.LimitMinutes, &w.AllowEarning, &st, &en, &cr, &w.DeviceID, &w.DeviceName)
	if err != nil {
		return w, err
	}
	w.StartsAt, _ = time.Parse(time.RFC3339Nano, st)
	w.EndsAt, _ = time.Parse(time.RFC3339Nano, en)
	w.CreatedAt, _ = time.Parse("2006-01-02T15:04:05.000Z", cr)
	w.Source = "web"
	if w.DeviceID != "" {
		w.Source = "device"
	}
	return w, nil
}

// ts stores times with a fixed width (milliseconds, UTC), so SQLite's text comparison orders them.
func ts(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }

// TempWindows lists the windows of the given children (all when kids is unrestricted) that end
// after since, newest first.
func (s *Service) TempWindows(ctx context.Context, kids Kids, since time.Time) ([]TempWindow, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+tempCols+` FROM temp_window t LEFT JOIN device d ON d.id = t.device_id
		WHERE t.ends_at > ? AND (? IS NULL OR t.child_id IN (SELECT value FROM json_each(?))) ORDER BY t.starts_at DESC`,
		ts(since), kids.arg(), kids.arg())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TempWindow{}
	for rows.Next() {
		w, err := scanTemp(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// TempWindow returns one window.
func (s *Service) TempWindow(ctx context.Context, id string) (*TempWindow, error) {
	w, err := scanTemp(s.DB.QueryRowContext(ctx, `SELECT `+tempCols+` FROM temp_window t LEFT JOIN device d ON d.id = t.device_id WHERE t.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &w, err
}

func checkTemp(mode string, limit int) error {
	if !slices.Contains(TempWindowModes, mode) {
		return invalid("unknown mode %q", mode)
	}
	if mode == "fixed" && limit <= 0 {
		return invalid("a fixed window needs a time limit")
	}
	return nil
}

// StartTempWindow starts a window for a child now. Any of the child's windows still running
// end when it starts, so only one runs at a time.
func (s *Service) StartTempWindow(ctx context.Context, childID, guardianID string, n NewTempWindow) (*TempWindow, error) {
	if _, err := s.Child(ctx, childID); err != nil {
		return nil, err
	}
	if err := checkTemp(n.Mode, n.LimitMinutes); err != nil {
		return nil, err
	}
	now := time.Now()
	id := ids.New()
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE temp_window SET ends_at = ? WHERE child_id = ? AND ends_at > ? AND starts_at < ?`, ts(now), childID, ts(now), ts(now)); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO temp_window (id, child_id, mode, limit_minutes, allow_earning, starts_at, ends_at, guardian_id)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, id, childID, n.Mode, n.LimitMinutes, n.AllowEarning, ts(now), ts(now.Add(time.Duration(n.Minutes)*time.Minute)), nullable(guardianID)); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	if err := s.bump(ctx); err != nil {
		return nil, err
	}
	return s.TempWindow(ctx, id)
}

// SetTempWindowEnd moves a window's end; a time at or before now ends it now.
func (s *Service) SetTempWindowEnd(ctx context.Context, id string, end time.Time) (*TempWindow, error) {
	w, err := s.TempWindow(ctx, id)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	if !w.EndsAt.After(now) {
		return nil, invalid("this window has already ended")
	}
	if end.Before(now) {
		end = now
	}
	if !end.After(w.StartsAt) {
		end = w.StartsAt.Add(time.Second)
	}
	if end.Sub(now) > 7*24*time.Hour {
		return nil, invalid("a temporary window can run at most 7 days from now")
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE temp_window SET ends_at = ? WHERE id = ?`, ts(end), id); err != nil {
		return nil, err
	}
	if err := s.bump(ctx); err != nil {
		return nil, err
	}
	return s.TempWindow(ctx, id)
}

// DeviceTempWindow is a window a tablet started from its admin menu, uploaded with events.
type DeviceTempWindow struct {
	ID           string    `json:"id" minLength:"1" maxLength:"64"`
	ChildID      string    `json:"child_id"`
	Mode         string    `json:"mode" enum:"unlimited,fixed,flexible,no_access,pause"`
	LimitMinutes int       `json:"limit_minutes" minimum:"0" maximum:"1440"`
	AllowEarning bool      `json:"allow_earning,omitempty"`
	StartsAt     time.Time `json:"starts_at"`
	EndsAt       time.Time `json:"ends_at"`
}

// AddDeviceTempWindows stores windows a tablet started (once each; a resend changes nothing)
// and returns the ones that were new.
func (s *Service) AddDeviceTempWindows(ctx context.Context, deviceID string, list []DeviceTempWindow) ([]TempWindow, error) {
	added := []string{}
	for _, w := range list {
		if checkTemp(w.Mode, w.LimitMinutes) != nil || !w.EndsAt.After(w.StartsAt) {
			continue
		}
		res, err := s.DB.ExecContext(ctx, `INSERT INTO temp_window (id, child_id, mode, limit_minutes, allow_earning, starts_at, ends_at, device_id)
			SELECT ?, ?, ?, ?, ?, ?, ?, ? WHERE EXISTS (SELECT 1 FROM child WHERE id = ?) ON CONFLICT (id) DO NOTHING`,
			w.ID, w.ChildID, w.Mode, w.LimitMinutes, w.AllowEarning, ts(w.StartsAt), ts(w.EndsAt), deviceID, w.ChildID)
		if err != nil {
			return nil, err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			// The newest window replaces the child's running ones, as on the tablet.
			if _, err := s.DB.ExecContext(ctx, `UPDATE temp_window SET ends_at = ? WHERE child_id = ? AND id <> ? AND starts_at < ? AND ends_at > ?`,
				ts(w.StartsAt), w.ChildID, w.ID, ts(w.StartsAt), ts(w.StartsAt)); err != nil {
				return nil, err
			}
			added = append(added, w.ID)
		}
	}
	out := []TempWindow{}
	for _, id := range added {
		w, err := s.TempWindow(ctx, id)
		if err != nil {
			return nil, err
		}
		out = append(out, *w)
	}
	if len(out) > 0 {
		if err := s.bump(ctx); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// bundleTempWindow mirrors TempWindow in agents/android/domain Rules.kt (epoch milliseconds).
type bundleTempWindow struct {
	ID           string `json:"id"`
	Mode         string `json:"mode"`
	LimitMinutes int    `json:"limit_minutes"`
	AllowEarning bool   `json:"allow_earning"`
	StartsAt     int64  `json:"starts_at"`
	EndsAt       int64  `json:"ends_at"`
}

func (s *Service) bundleTempWindows(ctx context.Context, childID string) ([]bundleTempWindow, error) {
	list, err := s.TempWindows(ctx, One(childID), time.Now().Add(-24*time.Hour))
	if err != nil {
		return nil, err
	}
	out := []bundleTempWindow{}
	for _, w := range list {
		out = append(out, bundleTempWindow{w.ID, w.Mode, w.LimitMinutes, w.AllowEarning, w.StartsAt.UnixMilli(), w.EndsAt.UnixMilli()})
	}
	return out, nil
}
