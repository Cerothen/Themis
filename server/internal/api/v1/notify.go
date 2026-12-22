package v1

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/entity"
	"github.com/Cerothen/themis/server/internal/ids"
	"github.com/Cerothen/themis/server/internal/notify"
	"github.com/Cerothen/themis/server/internal/policyspec"
)

// NotifyCatalogue lists the services a target can use and the events it can follow.
type NotifyCatalogue struct {
	Services []policyspec.Service `json:"services"`
	Events   []policyspec.Event   `json:"events"`
}

// NotifyTargetBody creates or replaces a target.
type NotifyTargetBody struct {
	Name       string            `json:"name" minLength:"1" maxLength:"120"`
	Service    string            `json:"service"`
	Config     map[string]string `json:"config" doc:"Service fields; secrets left out of an update keep their value"`
	Events     []string          `json:"events"`
	Enabled    bool              `json:"enabled"`
	QuietStart string            `json:"quietStart,omitempty" pattern:"^$|^([01][0-9]|2[0-3]):[0-5][0-9]$"`
	QuietEnd   string            `json:"quietEnd,omitempty" pattern:"^$|^([01][0-9]|2[0-3]):[0-5][0-9]$"`
	MinUrgency string            `json:"minUrgency" enum:"low,normal,high"`
	Language   string            `json:"language,omitempty" enum:",en,fr,de,it" doc:"Language of the messages; empty follows the owner's own setting"`
	Global     bool              `json:"global,omitempty" doc:"Shared by the household (needs notify.global); set on create only"`
}

// NotifyTarget is a target without its secrets.
type NotifyTarget struct {
	ID string `json:"id"`
	NotifyTargetBody
	SecretsSet []string `json:"secretsSet"`
	LastOKAt   *string  `json:"lastOkAt,omitempty"`
	LastError  string   `json:"lastError,omitempty"`
}

// PushKey is what a browser needs to subscribe to Web Push.
type PushKey struct {
	PublicKey string `json:"publicKey"`
}

type targetRow struct {
	NotifyTarget
	owner  sql.NullString
	sealed []byte
}

const targetCols = `id, name, service, owner_user_id, config_sealed, events_json, enabled, quiet_start, quiet_end, min_urgency, language, last_ok_at, last_error`

func scanTarget(sc interface{ Scan(...any) error }) (targetRow, error) {
	var t targetRow
	var events string
	err := sc.Scan(&t.ID, &t.Name, &t.Service, &t.owner, &t.sealed, &events, &t.Enabled, &t.QuietStart, &t.QuietEnd, &t.MinUrgency, &t.Language, &t.LastOKAt, &t.LastError)
	t.Global = !t.owner.Valid
	_ = json.Unmarshal([]byte(events), &t.Events)
	return t, err
}

// public fills Config without secret values.
func (d *Deps) public(t targetRow) NotifyTarget {
	out := t.NotifyTarget
	out.Config, out.SecretsSet = map[string]string{}, []string{}
	c, err := d.Notify.Open(t.sealed)
	if err != nil {
		return out
	}
	secret := map[string]bool{}
	for _, s := range d.Spec.Services {
		if s.ID == t.Service {
			for _, f := range s.Fields {
				secret[f.ID] = f.Secret
			}
		}
	}
	for k, v := range c {
		if secret[k] {
			out.SecretsSet = append(out.SecretsSet, k)
		} else {
			out.Config[k] = v
		}
	}
	slices.Sort(out.SecretsSet)
	return out
}

// loadTarget returns a target the signed-in user may manage.
func (d *Deps) loadTarget(ctx context.Context, id string) (targetRow, *auth.Principal, error) {
	p, err := signedIn(ctx)
	if err != nil {
		return targetRow{}, nil, err
	}
	t, err := scanTarget(d.DB.QueryRowContext(ctx, `SELECT `+targetCols+` FROM notify_target WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) || err == nil && t.owner.Valid && t.owner.String != p.UserID {
		return t, p, huma.Error404NotFound("not found")
	}
	if err != nil {
		return t, p, err
	}
	if !t.owner.Valid && !p.Can("notify.global") {
		return t, p, huma.Error403Forbidden("permission denied")
	}
	return t, p, nil
}

// claimBrowser keeps one target per browser: a second one of the same person is
// refused, and one of somebody else who used this browser before is removed, so
// their messages stop appearing in it.
func (d *Deps) claimBrowser(ctx context.Context, user, id string, b *NotifyTargetBody) error {
	if b.Service != notify.Browser {
		return nil
	}
	if !strings.HasPrefix(b.Config["endpoint"], "https://") {
		return huma.Error422UnprocessableEntity(notify.ErrBrowserEndpoint.Error())
	}
	type row struct {
		ID, Owner string
		Sealed    []byte
	}
	list, err := query(ctx, d, func(r *row) []any { return []any{&r.ID, &r.Owner, &r.Sealed} },
		`SELECT id, coalesce(owner_user_id, ''), config_sealed FROM notify_target WHERE service = ? AND id <> ?`, notify.Browser, id)
	if err != nil {
		return err
	}
	for _, r := range list {
		c, err := d.Notify.Open(r.Sealed)
		if err != nil || c["endpoint"] != b.Config["endpoint"] {
			continue
		}
		if r.Owner == user || r.Owner == "" {
			return huma.Error409Conflict("browser_exists")
		}
		if _, err := d.DB.ExecContext(ctx, `DELETE FROM notify_target WHERE id = ?`, r.ID); err != nil {
			return err
		}
		d.Audit(ctx, "notify.target_deleted", "notify/"+r.ID, map[string]string{"service": notify.Browser})
	}
	return nil
}

func (d *Deps) checkTarget(b *NotifyTargetBody) error {
	if err := d.Notify.Validate(b.Service, b.Config); err != nil {
		return huma.Error422UnprocessableEntity(err.Error())
	}
	for _, e := range b.Events {
		if !slices.ContainsFunc(d.Spec.Events, func(v policyspec.Event) bool { return v.ID == e }) {
			return huma.Error422UnprocessableEntity("unknown event " + e)
		}
	}
	return nil
}

func registerNotify(api huma.API, d *Deps) {
	tags := []string{"Notifications"}
	op := func(id, method, path, summary string) huma.Operation {
		return huma.Operation{OperationID: id, Method: method, Path: Prefix + path, Tags: tags, Summary: summary}
	}

	huma.Register(api, op("get-notify-services", http.MethodGet, "/notify/services", "Services and events for notification targets"),
		func(ctx context.Context, _ *struct{}) (*struct{ Body NotifyCatalogue }, error) {
			if _, err := signedIn(ctx); err != nil {
				return nil, err
			}
			return &struct{ Body NotifyCatalogue }{NotifyCatalogue{d.Spec.Services, d.Spec.Events}}, nil
		})

	huma.Register(api, op("list-notify-targets", http.MethodGet, "/notify/targets", "Your targets, and the household ones if you may manage them"),
		func(ctx context.Context, _ *struct{}) (*struct{ Body []NotifyTarget }, error) {
			p, err := signedIn(ctx)
			if err != nil {
				return nil, err
			}
			rows, err := d.DB.QueryContext(ctx, `SELECT `+targetCols+` FROM notify_target WHERE owner_user_id = ? OR (owner_user_id IS NULL AND ?) ORDER BY name`,
				p.UserID, p.Can("notify.global"))
			if err != nil {
				return nil, err
			}
			defer rows.Close()
			var list []targetRow
			for rows.Next() {
				t, err := scanTarget(rows)
				if err != nil {
					return nil, err
				}
				list = append(list, t)
			}
			if err := rows.Err(); err != nil {
				return nil, err
			}
			out := []NotifyTarget{}
			for _, t := range list {
				out = append(out, d.public(t))
			}
			return &struct{ Body []NotifyTarget }{out}, nil
		})

	huma.Register(api, func() huma.Operation {
		o := op("create-notify-target", http.MethodPost, "/notify/targets", "Add a notification target")
		o.DefaultStatus = http.StatusCreated
		return o
	}(),
		func(ctx context.Context, in *struct{ Body NotifyTargetBody }) (*struct{ Body NotifyTarget }, error) {
			p, err := signedIn(ctx)
			if err != nil {
				return nil, err
			}
			b := in.Body
			var owner any = p.UserID
			if b.Global {
				if !p.Can("notify.global") {
					return nil, huma.Error403Forbidden("permission denied")
				}
				owner = nil
			}
			if err := d.checkTarget(&b); err != nil {
				return nil, err
			}
			if err := d.claimBrowser(ctx, p.UserID, "", &b); err != nil {
				return nil, err
			}
			events, _ := json.Marshal(b.Events)
			id, now := ids.New(), entity.Timestamp(d.Now())
			if _, err := d.DB.ExecContext(ctx, `INSERT INTO notify_target (id, name, created_at, updated_at, created_by, updated_by, owner_user_id, service, config_sealed, events_json, enabled, quiet_start, quiet_end, min_urgency, language)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, id, strings.TrimSpace(b.Name), now, now, p.UserID, p.UserID, owner, b.Service, d.Notify.Seal(b.Config), string(events), b.Enabled, b.QuietStart, b.QuietEnd, b.MinUrgency, b.Language); err != nil {
				return nil, err
			}
			d.noteOrigin(ctx, p.UserID)
			d.Audit(ctx, "notify.target_created", "notify/"+id, map[string]string{"service": b.Service})
			t, _, err := d.loadTarget(ctx, id)
			if err != nil {
				return nil, err
			}
			return &struct{ Body NotifyTarget }{d.public(t)}, nil
		})

	huma.Register(api, op("update-notify-target", http.MethodPut, "/notify/targets/{id}", "Change a notification target"),
		func(ctx context.Context, in *struct {
			ID   string `path:"id"`
			Body NotifyTargetBody
		}) (*struct{ Body NotifyTarget }, error) {
			t, p, err := d.loadTarget(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			b := in.Body
			// Secrets left out keep their value, unless the service changed.
			if b.Service == t.Service {
				old, err := d.Notify.Open(t.sealed)
				if err != nil {
					return nil, err
				}
				if b.Config == nil {
					b.Config = map[string]string{}
				}
				for _, k := range d.public(t).SecretsSet {
					if _, ok := b.Config[k]; !ok {
						b.Config[k] = old[k]
					}
				}
			}
			if err := d.checkTarget(&b); err != nil {
				return nil, err
			}
			if err := d.claimBrowser(ctx, p.UserID, in.ID, &b); err != nil {
				return nil, err
			}
			events, _ := json.Marshal(b.Events)
			if _, err := d.DB.ExecContext(ctx, `UPDATE notify_target SET name = ?, updated_at = ?, updated_by = ?, service = ?, config_sealed = ?, events_json = ?, enabled = ?, quiet_start = ?, quiet_end = ?, min_urgency = ?, language = ?, last_error = '' WHERE id = ?`,
				strings.TrimSpace(b.Name), entity.Timestamp(d.Now()), p.UserID, b.Service, d.Notify.Seal(b.Config), string(events), b.Enabled, b.QuietStart, b.QuietEnd, b.MinUrgency, b.Language, in.ID); err != nil {
				return nil, err
			}
			d.Audit(ctx, "notify.target_updated", "notify/"+in.ID, map[string]string{"service": b.Service})
			t, _, err = d.loadTarget(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			return &struct{ Body NotifyTarget }{d.public(t)}, nil
		})

	huma.Register(api, op("delete-notify-target", http.MethodDelete, "/notify/targets/{id}", "Remove a notification target"),
		func(ctx context.Context, in *struct {
			ID string `path:"id"`
		}) (*struct{}, error) {
			if _, _, err := d.loadTarget(ctx, in.ID); err != nil {
				return nil, err
			}
			if _, err := d.DB.ExecContext(ctx, `DELETE FROM notify_target WHERE id = ?`, in.ID); err != nil {
				return nil, err
			}
			d.Audit(ctx, "notify.target_deleted", "notify/"+in.ID, nil)
			return nil, nil
		})

	huma.Register(api, op("test-notify-target", http.MethodPost, "/notify/targets/{id}/test", "Send a test message"),
		func(ctx context.Context, in *struct {
			ID string `path:"id"`
		}) (*struct{}, error) {
			t, p, err := d.loadTarget(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			c, err := d.Notify.Open(t.sealed)
			if err != nil {
				return nil, err
			}
			d.noteOrigin(ctx, p.UserID)
			lang := t.Language
			if lang == "" && t.owner.Valid {
				_ = d.DB.QueryRowContext(ctx, `SELECT language FROM user WHERE id = ?`, p.UserID).Scan(&lang)
			}
			err = d.Notify.Deliver(ctx, t.Service, c, d.Notify.Render(notify.Message{Event: "test", URL: "/"}, lang))
			d.Notify.Record(ctx, in.ID, err)
			if err != nil {
				return nil, huma.Error502BadGateway(err.Error())
			}
			return nil, nil
		})

	huma.Register(api, op("get-push-key", http.MethodGet, "/notify/push", "The key browsers subscribe with"),
		func(ctx context.Context, _ *struct{}) (*struct{ Body PushKey }, error) {
			if _, err := signedIn(ctx); err != nil {
				return nil, err
			}
			if d.Notify.Push == nil {
				return nil, huma.Error404NotFound("not found")
			}
			return &struct{ Body PushKey }{PushKey{d.Notify.Push.PublicKey}}, nil
		})
}

const originKey = "web.origin"

// noteOrigin remembers the address a person set up notifications from, for links in them when the
// configuration has no public address.
func (d *Deps) noteOrigin(ctx context.Context, userID string) {
	now, old := auth.Origin(d.Cfg.PublicURL, requestFrom(ctx)), ""
	if _, err := GetSetting(ctx, d.DB, originKey, &old); err == nil && old != now {
		_ = PutSetting(ctx, d.DB, originKey, userID, now, d.Now())
	}
}

// WebOrigin is the address of the web app as people reach it, or "" when it isn't known.
func (d *Deps) WebOrigin(ctx context.Context) string {
	if u, err := url.Parse(d.Cfg.PublicURL); err == nil && u.Scheme != "" && u.Host != "" {
		return u.Scheme + "://" + u.Host
	}
	at := ""
	_, _ = GetSetting(ctx, d.DB, originKey, &at)
	return at
}

// Tell sends a notification if notifications are configured.
func (d *Deps) Tell(m notify.Message) {
	if d.Notify != nil {
		d.Notify.Notify(m)
	}
}
