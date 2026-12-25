package v1

import (
	"context"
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
	if device == "" {
		return policy.Segment{}, false, false
	}
	in, _, err := LoadInput(ctx, d.DB, nil, device, child, d.Now(), false)
	if err != nil {
		return policy.Segment{}, false, false
	}
	e, err := policy.Resolve(d.Spec, in)
	if err != nil {
		return policy.Segment{}, false, false
	}
	if seg, ok = e.Extra(d.Now(), func(s policy.Segment) int64 { return d.grantedLeft(ctx, child, &e, s) }); ok {
		return seg, true, true
	}
	seg, ok = e.At(d.Now())
	return seg, false, ok
}

// grantedLeft is what remains of the time granted in a window.
func (d *Deps) grantedLeft(ctx context.Context, child string, e *policy.Effective, s policy.Segment) int64 {
	rows, err := d.DB.QueryContext(ctx, `SELECT kind, window_ref, seconds, occurred_at FROM time_ledger
		WHERE child_id = ? AND window_ref IS NOT NULL AND occurred_at >= ?`, child, entity.Timestamp(s.Start.AddDate(0, 0, -1)))
	if err != nil {
		return 0
	}
	defer rows.Close()
	changes := e.Later(s, d.Now())
	for rows.Next() {
		var u policy.Used
		var at string
		if rows.Scan(&u.Kind, &u.Ref, &u.Seconds, &at) != nil {
			return 0
		}
		u.At, _ = time.Parse(time.RFC3339, at)
		changes = append(changes, u)
	}
	return policy.GrantedLeft(s, changes, d.Now())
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
