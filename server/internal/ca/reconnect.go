package ca

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/oklog/ulid/v2"
)

// Request is a reconnect request: a device with a valid certificate that the
// server no longer knows (it was force-deleted, or the database was restored).
type Request struct {
	ID           string `json:"id"`
	DeviceID     string `json:"deviceId"`
	Fingerprint  string `json:"fingerprint"`
	Name         string `json:"name"`
	Model        string `json:"model"`
	OS           string `json:"os"`
	AgentVersion string `json:"agentVersion"`
	Status       string `json:"status"`
}

// ErrNotPending is returned when deciding a request that is not pending.
var ErrNotPending = errors.New("ca: reconnect request is not pending")

// HandleUnknown records (or refreshes) the pending reconnect request of a
// device whose certificate verified but that has no device row. It returns
// the request and whether it is new (so parents are told once).
func HandleUnknown(ctx context.Context, q Querier, r Request, now time.Time) (Request, bool, error) {
	var id string
	err := q.QueryRowContext(ctx, `SELECT id FROM reconnect_request WHERE device_id = ? AND status = 'pending'`, r.DeviceID).Scan(&id)
	switch {
	case err == nil:
		r.ID, r.Status = id, "pending"
		_, err = q.ExecContext(ctx, `UPDATE reconnect_request SET fingerprint = ?, name = ?, model = ?, os = ?, agent_version = ?, last_seen_at = ? WHERE id = ?`,
			r.Fingerprint, r.Name, r.Model, r.OS, r.AgentVersion, ts(now), id)
		return r, false, err
	case !errors.Is(err, sql.ErrNoRows):
		return r, false, err
	}
	r.ID, r.Status = ulid.Make().String(), "pending"
	_, err = q.ExecContext(ctx, `INSERT INTO reconnect_request (id, device_id, fingerprint, name, model, os, agent_version, first_seen_at, last_seen_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.ID, r.DeviceID, r.Fingerprint, r.Name, r.Model, r.OS, r.AgentVersion, ts(now), ts(now))
	return r, err == nil, err
}

func decide(ctx context.Context, q Querier, id, status, user string, now time.Time) (Request, error) {
	var r Request
	var by any
	if user != "" {
		by = user
	}
	err := q.QueryRowContext(ctx, `UPDATE reconnect_request SET status = ?, decided_by = ?, decided_at = ? WHERE id = ? AND status = 'pending'
		RETURNING id, device_id, fingerprint, name, model, os, agent_version, status`, status, by, ts(now), id).
		Scan(&r.ID, &r.DeviceID, &r.Fingerprint, &r.Name, &r.Model, &r.OS, &r.AgentVersion, &r.Status)
	if errors.Is(err, sql.ErrNoRows) {
		return r, ErrNotPending
	}
	return r, err
}

// Approve marks a request approved. The caller recreates the device row in
// the same transaction; the device keeps its certificate.
func Approve(ctx context.Context, q Querier, id, user string, now time.Time) (Request, error) {
	return decide(ctx, q, id, "approved", user, now)
}

// Reject marks a request rejected and revokes the device's certificates, so
// the agent lets go (local offboard) at its next contact.
func (a *Authority) Reject(ctx context.Context, q Querier, id, user string, now time.Time) (Request, error) {
	r, err := decide(ctx, q, id, "rejected", user, now)
	if err != nil {
		return r, err
	}
	return r, a.Revoke(ctx, q, r.DeviceID, "reconnect rejected", now)
}
