package v1

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/api/crud"
	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/devices"
	"github.com/Cerothen/themis/server/internal/domainlist"
	"github.com/Cerothen/themis/server/internal/entity"
	"github.com/Cerothen/themis/server/internal/ids"
	"github.com/Cerothen/themis/server/internal/notify"
	"github.com/Cerothen/themis/server/internal/policy"
)

func jsonUnmarshal(s string, out any) error { return json.Unmarshal([]byte(s), out) }

// PolicyLinks is the ordered list of policies linked to a child or device (top first).
type PolicyLinks struct {
	PolicyIDs []string `json:"policyIds"`
}

type linksIn struct {
	ID   string `path:"id"`
	Body PolicyLinks
}

// Assignment says who uses a device and how they sign in.
type Assignment struct {
	LoginMode      string       `json:"loginMode" enum:"default_child,ask"`
	DefaultChildID *string      `json:"defaultChildId,omitempty"`
	ChildIDs       []string     `json:"childIds" doc:"Children allowed on the device. The device can always be switched to another of them, also when it has a default child"`
	Users          []DeviceUser `json:"users,omitempty" doc:"The device's user accounts. Only key, childId, exempt and softwareGroupId can be set; accounts left out stay as they are"`
}

// DeviceUser is a user account on a device.
type DeviceUser struct {
	Key             string  `json:"key"`
	Name            string  `json:"name,omitempty" readOnly:"true"`
	Kind            string  `json:"kind,omitempty" enum:"main,user,admin,guest,restricted" readOnly:"true" doc:"admin: an administrator of the computer, who can get around the app"`
	Managed         bool    `json:"managed,omitempty" readOnly:"true" doc:"The app controls this account; the choices below have no effect otherwise"`
	DeviceID        string  `json:"deviceId,omitempty" readOnly:"true" doc:"The account's own entry among the devices, once the app runs in it"`
	ChildID         *string `json:"childId,omitempty" doc:"Who uses this account unless somebody else signs in; without one it asks. The main account uses defaultChildId"`
	Exempt          bool    `json:"exempt,omitempty" doc:"No rules apply in this account: a parent's own on a shared computer (Windows, macOS). New administrator accounts start this way"`
	SoftwareGroupID *string `json:"softwareGroupId,omitempty" doc:"Only the apps of this software group (and the system's own) are allowed in this account"`
}

// TempWindow is a temporary override for a child.
type TempWindow struct {
	ID             string  `json:"id" readOnly:"true"`
	Mode           string  `json:"mode" enum:"unlimited,time_limited,no_access,pause"`
	LimitMinutes   int     `json:"limitMinutes" minimum:"0" maximum:"1440"`
	EarningAllowed bool    `json:"earningAllowed"`
	AllowBank      bool    `json:"allowBank"`
	StartsAt       string  `json:"startsAt" format:"date-time"`
	EndsAt         string  `json:"endsAt" format:"date-time"`
	DeviceID       *string `json:"deviceId,omitempty" doc:"Only on this device"`
	CreatedBy      *string `json:"createdBy,omitempty" readOnly:"true"`
}

// PreviewRequest asks what applies to a child on a device at a time.
type PreviewRequest struct {
	DeviceID string     `json:"deviceId"`
	ChildID  string     `json:"childId,omitempty" doc:"Empty: nobody signed in"`
	At       *time.Time `json:"at,omitempty" doc:"Default now"`
	App      string     `json:"app,omitempty"`
	Domain   string     `json:"domain,omitempty"`
	Number   string     `json:"number,omitempty"`
	SSID     string     `json:"ssid,omitempty"`
	Active   *[]string  `json:"active,omitempty" doc:"Ids of the policies whose triggers count as met. Left out: those that are met on the device now"`
}

// Credential sets how a child signs in on shared devices.
type Credential struct {
	Kind   string `json:"kind" enum:"none,pin,password,symbol,pattern"`
	Secret string `json:"secret,omitempty" maxLength:"128" writeOnly:"true" doc:"PIN, password, symbol id or pattern dots (e.g. 1-5-9-6)"`
}

// HashCredential makes the salted hash devices check offline:
// pbkdf2-sha256$<iterations>$<salt b64>$<hash b64>.
func HashCredential(secret string) (string, error) {
	salt := make([]byte, 16)
	_, _ = rand.Read(salt)
	const iter = 120000
	k, err := pbkdf2.Key(sha256.New, secret, salt, iter, 32)
	if err != nil {
		return "", err
	}
	enc := base64.RawStdEncoding.EncodeToString
	return "pbkdf2-sha256$" + strconv.Itoa(iter) + "$" + enc(salt) + "$" + enc(k), nil
}

// CheckCredential reports whether a secret made this hash.
func CheckCredential(hash, secret string) bool {
	p := strings.Split(hash, "$")
	if len(p) != 4 || p[0] != "pbkdf2-sha256" {
		return false
	}
	iter, err := strconv.Atoi(p[1])
	if err != nil || iter < 1 || iter > 1_000_000 { // devices send hashes too
		return false
	}
	salt, err1 := base64.RawStdEncoding.DecodeString(p[2])
	want, err2 := base64.RawStdEncoding.DecodeString(p[3])
	if err1 != nil || err2 != nil || len(want) == 0 || len(want) > 64 {
		return false
	}
	k, err := pbkdf2.Key(sha256.New, secret, salt, iter, len(want))
	return err == nil && subtle.ConstantTimeCompare(k, want) == 1
}

func (d *Deps) readLinks(ctx context.Context, col, id string) (*struct{ Body PolicyLinks }, error) {
	l, err := linkedPolicies(ctx, d.DB, col, id)
	if l == nil {
		l = []string{}
	}
	return &struct{ Body PolicyLinks }{PolicyLinks{l}}, crud.Err(err)
}

func (d *Deps) writeLinks(ctx context.Context, p *auth.Principal, kind, col, id string, ids []string) (*struct{ Body PolicyLinks }, error) {
	if err := crud.CheckLock(ctx, d.env, p, kind, id); err != nil {
		return nil, crud.Err(err)
	}
	tx, err := d.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM policy_link WHERE `+col+` = ?`, id); err != nil {
		return nil, err
	}
	for i, pid := range ids {
		if _, err := tx.ExecContext(ctx, `INSERT INTO policy_link (policy_id, `+col+`, position) VALUES (?, ?, ?)`, pid, id, i); err != nil {
			return nil, crud.Err(fmt.Errorf("policy %s: %w", pid, err))
		}
	}
	most := policy.MaxTriggeredChild
	if col == "device_id" {
		most = policy.MaxTriggeredDevice
	}
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM policy_link l JOIN policy p ON p.id = l.policy_id WHERE l.`+col+` = ? AND p.triggers_json <> 'null'`, id).Scan(&n); err != nil {
		return nil, err
	} else if n > most {
		return nil, fieldError("policyIds", "triggers_linked")
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	d.Audit(ctx, kind+".policies_set", kind+"/"+id, map[string]any{"policyIds": ids})
	d.Changed(ctx, kind, id)
	return d.readLinks(ctx, col, id)
}

func registerLinks(api huma.API, d *Deps) {
	ch := []string{"Children"}
	dv := []string{"Devices"}
	huma.Register(api, huma.Operation{OperationID: "get-child-policies", Method: http.MethodGet, Path: Prefix + "/children/{id}/policies", Tags: ch, Summary: "A child's policies in order"},
		func(ctx context.Context, in *idPath) (*struct{ Body PolicyLinks }, error) {
			p := auth.FromContext(ctx)
			if err := d.mayChild(p, "children.view", in.ID); err != nil {
				return nil, crud.Err(err)
			}
			return d.readLinks(ctx, "child_id", in.ID)
		})
	huma.Register(api, huma.Operation{OperationID: "set-child-policies", Method: http.MethodPut, Path: Prefix + "/children/{id}/policies", Tags: ch, Summary: "Set a child's policies in order (needs the child's edit lock)"},
		func(ctx context.Context, in *linksIn) (*struct{ Body PolicyLinks }, error) {
			p := auth.FromContext(ctx)
			if err := d.mayChild(p, "children.edit", in.ID); err != nil {
				return nil, crud.Err(err)
			}
			return d.writeLinks(ctx, p, "child", "child_id", in.ID, in.Body.PolicyIDs)
		})
	huma.Register(api, huma.Operation{OperationID: "get-device-policies", Method: http.MethodGet, Path: Prefix + "/devices/{id}/policies", Tags: dv, Summary: "A device's policies in order (its OS default always comes last)"},
		func(ctx context.Context, in *idPath) (*struct{ Body PolicyLinks }, error) {
			p := auth.FromContext(ctx)
			if err := d.mayDevice(ctx, p, "devices.view", in.ID); err != nil {
				return nil, crud.Err(err)
			}
			return d.readLinks(ctx, "device_id", in.ID)
		})
	huma.Register(api, huma.Operation{OperationID: "set-device-policies", Method: http.MethodPut, Path: Prefix + "/devices/{id}/policies", Tags: dv, Summary: "Set a device's policies in order (needs the device's edit lock)"},
		func(ctx context.Context, in *linksIn) (*struct{ Body PolicyLinks }, error) {
			p := auth.FromContext(ctx)
			if err := d.mayDevice(ctx, p, "devices.edit", in.ID); err != nil {
				return nil, crud.Err(err)
			}
			return d.writeLinks(ctx, p, "device", "device_id", in.ID, in.Body.PolicyIDs)
		})

	readAssignment := func(ctx context.Context, id string) (*struct{ Body Assignment }, error) {
		a := Assignment{LoginMode: "default_child", ChildIDs: []string{}}
		var def sql.NullString
		err := d.DB.QueryRowContext(ctx, `SELECT login_mode, default_child_id FROM device_assignment WHERE device_id = ?`, id).Scan(&a.LoginMode, &def)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		if def.Valid {
			a.DefaultChildID = &def.String
		}
		rows, err := d.DB.QueryContext(ctx, `SELECT child_id FROM device_assignment_child WHERE device_id = ? ORDER BY child_id`, id)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var c string
			if err := rows.Scan(&c); err != nil {
				return nil, err
			}
			a.ChildIDs = append(a.ChildIDs, c)
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
		rows.Close()
		users, err := d.DB.QueryContext(ctx, `SELECT u.key, u.name, u.kind, u.managed, coalesce(d.id, ''), u.child_id, u.exempt, u.software_group_id
			FROM device_user u LEFT JOIN device d ON d.parent_id = u.device_id AND d.user_key = u.key
			WHERE u.device_id = ? ORDER BY u.kind <> 'main', u.name, u.key`, id)
		if err != nil {
			return nil, err
		}
		defer users.Close()
		for users.Next() {
			var u DeviceUser
			if err := users.Scan(&u.Key, &u.Name, &u.Kind, &u.Managed, &u.DeviceID, &u.ChildID, &u.Exempt, &u.SoftwareGroupID); err != nil {
				return nil, err
			}
			a.Users = append(a.Users, u)
		}
		return &struct{ Body Assignment }{a}, users.Err()
	}
	huma.Register(api, huma.Operation{OperationID: "get-device-assignment", Method: http.MethodGet, Path: Prefix + "/devices/{id}/assignment", Tags: dv, Summary: "Who uses a device"},
		func(ctx context.Context, in *idPath) (*struct{ Body Assignment }, error) {
			p := auth.FromContext(ctx)
			if err := d.mayDevice(ctx, p, "devices.view", in.ID); err != nil {
				return nil, crud.Err(err)
			}
			return readAssignment(ctx, in.ID)
		})
	huma.Register(api, huma.Operation{OperationID: "set-device-assignment", Method: http.MethodPut, Path: Prefix + "/devices/{id}/assignment", Tags: dv, Summary: "Set who uses a device (needs the device's edit lock)"},
		func(ctx context.Context, in *struct {
			ID   string `path:"id"`
			Body Assignment
		}) (*struct{ Body Assignment }, error) {
			p := auth.FromContext(ctx)
			if err := d.mayDevice(ctx, p, "devices.edit", in.ID); err != nil {
				return nil, crud.Err(err)
			}
			if err := crud.CheckLock(ctx, d.env, p, "device", in.ID); err != nil {
				return nil, crud.Err(err)
			}
			var parent sql.NullString
			if err := d.DB.QueryRowContext(ctx, `SELECT parent_id FROM device WHERE id = ?`, in.ID).Scan(&parent); err != nil {
				return nil, err
			}
			if parent.Valid {
				return nil, unprocessable("this is a user account; set who uses it in its device")
			}
			kids := in.Body.ChildIDs
			if in.Body.DefaultChildID != nil {
				kids = append(kids, *in.Body.DefaultChildID)
			}
			for _, u := range in.Body.Users {
				if u.ChildID != nil {
					kids = append(kids, *u.ChildID)
				}
			}
			// Children that this person doesn't see can neither be added nor be taken away.
			now, err := query(ctx, d, func(v *string) []any { return []any{v} }, `SELECT child_id FROM device_assignment_child WHERE device_id = ?`, in.ID)
			if err != nil {
				return nil, err
			}
			for _, c := range kids {
				if !p.CanSeeChild(c) && !slices.Contains(now, c) {
					return nil, unprocessable("unknown child %q", c)
				}
			}
			for _, c := range now {
				if !p.CanSeeChild(c) {
					kids = append(kids, c)
				}
			}
			tx, err := d.DB.BeginTx(ctx, nil)
			if err != nil {
				return nil, err
			}
			defer tx.Rollback()
			if _, err := tx.ExecContext(ctx, `INSERT INTO device_assignment (device_id, login_mode, default_child_id) VALUES (?, ?, ?)
				ON CONFLICT (device_id) DO UPDATE SET login_mode = excluded.login_mode, default_child_id = excluded.default_child_id`,
				in.ID, in.Body.LoginMode, in.Body.DefaultChildID); err != nil {
				return nil, crud.Err(err)
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM device_assignment_child WHERE device_id = ?`, in.ID); err != nil {
				return nil, err
			}
			for _, c := range kids {
				if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO device_assignment_child (device_id, child_id) VALUES (?, ?)`, in.ID, c); err != nil {
					return nil, crud.Err(err)
				}
			}
			for _, u := range in.Body.Users {
				if _, err := tx.ExecContext(ctx, `UPDATE device_user SET child_id = ?, exempt = ?, software_group_id = ? WHERE device_id = ? AND key = ?`, u.ChildID, u.Exempt, u.SoftwareGroupID, in.ID, u.Key); err != nil {
					return nil, crud.Err(err)
				}
			}
			if err := devices.SyncUsers(ctx, tx, in.ID); err != nil {
				return nil, err
			}
			if err := tx.Commit(); err != nil {
				return nil, err
			}
			d.Audit(ctx, "device.assignment_set", "device/"+in.ID, in.Body)
			d.Changed(ctx, "device", in.ID)
			return readAssignment(ctx, in.ID)
		})

	huma.Register(api, huma.Operation{OperationID: "set-child-credential", Method: http.MethodPut, Path: Prefix + "/children/{id}/credential", Tags: ch, Summary: "Set how a child signs in on shared devices", DefaultStatus: http.StatusNoContent},
		func(ctx context.Context, in *struct {
			ID   string `path:"id"`
			Body Credential
		}) (*struct{}, error) {
			p := auth.FromContext(ctx)
			if err := d.mayChild(p, "children.edit", in.ID); err != nil {
				return nil, crud.Err(err)
			}
			hash := ""
			if in.Body.Kind != "none" {
				if in.Body.Secret == "" {
					return nil, unprocessable("a secret is needed")
				}
				var err error
				if hash, err = HashCredential(in.Body.Secret); err != nil {
					return nil, err
				}
			}
			if _, err := d.DB.ExecContext(ctx, `INSERT INTO child_credential (child_id, kind, secret_hash) VALUES (?, ?, ?)
				ON CONFLICT (child_id) DO UPDATE SET kind = excluded.kind, secret_hash = excluded.secret_hash`, in.ID, in.Body.Kind, hash); err != nil {
				return nil, crud.Err(err)
			}
			d.Audit(ctx, "child.credential_set", "child/"+in.ID, map[string]string{"kind": in.Body.Kind})
			d.Changed(ctx, "child", in.ID)
			return nil, nil
		})

	huma.Register(api, huma.Operation{OperationID: "list-temp-windows", Method: http.MethodGet, Path: Prefix + "/children/{id}/temp-windows", Tags: ch, Summary: "A child's temporary windows that have not ended"},
		func(ctx context.Context, in *idPath) (*struct{ Body []TempWindow }, error) {
			p := auth.FromContext(ctx)
			if err := d.mayChild(p, "children.view", in.ID); err != nil {
				return nil, crud.Err(err)
			}
			rows, err := d.DB.QueryContext(ctx, `SELECT id, mode, limit_minutes, earning_allowed, allow_bank, starts_at, ends_at, device_id, created_by
				FROM temp_window WHERE child_id = ? AND ends_at > ? ORDER BY starts_at`, in.ID, entity.Timestamp(d.Now()))
			if err != nil {
				return nil, err
			}
			defer rows.Close()
			out := []TempWindow{}
			for rows.Next() {
				var t TempWindow
				if err := rows.Scan(&t.ID, &t.Mode, &t.LimitMinutes, &t.EarningAllowed, &t.AllowBank, &t.StartsAt, &t.EndsAt, &t.DeviceID, &t.CreatedBy); err != nil {
					return nil, err
				}
				out = append(out, t)
			}
			return &struct{ Body []TempWindow }{out}, rows.Err()
		})
	huma.Register(api, huma.Operation{OperationID: "create-temp-window", Method: http.MethodPost, Path: Prefix + "/children/{id}/temp-windows", Tags: ch, Summary: "Start a temporary window (outranks every schedule and replaces the one that runs)", DefaultStatus: http.StatusCreated},
		func(ctx context.Context, in *struct {
			ID   string `path:"id"`
			Body TempWindow
		}) (*struct{ Body TempWindow }, error) {
			p := auth.FromContext(ctx)
			if err := d.mayChild(p, "children.time", in.ID); err != nil {
				return nil, crud.Err(err)
			}
			t := in.Body
			if t.DeviceID != nil {
				if err := d.canSeeDevice(ctx, p, *t.DeviceID); err != nil {
					return nil, crud.Err(err)
				}
			}
			s, err1 := time.Parse(time.RFC3339, t.StartsAt)
			e, err2 := time.Parse(time.RFC3339, t.EndsAt)
			if err1 != nil || err2 != nil || !e.After(s) {
				return nil, unprocessable("endsAt must be after startsAt")
			}
			t.ID, t.StartsAt, t.EndsAt, t.CreatedBy = ids.New(), entity.Timestamp(s), entity.Timestamp(e), &p.UserID
			if err := StartTemp(ctx, d.DB, in.ID, t, d.Now()); err != nil {
				return nil, crud.Err(err)
			}
			d.Audit(ctx, "child.temp_window", "child/"+in.ID, t)
			var child string
			_ = d.DB.QueryRowContext(ctx, `SELECT name FROM child WHERE id = ?`, in.ID).Scan(&child)
			d.Tell(notify.Message{Event: "window.started", ChildID: in.ID, Urgency: "low", Args: notify.Args{"child": child}, URL: "/children?open=child:" + in.ID})
			d.Changed(ctx, "child", in.ID)
			return &struct{ Body TempWindow }{t}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "end-temp-window", Method: http.MethodDelete, Path: Prefix + "/children/{id}/temp-windows/{window}", Tags: ch, Summary: "End a temporary window now", DefaultStatus: http.StatusNoContent},
		func(ctx context.Context, in *struct {
			ID     string `path:"id"`
			Window string `path:"window"`
		}) (*struct{}, error) {
			p := auth.FromContext(ctx)
			if err := d.mayChild(p, "children.time", in.ID); err != nil {
				return nil, crud.Err(err)
			}
			if _, err := d.DB.ExecContext(ctx, `DELETE FROM temp_window WHERE id = ? AND child_id = ?`, in.Window, in.ID); err != nil {
				return nil, err
			}
			d.Audit(ctx, "child.temp_window_ended", "child/"+in.ID, nil)
			d.Changed(ctx, "child", in.ID)
			return nil, nil
		})

	huma.Register(api, huma.Operation{OperationID: "preview", Method: http.MethodPost, Path: Prefix + "/preview", Tags: []string{"Policies"}, Summary: "What applies to a child on a device at a time, and what the device cannot enforce"},
		func(ctx context.Context, in *struct{ Body PreviewRequest }) (*struct{ Body policy.PreviewResult }, error) {
			p := auth.FromContext(ctx)
			if err := auth.Require(p, "policies.view"); err != nil {
				return nil, crud.Err(err)
			}
			b := in.Body
			if err := d.canSeeDevice(ctx, p, b.DeviceID); err != nil {
				return nil, crud.Err(err)
			}
			if b.ChildID != "" {
				if err := d.canSeeChild(p, b.ChildID); err != nil {
					return nil, crud.Err(err)
				}
			}
			at := d.Now()
			if b.At != nil {
				at = *b.At
			}
			input, caps, err := LoadInput(ctx, d.DB, d.Sealer, b.DeviceID, b.ChildID, at, false)
			if err != nil {
				return nil, crud.Err(err)
			}
			if b.Active != nil {
				input.Active = map[string]bool{}
				for _, id := range *b.Active {
					input.Active[id] = true
				}
			}
			// Matching needs the downloaded lists too.
			for id, g := range input.Library.Domains {
				for _, h := range g.Lists {
					if more, err := domainlist.Load(d.Cfg.DataDir, h); err == nil {
						g.Domains = append(g.Domains, more...)
					}
				}
				input.Library.Domains[id] = g
			}
			res, err := policy.Preview(d.Spec, d.Matrix, input, caps, policy.Tests{App: b.App, Domain: b.Domain, Number: b.Number, SSID: b.SSID})
			if err != nil {
				return nil, huma.Error422UnprocessableEntity(err.Error())
			}
			return &struct{ Body policy.PreviewResult }{res}, nil
		})
}
