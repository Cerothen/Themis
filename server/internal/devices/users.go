package devices

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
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
// gone, for the caller to revoke and delete. What their children did there stays, with the device.
func reportUsers(ctx context.Context, tx *sql.Tx, deviceID string, users []ReportedUser, now time.Time) ([]string, error) {
	// Only accounts that were reported before can be gone, or that enrolled a while ago: a new
	// one may enrol before the device reports it.
	rows, err := tx.QueryContext(ctx, `SELECT u.key, coalesce(d.id, '') FROM device_user u LEFT JOIN device d ON d.parent_id = u.device_id AND d.user_key = u.key WHERE u.device_id = ?1
		UNION SELECT user_key, id FROM device WHERE parent_id = ?1 AND enrolled_at < ?2`, deviceID, ts(now.Add(-time.Hour)))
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
			if err := keepHistory(ctx, tx, dev, deviceID); err != nil {
				return nil, err
			}
			gone = append(gone, dev)
		}
	}
	return gone, nil
}

// keepHistory moves what an account recorded to the device it was on, for the reports. The time
// ledger is left alone: its entries lose their device, so they count against the child's time on
// every device, this one too.
func keepHistory(ctx context.Context, tx *sql.Tx, account, deviceID string) error {
	for _, q := range []string{
		`INSERT INTO usage_daily (device_id, child_id, day, package_name, seconds)
		 SELECT ?2, child_id, day, package_name, seconds FROM usage_daily WHERE device_id = ?1
		 ON CONFLICT DO UPDATE SET seconds = seconds + excluded.seconds`,
		`INSERT INTO dns_daily (device_id, child_id, day, domain, app, queries, blocked)
		 SELECT ?2, child_id, day, domain, app, queries, blocked FROM dns_daily WHERE device_id = ?1
		 ON CONFLICT DO UPDATE SET queries = queries + excluded.queries, blocked = blocked + excluded.blocked`,
		`UPDATE OR IGNORE app_time SET device_id = ?2 WHERE device_id = ?1`,
		`UPDATE OR IGNORE rule_time SET device_id = ?2 WHERE device_id = ?1`,
		// The numbers a device gives its entries only tell repeated uploads apart; negative ones are never its own.
		`UPDATE web_visit SET device_id = ?2, device_seq = -rowid WHERE device_id = ?1`,
		`UPDATE call_log SET device_id = ?2, device_call_id = -rowid WHERE device_id = ?1`,
		`UPDATE custom_game_session SET device_id = ?2 WHERE device_id = ?1`,
		`UPDATE screenshot SET device_id = ?2 WHERE device_id = ?1`,
		`UPDATE location_point SET device_id = ?2 WHERE device_id = ?1`,
		`UPDATE place_event SET device_id = ?2 WHERE device_id = ?1`,
		`UPDATE chore_done SET device_id = ?2 WHERE device_id = ?1`,
		`UPDATE time_request SET device_id = ?2 WHERE device_id = ?1`,
		`UPDATE app_request SET device_id = ?2 WHERE device_id = ?1`,
	} {
		if _, err := tx.ExecContext(ctx, q, account, deviceID); err != nil {
			return err
		}
	}
	return nil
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

// family are the ids of a device and of the accounts on it; the device's id is its parameter.
const family = `(SELECT id FROM device WHERE ?1 IN (id, parent_id))`

// AccountInUse is the user account that is on a device's screen, or was last.
type AccountInUse struct {
	DeviceID string `json:"deviceId" doc:"The account's own device"`
	Name     string `json:"name"`
	Main     bool   `json:"main" doc:"The account the app was set up in, which does what belongs to the whole device"`
}

// InUse returns the device of the account that is on the screen of a device, or was last. That
// is the device itself when it has no other accounts, and for an account the account.
func (s *Service) InUse(ctx context.Context, deviceID string) (string, error) {
	var id string
	err := s.DB.QueryRowContext(ctx, `SELECT d.id FROM device d LEFT JOIN device_now n ON n.device_id = d.id WHERE d.id IN `+family+`
		ORDER BY coalesce(n.away, 1), coalesce(n.state, 'screen_off') = 'screen_off', n.reported_at DESC, d.parent_id IS NOT NULL LIMIT 1`, deviceID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return id, err
}

// SameDevice reports whether id is the device or an account on it.
func (s *Service) SameDevice(ctx context.Context, deviceID, id string) bool {
	var ok bool
	_ = s.DB.QueryRowContext(ctx, `SELECT ?2 IN `+family, deviceID, id).Scan(&ok)
	return ok
}

// AccountName is what the user account of a device is called on it; empty for the main one.
func (s *Service) AccountName(ctx context.Context, id string) (string, error) {
	var name string
	err := s.DB.QueryRowContext(ctx, `SELECT coalesce((SELECT coalesce(nullif(u.name, ''), u.key) FROM device_user u WHERE u.device_id = d.parent_id AND u.key = d.user_key), '') FROM device d WHERE d.id = ?`, id).Scan(&name)
	return name, err
}

// Merge shows a device with several accounts as the one thing it is: what belongs to the whole
// device comes from d, what depends on who is using it from u, the account in use.
func (d *Device) Merge(u *Device) {
	d.Now, d.Capabilities = u.Now, u.Capabilities
	d.Battery = cmp.Or(u.Battery, d.Battery)
	if d.Wake == "" {
		d.Wake, d.Wakeups = u.Wake, u.Wakeups
	}
	if u.Location != nil && (d.Location == nil || u.Location.At > d.Location.At) {
		d.Location = u.Location
	}
	if u.LastSeenAt != nil && (d.LastSeenAt == nil || *u.LastSeenAt > *d.LastSeenAt) {
		d.LastSeenAt, d.NextCheckin = u.LastSeenAt, u.NextCheckin
	}
	if rank := map[string]int{"online": 2, "asleep": 1}; rank[u.Connection] > rank[d.Connection] {
		d.Connection, d.Online = u.Connection, u.Online
	}
}

// Known reports whether a device is here and has an app that may speak for it. An error isn't a no.
func (s *Service) Known(ctx context.Context, deviceID string) (known bool) {
	err := s.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM device WHERE id = ? AND released_at IS NULL)`, deviceID).Scan(&known)
	return known || err != nil
}

// Release marks a device whose app was let go to be set up again, and returns the devices of its
// user accounts, for the caller to remove.
func (s *Service) Release(ctx context.Context, deviceID string) ([]string, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	gone, err := release(ctx, tx, deviceID)
	if err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE device SET released_at = ?, silent_since = NULL WHERE id = ?`, ts(s.now()), deviceID); err != nil {
		return nil, err
	}
	return gone, tx.Commit()
}

// release drops everything about a device that only the app it had was good for. What is left is
// what a parent set and what the children did.
func release(ctx context.Context, tx *sql.Tx, deviceID string) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id FROM device WHERE parent_id = ?`, deviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var accounts []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		accounts = append(accounts, id)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	for _, id := range accounts {
		if err := keepHistory(ctx, tx, id, deviceID); err != nil {
			return nil, err
		}
	}
	for _, q := range []string{
		`DELETE FROM device_token WHERE device_id = ?`,
		`DELETE FROM device_challenge WHERE device_id = ?`,
		`DELETE FROM device_wake WHERE device_id = ?`,
		`DELETE FROM device_capability WHERE device_id = ?`,
		`DELETE FROM device_now WHERE device_id = ?`,
		`DELETE FROM device_user WHERE device_id = ? AND kind <> 'main'`,
		`UPDATE device_command SET status = 'cancelled' WHERE device_id = ? AND status IN ('queued', 'delivered')`,
		// A new app counts its entries from the start again, and must not run into the old ones.
		`UPDATE web_visit SET device_seq = -rowid WHERE device_id = ? AND device_seq > 0`,
		`UPDATE call_log SET device_call_id = -rowid WHERE device_id = ? AND device_call_id > 0`,
		`UPDATE device SET control_tier = 'notify', battery = NULL, package_name = '', signed_by = '', root = 0, other_agents_json = '[]', update_problem_json = NULL,
			next_checkin_at = NULL, rules_revision = NULL WHERE id = ?`,
	} {
		if _, err := tx.ExecContext(ctx, q, deviceID); err != nil {
			return nil, err
		}
	}
	return accounts, nil
}

// setUpAgain gives a known device the identity of the app that was just set up on it.
func setUpAgain(ctx context.Context, tx *sql.Tx, deviceID string, key []byte, info DeviceInfo, now time.Time) ([]string, error) {
	gone, err := release(ctx, tx, deviceID)
	if err != nil {
		return nil, err
	}
	res, err := tx.ExecContext(ctx, `UPDATE device SET model = ?, manufacturer = ?, os_version = ?, sdk = ?, agent_version = ?, public_key = ?,
		last_seen_at = ?, enrolled_at = ?, released_at = NULL, silent_since = NULL WHERE id = ? AND os = ? AND parent_id IS NULL`,
		info.Model, info.Manufacturer, info.OSVersion, info.SDK, info.AgentVersion, key, ts(now), ts(now), deviceID, info.OS)
	if err != nil {
		return nil, err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return nil, errors.Join(err, ErrInvalidToken)
	}
	return gone, nil
}
