package entity

import (
	"context"
	"time"
)

// DataKind is one kind of collected data with its own retention period.
type DataKind struct {
	ID          string
	Table       string
	TimeColumn  string
	DateOnly    bool   // TimeColumn holds YYYY-MM-DD
	Filter      string // extra condition: only rows that are finished
	DefaultDays int    // 0 = keep forever
	With        string // a table with an ended_at whose rows are kept as long
}

// DataKinds lists everything Settings > Retention controls. Files on disk
// (screenshots, transfers) are removed by the job that owns them.
var DataKinds = []DataKind{
	{ID: "screenshots", Table: "screenshot", TimeColumn: "taken_at", DefaultDays: 30},
	{ID: "web_history", Table: "web_visit", TimeColumn: "visited_at", DefaultDays: 30},
	{ID: "dns_lookups", Table: "dns_daily", TimeColumn: "day", DateOnly: true, DefaultDays: 30},
	{ID: "usage", Table: "usage_daily", TimeColumn: "day", DateOnly: true, DefaultDays: 30},
	{ID: "app_times", Table: "app_time", TimeColumn: "started_at", DefaultDays: 30, With: "rule_time"},
	{ID: "calls", Table: "call_log", TimeColumn: "started_at", DefaultDays: 30},
	{ID: "game_sessions", Table: "custom_game_session", TimeColumn: "played_at", DefaultDays: 30},
	{ID: "locations", Table: "location_point", TimeColumn: "at", DefaultDays: 30},
	{ID: "place_events", Table: "place_event", TimeColumn: "at", DefaultDays: 30},
	{ID: "file_transfers", Table: "file_transfer", TimeColumn: "created_at", DefaultDays: 30},
	{ID: "time_requests", Table: "time_request", TimeColumn: "created_at", Filter: "status <> 'pending'", DefaultDays: 30},
	{ID: "app_requests", Table: "app_request", TimeColumn: "created_at", Filter: "status <> 'pending'", DefaultDays: 30},
	{ID: "finished_chores", Table: "chore_done", TimeColumn: "created_at", Filter: "status <> 'pending'", DefaultDays: 30},
	{ID: "temporary_windows", Table: "temp_window", TimeColumn: "ends_at", DefaultDays: 30},
	{ID: "activity_log", Table: "audit_log", TimeColumn: "at", DefaultDays: 365},
	{ID: "time_ledger", Table: "time_ledger", TimeColumn: "occurred_at", DefaultDays: 0},
}

// SeedRetention inserts the default period of every data kind that has none.
func SeedRetention(ctx context.Context, q Querier) error {
	for _, k := range DataKinds {
		if _, err := q.ExecContext(ctx, `INSERT OR IGNORE INTO retention (kind, days) VALUES (?, ?)`, k.ID, k.DefaultDays); err != nil {
			return err
		}
	}
	return nil
}

func (k DataKind) where(days int, now time.Time) (string, string) {
	cut := now.UTC().AddDate(0, 0, -days)
	arg := Timestamp(cut)
	if k.DateOnly {
		arg = cut.Format(time.DateOnly)
	}
	w := k.TimeColumn + " < ?"
	if k.Filter != "" {
		w += " AND " + k.Filter
	}
	return w, arg
}

// CountExpired is how many rows of kind a period of days would remove now
// (shown before shortening a period).
func CountExpired(ctx context.Context, q Querier, k DataKind, days int, now time.Time) (int64, error) {
	if days == 0 {
		return 0, nil
	}
	w, arg := k.where(days, now)
	var n int64
	err := q.QueryRowContext(ctx, "SELECT count(*) FROM "+k.Table+" WHERE "+w, arg).Scan(&n)
	return n, err
}

// Prune deletes rows older than each kind's period and returns the counts.
func Prune(ctx context.Context, q Querier, now time.Time) (map[string]int64, error) {
	out := map[string]int64{}
	for _, k := range DataKinds {
		days := k.DefaultDays
		if err := q.QueryRowContext(ctx, `SELECT days FROM retention WHERE kind = ?`, k.ID).Scan(&days); err != nil && !isNoRows(err) {
			return out, err
		}
		if days == 0 {
			continue
		}
		w, arg := k.where(days, now)
		res, err := q.ExecContext(ctx, "DELETE FROM "+k.Table+" WHERE "+w, arg)
		if err != nil {
			return out, err
		}
		out[k.ID], _ = res.RowsAffected()
		if k.With != "" {
			if _, err := q.ExecContext(ctx, "DELETE FROM "+k.With+" WHERE ended_at < ?", arg); err != nil {
				return out, err
			}
		}
	}
	return out, nil
}
