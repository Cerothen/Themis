package rules

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/Cerothen/themis/server/internal/ids"
)

// CallNumber is one number on a call list and which calls it may make or take.
type CallNumber struct {
	Number string `json:"number" minLength:"1" maxLength:"40" doc:"Phone number; spaces, dashes, dots and brackets are removed"`
	Label  string `json:"label,omitempty" required:"false" maxLength:"80"`
	Allow  string `json:"allow" enum:"both,incoming,outgoing,none"`
}

// CallSettings are the call rules for everyone or one child. Rules apply from the most general
// to the most specific: all calls, then unknown callers, then a specific number. Emergency
// numbers are never blocked.
type CallSettings struct {
	RestrictIncoming bool         `json:"restrictIncoming" doc:"Reject incoming calls the rules don't allow (off: every call rings)"`
	RestrictOutgoing bool         `json:"restrictOutgoing" doc:"Stop outgoing calls the rules don't allow (off: any number can be called)"`
	AllCalls         string       `json:"allCalls" enum:"both,incoming,outgoing,none" doc:"Default for every call"`
	UnknownCalls     string       `json:"unknownCalls" enum:"both,incoming,outgoing,none" doc:"For numbers not in the tablet's contacts and not on a list, and hidden numbers"`
	Numbers          []CallNumber `json:"numbers" maxItems:"500" doc:"This level's own numbers"`
	UseEveryone      bool         `json:"useEveryone,omitempty" required:"false" doc:"Child only: use everyone's settings above; this child's numbers still add to everyone's"`
	EveryoneNumbers  []CallNumber `json:"everyoneNumbers,omitempty" readOnly:"true" doc:"Child only: everyone's numbers, which also apply"`
}

// NormalizeNumber keeps digits and a leading +.
func NormalizeNumber(n string) string {
	var b strings.Builder
	for i, r := range strings.TrimSpace(n) {
		if r >= '0' && r <= '9' || (r == '+' && i == 0) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func ownerArg(childID string) any {
	if childID == "" {
		return nil
	}
	return childID
}

// callPolicy reads the policy row of childID ("" = everyone); ok is false when there is none.
func (s *Service) callPolicy(ctx context.Context, childID string) (c CallSettings, ok bool, err error) {
	c = CallSettings{AllCalls: "both", UnknownCalls: "both"}
	err = s.DB.QueryRowContext(ctx, `SELECT restrict_incoming, restrict_outgoing, all_calls, unknown_calls FROM call_policy WHERE ifnull(child_id, '') = ?`, childID).
		Scan(&c.RestrictIncoming, &c.RestrictOutgoing, &c.AllCalls, &c.UnknownCalls)
	if errors.Is(err, sql.ErrNoRows) {
		return c, false, nil
	}
	return c, err == nil, err
}

func (s *Service) callNumbers(ctx context.Context, childID string) ([]CallNumber, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT number, label, allow FROM call_number WHERE ifnull(child_id, '') = ? ORDER BY label, number`, childID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CallNumber{}
	for rows.Next() {
		var n CallNumber
		if err := rows.Scan(&n.Number, &n.Label, &n.Allow); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// CallSettingsFor returns everyone's settings (childID "") or a child's.
func (s *Service) CallSettingsFor(ctx context.Context, childID string) (*CallSettings, error) {
	c, ok, err := s.callPolicy(ctx, childID)
	if err != nil {
		return nil, err
	}
	if childID != "" && !ok {
		if c, _, err = s.callPolicy(ctx, ""); err != nil {
			return nil, err
		}
		c.UseEveryone = true
	}
	if c.Numbers, err = s.callNumbers(ctx, childID); err != nil {
		return nil, err
	}
	if childID != "" {
		if c.EveryoneNumbers, err = s.callNumbers(ctx, ""); err != nil {
			return nil, err
		}
	}
	return &c, nil
}

// SetCallSettings replaces everyone's settings (childID "") or a child's.
func (s *Service) SetCallSettings(ctx context.Context, childID string, c CallSettings) (*CallSettings, error) {
	seen := map[string]bool{}
	for i := range c.Numbers {
		n := NormalizeNumber(c.Numbers[i].Number)
		if n == "" || n == "+" {
			return nil, invalid("%q is not a phone number", c.Numbers[i].Number)
		}
		if seen[n] {
			return nil, invalid("%s is on the list twice", n)
		}
		seen[n] = true
		c.Numbers[i].Number = n
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM call_policy WHERE ifnull(child_id, '') = ?`, childID); err != nil {
		return nil, err
	}
	if childID == "" || !c.UseEveryone {
		if _, err := tx.ExecContext(ctx, `INSERT INTO call_policy (child_id, restrict_incoming, restrict_outgoing, all_calls, unknown_calls) VALUES (?, ?, ?, ?, ?)`,
			ownerArg(childID), c.RestrictIncoming, c.RestrictOutgoing, c.AllCalls, c.UnknownCalls); err != nil {
			return nil, err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM call_number WHERE ifnull(child_id, '') = ?`, childID); err != nil {
		return nil, err
	}
	for _, n := range c.Numbers {
		if _, err := tx.ExecContext(ctx, `INSERT INTO call_number (child_id, number, label, allow) VALUES (?, ?, ?, ?)`, ownerArg(childID), n.Number, n.Label, n.Allow); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	if err := s.bump(ctx); err != nil {
		return nil, err
	}
	return s.CallSettingsFor(ctx, childID)
}

// bundleCalls is a child's effective call rules, as agents/android/domain Calls.kt reads them.
type bundleCalls struct {
	RestrictIncoming bool               `json:"restrict_incoming"`
	RestrictOutgoing bool               `json:"restrict_outgoing"`
	All              string             `json:"all"`
	Unknown          string             `json:"unknown"`
	Numbers          []bundleCallNumber `json:"numbers"`
}

type bundleCallNumber struct {
	Number string `json:"number"`
	Allow  string `json:"allow"`
}

func (s *Service) bundleCalls(ctx context.Context, childID string) (*bundleCalls, error) {
	c, err := s.CallSettingsFor(ctx, childID)
	if err != nil {
		return nil, err
	}
	b := &bundleCalls{RestrictIncoming: c.RestrictIncoming, RestrictOutgoing: c.RestrictOutgoing, All: c.AllCalls, Unknown: c.UnknownCalls, Numbers: []bundleCallNumber{}}
	mine := map[string]bool{}
	for _, n := range c.Numbers {
		mine[n.Number] = true
		b.Numbers = append(b.Numbers, bundleCallNumber{n.Number, n.Allow})
	}
	for _, n := range c.EveryoneNumbers {
		if !mine[n.Number] {
			b.Numbers = append(b.Numbers, bundleCallNumber{n.Number, n.Allow})
		}
	}
	return b, nil
}

// DeviceCall is one call-log entry a tablet uploads.
type DeviceCall struct {
	ID        int64     `json:"id" doc:"The tablet's own call-log id"`
	ChildID   string    `json:"child_id,omitempty" required:"false"`
	Number    string    `json:"number" maxLength:"40"`
	Direction string    `json:"direction" enum:"incoming,outgoing,missed,rejected,blocked"`
	StartedAt time.Time `json:"started_at"`
	Duration  int64     `json:"duration_s" minimum:"0"`
	Emergency bool      `json:"emergency,omitempty" required:"false"`
}

// AddCalls stores call-log entries once each and returns the new emergency calls.
func (s *Service) AddCalls(ctx context.Context, deviceID string, list []DeviceCall) ([]DeviceCall, error) {
	sos := []DeviceCall{}
	for _, c := range list {
		res, err := s.DB.ExecContext(ctx, `INSERT INTO call_log (id, device_id, device_call_id, child_id, number, direction, started_at, duration_s, emergency)
			VALUES (?, ?, ?, (SELECT id FROM child WHERE id = ?), ?, ?, ?, ?, ?) ON CONFLICT (device_id, device_call_id) DO NOTHING`,
			ids.New(), deviceID, c.ID, c.ChildID, NormalizeNumber(c.Number), c.Direction, ts(c.StartedAt), c.Duration, c.Emergency)
		if err != nil {
			return nil, err
		}
		if n, _ := res.RowsAffected(); n > 0 && c.Emergency {
			sos = append(sos, c)
		}
	}
	return sos, nil
}

// Call is a call-log row for guardians.
type Call struct {
	ID         string `json:"id"`
	DeviceID   string `json:"deviceId"`
	DeviceName string `json:"deviceName"`
	ChildID    string `json:"childId,omitempty"`
	Number     string `json:"number"`
	Label      string `json:"label,omitempty" doc:"The number's label from a call list, if any"`
	Direction  string `json:"direction" enum:"incoming,outgoing,missed,rejected,blocked"`
	StartedAt  string `json:"startedAt" format:"date-time"`
	Duration   int64  `json:"durationSeconds"`
	Emergency  bool   `json:"emergency"`
}

// Calls lists calls of the given children (or all), newest first, since a time.
func (s *Service) Calls(ctx context.Context, kids Kids, deviceID string, since time.Time) ([]Call, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT l.id, l.device_id, d.name, coalesce(l.child_id, ''), l.number,
			coalesce((SELECT label FROM call_number n WHERE n.number = l.number AND (n.child_id IS NULL OR n.child_id = l.child_id) ORDER BY n.child_id IS NULL LIMIT 1), ''),
			l.direction, l.started_at, l.duration_s, l.emergency
		FROM call_log l JOIN device d ON d.id = l.device_id
		WHERE l.started_at >= ? AND (? = '' OR l.device_id = ?) AND (? IS NULL OR l.child_id IN (SELECT value FROM json_each(?)))
		ORDER BY l.started_at DESC LIMIT 5000`, ts(since), deviceID, deviceID, kids.arg(), kids.arg())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Call{}
	for rows.Next() {
		var c Call
		if err := rows.Scan(&c.ID, &c.DeviceID, &c.DeviceName, &c.ChildID, &c.Number, &c.Label, &c.Direction, &c.StartedAt, &c.Duration, &c.Emergency); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// PruneCalls deletes calls older than the retention period.
func (s *Service) PruneCalls(ctx context.Context, retention time.Duration) (int64, error) {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM call_log WHERE started_at < ?`, ts(time.Now().Add(-retention)))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
