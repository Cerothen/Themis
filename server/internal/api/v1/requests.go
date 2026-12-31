package v1

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/api/crud"
	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/devices"
	"github.com/Cerothen/themis/server/internal/entity"
)

// enqueue queues a command that a person asked for. The example device has nobody to carry it out.
func (d *Deps) enqueue(ctx context.Context, deviceID, kind string, payload json.RawMessage, user string) (*devices.Command, error) {
	cmd, err := d.Devices.Enqueue(ctx, deviceID, kind, payload, user)
	if errors.Is(err, devices.ErrExample) {
		return nil, huma.Error409Conflict("example_device")
	}
	return cmd, err
}

// send queues a command for a device and pushes or wakes it.
func (d *Deps) send(ctx context.Context, deviceID, kind string, payload any, user string) (string, error) {
	b, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	cmd, err := d.enqueue(ctx, deviceID, kind, b, user)
	if err != nil {
		return "", err
	}
	if d.Hub != nil {
		d.Hub.Deliver(context.WithoutCancel(ctx), cmd)
	}
	return cmd.ID, nil
}

// TimeRequest is a child asking for more time.
type TimeRequest struct {
	ID        string `json:"id"`
	ChildID   string `json:"childId"`
	ChildName string `json:"childName"`
	Minutes   int    `json:"minutes"`
	Reason    string `json:"reason"`
	Status    string `json:"status"`
	Granted   int    `json:"grantedMinutes"`
	CreatedAt string `json:"createdAt"`
}

// AppRequest is a child asking to install an app.
type AppRequest struct {
	ID        string `json:"id"`
	ChildID   string `json:"childId"`
	ChildName string `json:"childName"`
	OS        string `json:"os"`
	Package   string `json:"package"`
	Label     string `json:"label"`
	Status    string `json:"status"`
	CreatedAt string `json:"createdAt"`
}

// ChoreRequest is a ticked chore waiting for a parent.
type ChoreRequest struct {
	ID            string `json:"id"`
	ChildID       string `json:"childId"`
	ChildName     string `json:"childName"`
	Chore         string `json:"chore"`
	Day           string `json:"day"`
	RewardSeconds int    `json:"rewardSeconds"`
	Status        string `json:"status"`
}

// Requests is everything waiting on a parent.
type Requests struct {
	Time   []TimeRequest  `json:"time"`
	Apps   []AppRequest   `json:"apps"`
	Chores []ChoreRequest `json:"chores"`
}

type decision struct {
	Approve         bool   `json:"approve"`
	Minutes         int    `json:"minutes,omitempty" minimum:"0" maximum:"240" doc:"Time requests: minutes to give (default: what was asked)"`
	SoftwareGroupID string `json:"softwareGroupId,omitempty" doc:"App requests: the group to add the app to"`
}

type decideIn struct {
	ID   string `path:"id"`
	Body decision
}

func registerRequests(api huma.API, d *Deps) {
	tags := []string{"Requests"}
	op := func(id, method, path, summary string) huma.Operation {
		o := huma.Operation{OperationID: id, Method: method, Path: Prefix + path, Tags: tags, Summary: summary}
		if method == http.MethodPost {
			o.DefaultStatus = http.StatusNoContent
		}
		return o
	}

	huma.Register(api, op("list-requests", http.MethodGet, "/requests", "Time, app and chore requests"),
		func(ctx context.Context, in *struct {
			All bool `query:"all" doc:"Include decided ones (newest 200)"`
		}) (*struct{ Body Requests }, error) {
			p, err := signedIn(ctx)
			if err != nil {
				return nil, err
			}
			canTime, canChore := p.Can("requests.decide"), p.Can("chores.manage")
			if !canTime && !canChore {
				return nil, crud.Err(auth.ErrForbidden)
			}
			// where limits rows to the caller's children and, unless all, to pending ones.
			where := func(alias, perm string) (string, []any) {
				q, args := " WHERE 1 = 1", []any{}
				if !in.All {
					q += " AND " + alias + ".status = 'pending'"
				}
				if w, a := theirs(p, alias+".child_id", p.ChildrenWith(perm)); w != "" {
					q, args = q+" AND "+w, append(args, a...)
				}
				return q, args
			}
			out := Requests{Time: []TimeRequest{}, Apps: []AppRequest{}, Chores: []ChoreRequest{}}
			if canTime {
				w, args := where("r", "requests.decide")
				if out.Time, err = query(ctx, d, func(v *TimeRequest) []any {
					return []any{&v.ID, &v.ChildID, &v.ChildName, &v.Minutes, &v.Reason, &v.Status, &v.Granted, &v.CreatedAt}
				}, `SELECT r.id, r.child_id, c.name, r.minutes, r.reason, r.status, r.granted_minutes, r.created_at FROM time_request r JOIN child c ON c.id = r.child_id`+w+` ORDER BY r.created_at DESC LIMIT 200`, args...); err != nil {
					return nil, err
				}
				if out.Apps, err = query(ctx, d, func(v *AppRequest) []any {
					return []any{&v.ID, &v.ChildID, &v.ChildName, &v.OS, &v.Package, &v.Label, &v.Status, &v.CreatedAt}
				}, `SELECT r.id, r.child_id, c.name, coalesce(dv.os, 'android'), r.package_name, r.label, r.status, r.created_at FROM app_request r JOIN child c ON c.id = r.child_id
					LEFT JOIN device dv ON dv.id = r.device_id`+w+` ORDER BY r.created_at DESC LIMIT 200`, args...); err != nil {
					return nil, err
				}
			}
			if canChore {
				w, args := where("r", "chores.manage")
				if out.Chores, err = query(ctx, d, func(v *ChoreRequest) []any {
					return []any{&v.ID, &v.ChildID, &v.ChildName, &v.Chore, &v.Day, &v.RewardSeconds, &v.Status}
				}, `SELECT r.id, r.child_id, c.name, h.name, r.day, h.reward_seconds, r.status FROM chore_done r JOIN child c ON c.id = r.child_id
					JOIN chore h ON h.id = r.chore_id`+w+` ORDER BY r.created_at DESC LIMIT 200`, args...); err != nil {
					return nil, err
				}
			}
			return &struct{ Body Requests }{out}, nil
		})

	// pending reads the child and device of a request that still needs an answer
	// and that the caller may decide.
	pending := func(ctx context.Context, perm, table, id string) (*auth.Principal, string, string, error) {
		p := auth.FromContext(ctx)
		if err := auth.Require(p, perm); err != nil {
			return nil, "", "", crud.Err(err)
		}
		var child string
		var device sql.NullString
		err := d.DB.QueryRowContext(ctx, "SELECT child_id, device_id FROM "+table+" WHERE id = ? AND status = 'pending'", id).Scan(&child, &device)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, "", "", huma.Error404NotFound("no such pending request")
		}
		if err != nil {
			return nil, "", "", err
		}
		if err := d.mayChild(p, perm, child); err != nil {
			return nil, "", "", crud.Err(err)
		}
		return p, child, device.String, nil
	}
	// reopen makes an approved request pending again when the time could not be given.
	reopen := func(ctx context.Context, table, id string, cause error) error {
		_, err := d.DB.ExecContext(ctx, "UPDATE "+table+" SET status = 'pending', decided_by = NULL, decided_at = NULL WHERE id = ?", id)
		return errors.Join(cause, err)
	}
	status := map[bool]string{true: "approved", false: "denied"}
	// tell sends the device the answer; the decision stands if the device is gone.
	tell := func(ctx context.Context, device, kind string, payload any, user string) {
		if device == "" || d.Devices == nil {
			return
		}
		if _, err := d.send(ctx, device, kind, payload, user); err != nil {
			slog.Warn("sending a decision to a device", "device", device, "err", err)
		}
	}
	changed := func(ctx context.Context, p *auth.Principal, what, id string, approve bool) {
		d.Audit(ctx, what+"."+status[approve], what+"/"+id, nil)
		if d.Hub != nil {
			d.Hub.Event("requests.changed", map[string]string{"id": id})
		}
	}

	huma.Register(api, op("decide-time-request", http.MethodPost, "/requests/time/{id}", "Give or refuse more time"),
		func(ctx context.Context, in *decideIn) (*struct{}, error) {
			p, child, device, err := pending(ctx, "requests.decide", "time_request", in.ID)
			if err != nil {
				return nil, err
			}
			minutes := in.Body.Minutes
			if minutes == 0 {
				if err := d.DB.QueryRowContext(ctx, `SELECT minutes FROM time_request WHERE id = ?`, in.ID).Scan(&minutes); err != nil {
					return nil, err
				}
			}
			if !in.Body.Approve {
				minutes = 0
			}
			res, err := d.DB.ExecContext(ctx, `UPDATE time_request SET status = ?, granted_minutes = ?, decided_by = ?, decided_at = ? WHERE id = ? AND status = 'pending'`,
				status[in.Body.Approve], minutes, p.UserID, entity.Timestamp(d.Now()), in.ID)
			if err != nil {
				return nil, err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return nil, huma.Error404NotFound("no such pending request")
			}
			if in.Body.Approve {
				if err := d.giveTime(ctx, child, device, minutes*60, false, p.UserID); err != nil {
					return nil, reopen(ctx, "time_request", in.ID, err)
				}
			}
			tell(ctx, device, "answer_time_request", map[string]any{"requestId": in.ID, "childId": child, "approved": in.Body.Approve, "minutes": minutes}, p.UserID)
			changed(ctx, p, "time_request", in.ID, in.Body.Approve)
			return nil, nil
		})

	huma.Register(api, op("decide-app-request", http.MethodPost, "/requests/apps/{id}", "Approve or refuse an app; approval adds it to a software group"),
		func(ctx context.Context, in *decideIn) (*struct{}, error) {
			p, child, device, err := pending(ctx, "requests.decide", "app_request", in.ID)
			if err != nil {
				return nil, err
			}
			var pkg string
			if err := d.DB.QueryRowContext(ctx, `SELECT package_name FROM app_request WHERE id = ?`, in.ID).Scan(&pkg); err != nil {
				return nil, err
			}
			var group any
			if in.Body.Approve {
				var n int
				if err := d.DB.QueryRowContext(ctx, `SELECT count(*) FROM software_group WHERE id = ?`, in.Body.SoftwareGroupID).Scan(&n); err != nil {
					return nil, err
				}
				if n == 0 {
					return nil, unprocessable("choose a software group to add the app to")
				}
				if _, err := d.DB.ExecContext(ctx, `INSERT OR IGNORE INTO software_group_member (group_id, package_name) VALUES (?, ?)`, in.Body.SoftwareGroupID, pkg); err != nil {
					return nil, err
				}
				group = in.Body.SoftwareGroupID
			}
			if _, err := d.DB.ExecContext(ctx, `UPDATE app_request SET status = ?, software_group_id = ?, decided_by = ?, decided_at = ? WHERE id = ?`,
				status[in.Body.Approve], group, p.UserID, entity.Timestamp(d.Now()), in.ID); err != nil {
				return nil, err
			}
			if in.Body.Approve {
				d.Changed(ctx, "software-group", in.Body.SoftwareGroupID)
				// The store opens for a while so the app can be installed.
				tell(ctx, device, "allow_install", map[string]any{"childId": child, "package": pkg, "minutes": 30}, p.UserID)
			}
			changed(ctx, p, "app_request", in.ID, in.Body.Approve)
			return nil, nil
		})

	huma.Register(api, op("decide-chore", http.MethodPost, "/requests/chores/{id}", "Approve or refuse a ticked chore"),
		func(ctx context.Context, in *decideIn) (*struct{}, error) {
			p, child, device, err := pending(ctx, "chores.manage", "chore_done", in.ID)
			if err != nil {
				return nil, err
			}
			var reward int
			if err := d.DB.QueryRowContext(ctx, `SELECT h.reward_seconds FROM chore_done r JOIN chore h ON h.id = r.chore_id WHERE r.id = ?`, in.ID).Scan(&reward); err != nil {
				return nil, err
			}
			res, err := d.DB.ExecContext(ctx, `UPDATE chore_done SET status = ?, decided_by = ?, decided_at = ? WHERE id = ? AND status = 'pending'`,
				status[in.Body.Approve], p.UserID, entity.Timestamp(d.Now()), in.ID)
			if err != nil {
				return nil, err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return nil, huma.Error404NotFound("no such pending request")
			}
			if in.Body.Approve {
				if err := d.giveTime(ctx, child, device, reward, true, p.UserID); err != nil {
					return nil, reopen(ctx, "chore_done", in.ID, err)
				}
			}
			changed(ctx, p, "chore", in.ID, in.Body.Approve)
			return nil, nil
		})
}
