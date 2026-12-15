package rules

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/Cerothen/themis/server/internal/ids"
)

// SharedLedger is the sum of one kind of time change in one window, from the child's other
// devices and from changes made on the server.
type SharedLedger struct {
	Kind       string `json:"kind"`
	Ref        string `json:"ref"`
	Seconds    int64  `json:"seconds"`
	OccurredAt string `json:"occurred_at" doc:"The newest entry summed"`
}

// SharedUsage is one app's foreground time on one local day, from the child's other devices.
type SharedUsage struct {
	Day     string `json:"day"`
	Package string `json:"package"`
	Seconds int64  `json:"seconds"`
}

// SharedChild is what a device adds to its own records for one child.
type SharedChild struct {
	ChildID     string         `json:"child_id"`
	BankSeconds int64          `json:"bank_seconds" doc:"The child's whole bank as the server knows it, this device's entries up to ledger_seq included"`
	Ledger      []SharedLedger `json:"ledger" doc:"Other devices' time per window over the last 3 days (window-scoped kinds only)"`
	Usage       []SharedUsage  `json:"usage" doc:"Other devices' app time over the last 3 days"`
}

// SharedTime lets every device count a child's time from all of the child's devices.
type SharedTime struct {
	LedgerSeq int64         `json:"ledger_seq" doc:"Highest device_seq of this device's entries the server holds; add only newer local bank entries to bank_seconds"`
	Children  []SharedChild `json:"children"`
}

// SharedTime builds the shared time for the children who may use a device.
func (s *Service) SharedTime(ctx context.Context, deviceID string) (*SharedTime, error) {
	asg, err := s.Assignment(ctx, deviceID)
	if err != nil {
		return nil, err
	}
	children, err := s.Children(ctx)
	if err != nil {
		return nil, err
	}
	out := &SharedTime{Children: []SharedChild{}}
	if err := s.DB.QueryRowContext(ctx, `SELECT coalesce(max(device_seq), 0) FROM time_ledger WHERE device_id = ?`, deviceID).Scan(&out.LedgerSeq); err != nil {
		return nil, err
	}
	since := time.Now().UTC().AddDate(0, 0, -3)
	for _, c := range children {
		if len(asg.ChildIDs) > 0 && !slices.Contains(asg.ChildIDs, c.ID) && c.ID != asg.DefaultChildID {
			continue
		}
		sc := SharedChild{ChildID: c.ID, Ledger: []SharedLedger{}, Usage: []SharedUsage{}}
		if sc.BankSeconds, err = s.BankSeconds(ctx, c.ID); err != nil {
			return nil, err
		}
		rows, err := s.DB.QueryContext(ctx, `SELECT kind, window_ref, sum(seconds), max(occurred_at) FROM time_ledger
			WHERE child_id = ? AND window_ref IS NOT NULL AND device_id IS NOT ? AND occurred_at >= ?
			GROUP BY window_ref, kind ORDER BY window_ref, kind`, c.ID, deviceID, since.Format("2006-01-02T15:04:05.000Z"))
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var l SharedLedger
			if err := rows.Scan(&l.Kind, &l.Ref, &l.Seconds, &l.OccurredAt); err != nil {
				rows.Close()
				return nil, err
			}
			sc.Ledger = append(sc.Ledger, l)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
		rows, err = s.DB.QueryContext(ctx, `SELECT day, package_name, sum(seconds) FROM usage_daily
			WHERE child_id = ? AND device_id <> ? AND day >= ? GROUP BY day, package_name ORDER BY day, package_name`, c.ID, deviceID, since.Format("2006-01-02"))
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var u SharedUsage
			if err := rows.Scan(&u.Day, &u.Package, &u.Seconds); err != nil {
				rows.Close()
				return nil, err
			}
			sc.Usage = append(sc.Usage, u)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
		out.Children = append(out.Children, sc)
	}
	return out, nil
}

// Overuse is a device's report that a child went past a limit: devices that were offline
// could not see each other's time. Balances never go below 0; this only records it.
type Overuse struct {
	ChildID string `json:"child_id"`
	Ref     string `json:"ref" minLength:"1" maxLength:"200" doc:"The window (occurrence ref), or app:<package>/<day> or group:<id>/<day> for a daily app limit"`
	Seconds int64  `json:"seconds" minimum:"1" maximum:"86400" doc:"How far past the limit"`
}

// RecordOveruse writes one activity-log warning per child and window; a later report for the
// same window only raises the amount. Returns the reports that were new.
func (s *Service) RecordOveruse(ctx context.Context, deviceID string, list []Overuse) ([]Overuse, error) {
	var fresh []Overuse
	for _, o := range list {
		var id string
		var prev int64
		err := s.DB.QueryRowContext(ctx, `SELECT id, coalesce(json_extract(details_json, '$.seconds'), 0) FROM audit_log
			WHERE action = 'child.time_overused' AND target = ? AND json_extract(details_json, '$.ref') = ?`, o.ChildID, o.Ref).Scan(&id, &prev)
		if err == nil {
			if o.Seconds > prev {
				if _, err := s.DB.ExecContext(ctx, `UPDATE audit_log SET details_json = json_set(details_json, '$.seconds', ?) WHERE id = ?`, o.Seconds, id); err != nil {
					return nil, err
				}
			}
			continue
		}
		d, _ := json.Marshal(map[string]any{"ref": o.Ref, "seconds": o.Seconds})
		res, err := s.DB.ExecContext(ctx, `INSERT INTO audit_log (id, actor_kind, actor_id, action, target, details_json)
			SELECT ?, 'device', ?, 'child.time_overused', ?, ? WHERE EXISTS (SELECT 1 FROM child WHERE id = ?)`, ids.New(), deviceID, o.ChildID, string(d), o.ChildID)
		if err != nil {
			return nil, err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			fresh = append(fresh, o)
		}
	}
	return fresh, nil
}
