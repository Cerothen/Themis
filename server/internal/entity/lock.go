package entity

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Lock is an edit lock on one item. Locks expire unless the browser renews
// them while the person is active; app administrators can take one over.
type Lock struct {
	EntityType string    `json:"entityType"`
	EntityID   string    `json:"entityId"`
	UserID     string    `json:"userId"`
	SessionID  string    `json:"-"`
	AcquiredAt time.Time `json:"acquiredAt"`
	ExpiresAt  time.Time `json:"expiresAt"`
}

// DefaultLockTTL is the lock length unless the server setting changes it.
const DefaultLockTTL = 10 * time.Minute

// LockedError reports who holds a lock.
type LockedError struct{ Holder Lock }

func (e *LockedError) Error() string { return "locked by " + e.Holder.UserID }

// ErrNoLock means a save came without a valid lock (HTTP 409).
var ErrNoLock = errors.New("no valid edit lock")

func readLock(ctx context.Context, q Querier, typ, id string) (Lock, bool, error) {
	l := Lock{EntityType: typ, EntityID: id}
	var acq, exp string
	err := q.QueryRowContext(ctx, `SELECT user_id, session_id, acquired_at, expires_at FROM edit_lock
		WHERE entity_type = ? AND entity_id = ?`, typ, id).Scan(&l.UserID, &l.SessionID, &acq, &exp)
	if errors.Is(err, sql.ErrNoRows) {
		return l, false, nil
	}
	if err != nil {
		return l, false, err
	}
	l.AcquiredAt, _ = time.Parse(time.RFC3339Nano, acq)
	l.ExpiresAt, _ = time.Parse(time.RFC3339Nano, exp)
	return l, true, nil
}

func writeLock(ctx context.Context, q Querier, l Lock) error {
	_, err := q.ExecContext(ctx, `INSERT INTO edit_lock (entity_type, entity_id, user_id, session_id, acquired_at, expires_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (entity_type, entity_id) DO UPDATE SET user_id = excluded.user_id, session_id = excluded.session_id,
			acquired_at = excluded.acquired_at, expires_at = excluded.expires_at`,
		l.EntityType, l.EntityID, l.UserID, l.SessionID, Timestamp(l.AcquiredAt), Timestamp(l.ExpiresAt))
	return err
}

// AcquireLock takes or renews the lock for this session. It fails with
// *LockedError while another session holds an unexpired lock, unless takeOver
// (app administrators only; the caller logs it).
func AcquireLock(ctx context.Context, q Querier, typ, id, user, session string, now time.Time, ttl time.Duration, takeOver bool) (Lock, error) {
	cur, ok, err := readLock(ctx, q, typ, id)
	if err != nil {
		return Lock{}, err
	}
	held := ok && now.Before(cur.ExpiresAt)
	if held && cur.SessionID != session && !takeOver {
		return Lock{}, &LockedError{Holder: cur}
	}
	l := Lock{EntityType: typ, EntityID: id, UserID: user, SessionID: session, AcquiredAt: now.UTC(), ExpiresAt: now.UTC().Add(ttl)}
	if held && cur.SessionID == session {
		l.AcquiredAt = cur.AcquiredAt // a renewal keeps the original time
	}
	return l, writeLock(ctx, q, l)
}

// ReleaseLock drops the lock if this session holds it.
func ReleaseLock(ctx context.Context, q Querier, typ, id, session string) error {
	_, err := q.ExecContext(ctx, `DELETE FROM edit_lock WHERE entity_type = ? AND entity_id = ? AND session_id = ?`, typ, id, session)
	return err
}

// CheckLock returns ErrNoLock unless this session holds an unexpired lock.
func CheckLock(ctx context.Context, q Querier, typ, id, session string, now time.Time) error {
	cur, ok, err := readLock(ctx, q, typ, id)
	if err != nil {
		return err
	}
	if !ok || cur.SessionID != session || !now.Before(cur.ExpiresAt) {
		return ErrNoLock
	}
	return nil
}

// LockHolder returns the current unexpired lock, if any (for "Locked by" in tables).
func LockHolder(ctx context.Context, q Querier, typ, id string, now time.Time) (Lock, bool, error) {
	cur, ok, err := readLock(ctx, q, typ, id)
	if err != nil || !ok || !now.Before(cur.ExpiresAt) {
		return Lock{}, false, err
	}
	return cur, true, nil
}

// ListLocks returns every unexpired lock, of one kind unless typ is empty.
func ListLocks(ctx context.Context, q Querier, typ string, now time.Time) ([]Lock, error) {
	rows, err := q.QueryContext(ctx, `SELECT entity_type, entity_id, user_id, session_id, acquired_at, expires_at FROM edit_lock
		WHERE expires_at > ? AND (? = '' OR entity_type = ?)`, Timestamp(now), typ, typ)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Lock
	for rows.Next() {
		var l Lock
		var acq, exp string
		if err := rows.Scan(&l.EntityType, &l.EntityID, &l.UserID, &l.SessionID, &acq, &exp); err != nil {
			return nil, err
		}
		l.AcquiredAt, _ = time.Parse(time.RFC3339Nano, acq)
		l.ExpiresAt, _ = time.Parse(time.RFC3339Nano, exp)
		out = append(out, l)
	}
	return out, rows.Err()
}

// PurgeExpiredLocks deletes expired locks.
func PurgeExpiredLocks(ctx context.Context, q Querier, now time.Time) error {
	_, err := q.ExecContext(ctx, `DELETE FROM edit_lock WHERE expires_at <= ?`, Timestamp(now))
	return err
}

func isNoRows(err error) bool { return errors.Is(err, sql.ErrNoRows) }
