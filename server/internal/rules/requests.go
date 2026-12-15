package rules

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/Cerothen/themis/server/internal/ids"
)

// TimeRequest is a child's "Ask for more time".
type TimeRequest struct {
	ID             string `json:"id"`
	ChildID        string `json:"childId"`
	ChildName      string `json:"childName"`
	DeviceID       string `json:"deviceId"`
	DeviceName     string `json:"deviceName"`
	Minutes        int    `json:"minutes"`
	Reason         string `json:"reason"`
	Status         string `json:"status" enum:"pending,approved,denied"`
	GrantedMinutes int    `json:"grantedMinutes"`
	DecidedBy      string `json:"decidedBy,omitempty"`
	DecidedAt      string `json:"decidedAt,omitempty" format:"date-time"`
	CreatedAt      string `json:"createdAt" format:"date-time"`
}

// RequestTTL is how long a request waits; older pending requests are listed as stale and
// can't be approved.
const RequestTTL = 30 * time.Minute

// AddTimeRequest stores a request from a device. A child with a pending request on the same
// device gets that one back instead of a second.
func (s *Service) AddTimeRequest(ctx context.Context, deviceID, childID string, minutes int, reason string) (*TimeRequest, error) {
	if _, err := s.Child(ctx, childID); err != nil {
		return nil, invalid("unknown child")
	}
	since := time.Now().Add(-RequestTTL).UTC().Format("2006-01-02T15:04:05.000Z")
	var id string
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM time_request WHERE device_id = ? AND child_id = ? AND status = 'pending' AND created_at >= ?`,
		deviceID, childID, since).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		id = ids.New()
		_, err = s.DB.ExecContext(ctx, `INSERT INTO time_request (id, child_id, device_id, minutes, reason) VALUES (?, ?, ?, ?, ?)`,
			id, childID, deviceID, minutes, reason)
	}
	if err != nil {
		return nil, err
	}
	return s.TimeRequest(ctx, id)
}

const requestCols = `r.id, r.child_id, c.name, r.device_id, d.name, r.minutes, r.reason, r.status, r.granted_minutes,
	coalesce(r.decided_by, ''), coalesce(r.decided_at, ''), r.created_at
	FROM time_request r JOIN child c ON c.id = r.child_id JOIN device d ON d.id = r.device_id`

func scanRequest(sc interface{ Scan(...any) error }) (*TimeRequest, error) {
	var r TimeRequest
	err := sc.Scan(&r.ID, &r.ChildID, &r.ChildName, &r.DeviceID, &r.DeviceName, &r.Minutes, &r.Reason, &r.Status, &r.GrantedMinutes,
		&r.DecidedBy, &r.DecidedAt, &r.CreatedAt)
	return &r, err
}

func (s *Service) TimeRequest(ctx context.Context, id string) (*TimeRequest, error) {
	r, err := scanRequest(s.DB.QueryRowContext(ctx, `SELECT `+requestCols+` WHERE r.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return r, err
}

// TimeRequests lists recent requests, newest first: pending ones younger than RequestTTL, or
// every request of the last day when all is set.
func (s *Service) TimeRequests(ctx context.Context, all bool, kids Kids) ([]TimeRequest, error) {
	q := `SELECT ` + requestCols + ` WHERE r.status = 'pending' AND r.created_at >= ? AND (? IS NULL OR r.child_id IN (SELECT value FROM json_each(?))) ORDER BY r.created_at DESC`
	since := time.Now().Add(-RequestTTL)
	if all {
		q = `SELECT ` + requestCols + ` WHERE r.created_at >= ? AND (? IS NULL OR r.child_id IN (SELECT value FROM json_each(?))) ORDER BY r.created_at DESC`
		since = time.Now().Add(-24 * time.Hour)
	}
	rows, err := s.DB.QueryContext(ctx, q, since.UTC().Format("2006-01-02T15:04:05.000Z"), kids.arg(), kids.arg())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TimeRequest{}
	for rows.Next() {
		r, err := scanRequest(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *r)
	}
	return out, rows.Err()
}

// ErrDecided means the request was already answered or has gone stale.
var ErrDecided = errors.New("request already answered or expired")

// DecideTimeRequest approves (granting minutes) or denies a pending request.
func (s *Service) DecideTimeRequest(ctx context.Context, id, guardianID string, approve bool, minutes int) (*TimeRequest, error) {
	status, granted := "denied", 0
	if approve {
		status, granted = "approved", minutes
	}
	since := time.Now().Add(-RequestTTL).UTC().Format("2006-01-02T15:04:05.000Z")
	res, err := s.DB.ExecContext(ctx, `UPDATE time_request SET status = ?, granted_minutes = ?, decided_by = ?, decided_at = ?
		WHERE id = ? AND status = 'pending' AND created_at >= ?`,
		status, granted, guardianID, time.Now().UTC().Format("2006-01-02T15:04:05.000Z"), id, since)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		if _, err := s.TimeRequest(ctx, id); err != nil {
			return nil, err
		}
		return nil, ErrDecided
	}
	return s.TimeRequest(ctx, id)
}
