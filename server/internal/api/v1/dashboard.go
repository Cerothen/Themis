package v1

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/api/crud"
	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/devices"
	"github.com/Cerothen/themis/server/internal/entity"
)

// DeviceLive is what a device last said about itself.
type DeviceLive struct {
	ID         string             `json:"id"`
	Name       string             `json:"name"`
	Connection string             `json:"connection" enum:"online,asleep,offline"`
	LastSeenAt *string            `json:"lastSeenAt,omitempty" format:"date-time"`
	Battery    *int               `json:"battery,omitempty"`
	Now        *devices.DeviceNow `json:"now,omitempty" doc:"Who is using it, the app in front and the time left"`
}

// ChildLive is a child's time today.
type ChildLive struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	Color        string  `json:"color"`
	BankSeconds  int64   `json:"bankSeconds"`
	TodaySeconds int64   `json:"todaySeconds"`
	TempUntil    *string `json:"tempUntil,omitempty" format:"date-time" doc:"End of the temporary window running now"`
}

// Live is the dashboard: children and devices the caller may see.
type Live struct {
	Children []ChildLive  `json:"children"`
	Devices  []DeviceLive `json:"devices"`
}

func registerDashboard(api huma.API, d *Deps) {
	huma.Register(api, huma.Operation{OperationID: "get-live", Method: http.MethodGet, Path: Prefix + "/live", Tags: []string{"Reports"}, Summary: "Who is on which device now, time left, today's use and time banks"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body Live }, error) {
			p, err := signedIn(ctx)
			if err != nil {
				return nil, err
			}
			if !p.Can("children.view") && !p.Can("devices.view") {
				return nil, crud.Err(auth.ErrForbidden)
			}
			out := Live{Children: []ChildLive{}, Devices: []DeviceLive{}}
			if p.Can("children.view") {
				w, args := childScope(p)
				if w != "" {
					w = "WHERE " + w
				}
				if out.Children, err = query(ctx, d, func(v *ChildLive) []any { return []any{&v.ID, &v.Name, &v.Color} },
					`SELECT id, name, color FROM child `+w+` ORDER BY name`, args...); err != nil {
					return nil, err
				}
				now := entity.Timestamp(d.Now())
				for i := range out.Children {
					c := &out.Children[i]
					if c.BankSeconds, err = BankSeconds(ctx, d.DB, c.ID); err != nil {
						return nil, err
					}
					if err := d.DB.QueryRowContext(ctx, `SELECT (SELECT coalesce(sum(seconds), 0) FROM usage_daily WHERE child_id = ? AND day = ?),
						(SELECT max(ends_at) FROM temp_window WHERE child_id = ? AND starts_at <= ? AND ends_at > ?)`,
						c.ID, d.Now().Format(time.DateOnly), c.ID, now, now).Scan(&c.TodaySeconds, &c.TempUntil); err != nil {
						return nil, err
					}
				}
			}
			if p.Can("devices.view") {
				w, args := deviceScope(p)
				if w != "" {
					w = "WHERE " + w
				}
				visible, err := query(ctx, d, func(v *string) []any { return []any{v} }, `SELECT id FROM device `+w, args...)
				if err != nil {
					return nil, err
				}
				list, err := d.Devices.List(ctx)
				if err != nil {
					return nil, err
				}
				at := map[string]int{} // by device: its place in the output
				var accounts []devices.Device
				add := func(v devices.Device) {
					of := cmp.Or(v.ParentID, v.ID)
					i, ok := at[of]
					if !ok {
						at[of] = len(out.Devices)
						out.Devices = append(out.Devices, DeviceLive{v.ID, v.Name, v.Connection, v.LastSeenAt, v.Battery, v.Now})
						return
					}
					// One device with several user accounts: what the account in use says.
					o, n := &out.Devices[i], DeviceLive{out.Devices[i].ID, out.Devices[i].Name, v.Connection, v.LastSeenAt, v.Battery, v.Now}
					if n.inUse() > o.inUse() {
						*o = n
					}
				}
				for _, v := range list {
					if !slices.Contains(visible, v.ID) {
						continue
					}
					v.SetConnection(d.Hub != nil && d.Hub.Online(v.ID), d.Now())
					// A shared device may be used by a child the caller does not look after.
					if v.Now != nil && v.Now.ChildID != "" && !p.CanSeeChild(v.Now.ChildID) {
						v.Now = nil
					}
					if v.ParentID != "" {
						accounts = append(accounts, v)
						continue
					}
					add(v)
				}
				for _, v := range accounts {
					if _, ok := at[v.ParentID]; ok {
						add(v)
					}
				}
			}
			return &struct{ Body Live }{out}, nil
		})
}

// inUse sorts the accounts of a device: connected ones last, then by when they were heard from.
// Only the account on the screen stays connected.
func (l DeviceLive) inUse() string {
	heard := deref(l.LastSeenAt)
	if l.Now != nil {
		heard = max(heard, l.Now.ReportedAt)
	}
	return cmp.Or(map[string]string{"online": "2", "asleep": "1"}[l.Connection], "0") + heard
}
