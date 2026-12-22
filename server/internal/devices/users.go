package devices

import (
	"context"
	"database/sql"
	"time"

	"github.com/Cerothen/themis/server/internal/ids"
)

// A device can have several user accounts. Where the app must run in each account by itself (on
// Android), the copy in another account enrols as a device of its own whose parent_id is the
// device it is on: it has its own identity, commands and time, and takes its policies, PIN and
// children from the parent (docs/spec/device-onboarding.md, "User accounts").

// ReportedUser is a user account a device reports at check-in.
type ReportedUser struct {
	Key     string `json:"key" minLength:"1" maxLength:"100" doc:"The system's stable name for it: the serial number on Android, the SID on Windows, the UID on macOS"`
	Name    string `json:"name,omitempty" maxLength:"100"`
	Kind    string `json:"kind" enum:"main,user,admin,guest,restricted" doc:"main: the account the app was set up in, on systems where that one is special. admin: an administrator, on systems where the app controls every account"`
	Managed bool   `json:"managed,omitempty" doc:"The app controls this account"`
}

// UserTicketTTL is how long a new account has to start the app and enrol.
const UserTicketTTL = 7 * 24 * time.Hour

// CreateUserTicket issues the single-use token with which the app in another account of a device enrols.
func (s *Service) CreateUserTicket(ctx context.Context, parent string) (*Enrollment, error) {
	var os string
	var of sql.NullString
	err := s.DB.QueryRowContext(ctx, `SELECT os, parent_id FROM device WHERE id = ?`, parent).Scan(&os, &of)
	if err != nil || of.Valid {
		return nil, ErrNotFound
	}
	tok, hash := randomToken()
	e := &Enrollment{ID: ids.New(), Token: tok, ExpiresAt: s.now().Add(UserTicketTTL)}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO enrollment_token (id, token_hash, os, parent_id, expires_at) VALUES (?, ?, ?, ?, ?)`, e.ID, hash, os, parent, ts(e.ExpiresAt))
	return e, err
}

type execer interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

// SyncUsers gives the devices of parent's accounts the name, children and sign-in of parent. An
// account that is linked to a child starts with that child; any other does what its device does.
func SyncUsers(ctx context.Context, tx execer, parent string) error {
	for _, q := range []string{
		`INSERT INTO device_assignment (device_id, login_mode, default_child_id)
		 SELECT d.id, iif(u.child_id IS NULL, coalesce(a.login_mode, 'default_child'), 'default_child'), coalesce(u.child_id, a.default_child_id)
		 FROM device d LEFT JOIN device_user u ON u.device_id = d.parent_id AND u.key = d.user_key
		 LEFT JOIN device_assignment a ON a.device_id = d.parent_id WHERE d.parent_id = ?
		 ON CONFLICT (device_id) DO UPDATE SET login_mode = excluded.login_mode, default_child_id = excluded.default_child_id`,
		`UPDATE device SET name = (SELECT substr(p.name || ' · ' || coalesce(nullif(u.name, ''), device.user_key), 1, 120) FROM device p
		 LEFT JOIN device_user u ON u.device_id = p.id AND u.key = device.user_key WHERE p.id = device.parent_id)
		 WHERE parent_id = ? AND EXISTS (SELECT 1 FROM device_user u WHERE u.device_id = device.parent_id AND u.key = device.user_key)`,
		`DELETE FROM device_assignment_child WHERE device_id IN (SELECT id FROM device WHERE parent_id = ?)`,
		`INSERT INTO device_assignment_child (device_id, child_id)
		 SELECT d.id, c.child_id FROM device d JOIN device_assignment_child c ON c.device_id = d.parent_id WHERE d.parent_id = ?`,
	} {
		if _, err := tx.ExecContext(ctx, q, parent); err != nil {
			return err
		}
	}
	return nil
}

// SyncAllUsers does SyncUsers for every device that has accounts, for a start after an update.
func (s *Service) SyncAllUsers(ctx context.Context) error {
	rows, err := s.DB.QueryContext(ctx, `SELECT DISTINCT parent_id FROM device WHERE parent_id IS NOT NULL`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var parents []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		parents = append(parents, id)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()
	for _, id := range parents {
		if err := SyncUsers(ctx, s.DB, id); err != nil {
			return err
		}
	}
	return nil
}

// reportUsers stores the accounts a device has now and returns the devices of accounts that are
// gone, for the caller to revoke and delete.
func reportUsers(ctx context.Context, tx *sql.Tx, deviceID string, users []ReportedUser) ([]string, error) {
	// Only accounts that were reported before can be gone: a new one may enrol before the
	// device reports it.
	rows, err := tx.QueryContext(ctx, `SELECT u.key, coalesce(d.id, '') FROM device_user u LEFT JOIN device d ON d.parent_id = u.device_id AND d.user_key = u.key WHERE u.device_id = ?`, deviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	left := map[string]string{}
	for rows.Next() {
		var key, dev string
		if err := rows.Scan(&key, &dev); err != nil {
			return nil, err
		}
		left[key] = dev
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	for _, u := range users {
		delete(left, u.Key)
		// A computer's administrator is most likely a parent, who must not be locked out of it.
		if _, err := tx.ExecContext(ctx, `INSERT INTO device_user (device_id, key, name, kind, managed, exempt) VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT (device_id, key) DO UPDATE SET name = excluded.name, kind = excluded.kind, managed = excluded.managed`,
			deviceID, u.Key, u.Name, u.Kind, u.Managed, u.Kind == "admin"); err != nil {
			return nil, err
		}
	}
	var gone []string
	for key, dev := range left {
		if _, err := tx.ExecContext(ctx, `DELETE FROM device_user WHERE device_id = ? AND key = ?`, deviceID, key); err != nil {
			return nil, err
		}
		if dev != "" {
			gone = append(gone, dev)
		}
	}
	return gone, nil
}

// UserDevices lists the devices that are accounts of parent.
func (s *Service) UserDevices(ctx context.Context, parent string) ([]string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM device WHERE parent_id = ?`, parent)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
