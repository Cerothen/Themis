package v1

import (
	"context"
	"database/sql"
	"errors"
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
	OS         string             `json:"os"`
	Connection string             `json:"connection" enum:"online,asleep,offline"`
	State      string             `json:"state" enum:"awake,waking,asleep,no_answer,quiet,missing,new,example" doc:"See the status of a device"`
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
	UsualSeconds int64   `json:"usualSeconds" doc:"Average of the last 7 days before today on which the child used a device; 0 without any"`
	Access       string  `json:"access,omitempty" enum:"unlimited,time_limited,no_access" doc:"What the rules allow now; no_access also when the time is used up. Worked out from what the devices sent so far. Missing without a device to tell the rules for"`
	LeftSeconds  *int64  `json:"leftSeconds,omitempty" doc:"Time left; only when time_limited"`
	UsedSeconds  *int64  `json:"usedSeconds,omitempty" doc:"What was used of the time that leftSeconds is the rest of"`
	TempUntil    *string `json:"tempUntil,omitempty" format:"date-time" doc:"End of the temporary window running now"`
	TempMode     *string `json:"tempMode,omitempty" enum:"unlimited,time_limited,no_access,pause" doc:"What the temporary window running now allows"`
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
				w, args := childScope(p, "children.view")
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
					if err := d.DB.QueryRowContext(ctx, `SELECT coalesce(sum(seconds), 0) FROM usage_daily WHERE child_id = ? AND day = ?`, c.ID, d.Now().Format(time.DateOnly)).Scan(&c.TodaySeconds); err != nil {
						return nil, err
					}
					if err := d.DB.QueryRowContext(ctx, `SELECT coalesce(cast(avg(n) AS INTEGER), 0) FROM (SELECT sum(seconds) n FROM usage_daily WHERE child_id = ? AND day < ? AND day >= ? GROUP BY day HAVING n > 0)`,
						c.ID, d.Now().Format(time.DateOnly), d.Now().AddDate(0, 0, -7).Format(time.DateOnly)).Scan(&c.UsualSeconds); err != nil {
						return nil, err
					}
					if err := d.DB.QueryRowContext(ctx, `SELECT ends_at, mode FROM temp_window WHERE child_id = ? AND starts_at <= ? AND ends_at > ? AND stopped = 0 ORDER BY starts_at DESC, id DESC LIMIT 1`,
						c.ID, now, now).Scan(&c.TempUntil, &c.TempMode); err != nil && !errors.Is(err, sql.ErrNoRows) {
						return nil, err
					}
					c.Access, c.LeftSeconds, c.UsedSeconds = d.access(ctx, c.ID)
				}
			}
			if p.Can("devices.view") {
				w, args := deviceScope(p, "devices.view")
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
				byID := map[string]devices.Device{}
				for _, v := range list {
					v.SetConnection(d.Hub != nil && d.Hub.Online(v.ID), d.Now())
					// A shared device may be used by a child the caller does not look after.
					if v.Now != nil && v.Now.ChildID != "" && !p.CanSeeChild(v.Now.ChildID) {
						v.Now = nil
					}
					byID[v.ID] = v
				}
				for _, v := range list {
					if v.ParentID != "" || !slices.Contains(visible, v.ID) {
						continue
					}
					v = byID[v.ID]
					use, err := d.Devices.InUse(ctx, v.ID)
					if err != nil {
						return nil, err
					}
					if u, ok := byID[use]; ok && use != v.ID {
						v.Merge(&u)
					}
					v.SetState(d.Now())
					out.Devices = append(out.Devices, DeviceLive{v.ID, v.Name, v.OS, v.Connection, v.State, v.LastSeenAt, v.Battery, v.Now})
				}
			}
			return &struct{ Body Live }{out}, nil
		})
}
