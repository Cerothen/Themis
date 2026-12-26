package devices

import (
	"context"
	"time"
)

// Quiet is a tablet that went silent or came back.
type Quiet struct {
	ID       string
	Name     string
	LastSeen string
	Battery  *int
}

// SilentSweep marks tablets not heard from for longer than after, counted from the check-in
// they announced if that is later (and not connected now, per online) as silent, and clears the mark on tablets heard from since. It returns both
// lists so the caller can tell admins once per change. User accounts of a device are left out: one
// that nobody opens is quiet for good reason.
func (s *Service) SilentSweep(ctx context.Context, after time.Duration, online func(string) bool) (silent, back []Quiet, err error) {
	now := s.now()
	rows, err := s.DB.QueryContext(ctx, `SELECT id, name, last_seen_at, battery, silent_since IS NOT NULL, coalesce(last_seen_at >= silent_since, 0)
		FROM device WHERE parent_id IS NULL AND released_at IS NULL AND last_seen_at IS NOT NULL AND (silent_since IS NOT NULL OR max(last_seen_at, coalesce(next_checkin_at, '')) < ?)`, ts(now.Add(-after)))
	if err != nil {
		return nil, nil, err
	}
	type row struct {
		q           Quiet
		marked, new bool
	}
	var list []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.q.ID, &r.q.Name, &r.q.LastSeen, &r.q.Battery, &r.marked, &r.new); err != nil {
			rows.Close()
			return nil, nil, err
		}
		list = append(list, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	for _, r := range list {
		switch {
		case r.marked && (r.new || online(r.q.ID)):
			if _, err := s.DB.ExecContext(ctx, `UPDATE device SET silent_since = NULL WHERE id = ?`, r.q.ID); err != nil {
				return nil, nil, err
			}
			back = append(back, r.q)
		case !r.marked && !online(r.q.ID):
			if _, err := s.DB.ExecContext(ctx, `UPDATE device SET silent_since = ? WHERE id = ?`, ts(now), r.q.ID); err != nil {
				return nil, nil, err
			}
			silent = append(silent, r.q)
		}
	}
	return silent, back, nil
}
