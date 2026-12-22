package v1

import (
	"context"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/notify"
	"github.com/Cerothen/themis/server/internal/updater"
)

const updatesKey = "updates"

// Updates is Settings > Updates.
type Updates struct {
	updater.State
	Settings updater.Settings  `json:"settings"`
	Releases []updater.Release `json:"releases" doc:"The newest releases the last check found"`
}

// UpdateSettings are the stored choices, or the defaults.
func (d *Deps) UpdateSettings(ctx context.Context) updater.Settings {
	s := updater.Defaults()
	_, _ = GetSetting(ctx, d.DB, updatesKey, &s)
	return s
}

// UpdateFound tells administrators about a newer release.
func (d *Deps) UpdateFound(ctx context.Context, r updater.Release) {
	d.Audit(ctx, "server.update_found", "server", map[string]string{"version": r.Version})
	m := notify.Message{Event: "server.update", Admins: true, URL: "/settings/updates", Args: notify.Args{"version": r.Version, "current": d.Updates.State().Current}}
	if d.Updates.State().Install.How != updater.ByHand && d.UpdateSettings(ctx).Mode != "auto" {
		m.Actions = []notify.Action{{Word: "install", Path: Prefix + "/updates/install", Body: map[string]any{"version": r.Version}, Done: "installing"}}
	}
	d.Notify.Notify(m)
}

// BeforeUpdate logs an update and keeps the data as the version that is still running wrote it.
func (d *Deps) BeforeUpdate(ctx context.Context) error {
	st := d.Updates.State()
	d.Audit(ctx, "server.update", "server", map[string]string{"from": st.Current, "to": st.Installing})
	run, err := d.RunBackup(ctx, false)
	if err == nil && !run.OK {
		err = errors.New(run.Error)
	}
	return err
}

func registerUpdates(api huma.API, d *Deps) {
	tags := []string{"Updates"}
	type out struct{ Body Updates }
	admin := func(ctx context.Context) (*auth.Principal, error) {
		p, err := adminOnly(ctx)
		if err == nil && d.Updates == nil {
			err = huma.Error404NotFound("updates_off: updates.releasesUrl is empty in the configuration")
		}
		return p, err
	}
	view := func(ctx context.Context) *out {
		rels := d.Updates.Releases()
		return &out{Updates{State: d.Updates.State(), Settings: d.UpdateSettings(ctx), Releases: append([]updater.Release{}, rels[:min(len(rels), 8)]...)}}
	}
	huma.Register(api, huma.Operation{OperationID: "get-updates", Method: http.MethodGet, Path: Prefix + "/updates", Tags: tags, Summary: "This server's version, newer releases and how it updates (administrators)"},
		func(ctx context.Context, _ *struct{}) (*out, error) {
			if _, err := admin(ctx); err != nil {
				return nil, err
			}
			return view(ctx), nil
		})
	huma.Register(api, huma.Operation{OperationID: "update-update-settings", Method: http.MethodPut, Path: Prefix + "/updates/settings", Tags: tags, Summary: "Choose when to check and whether to install by itself (administrators)"},
		func(ctx context.Context, in *struct{ Body updater.Settings }) (*out, error) {
			p, err := admin(ctx)
			if err != nil {
				return nil, err
			}
			if err := PutSetting(ctx, d.DB, updatesKey, p.UserID, in.Body, d.Now()); err != nil {
				return nil, err
			}
			d.Updates.SettingsChanged(in.Body)
			d.Audit(ctx, "settings.updates", "settings/updates", in.Body)
			return view(ctx), nil
		})
	huma.Register(api, huma.Operation{OperationID: "check-updates", Method: http.MethodPost, Path: Prefix + "/updates/check", Tags: tags, Summary: "Look for newer releases now (administrators)"},
		func(ctx context.Context, _ *struct{}) (*out, error) {
			if _, err := admin(ctx); err != nil {
				return nil, err
			}
			d.Updates.Check(ctx)
			return view(ctx), nil
		})
	huma.Register(api, huma.Operation{OperationID: "install-update", Method: http.MethodPost, Path: Prefix + "/updates/install", Tags: tags, DefaultStatus: http.StatusAccepted, Summary: "Back up, install a newer release and restart (administrators)"},
		func(ctx context.Context, in *struct {
			Body struct {
				Version string `json:"version,omitempty" doc:"The newest one when left out"`
			}
		}) (*out, error) {
			if _, err := admin(ctx); err != nil {
				return nil, err
			}
			if _, err := d.Updates.Start(ctx, in.Body.Version); err != nil {
				return nil, huma.Error409Conflict(err.Error())
			}
			return view(ctx), nil
		})
}
