package rules

import (
	"context"
	"time"
)

// TimeBank is one child's banked time on one tablet. Tablets keep their own ledgers, so each
// tablet has its own bank; the balance is what the tablet last uploaded.
type TimeBank struct {
	ChildID    string  `json:"childId"`
	DeviceID   string  `json:"deviceId"`
	DeviceName string  `json:"deviceName"`
	Seconds    int64   `json:"seconds" doc:"banked minus spent minus removed, over the 30 days the ledger is kept; never below 0"`
	Minutes    float64 `json:"minutes" doc:"seconds / 60, rounded down to quarter minutes"`
}

// TimeBanks lists the bank per child and tablet: every tablet with bank entries for the child,
// plus every tablet the child is assigned to (at 0 when it has none).
func (s *Service) TimeBanks(ctx context.Context, kids Kids) ([]TimeBank, error) {
	cutoff := time.Now().Add(-30 * 24 * time.Hour).UTC().Format("2006-01-02T15:04:05.000Z")
	rows, err := s.DB.QueryContext(ctx, `
		WITH pairs AS (
			SELECT child_id, device_id FROM time_ledger WHERE kind IN ('banked', 'bank_spent', 'expired') AND device_id IS NOT NULL
			UNION SELECT child_id, device_id FROM device_assignment_child
			UNION SELECT default_child_id, device_id FROM device_assignment WHERE default_child_id IS NOT NULL
		)
		SELECT p.child_id, p.device_id, d.name,
			coalesce((SELECT sum(CASE l.kind WHEN 'banked' THEN l.seconds ELSE -l.seconds END) FROM time_ledger l
				WHERE l.child_id = p.child_id AND l.device_id = p.device_id AND l.kind IN ('banked', 'bank_spent', 'expired') AND l.occurred_at >= ?), 0)
		FROM pairs p JOIN device d ON d.id = p.device_id JOIN child c ON c.id = p.child_id
		WHERE (? IS NULL OR p.child_id IN (SELECT value FROM json_each(?)))
		ORDER BY c.name, d.name`, cutoff, kids.arg(), kids.arg())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TimeBank{}
	for rows.Next() {
		var b TimeBank
		if err := rows.Scan(&b.ChildID, &b.DeviceID, &b.DeviceName, &b.Seconds); err != nil {
			return nil, err
		}
		if b.Seconds < 0 {
			b.Seconds = 0
		}
		b.Minutes = float64(b.Seconds/15) / 4
		out = append(out, b)
	}
	return out, rows.Err()
}
