package v1

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/api/crud"
	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/ca"
	"github.com/Cerothen/themis/server/internal/capabilities"
	"github.com/Cerothen/themis/server/internal/devices"
	"github.com/Cerothen/themis/server/internal/entity"
	"github.com/Cerothen/themis/server/internal/policyspec"
)

// Registry is everything the policy editor draws from.
type Registry struct {
	Tabs     []policyspec.Tab             `json:"tabs"`
	Settings []policyspec.Setting         `json:"settings"`
	Hardware []policyspec.HardwareFeature `json:"hardware"`
}

// LockInfo is an edit lock with the holder's name.
type LockInfo struct {
	entity.Lock
	UserName string `json:"userName"`
	Mine     bool   `json:"mine"`
}

// LockRequest takes, renews or takes over a lock.
type LockRequest struct {
	Kind     string `json:"kind" doc:"Entity kind, e.g. child, policy, software-group"`
	ID       string `json:"id"`
	TakeOver bool   `json:"takeOver,omitempty" doc:"Administrators only; logged"`
}

// Retention is how long one kind of data is kept.
type Retention struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
	Days int    `json:"days" minimum:"0" doc:"0 keeps forever"`
}

// ServerSettings are the settings stored in the database (Settings > Server).
type ServerSettings struct {
	Lockout         LockoutSettings `json:"lockout"`
	EditLockMinutes int             `json:"editLockMinutes" minimum:"1" maximum:"120"`
}

// LockoutSettings are the anti-lockout settings sent to every device.
type LockoutSettings struct {
	ExpireDays   int    `json:"expireDays" minimum:"0" maximum:"3650" doc:"0 never"`
	WipeOnExpiry bool   `json:"wipeOnExpiry"`
	NTPServer    string `json:"ntpServer" maxLength:"253"`
}

// AuditEntry is one activity log row.
type AuditEntry struct {
	ID        string `json:"id"`
	ActorKind string `json:"actorKind" doc:"user, device, or server for what the server did by itself"`
	ActorID   string `json:"actorId"`
	ActorName string `json:"actorName"`
	Action    string `json:"action"`
	Target    string `json:"target"`
	// TargetName is what the target is called now; empty when it is gone or has no name.
	TargetName string `json:"targetName,omitempty"`
	Details    string `json:"details" doc:"JSON"`
	At         string `json:"at"`
}

// nameTargets fills in what the targets of activity log entries are called.
func (d *Deps) nameTargets(ctx context.Context, l []AuditEntry) {
	names := map[string]string{}
	for i, e := range l {
		name, known := names[e.Target]
		if kind, id, ok := strings.Cut(e.Target, "/"); ok && !known {
			table := ""
			if k, ok := entity.Get(kind); ok {
				table = k.Table
			} else if kind == "app-file" {
				table = "app_file"
			}
			if table != "" {
				_ = d.DB.QueryRowContext(ctx, `SELECT name FROM `+table+` WHERE id = ?`, id).Scan(&name)
			}
			names[e.Target] = name
		}
		l[i].TargetName = name
	}
}

func (d *Deps) serverSettings(ctx context.Context) (ServerSettings, error) {
	s := ServerSettings{Lockout: LockoutSettings{ExpireDays: 90, NTPServer: "time.android.com"}, EditLockMinutes: int(entity.DefaultLockTTL / time.Minute)}
	if _, err := GetSetting(ctx, d.DB, "lockout", &s.Lockout); err != nil {
		return s, err
	}
	_, err := GetSetting(ctx, d.DB, "editLockMinutes", &s.EditLockMinutes)
	return s, err
}

func (d *Deps) lockInfo(ctx context.Context, p *auth.Principal, l entity.Lock) LockInfo {
	li := LockInfo{Lock: l, Mine: l.SessionID == crud.LockSession(p)}
	_ = d.DB.QueryRowContext(ctx, `SELECT name FROM user WHERE id = ?`, l.UserID).Scan(&li.UserName)
	return li
}

func registerSystem(api huma.API, d *Deps) {
	registerPolicyTransfer(api, d)
	pol := []string{"Policies"}
	huma.Register(api, huma.Operation{OperationID: "get-settings-registry", Method: http.MethodGet, Path: Prefix + "/settings/registry", Tags: pol, Summary: "Every policy setting, tab and hardware feature"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body Registry }, error) {
			if _, err := signedIn(ctx); err != nil {
				return nil, err
			}
			return &struct{ Body Registry }{Registry{d.Spec.Tabs, d.Spec.Settings, d.Spec.Hardware}}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "get-capabilities", Method: http.MethodGet, Path: Prefix + "/capabilities", Tags: pol, Summary: "The capability matrix: what each tier and OS version can enforce"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body capabilities.Matrix }, error) {
			if _, err := signedIn(ctx); err != nil {
				return nil, err
			}
			return &struct{ Body capabilities.Matrix }{d.Matrix}, nil
		})

	locks := []string{"Edit locks"}
	lockChanged := func(kind string) {
		if d.Hub != nil {
			d.Hub.Event("lock.changed", map[string]string{"kind": kind})
		}
	}
	huma.Register(api, huma.Operation{OperationID: "acquire-lock", Method: http.MethodPost, Path: Prefix + "/locks", Tags: locks, Summary: "Take or renew the edit lock on an item"},
		func(ctx context.Context, in *struct{ Body LockRequest }) (*struct{ Body LockInfo }, error) {
			p, err := signedIn(ctx)
			if err != nil {
				return nil, err
			}
			k, ok := entity.Get(in.Body.Kind)
			if !ok {
				return nil, unprocessable("unknown kind %q", in.Body.Kind)
			}
			if err := auth.Require(p, k.Permission); err != nil {
				return nil, crud.Err(err)
			}
			if !mayEdit(p, k, in.Body.ID) {
				return nil, crud.Err(auth.ErrForbidden)
			}
			if in.Body.TakeOver && !p.Admin() {
				return nil, huma.Error403Forbidden("only administrators can take over a lock")
			}
			s, err := d.serverSettings(ctx)
			if err != nil {
				return nil, err
			}
			prev, held, _ := entity.LockHolder(ctx, d.DB, k.ID, in.Body.ID, d.Now())
			l, err := entity.AcquireLock(ctx, d.DB, k.ID, in.Body.ID, p.UserID, crud.LockSession(p), d.Now(), time.Duration(s.EditLockMinutes)*time.Minute, in.Body.TakeOver)
			var le *entity.LockedError
			if errors.As(err, &le) {
				li := d.lockInfo(ctx, p, le.Holder)
				return nil, huma.Error409Conflict("locked", &huma.ErrorDetail{Location: "lock.userName", Message: li.UserName, Value: li.ExpiresAt})
			}
			if err != nil {
				return nil, err
			}
			if held && prev.SessionID != crud.LockSession(p) {
				d.Audit(ctx, "lock.taken_over", k.ID+"/"+in.Body.ID, map[string]string{"from": prev.UserID})
			}
			if !held || prev.SessionID != l.SessionID {
				lockChanged(k.ID)
			}
			return &struct{ Body LockInfo }{d.lockInfo(ctx, p, l)}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "list-locks", Method: http.MethodGet, Path: Prefix + "/locks", Tags: locks, Summary: "Edit locks held now on items you may edit"},
		func(ctx context.Context, in *struct {
			Kind string `query:"kind" doc:"Only locks on this kind of item"`
		}) (*struct{ Body []LockInfo }, error) {
			p, err := signedIn(ctx)
			if err != nil {
				return nil, err
			}
			held, err := entity.ListLocks(ctx, d.DB, in.Kind, d.Now())
			if err != nil {
				return nil, err
			}
			out := []LockInfo{}
			for _, l := range held {
				if k, ok := entity.Get(l.EntityType); ok && p.Can(k.Permission) && mayEdit(p, k, l.EntityID) {
					out = append(out, d.lockInfo(ctx, p, l))
				}
			}
			return &struct{ Body []LockInfo }{out}, nil
		})
	type lockPath struct {
		Kind string `path:"kind"`
		ID   string `path:"id"`
	}
	huma.Register(api, huma.Operation{OperationID: "get-lock", Method: http.MethodGet, Path: Prefix + "/locks/{kind}/{id}", Tags: locks, Summary: "Who holds the edit lock on an item (404: nobody)"},
		func(ctx context.Context, in *lockPath) (*struct{ Body LockInfo }, error) {
			p, err := signedIn(ctx)
			if err != nil {
				return nil, err
			}
			l, held, err := entity.LockHolder(ctx, d.DB, in.Kind, in.ID, d.Now())
			if err != nil {
				return nil, err
			}
			if k, ok := entity.Get(in.Kind); !held || !ok || !p.Can(k.Permission) || !mayEdit(p, k, in.ID) {
				return nil, huma.Error404NotFound("not locked")
			}
			return &struct{ Body LockInfo }{d.lockInfo(ctx, p, l)}, nil
		})
	release := func(ctx context.Context, in *lockPath) (*struct{}, error) {
		p, err := signedIn(ctx)
		if err != nil {
			return nil, err
		}
		if err := entity.ReleaseLock(ctx, d.DB, in.Kind, in.ID, crud.LockSession(p)); err != nil {
			return nil, err
		}
		lockChanged(in.Kind)
		return nil, nil
	}
	huma.Register(api, huma.Operation{OperationID: "release-lock", Method: http.MethodDelete, Path: Prefix + "/locks/{kind}/{id}", Tags: locks, Summary: "Release your edit lock", DefaultStatus: http.StatusNoContent}, release)
	huma.Register(api, huma.Operation{OperationID: "release-lock-beacon", Method: http.MethodPost, Path: Prefix + "/locks/{kind}/{id}/release", Tags: locks, Summary: "Release your edit lock (for navigator.sendBeacon on page hide)", DefaultStatus: http.StatusNoContent}, release)

	set := []string{"Settings"}
	huma.Register(api, huma.Operation{OperationID: "get-server-settings", Method: http.MethodGet, Path: Prefix + "/settings/server", Tags: set, Summary: "Server settings kept in the database"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body ServerSettings }, error) {
			p, err := signedIn(ctx)
			if err != nil {
				return nil, err
			}
			if err := auth.Require(p, "settings.server"); err != nil {
				return nil, crud.Err(err)
			}
			s, err := d.serverSettings(ctx)
			return &struct{ Body ServerSettings }{s}, err
		})
	huma.Register(api, huma.Operation{OperationID: "update-server-settings", Method: http.MethodPut, Path: Prefix + "/settings/server", Tags: set, Summary: "Change server settings"},
		func(ctx context.Context, in *struct{ Body ServerSettings }) (*struct{ Body ServerSettings }, error) {
			p := auth.FromContext(ctx)
			if err := auth.Require(p, "settings.server"); err != nil {
				return nil, crud.Err(err)
			}
			if err := PutSetting(ctx, d.DB, "lockout", p.UserID, in.Body.Lockout, d.Now()); err != nil {
				return nil, err
			}
			if err := PutSetting(ctx, d.DB, "editLockMinutes", p.UserID, in.Body.EditLockMinutes, d.Now()); err != nil {
				return nil, err
			}
			d.Audit(ctx, "settings.server", "settings/server", in.Body)
			d.Changed(ctx, "settings", "server")
			s, err := d.serverSettings(ctx)
			return &struct{ Body ServerSettings }{s}, err
		})

	huma.Register(api, huma.Operation{OperationID: "list-retention", Method: http.MethodGet, Path: Prefix + "/retention", Tags: set, Summary: "How long each kind of data is kept"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body []Retention }, error) {
			p, err := signedIn(ctx)
			if err != nil {
				return nil, err
			}
			if err := auth.Require(p, "settings.server"); err != nil {
				return nil, crud.Err(err)
			}
			out := []Retention{}
			for _, k := range entity.DataKinds {
				r := Retention{Kind: k.ID, Name: k.ID}
				if err := d.DB.QueryRowContext(ctx, `SELECT days FROM retention WHERE kind = ?`, k.ID).Scan(&r.Days); err != nil {
					return nil, err
				}
				out = append(out, r)
			}
			return &struct{ Body []Retention }{out}, nil
		})
	type retIn struct {
		Kind    string `path:"kind"`
		Confirm bool   `query:"confirm" doc:"Needed when the change deletes rows"`
		Body    struct {
			Days int `json:"days" minimum:"0" maximum:"36500"`
		}
	}
	type retOut struct {
		Body struct {
			Days         int   `json:"days"`
			WouldDelete  int64 `json:"wouldDelete" doc:"Rows the next prune removes"`
			NeedsConfirm bool  `json:"needsConfirm"`
		}
	}
	huma.Register(api, huma.Operation{OperationID: "set-retention", Method: http.MethodPut, Path: Prefix + "/retention/{kind}", Tags: set, Summary: "Change how long a kind of data is kept (shortening asks for confirmation)"},
		func(ctx context.Context, in *retIn) (*retOut, error) {
			p := auth.FromContext(ctx)
			if err := auth.Require(p, "settings.server"); err != nil {
				return nil, crud.Err(err)
			}
			var kind *entity.DataKind
			for i := range entity.DataKinds {
				if entity.DataKinds[i].ID == in.Kind {
					kind = &entity.DataKinds[i]
				}
			}
			if kind == nil {
				return nil, huma.Error404NotFound("unknown data kind")
			}
			out := &retOut{}
			out.Body.Days = in.Body.Days
			n, err := entity.CountExpired(ctx, d.DB, *kind, in.Body.Days, d.Now())
			if err != nil {
				return nil, err
			}
			out.Body.WouldDelete = n
			if n > 0 && !in.Confirm {
				out.Body.NeedsConfirm = true
				return out, nil
			}
			if _, err := d.DB.ExecContext(ctx, `UPDATE retention SET days = ?, updated_at = ?, updated_by = ? WHERE kind = ?`,
				in.Body.Days, entity.Timestamp(d.Now()), p.UserID, in.Kind); err != nil {
				return nil, err
			}
			d.Audit(ctx, "retention.set", "retention/"+in.Kind, map[string]int{"days": in.Body.Days})
			return out, nil
		})

	type auditIn struct {
		Before string `query:"before" doc:"Only entries before this time"`
		Target string `query:"target" doc:"Only entries about this kind/id"`
		Limit  int    `query:"limit" minimum:"1" maximum:"1000" default:"200"`
	}
	huma.Register(api, huma.Operation{OperationID: "list-audit", Method: http.MethodGet, Path: Prefix + "/audit", Tags: set, Summary: "The activity log, newest first"},
		func(ctx context.Context, in *auditIn) (*struct{ Body []AuditEntry }, error) {
			p := auth.FromContext(ctx)
			if err := auth.Require(p, "audit.view"); err != nil {
				return nil, crud.Err(err)
			}
			q := `SELECT a.id, a.actor_kind, a.actor_id, coalesce(u.name, d.name, ''), a.action, a.target, a.details_json, a.at FROM audit_log a
				LEFT JOIN user u ON a.actor_kind = 'user' AND u.id = a.actor_id LEFT JOIN device d ON a.actor_kind = 'device' AND d.id = a.actor_id WHERE 1 = 1`
			var args []any
			if in.Before != "" {
				q, args = q+" AND a.at < ?", append(args, in.Before)
			}
			if in.Target != "" {
				q, args = q+" AND a.target = ?", append(args, in.Target)
			}
			rows, err := d.DB.QueryContext(ctx, q+" ORDER BY a.at DESC LIMIT ?", append(args, in.Limit)...)
			if err != nil {
				return nil, err
			}
			defer rows.Close()
			out := []AuditEntry{}
			for rows.Next() {
				var e AuditEntry
				if err := rows.Scan(&e.ID, &e.ActorKind, &e.ActorID, &e.ActorName, &e.Action, &e.Target, &e.Details, &e.At); err != nil {
					return nil, err
				}
				out = append(out, e)
			}
			if err := rows.Err(); err != nil {
				return nil, err
			}
			rows.Close()
			d.nameTargets(ctx, out)
			return &struct{ Body []AuditEntry }{out}, nil
		})

	caTags := []string{"Certificate authority"}
	huma.Register(api, huma.Operation{OperationID: "get-ca", Method: http.MethodGet, Path: Prefix + "/ca", Tags: caTags, Summary: "The server's certificate authority"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body CAInfo }, error) {
			p, err := signedIn(ctx)
			if err != nil {
				return nil, err
			}
			if err := auth.Require(p, "devices.view"); err != nil {
				return nil, crud.Err(err)
			}
			if d.CA == nil {
				return nil, huma.Error503ServiceUnavailable("no certificate authority")
			}
			info := CAInfo{Info: d.CA.Info(), AllowUntrusted: d.Cfg.Security.AllowUntrustedCerts}
			_ = d.DB.QueryRowContext(ctx, `SELECT count(*), coalesce(sum(revoked_at IS NOT NULL), 0) FROM device_cert WHERE not_after > ?`,
				entity.Timestamp(d.Now())).Scan(&info.Issued, &info.Revoked)
			return &struct{ Body CAInfo }{info}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "download-ca", Method: http.MethodGet, Path: Prefix + "/ca/certificate", Tags: caTags, Summary: "Download the CA certificate (PEM)"},
		func(ctx context.Context, _ *struct{}) (*pemOut, error) {
			if _, err := signedIn(ctx); err != nil {
				return nil, err
			}
			if d.CA == nil {
				return nil, huma.Error503ServiceUnavailable("no certificate authority")
			}
			return &pemOut{ContentType: "application/x-pem-file", Disposition: `attachment; filename="ca.pem"`, Body: d.CA.CACertPEM()}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "rotate-ca", Method: http.MethodPost, Path: Prefix + "/ca/rotate", Tags: caTags, Summary: "Rotate the CA now (administrators only)"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body CAInfo }, error) {
			p, err := signedIn(ctx)
			if err != nil {
				return nil, err
			}
			if !p.Admin() {
				return nil, huma.Error403Forbidden("administrators only")
			}
			if d.CA == nil {
				return nil, huma.Error503ServiceUnavailable("no certificate authority")
			}
			if err := d.CA.Rotate(d.Now()); err != nil {
				return nil, err
			}
			d.Audit(ctx, "ca.rotated", "ca", nil)
			return &struct{ Body CAInfo }{CAInfo{Info: d.CA.Info(), AllowUntrusted: d.Cfg.Security.AllowUntrustedCerts}}, nil
		})

	huma.Register(api, huma.Operation{OperationID: "list-reconnect-requests", Method: http.MethodGet, Path: Prefix + "/reconnect-requests", Tags: []string{"Devices"}, Summary: "Devices waiting to reconnect"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body []ca.Request }, error) {
			p, err := signedIn(ctx)
			if err != nil {
				return nil, err
			}
			if err := auth.Require(p, "devices.enroll"); err != nil {
				return nil, crud.Err(err)
			}
			rows, err := d.DB.QueryContext(ctx, `SELECT id, device_id, fingerprint, name, model, os, agent_version, status FROM reconnect_request WHERE status = 'pending' ORDER BY last_seen_at DESC`)
			if err != nil {
				return nil, err
			}
			defer rows.Close()
			out := []ca.Request{}
			for rows.Next() {
				var r ca.Request
				if err := rows.Scan(&r.ID, &r.DeviceID, &r.Fingerprint, &r.Name, &r.Model, &r.OS, &r.AgentVersion, &r.Status); err != nil {
					return nil, err
				}
				out = append(out, r)
			}
			return &struct{ Body []ca.Request }{out}, rows.Err()
		})
	type decideIn struct {
		ID       string `path:"id"`
		Decision string `path:"decision" enum:"approve,reject"`
	}
	huma.Register(api, huma.Operation{OperationID: "decide-reconnect-request", Method: http.MethodPost, Path: Prefix + "/reconnect-requests/{id}/{decision}", Tags: []string{"Devices"}, Summary: "Approve (recreate the device with only its OS default policy) or reject (revoke its certificate)"},
		func(ctx context.Context, in *decideIn) (*struct{ Body ca.Request }, error) {
			p := auth.FromContext(ctx)
			if err := auth.Require(p, "devices.enroll"); err != nil {
				return nil, crud.Err(err)
			}
			tx, err := d.DB.BeginTx(ctx, nil)
			if err != nil {
				return nil, err
			}
			defer tx.Rollback()
			var r ca.Request
			if in.Decision == "approve" {
				r, err = ca.Approve(ctx, tx, in.ID, p.UserID, d.Now())
				if err == nil {
					name := r.Name
					if name == "" {
						name = r.Model
					}
					if name == "" {
						name = "Device"
					}
					_, err = tx.ExecContext(ctx, `INSERT INTO device (id, name, os, model, agent_version, public_key, created_by, updated_by) VALUES (?, ?, ?, ?, ?, x'', ?, ?)`,
						r.DeviceID, name, r.OS, r.Model, r.AgentVersion, p.UserID, p.UserID)
					if err == nil {
						err = devices.LinkGroups(ctx, tx, r.DeviceID, p.UserID)
					}
				}
			} else {
				if d.CA == nil {
					return nil, huma.Error503ServiceUnavailable("no certificate authority")
				}
				r, err = d.CA.Reject(ctx, tx, in.ID, p.UserID, d.Now())
			}
			if errors.Is(err, ca.ErrNotPending) {
				return nil, huma.Error409Conflict("already decided")
			}
			if errors.Is(err, sql.ErrNoRows) {
				return nil, huma.Error404NotFound("not found")
			}
			if err != nil {
				return nil, crud.Err(err)
			}
			if err := tx.Commit(); err != nil {
				return nil, err
			}
			d.Audit(ctx, "device.reconnect_"+in.Decision, "device/"+r.DeviceID, r)
			d.Changed(ctx, "device", r.DeviceID)
			return &struct{ Body ca.Request }{r}, nil
		})
}

// CAInfo is the Settings > Server > Certificate authority card.
type CAInfo struct {
	ca.Info
	Issued         int  `json:"issued" doc:"Unexpired device certificates"`
	Revoked        int  `json:"revoked"`
	AllowUntrusted bool `json:"allowUntrusted" doc:"security.allowUntrustedCerts is on (show a warning)"`
}

type pemOut struct {
	ContentType string `header:"Content-Type"`
	Disposition string `header:"Content-Disposition"`
	Body        []byte
}

// mayEdit reports whether p, who holds the permission of kind k, holds it for one item.
func mayEdit(p *auth.Principal, k entity.Kind, id string) bool {
	switch k.ID {
	case "child":
		return p.CanChild(k.Permission, id)
	case "device":
		return p.CanDevice(k.Permission, id)
	}
	return true
}
