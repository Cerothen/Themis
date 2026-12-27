package v1

import (
	"context"
	"database/sql"
	"net/http"
	"slices"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/api/crud"
	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/entity"
	"github.com/Cerothen/themis/server/internal/ids"
	"github.com/Cerothen/themis/server/internal/policy"
)

// ChildTime is a child's bank and what they used today.
type ChildTime struct {
	BankSeconds  int64  `json:"bankSeconds"`
	TodaySeconds int64  `json:"todaySeconds" doc:"App time today, all devices"`
	Mode         string `json:"mode,omitempty" doc:"The current window's mode on the device in use"`
}

// TimeChange gives or takes time.
type TimeChange struct {
	Seconds int    `json:"seconds" minimum:"-86400" maximum:"86400" doc:"Negative takes time away"`
	Target  string `json:"target" enum:"now,bank" doc:"now: the current window (outside a limited window, apps unlock for that long); bank: the child's bank"`
}

// BankSeconds is a child's bank: earned and banked time and chore rewards, less what was spent
// or revoked.
// Balances never go below zero.
func BankSeconds(ctx context.Context, q entity.Querier, childID string) (int64, error) {
	var n int64
	err := q.QueryRowContext(ctx, `SELECT coalesce(sum(CASE WHEN kind IN ('earned', 'banked', 'chore') THEN seconds
		WHEN kind IN ('bank_spent', 'expired', 'revoked') THEN -seconds ELSE 0 END), 0) FROM time_ledger WHERE child_id = ?`, childID).Scan(&n)
	return max(n, 0), err
}

func (d *Deps) addLedger(ctx context.Context, child, kind string, seconds int, ref any, user string) error {
	_, err := d.DB.ExecContext(ctx, `INSERT INTO time_ledger (id, child_id, kind, seconds, window_ref, occurred_at, created_by) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		ids.New(), child, kind, seconds, ref, entity.Timestamp(d.Now()), user)
	return err
}

// currentSegment is the window governing a child now, on the given device or the one in use. extra
// says that it has ended, and time granted in it still runs.
func (d *Deps) currentSegment(ctx context.Context, child, device string) (seg policy.Segment, extra, ok bool) {
	if device == "" && d.Devices != nil {
		device, _ = d.Devices.DeviceFor(ctx, child)
	}
	_, seg, extra, ok = d.governing(ctx, child, device)
	return seg, extra, ok
}

// governing is currentSegment with all the rules it comes from.
func (d *Deps) governing(ctx context.Context, child, device string) (e policy.Effective, seg policy.Segment, extra, ok bool) {
	if device == "" {
		return e, seg, false, false
	}
	in, _, err := LoadInput(ctx, d.DB, nil, device, child, d.Now(), false)
	if err != nil {
		return e, seg, false, false
	}
	if e, err = policy.Resolve(d.Spec, in); err != nil {
		return e, seg, false, false
	}
	if seg, ok = e.Extra(d.Now(), func(s policy.Segment) int64 { return d.grantedLeft(ctx, child, &e, s) }); ok {
		return e, seg, true, true
	}
	seg, ok = e.At(d.Now())
	return e, seg, false, ok
}

// access is what a child may do now, for the dashboard: on the device they use or used last, else
// on the first of theirs. The time left leaves out banked time only set aside on a device, which
// the device itself tells.
func (d *Deps) access(ctx context.Context, child string) (mode string, left, used *int64) {
	var device, zone string
	if d.DB.QueryRowContext(ctx, `SELECT d.id, d.timezone FROM device d LEFT JOIN device_now n ON n.device_id = d.id AND n.child_id = ?1
		WHERE n.child_id IS NOT NULL OR EXISTS (SELECT 1 FROM device_assignment_child a WHERE a.device_id = d.id AND a.child_id = ?1)
		ORDER BY n.state <> 'screen_off' DESC, n.reported_at DESC, d.id LIMIT 1`, child).Scan(&device, &zone) != nil {
		return "", nil, nil
	}
	now := d.Now()
	if l, err := time.LoadLocation(zone); err == nil {
		now = now.In(l)
	}
	e, seg, extra, ok := d.governing(ctx, child, device)
	if !ok {
		return "", nil, nil
	}
	if seg.Mode == "no_access" && !extra {
		return "no_access", nil, nil
	}
	changes, err := d.timeChanges(ctx, child, now.AddDate(0, 0, -2))
	if err != nil {
		return "", nil, nil
	}
	tight := func(l, u int64) {
		if left == nil || l < *left {
			left, used = &l, &u
		}
	}
	if extra || seg.Mode == "time_limited" {
		tight(policy.TimeLeft(seg, extra, append(e.Later(seg, now), changes...), now))
	}
	if n, _ := e.Settings["time.daily_limit_minutes"].Value.(float64); n > 0 && seg.Mode != "pause" { // numbers from JSON
		tight(policy.DayLeft(int(n), changes, now))
	}
	switch {
	case left == nil:
		return "unlimited", nil, nil
	case *left == 0:
		return "no_access", nil, nil
	}
	return "time_limited", left, used
}

// grantedLeft is what remains of the time granted in a window.
func (d *Deps) grantedLeft(ctx context.Context, child string, e *policy.Effective, s policy.Segment) int64 {
	changes, err := d.timeChanges(ctx, child, s.Start.AddDate(0, 0, -1))
	if err != nil {
		return 0
	}
	return policy.GrantedLeft(s, append(e.Later(s, d.Now()), changes...), d.Now())
}

// timeChanges are the entries about windows since a moment, with time used on two devices at once
// counted once.
func (d *Deps) timeChanges(ctx context.Context, child string, since time.Time) ([]policy.Used, error) {
	list, err := TimeChanges(ctx, d.DB, child, since)
	return policy.Once(list, ""), err
}

// TimeChanges are a child's entries about windows since a moment, as their devices sent them.
func TimeChanges(ctx context.Context, db *sql.DB, child string, since time.Time) ([]policy.Used, error) {
	rows, err := db.QueryContext(ctx, `SELECT kind, window_ref, seconds, occurred_at, coalesce(device_id, '') FROM time_ledger
		WHERE child_id = ? AND window_ref IS NOT NULL AND occurred_at >= ? ORDER BY occurred_at`, child, entity.Timestamp(since))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []policy.Used
	for rows.Next() {
		var u policy.Used
		var at string
		if err := rows.Scan(&u.Kind, &u.Ref, &u.Seconds, &at, &u.Device); err != nil {
			return nil, err
		}
		u.At, _ = time.Parse(time.RFC3339, at)
		out = append(out, u)
	}
	return out, rows.Err()
}

// giveTime adds time to (or takes it from) a child's current window. Outside a
// limited window a chore's reward goes to the bank, and other time unlocks the
// child's apps for that long, in place of a temporary window that runs. The server
// holds the record; devices are told to fetch it, so an offline device catches up and nothing is counted twice.
func (d *Deps) giveTime(ctx context.Context, child, device string, seconds int, chore bool, user string) error {
	now := d.Now()
	temp, err := LoadTemp(ctx, d.DB, child, now)
	if err != nil {
		return err
	}
	running := slices.IndexFunc(temp, func(t policy.TempWindow) bool { return !t.Starts.After(now) && t.Ends.After(now) })
	seg, extra, ok := d.currentSegment(ctx, child, device)
	if extra && chore {
		ok = false // the window is over, so the reward is kept for later
	}
	if !ok && !extra && running >= 0 { // no device yet to tell the rules for; a temporary window is known all the same
		seg, ok = policy.Segment{Mode: temp[running].Mode, WindowRef: "temp/" + temp[running].ID}, true
	}
	switch {
	case ok && seg.Mode == "time_limited" && seconds < 0:
		err = d.addLedger(ctx, child, "taken", -seconds, seg.WindowRef, user)
	case ok && seg.Mode == "time_limited":
		err = d.addLedger(ctx, child, "granted", seconds, seg.WindowRef, user)
	case chore:
		err = d.addLedger(ctx, child, "chore", seconds, nil, user)
	case seconds < 0:
		return unprocessable("time can only be taken while a limited window is running")
	default:
		id, ends := ids.New(), now.Add(time.Duration(seconds)*time.Second)
		// More time never shortens a window that leaves the apps open for longer.
		if running >= 0 && (temp[running].Mode == "unlimited" || temp[running].Mode == "pause") && !temp[running].Ends.Before(ends) {
			id = temp[running].ID
		} else if err = StartTemp(ctx, d.DB, child, TempWindow{ID: id, Mode: "unlimited", StartsAt: entity.Timestamp(now), EndsAt: entity.Timestamp(ends), CreatedBy: &user}, now); err != nil {
			return err
		}
		// The grant also extends a daily limit that is already used up.
		if err = d.addLedger(ctx, child, "granted", seconds, "temp/"+id, user); err == nil {
			d.Changed(ctx, "child", child)
		}
	}
	if err == nil {
		d.timeChanged(ctx, child)
	}
	return err
}

// timeChanged has connected devices fetch a child's time and wakes the sleeping ones the child uses.
func (d *Deps) timeChanged(ctx context.Context, child string) {
	if d.Hub != nil {
		d.Hub.NotifyDevices("time.changed")
	}
	if d.Wake == nil {
		return
	}
	rows, err := d.DB.QueryContext(ctx, `SELECT device_id FROM device_wake WHERE device_id IN (
		SELECT device_id FROM device_assignment_child WHERE child_id = ?1 UNION SELECT device_id FROM device_assignment WHERE default_child_id = ?1
		UNION SELECT device_id FROM device_user WHERE child_id = ?1)`, child)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			d.Wake.Wake(id)
		}
	}
}

func registerChildTime(api huma.API, d *Deps) {
	tags := []string{"Children"}
	huma.Register(api, huma.Operation{OperationID: "get-child-time", Method: http.MethodGet, Path: Prefix + "/children/{id}/time", Tags: tags, Summary: "A child's bank and time used today"},
		func(ctx context.Context, in *idPath) (*struct{ Body ChildTime }, error) {
			p := auth.FromContext(ctx)
			if err := d.mayChild(p, "children.view", in.ID); err != nil {
				return nil, crud.Err(err)
			}
			var out ChildTime
			var err error
			if out.BankSeconds, err = BankSeconds(ctx, d.DB, in.ID); err != nil {
				return nil, err
			}
			if err := d.DB.QueryRowContext(ctx, `SELECT coalesce(sum(seconds), 0) FROM usage_daily WHERE child_id = ? AND day = ?`, in.ID, d.Now().Format(time.DateOnly)).Scan(&out.TodaySeconds); err != nil {
				return nil, err
			}
			if seg, extra, ok := d.currentSegment(ctx, in.ID, ""); extra {
				out.Mode = "time_limited"
			} else if ok {
				out.Mode = seg.Mode
			}
			return &struct{ Body ChildTime }{out}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "change-child-time", Method: http.MethodPost, Path: Prefix + "/children/{id}/time", Tags: tags, Summary: "Give or take time now, or change the bank", DefaultStatus: http.StatusNoContent},
		func(ctx context.Context, in *struct {
			ID   string `path:"id"`
			Body TimeChange
		}) (*struct{}, error) {
			p := auth.FromContext(ctx)
			if err := d.mayChild(p, "children.time", in.ID); err != nil {
				return nil, crud.Err(err)
			}
			n := in.Body.Seconds
			if n == 0 {
				return nil, unprocessable("seconds must not be 0")
			}
			if in.Body.Target == "bank" {
				kind := "banked"
				if n < 0 {
					have, err := BankSeconds(ctx, d.DB, in.ID)
					if err != nil {
						return nil, err
					}
					kind, n = "expired", min(-n, int(have))
				}
				if n > 0 {
					if err := d.addLedger(ctx, in.ID, kind, n, nil, p.UserID); err != nil {
						return nil, err
					}
				}
				d.timeChanged(ctx, in.ID)
			} else if err := d.giveTime(ctx, in.ID, "", n, false, p.UserID); err != nil {
				return nil, err
			}
			d.Audit(ctx, "child.time_changed", "child/"+in.ID, in.Body)
			return nil, nil
		})
}
