package v1

import (
	"context"
	"time"

	"github.com/Cerothen/themis/server/internal/notify"
)

// lockoutSteps are the days before anti-lockout expiry at which parents are
// warned; 0 means it has happened.
var lockoutSteps = []int{0, 1, 7, 14, 30}

// WarnLockout tells parents about devices that have been out of contact for so
// long that their anti-lockout expiry is near. The device cannot say so itself,
// since it is the one that cannot reach the server.
func (d *Deps) WarnLockout(ctx context.Context) error {
	s, err := d.serverSettings(ctx)
	if err != nil {
		return err
	}
	sent := map[string]int{}
	if _, err := GetSetting(ctx, d.DB, "lockout.warned", &sent); err != nil {
		return err
	}
	type dev struct{ ID, Name, Seen string }
	list, err := query(ctx, d, func(v *dev) []any { return []any{&v.ID, &v.Name, &v.Seen} },
		`SELECT id, name, last_seen_at FROM device WHERE last_seen_at IS NOT NULL AND parent_id IS NULL`)
	if err != nil {
		return err
	}
	next := map[string]int{}
	for _, v := range list {
		seen, err := time.Parse(time.RFC3339Nano, v.Seen)
		if err != nil || s.Lockout.ExpireDays == 0 {
			continue
		}
		since := int(d.Now().Sub(seen) / (24 * time.Hour))
		if since < 1 {
			continue
		}
		left := s.Lockout.ExpireDays - since
		step, due := 0, false
		for _, x := range lockoutSteps {
			if left <= x {
				step, due = x, true
				break
			}
		}
		if !due {
			continue
		}
		next[v.ID] = step
		if old, ok := sent[v.ID]; ok && old == step {
			continue
		}
		m := notify.Message{Event: "device.lockout_expiring", DeviceID: v.ID, URL: "/devices?open=device:" + v.ID, Args: notify.Args{"device": v.Name, "left": notify.Count{N: left, Unit: "days"}}}
		if step == 1 {
			m.Urgency = "high"
		}
		if step == 0 {
			m.Event = "device.lockout_released"
			if s.Lockout.WipeOnExpiry {
				m.Text = "device.lockout_locked"
			}
		}
		d.Tell(m)
	}
	return PutSetting(ctx, d.DB, "lockout.warned", "", next, d.Now())
}
