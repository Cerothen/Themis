package device

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"

	v1 "github.com/Cerothen/themis/server/internal/api/v1"
	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/devices"
	"github.com/Cerothen/themis/server/internal/entity"
	"github.com/Cerothen/themis/server/internal/ids"
	"github.com/Cerothen/themis/server/internal/notify"
	"github.com/Cerothen/themis/server/internal/policy"
	"github.com/Cerothen/themis/server/internal/wake"
)

// LedgerEntry is one time change recorded on the device.
type LedgerEntry struct {
	Seq     int64  `json:"seq" minimum:"1" doc:"The device's own number; a repeated upload is ignored"`
	ChildID string `json:"childId"`
	Kind    string `json:"kind" enum:"used,earned,banked,bank_spent,granted,expired,taken,revoked,revoked_window"`
	Seconds int    `json:"seconds" minimum:"0" maximum:"86400"`
	Ref     string `json:"ref,omitempty" maxLength:"200" doc:"The window the time belongs to"`
	At      string `json:"at" format:"date-time"`
}

// SharedLedger sums one kind of change in one window from the child's other
// devices and from parents.
type SharedLedger struct {
	Kind    string `json:"kind"`
	Ref     string `json:"ref"`
	Seconds int64  `json:"seconds"`
	At      string `json:"at" doc:"The newest entry summed"`
}

// SharedUsage is app time on one local day on one of the child's other devices.
type SharedUsage struct {
	Day      string `json:"day"`
	Package  string `json:"package"`
	Seconds  int64  `json:"seconds"`
	DeviceID string `json:"deviceId"`
	System   bool   `json:"system" doc:"Part of the system, such as the launcher or the settings: shown to the child only where time.count_system_apps is on"`
}

// SecretAnswer says whether a secret was right.
type SecretAnswer struct {
	OK bool `json:"ok"`
}

// tries limits guessing to 5 wrong secrets a minute per device, as the devices do themselves.
type tries struct {
	mu sync.Mutex
	at map[string][]time.Time
}

func newTries() *tries { return &tries{at: map[string][]time.Time{}} }

// take counts a try, before it is looked at so that many at once don't slip through.
func (t *tries) take(dev string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.at[dev] = slices.DeleteFunc(t.at[dev], func(x time.Time) bool { return time.Since(x) >= time.Minute })
	if len(t.at[dev]) >= 5 {
		return false
	}
	t.at[dev] = append(t.at[dev], time.Now())
	return true
}

// right takes the last try back: only wrong ones count.
func (t *tries) right(dev string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if n := len(t.at[dev]); n > 0 {
		t.at[dev] = t.at[dev][:n-1]
	}
}

// ChoreStatus is a ticked chore.
type ChoreStatus struct {
	ChoreID string `json:"choreId"`
	Day     string `json:"day"`
	Status  string `json:"status" enum:"pending,approved,denied"`
}

// RequestStatus is the child's latest request for more time.
type RequestStatus struct {
	ID        string `json:"id"`
	Minutes   int    `json:"minutes"`
	Status    string `json:"status" enum:"pending,approved,denied"`
	Granted   int    `json:"grantedMinutes"`
	CreatedAt string `json:"createdAt"`
}

// SharedChild is what a device adds to its own records for one child.
type SharedChild struct {
	ChildID     string         `json:"childId"`
	BankSeconds int64          `json:"bankSeconds" doc:"The whole bank, this device's entries up to ledgerSeq included"`
	Ledger      []SharedLedger `json:"ledger" doc:"Last 3 days"`
	Usage       []SharedUsage  `json:"usage" doc:"Last 3 days"`
	Chores      []ChoreStatus  `json:"chores" doc:"Last 8 days"`
	Request     *RequestStatus `json:"request,omitempty"`
}

// SharedState lets every device count a child's time from all their devices.
type SharedState struct {
	LedgerSeq int64             `json:"ledgerSeq" doc:"Highest seq of this device's entries the server holds"`
	Devices   map[string]string `json:"devices" doc:"Names of the other devices, by id"`
	Children  []SharedChild     `json:"children"`
}

// AppsResult lists the apps whose icon the server does not have.
type AppsResult struct {
	MissingIcons []string `json:"missingIcons"`
}

// DeviceTemp is a temporary window started on the device with the override PIN.
type DeviceTemp struct {
	ID             string `json:"id" minLength:"8" maxLength:"64" doc:"Made by the device, so it can apply the window before the server answers"`
	ChildID        string `json:"childId"`
	Mode           string `json:"mode" enum:"unlimited,time_limited,no_access,pause"`
	LimitMinutes   int    `json:"limitMinutes,omitempty" minimum:"0" maximum:"1440"`
	EarningAllowed bool   `json:"earningAllowed,omitempty"`
	AllowBank      bool   `json:"allowBank,omitempty"`
	StartsAt       string `json:"startsAt" format:"date-time"`
	EndsAt         string `json:"endsAt" format:"date-time"`
}

func rows[T any](ctx context.Context, db *sql.DB, scan func(*T) []any, q string, args ...any) ([]T, error) {
	r, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	out := []T{}
	for r.Next() {
		var v T
		if err := r.Scan(scan(&v)...); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, r.Err()
}

// ownChild fails unless the child may use the device.
func ownChild(ctx context.Context, d *Deps, child string) (string, error) {
	dev, err := need(ctx)
	if err != nil {
		return "", err
	}
	kids, err := childrenOf(ctx, d.DB, dev)
	if err != nil {
		return "", err
	}
	if _, ok := kids[child]; !ok {
		return "", huma.Error404NotFound("no such child on this device")
	}
	return dev, nil
}

func sharedState(ctx context.Context, d *Deps, dev string) (*SharedState, error) {
	kids, err := childrenOf(ctx, d.DB, dev)
	if err != nil {
		return nil, err
	}
	out := &SharedState{Devices: map[string]string{}, Children: []SharedChild{}}
	if err := d.DB.QueryRowContext(ctx, `SELECT coalesce(max(device_seq), 0) FROM time_ledger WHERE device_id = ?`, dev).Scan(&out.LedgerSeq); err != nil {
		return nil, err
	}
	now := d.Now().UTC()
	since, sinceDay := entity.Timestamp(now.AddDate(0, 0, -3)), now.AddDate(0, 0, -3).Format(time.DateOnly)
	for id := range kids {
		c := SharedChild{ChildID: id}
		if c.BankSeconds, err = v1.BankSeconds(ctx, d.DB, id); err != nil {
			return nil, err
		}
		if c.Ledger, err = rows(ctx, d.DB, func(v *SharedLedger) []any { return []any{&v.Kind, &v.Ref, &v.Seconds, &v.At} },
			// Totals per window. After time was granted they are per 10 minutes, for that ends when the device isn't used for a while.
			`SELECT kind, window_ref, sum(seconds), max(occurred_at) FROM time_ledger WHERE child_id = ?1 AND window_ref IS NOT NULL AND device_id IS NOT ?2 AND occurred_at >= ?3
			 GROUP BY window_ref, kind, CASE WHEN EXISTS (SELECT 1 FROM time_ledger WHERE child_id = ?1 AND kind = 'granted' AND occurred_at >= ?3)
				THEN unixepoch(occurred_at) / 600 END ORDER BY window_ref, kind, 4`, id, dev, since); err != nil {
			return nil, err
		}
		if c.Usage, err = rows(ctx, d.DB, func(v *SharedUsage) []any { return []any{&v.Day, &v.Package, &v.Seconds, &v.DeviceID, &v.System} },
			`SELECT u.day, u.package_name, u.seconds, u.device_id, `+devices.PartOfSystem+` FROM usage_daily u LEFT JOIN app a ON a.package_name = u.package_name
			 WHERE u.child_id = ? AND u.device_id <> ? AND u.day >= ? ORDER BY u.day, u.package_name`, id, dev, sinceDay); err != nil {
			return nil, err
		}
		if c.Chores, err = rows(ctx, d.DB, func(v *ChoreStatus) []any { return []any{&v.ChoreID, &v.Day, &v.Status} },
			`SELECT chore_id, day, status FROM chore_done WHERE child_id = ? AND day >= ? ORDER BY day`, id, now.AddDate(0, 0, -8).Format(time.DateOnly)); err != nil {
			return nil, err
		}
		var r RequestStatus
		err := d.DB.QueryRowContext(ctx, `SELECT id, minutes, status, granted_minutes, created_at FROM time_request WHERE child_id = ? AND created_at >= ? ORDER BY created_at DESC LIMIT 1`,
			id, entity.Timestamp(now.AddDate(0, 0, -1))).Scan(&r.ID, &r.Minutes, &r.Status, &r.Granted, &r.CreatedAt)
		if err == nil {
			c.Request = &r
		} else if !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		for _, u := range c.Usage {
			if out.Devices[u.DeviceID] == "" {
				var name string
				_ = d.DB.QueryRowContext(ctx, `SELECT name FROM device WHERE id = ?`, u.DeviceID).Scan(&name)
				out.Devices[u.DeviceID] = name
			}
		}
		out.Children = append(out.Children, c)
	}
	return out, nil
}

// childMay is a resolved on/off setting of a child on a device.
func childMay(ctx context.Context, d *Deps, dev, child, key string) (bool, error) {
	in, _, err := v1.LoadInput(ctx, d.DB, nil, dev, child, d.Now(), false)
	if err != nil {
		return false, err
	}
	e, err := policy.Resolve(d.Spec, in)
	if err != nil {
		return false, err
	}
	on, _ := e.Settings[key].Value.(bool)
	return on, nil
}

func registerAgent(api huma.API, d *Deps, tags []string) {
	op := func(id, method, path, summary string) huma.Operation {
		o := huma.Operation{OperationID: id, Method: method, Path: Prefix + path, Tags: tags, Summary: summary}
		if method == http.MethodPut || method == http.MethodDelete {
			o.DefaultStatus = http.StatusNoContent
		}
		return o
	}
	huma.Register(api, op("device-ledger", http.MethodPost, "/ledger", "Upload time used, earned and spent"),
		func(ctx context.Context, in *struct {
			Body struct {
				Entries []LedgerEntry `json:"entries" maxItems:"2000"`
			}
		}) (*struct{ Body EventsResult }, error) {
			dev, err := need(ctx)
			if err != nil {
				return nil, err
			}
			kids, err := childrenOf(ctx, d.DB, dev)
			if err != nil {
				return nil, err
			}
			var res EventsResult
			var added int64
			tx, err := d.DB.BeginTx(ctx, nil)
			if err != nil {
				return nil, err
			}
			defer tx.Rollback()
			for _, e := range in.Body.Entries {
				at, terr := time.Parse(time.RFC3339, e.At)
				if _, ok := kids[e.ChildID]; !ok || terr != nil {
					res.Rejected++
					continue
				}
				if now := d.Now(); at.After(now) {
					at = now // a clock that runs ahead must not put time into the future
				}
				var ref any
				if e.Ref != "" {
					ref = e.Ref
				}
				r, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO time_ledger (id, child_id, device_id, kind, seconds, window_ref, occurred_at, device_seq) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
					ids.New(), e.ChildID, dev, e.Kind, e.Seconds, ref, entity.Timestamp(at), e.Seq)
				if err != nil {
					return nil, err
				}
				n, _ := r.RowsAffected()
				added += n
				res.Accepted++
			}
			if err := tx.Commit(); err != nil {
				return nil, err
			}
			if added > 0 && d.Hub != nil {
				d.Hub.NotifyOtherDevices("time.changed", dev)
			}
			return &struct{ Body EventsResult }{res}, nil
		})
	huma.Register(api, op("device-shared", http.MethodGet, "/shared", "Time, chores and requests of this device's children, from all their devices"),
		func(ctx context.Context, _ *struct{}) (*struct{ Body *SharedState }, error) {
			dev, err := need(ctx)
			if err != nil {
				return nil, err
			}
			s, err := sharedState(ctx, d, dev)
			return &struct{ Body *SharedState }{s}, err
		})
	huma.Register(api, op("device-now", http.MethodPut, "/now", "Report who is using the device and what is on screen"),
		func(ctx context.Context, in *struct{ Body devices.NowReport }) (*struct{}, error) {
			dev, err := need(ctx)
			if err != nil {
				return nil, err
			}
			if kids, err := childrenOf(ctx, d.DB, dev); err != nil {
				return nil, err
			} else if _, ok := kids[in.Body.ChildID]; !ok {
				in.Body.ChildID = "" // a device speaks for its own children only
			}
			if err := d.Devices.SetNow(ctx, dev, in.Body); err != nil {
				return nil, err
			}
			if d.Hub != nil {
				d.Hub.EventFor("device.now", map[string]any{"deviceId": dev, "now": in.Body}, func(p *auth.Principal) bool {
					return p.CanSeeDevice(dev) && (in.Body.ChildID == "" || p.CanSeeChild(in.Body.ChildID))
				})
			}
			return nil, nil
		})
	apps := op("device-apps", http.MethodPut, "/apps", "Replace the list of installed apps")
	apps.DefaultStatus = http.StatusOK
	huma.Register(api, apps,
		func(ctx context.Context, in *struct {
			Body struct {
				Apps []devices.InstalledApp `json:"apps" maxItems:"5000"`
			}
		}) (*struct{ Body AppsResult }, error) {
			dev, err := need(ctx)
			if err != nil {
				return nil, err
			}
			if err := d.Devices.SetApps(ctx, dev, in.Body.Apps); err != nil {
				return nil, err
			}
			d.InstallRequired(ctx, dev)
			missing, err := d.Devices.MissingIcons(ctx, dev)
			if missing == nil {
				missing = []string{}
			}
			return &struct{ Body AppsResult }{AppsResult{missing}}, err
		})
	icon := op("device-app-icon", http.MethodPut, "/apps/{package}/icon", "Send an app's icon (PNG)")
	icon.MaxBodyBytes = 1 << 20
	huma.Register(api, icon,
		func(ctx context.Context, in *struct {
			Package string `path:"package"`
			RawBody []byte `contentType:"image/png"`
		}) (*struct{}, error) {
			dev, err := need(ctx)
			if err != nil {
				return nil, err
			}
			if err := d.Devices.SetIcon(ctx, dev, in.Package, in.RawBody); err != nil {
				return nil, huma.Error422UnprocessableEntity(err.Error())
			}
			return nil, nil
		})
	huma.Register(api, op("device-set-wake", http.MethodPut, "/wake", "Register how to wake this device"),
		func(ctx context.Context, in *struct{ Body wake.Target }) (*struct{}, error) {
			dev, err := need(ctx)
			if err != nil {
				return nil, err
			}
			if err := d.Wake.Register(ctx, dev, in.Body); errors.Is(err, wake.ErrInvalid) {
				return nil, huma.Error422UnprocessableEntity(err.Error())
			} else if err != nil {
				return nil, err
			}
			return nil, nil
		})
	huma.Register(api, op("device-forget-wake", http.MethodDelete, "/wake", "Forget how to wake this device"),
		func(ctx context.Context, _ *struct{}) (*struct{}, error) {
			dev, err := need(ctx)
			if err != nil {
				return nil, err
			}
			return nil, d.Wake.Forget(ctx, dev)
		})

	temp := op("device-temp-window", http.MethodPut, "/temp-windows", "Record a temporary window a parent started on the device; it replaces those started before it")
	huma.Register(api, temp,
		func(ctx context.Context, in *struct{ Body DeviceTemp }) (*struct{}, error) {
			t := in.Body
			dev, err := ownChild(ctx, d, t.ChildID)
			if err != nil {
				return nil, err
			}
			s, err1 := time.Parse(time.RFC3339, t.StartsAt)
			e, err2 := time.Parse(time.RFC3339, t.EndsAt)
			if err1 != nil || err2 != nil || !e.After(s) || e.Sub(s) > 48*time.Hour {
				return nil, huma.Error422UnprocessableEntity("endsAt must be after startsAt, by 48 hours at most")
			}
			if t.Mode != "time_limited" {
				t.AllowBank, t.LimitMinutes = false, 0
			}
			if t.Mode != "time_limited" && t.Mode != "unlimited" {
				t.EarningAllowed = false
			}
			added, err := v1.AddDeviceTemp(ctx, d.DB, t.ChildID, v1.TempWindow{ID: t.ID, Mode: t.Mode, LimitMinutes: t.LimitMinutes, EarningAllowed: t.EarningAllowed,
				AllowBank: t.AllowBank, StartsAt: entity.Timestamp(s), EndsAt: entity.Timestamp(e), DeviceID: &dev}, d.Now())
			if err != nil {
				return nil, err
			}
			if added {
				audit(ctx, d, dev, "child.temp_window", t)
				d.Tell(notify.Message{Event: "window.started", ChildID: t.ChildID, Urgency: "low", Text: "window.started_on_device", Args: notify.Args{"device": deviceName(ctx, d.DB, dev)}, URL: "/children?open=child:" + t.ChildID})
				d.Changed(ctx, "child", t.ChildID)
			}
			return nil, nil
		})
	huma.Register(api, op("device-end-temp-window", http.MethodDelete, "/temp-windows/{id}", "End a temporary window early (override PIN)"),
		func(ctx context.Context, in *struct {
			ID string `path:"id"`
		}) (*struct{}, error) {
			dev, err := need(ctx)
			if err != nil {
				return nil, err
			}
			r, err := d.DB.ExecContext(ctx, `DELETE FROM temp_window WHERE id = ? AND child_id IN (SELECT child_id FROM device_assignment_child WHERE device_id = ?
				UNION SELECT default_child_id FROM device_assignment WHERE device_id = ?)`, in.ID, dev, dev)
			if err != nil {
				return nil, err
			}
			if n, _ := r.RowsAffected(); n > 0 {
				audit(ctx, d, dev, "child.temp_window_ended", nil)
				d.Changed(ctx, "child", "")
			}
			return nil, nil
		})

	tries := newTries()
	huma.Register(api, op("device-check-secret", http.MethodPost, "/sign-in/check", "Whether a child's sign-in or the device PIN is right now, for a device whose copy may be old"),
		func(ctx context.Context, in *struct {
			Body struct {
				ChildID string `json:"childId,omitempty" doc:"Empty: the device PIN"`
				Secret  string `json:"secret" minLength:"1" maxLength:"128"`
			}
		}) (*struct{ Body SecretAnswer }, error) {
			var dev, hash string
			var err error
			if in.Body.ChildID != "" {
				if dev, err = ownChild(ctx, d, in.Body.ChildID); err == nil {
					err = d.DB.QueryRowContext(ctx, `SELECT secret_hash FROM child_credential WHERE child_id = ? AND kind <> 'none'`, in.Body.ChildID).Scan(&hash)
				}
			} else if dev, err = need(ctx); err == nil {
				err = d.DB.QueryRowContext(ctx, `SELECT pin_hash FROM device_override_pin WHERE device_id = (SELECT coalesce(parent_id, id) FROM device WHERE id = ?)`, dev).Scan(&hash)
			}
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return nil, err
			}
			if !tries.take(dev) {
				return nil, huma.Error429TooManyRequests("too many wrong tries, wait a minute")
			}
			ok := hash != "" && v1.CheckCredential(hash, in.Body.Secret)
			if ok {
				tries.right(dev)
			}
			return &struct{ Body SecretAnswer }{SecretAnswer{ok}}, nil
		})

	huma.Register(api, op("device-child-credential", http.MethodPut, "/children/{id}/credential", "A child changes their own sign-in (only the salted hash is sent)"),
		func(ctx context.Context, in *struct {
			ID   string `path:"id"`
			Body struct {
				Kind string `json:"kind" enum:"none,pin,password,symbol,pattern"`
				Hash string `json:"hash,omitempty" maxLength:"300"`
			}
		}) (*struct{}, error) {
			dev, err := ownChild(ctx, d, in.ID)
			if err != nil {
				return nil, err
			}
			ok, err := childMay(ctx, d, dev, in.ID, "login.child_can_change")
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, huma.Error403Forbidden("children cannot change their own sign-in")
			}
			if (in.Body.Kind == "none") != (in.Body.Hash == "") || (in.Body.Hash != "" && !strings.HasPrefix(in.Body.Hash, "pbkdf2-sha256$")) {
				return nil, huma.Error422UnprocessableEntity("a pbkdf2-sha256 hash is needed")
			}
			if _, err := d.DB.ExecContext(ctx, `INSERT INTO child_credential (child_id, kind, secret_hash) VALUES (?, ?, ?)
				ON CONFLICT (child_id) DO UPDATE SET kind = excluded.kind, secret_hash = excluded.secret_hash, updated_at = excluded.updated_at`, in.ID, in.Body.Kind, in.Body.Hash); err != nil {
				return nil, err
			}
			audit(ctx, d, dev, "child.credential_changed", map[string]string{"childId": in.ID, "kind": in.Body.Kind})
			d.Changed(ctx, "child", in.ID)
			return nil, nil
		})
}
