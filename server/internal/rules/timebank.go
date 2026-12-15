package rules

import (
	"context"
	"time"

	"github.com/Cerothen/themis/server/internal/ids"
)

// TimeBank is one child's banked time. The bank belongs to the child, not to a tablet: every
// device adds to and draws from the same balance.
type TimeBank struct {
	ChildID string  `json:"childId"`
	Seconds int64   `json:"seconds" doc:"banked minus spent minus removed, from every device and from changes made here; never below 0"`
	Minutes float64 `json:"minutes" doc:"seconds / 60, rounded down to quarter minutes"`
}

func isBankKind(k string) bool { return k == "banked" || k == "bank_spent" || k == "expired" }

const bankSum = `coalesce((SELECT sum(CASE l.kind WHEN 'banked' THEN l.seconds ELSE -l.seconds END) FROM time_ledger l
	WHERE l.child_id = c.id AND l.kind IN ('banked', 'bank_spent', 'expired')), 0)`

// BankSeconds is one child's bank balance (0 when there is none).
func (s *Service) BankSeconds(ctx context.Context, childID string) (int64, error) {
	var n int64
	err := s.DB.QueryRowContext(ctx, `SELECT `+bankSum+` FROM child c WHERE c.id = ?`, childID).Scan(&n)
	return max(n, 0), err
}

// TimeBanks lists the bank of every child in scope.
func (s *Service) TimeBanks(ctx context.Context, kids Kids) ([]TimeBank, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT c.id, `+bankSum+` FROM child c
		WHERE (? IS NULL OR c.id IN (SELECT value FROM json_each(?))) ORDER BY c.name`, kids.arg(), kids.arg())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TimeBank{}
	for rows.Next() {
		var b TimeBank
		if err := rows.Scan(&b.ChildID, &b.Seconds); err != nil {
			return nil, err
		}
		b.Seconds = max(b.Seconds, 0)
		b.Minutes = float64(b.Seconds/15) / 4
		out = append(out, b)
	}
	return out, rows.Err()
}

// AdjustBank adds (seconds > 0) or removes (seconds < 0) banked time for a child. Removing is
// capped at the balance. The change is a ledger row with no device; every device picks it up
// from its shared time. Returns the new balance.
func (s *Service) AdjustBank(ctx context.Context, childID string, seconds int64) (int64, error) {
	bal, err := s.BankSeconds(ctx, childID)
	if err != nil {
		return 0, err
	}
	kind := "banked"
	if seconds < 0 {
		kind, seconds = "expired", min(-seconds, bal)
	}
	if seconds > 0 {
		if _, err := s.DB.ExecContext(ctx, `INSERT INTO time_ledger (id, child_id, device_id, kind, seconds, window_ref, occurred_at, device_seq)
			VALUES (?, ?, NULL, ?, ?, NULL, ?, NULL)`, ids.New(), childID, kind, seconds, time.Now().UTC().Format("2006-01-02T15:04:05.000Z")); err != nil {
			return 0, err
		}
	}
	return s.BankSeconds(ctx, childID)
}
