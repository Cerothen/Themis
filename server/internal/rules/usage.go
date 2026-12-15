package rules

import (
	"context"
	"time"
)

// UsageDay is one app's foreground time for a child on a local day, as a device reports it.
type UsageDay struct {
	Day     string `json:"day" pattern:"^[0-9]{4}-[0-9]{2}-[0-9]{2}$"`
	ChildID string `json:"child_id"`
	Package string `json:"package" minLength:"1" maxLength:"255"`
	Seconds int64  `json:"seconds" minimum:"0" maximum:"86400"`
}

// SetUsage stores day totals from a device. Totals only grow, so a late resend never lowers one.
func (s *Service) SetUsage(ctx context.Context, deviceID string, list []UsageDay) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, u := range list {
		if _, err := tx.ExecContext(ctx, `INSERT INTO usage_daily (device_id, child_id, day, package_name, seconds)
			SELECT ?, ?, ?, ?, ? WHERE EXISTS (SELECT 1 FROM child WHERE id = ?)
			ON CONFLICT (device_id, child_id, day, package_name) DO UPDATE SET seconds = max(seconds, excluded.seconds)`,
			deviceID, u.ChildID, u.Day, u.Package, u.Seconds, u.ChildID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// UsageApp is one app's total in a usage report.
type UsageApp struct {
	Package string `json:"package"`
	Label   string `json:"label"`
	Seconds int64  `json:"seconds"`
}

// UsageTotal is one child's total for one day.
type UsageTotal struct {
	ChildID string `json:"childId"`
	Day     string `json:"day"`
	Seconds int64  `json:"seconds"`
}

// UsageReport has daily totals per child and the top apps over the period.
type UsageReport struct {
	Days []UsageTotal `json:"days"`
	Apps []UsageApp   `json:"apps"`
}

// Usage reports foreground time from the given local day on; childID empty means every child.
func (s *Service) Usage(ctx context.Context, kids Kids, from string, topApps int) (*UsageReport, error) {
	out := &UsageReport{Days: []UsageTotal{}, Apps: []UsageApp{}}
	rows, err := s.DB.QueryContext(ctx, `SELECT child_id, day, sum(seconds) FROM usage_daily
		WHERE day >= ? AND (? IS NULL OR child_id IN (SELECT value FROM json_each(?))) GROUP BY child_id, day ORDER BY day, child_id`, from, kids.arg(), kids.arg())
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var t UsageTotal
		if err := rows.Scan(&t.ChildID, &t.Day, &t.Seconds); err != nil {
			rows.Close()
			return nil, err
		}
		out.Days = append(out.Days, t)
	}
	rows.Close()
	rows, err = s.DB.QueryContext(ctx, `SELECT u.package_name, coalesce(nullif(a.label, ''), u.package_name), sum(u.seconds) AS total
		FROM usage_daily u LEFT JOIN app a ON a.package_name = u.package_name
		WHERE u.day >= ? AND (? IS NULL OR u.child_id IN (SELECT value FROM json_each(?))) GROUP BY u.package_name ORDER BY total DESC LIMIT ?`, from, kids.arg(), kids.arg(), topApps)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var a UsageApp
		if err := rows.Scan(&a.Package, &a.Label, &a.Seconds); err != nil {
			return nil, err
		}
		out.Apps = append(out.Apps, a)
	}
	return out, rows.Err()
}

// PruneUsage deletes day totals older than the retention period.
func (s *Service) PruneUsage(ctx context.Context, retention time.Duration) (int64, error) {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM usage_daily WHERE day < ?`, time.Now().Add(-retention).Format("2006-01-02"))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
