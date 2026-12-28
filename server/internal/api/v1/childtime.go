package v1

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/api/crud"
	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/entity"
	"github.com/Cerothen/themis/server/internal/ids"
	"github.com/Cerothen/themis/server/internal/policy"
	"github.com/Cerothen/themis/shared/screentime"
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

// BankSeconds is a child's bank: earned and banked time and chore rewards, less what was spent,
// withdrawn or revoked.
// Balances never go below zero.
func BankSeconds(ctx context.Context, q entity.Querier, childID string) (int64, error) {
	var n int64
	err := q.QueryRowContext(ctx, `SELECT coalesce(sum(CASE WHEN kind IN ('earned', 'banked', 'chore', 'returned') THEN seconds
		WHEN kind IN ('bank_spent', 'withdrawn', 'expired', 'revoked') THEN -seconds ELSE 0 END), 0) FROM time_ledger WHERE child_id = ?`, childID).Scan(&n)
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
	g, ok := d.governing(ctx, child, device)
	return g.seg, g.extra, ok
}

// governed is what decides about a child's time on a device now.
type governed struct {
	policy.Effective
	seg     policy.Segment
	extra   bool // seg has ended, and time granted in it still runs
	account *screentime.Account
	changes []policy.Used
}

func (d *Deps) governing(ctx context.Context, child, device string) (g governed, ok bool) {
	if device == "" {
		return g, false
	}
	now := d.Now()
	in, _, err := LoadInput(ctx, d.DB, nil, device, child, now, false)
	if err != nil {
		return g, false
	}
	if g.Effective, err = policy.Resolve(d.Spec, in); err != nil {
		return g, false
	}
	if g.changes, err = onceUsed(ctx, d.DB, child, now.Add(-screentime.Reach)); err != nil {
		return g, false
	}
	known, err := KnownWindows(ctx, d.DB, in.Library, child, ZoneOf(in.Device.Timezone), g.changes, now)
	if err != nil {
		return g, false
	}
	g.account = g.Account(plain(known), g.changes, now)
	g.seg, g.extra, ok = g.Governs(g.account, now)
	return g, ok
}

// ZoneOf is a time zone by its name, or UTC.
func ZoneOf(name string) *time.Location {
	if l, err := time.LoadLocation(name); err == nil {
		return l
	}
	return time.UTC
}

// KnownWindow is a window in which something was noted.
type KnownWindow struct {
	screentime.Window
	Mode string
}

func plain(known []KnownWindow) []screentime.Window {
	out := make([]screentime.Window, len(known))
	for i, w := range known {
		out[i] = w.Window
	}
	return out
}

// KnownWindows are the windows in which something was noted lately and the temporary ones of that
// time, also those that ended early. The rules for now no longer list them, but time used in
// other windows counts in them.
func KnownWindows(ctx context.Context, q entity.Querier, lib policy.Library, child string, loc *time.Location, changes []policy.Used, now time.Time) ([]KnownWindow, error) {
	temp, err := loadTemp(ctx, q, child, now.Add(-screentime.Reach), "")
	if err != nil {
		return nil, err
	}
	var out []KnownWindow
	for _, t := range temp {
		out = append(out, KnownWindow{t.Known(), t.Mode})
	}
	seen := map[string]bool{}
	for _, c := range changes {
		ref := strings.TrimPrefix(c.Ref, screentime.ExtraRef)
		if seen[ref] {
			continue
		}
		seen[ref] = true
		if w, mode, ok := policy.Known(lib, ref, loc); ok {
			out = append(out, KnownWindow{w, mode})
		}
	}
	return out, nil
}

// SettleBank notes when withdrawn time went back to the child's bank because nobody used a device
// for a while. What a device sends late can change that, so the notes of the last days are made
// anew when they are no longer right.
func SettleBank(ctx context.Context, db *sql.DB, lib policy.Library, child string, now time.Time) (changed bool, err error) {
	changes, err := onceUsed(ctx, db, child, now.Add(-screentime.Reach))
	if err != nil || !slices.ContainsFunc(changes, func(c policy.Used) bool { return c.Kind == screentime.Withdrawn || c.Ref == screentime.AutoRef }) {
		return false, err
	}
	// Always the same zone for all of the child's devices, so that they agree.
	var zone string
	if err := db.QueryRowContext(ctx, `SELECT d.timezone FROM time_ledger t JOIN device d ON d.id = t.device_id WHERE t.child_id = ? ORDER BY t.occurred_at DESC LIMIT 1`, child).Scan(&zone); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	known, err := KnownWindows(ctx, db, lib, child, ZoneOf(zone), changes, now)
	if err != nil {
		return false, err
	}
	since := now.Add(-screentime.Settled)
	type note struct {
		at string
		n  int64
	}
	var is, want []note
	for _, c := range changes {
		if c.Kind == screentime.Returned && c.Ref == screentime.AutoRef && c.At.After(since) {
			is = append(is, note{entity.Timestamp(c.At), c.Seconds})
		}
	}
	for _, r := range screentime.Replay(plain(known), policy.Entries(changes), now).Returns {
		if r.At.After(since) {
			want = append(want, note{entity.Timestamp(r.At), r.Seconds})
		}
	}
	if slices.Equal(is, want) {
		return false, nil
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM time_ledger WHERE child_id = ? AND kind = 'returned' AND window_ref = ? AND occurred_at > ?`, child, screentime.AutoRef, entity.Timestamp(since)); err != nil {
		return false, err
	}
	for _, w := range want {
		if _, err := tx.ExecContext(ctx, `INSERT INTO time_ledger (id, child_id, kind, seconds, window_ref, occurred_at) VALUES (?, ?, 'returned', ?, ?, ?)`, ids.New(), child, w.n, screentime.AutoRef, w.at); err != nil {
			return false, err
		}
	}
	return true, tx.Commit()
}

// SettleBanks does [SettleBank] for every child who withdrew something lately.
func (d *Deps) SettleBanks(ctx context.Context) error {
	now := d.Now()
	kids, err := query(ctx, d, func(v *string) []any { return []any{v} },
		`SELECT DISTINCT child_id FROM time_ledger WHERE occurred_at > ? AND kind = 'withdrawn'`, entity.Timestamp(now.Add(-screentime.Reach)))
	if err != nil || len(kids) == 0 {
		return err
	}
	lib, err := LoadLibrary(ctx, d.DB, nil, false)
	if err != nil {
		return err
	}
	for _, child := range kids {
		changed, err := SettleBank(ctx, d.DB, lib, child, now)
		if err != nil {
			return err
		}
		if changed && d.Hub != nil {
			d.Hub.NotifyDevices("time.changed")
		}
	}
	return nil
}

// access is what a child may do now, for the dashboard: on the device they use or used last, else
// on the first of theirs.
func (d *Deps) access(ctx context.Context, child string) (mode string, left, used *int64) {
	var device, zone string
	if d.DB.QueryRowContext(ctx, `SELECT d.id, d.timezone FROM device d LEFT JOIN device_now n ON n.device_id = d.id AND n.child_id = ?1
		WHERE n.child_id IS NOT NULL OR EXISTS (SELECT 1 FROM device_assignment_child a WHERE a.device_id = d.id AND a.child_id = ?1)
		ORDER BY n.state <> 'screen_off' DESC, n.reported_at DESC, d.id LIMIT 1`, child).Scan(&device, &zone) != nil {
		return "", nil, nil
	}
	g, ok := d.governing(ctx, child, device)
	if !ok {
		return "", nil, nil
	}
	if g.seg.Mode == "no_access" && !g.extra {
		return "no_access", nil, nil
	}
	tight := func(l, u int64) {
		if left == nil || l < *left {
			left, used = &l, &u
		}
	}
	if g.seg.Mode == "time_limited" {
		ref := g.seg.WindowRef
		if g.extra {
			ref = screentime.ExtraRef + ref
		}
		tight(g.account.Left(ref), g.account.Used[g.seg.WindowRef])
	}
	if n, _ := g.Settings["time.daily_limit_minutes"].Value.(float64); n > 0 && g.seg.Mode != "pause" { // numbers from JSON
		l := ZoneOf(zone)
		tight(g.account.Day(int(n), d.Now().In(l).Format(time.DateOnly), l, policy.Entries(g.changes)))
	}
	switch {
	case left == nil:
		return "unlimited", nil, nil
	case *left == 0:
		return "no_access", nil, nil
	}
	return "time_limited", left, used
}

// onceUsed are [TimeChanges] with time used on two devices at once counted once.
func onceUsed(ctx context.Context, db *sql.DB, child string, since time.Time) ([]policy.Used, error) {
	list, err := TimeChanges(ctx, db, child, since)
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
