package v1

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/notify"
	"github.com/Cerothen/themis/server/internal/updater"
	"github.com/Cerothen/themis/server/internal/version"
)

const (
	updatesKey = "updates"
	// agentsKey is set while the apps for devices are to follow an update of the server.
	agentsKey = "updates.agents"
)

// Updates is Settings > Updates.
type Updates struct {
	updater.State
	Settings updater.Settings   `json:"settings"`
	Agents   updater.AgentState `json:"agents"`
	Releases []updater.Release  `json:"releases" doc:"The newest releases the last check found"`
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

// AgentsFound tells administrators that a release has newer apps for devices.
func (d *Deps) AgentsFound(_ context.Context, v string) {
	d.Notify.Notify(notify.Message{Event: "server.agents", Admins: true, URL: "/settings/updates", Args: notify.Args{"version": v},
		Actions: []notify.Action{{Word: "install", Path: Prefix + "/updates/agents", Done: "installing"}}})
}

// WantAgents remembers whether the apps for devices are to follow an update.
func (d *Deps) WantAgents(ctx context.Context, on bool) {
	if err := PutSetting(ctx, d.DB, agentsKey, "", on, d.Now()); err != nil {
		slog.Error("remembering to get the apps for devices", "err", err)
	}
}

// AgentsWanted reads what WantAgents wrote.
func (d *Deps) AgentsWanted(ctx context.Context) (on bool) {
	_, _ = GetSetting(ctx, d.DB, agentsKey, &on)
	return on
}

// ReleasedApps puts the apps of a release where uploaded ones are kept.
type ReleasedApps struct{ *Deps }

// Newest is the version of the newest app kept for a system.
func (a ReleasedApps) Newest(ctx context.Context, system string) (string, error) {
	list, err := a.Agents.List(ctx)
	out := ""
	for _, p := range list {
		if p.OS == system && version.Number(p.Version) > version.Number(out) {
			out = p.Version
		}
	}
	return out, err
}

// Take signs and keeps an app, and makes it the active one unless that is newer.
func (a ReleasedApps) Take(ctx context.Context, system string, app []byte) error {
	p, err := a.Agents.Add(ctx, system, "", "", "", bytes.NewReader(app))
	if err != nil {
		return err
	}
	a.Audit(ctx, "agent.uploaded", "agent/"+p.ID, map[string]string{"os": p.OS, "version": p.Version})
	now, err := a.Agents.Default(ctx, system)
	if err != nil || now.ID != p.ID && version.Number(p.Version) <= version.Number(now.Version) {
		return err
	}
	if now.ID != p.ID {
		err = a.Agents.SetDefault(ctx, p.ID)
	}
	if err == nil {
		a.Audit(ctx, "agent.default", "agent/"+p.ID, nil)
	}
	return err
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
		return &out{Updates{State: d.Updates.State(), Settings: d.UpdateSettings(ctx), Agents: d.Updates.Agents(ctx), Releases: append([]updater.Release{}, rels[:min(len(rels), 8)]...)}}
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
				Agents  *bool  `json:"agents,omitempty" doc:"Also get the apps for devices once the new server runs; as in the settings when left out"`
			}
		}) (*out, error) {
			if _, err := admin(ctx); err != nil {
				return nil, err
			}
			with := d.UpdateSettings(ctx).Agents
			if in.Body.Agents != nil {
				with = *in.Body.Agents
			}
			if _, err := d.Updates.Start(ctx, in.Body.Version, with); err != nil {
				return nil, huma.Error409Conflict(err.Error())
			}
			return view(ctx), nil
		})
	huma.Register(api, huma.Operation{OperationID: "get-latest-agents", Method: http.MethodPost, Path: Prefix + "/updates/agents", Tags: tags, DefaultStatus: http.StatusAccepted, Summary: "Get newer apps for devices from the release this server runs, sign them and make them active (administrators)"},
		func(ctx context.Context, _ *struct{}) (*out, error) {
			if _, err := admin(ctx); err != nil {
				return nil, err
			}
			if err := d.Updates.GetAgents(ctx); err != nil {
				return nil, huma.Error409Conflict(err.Error())
			}
			return view(ctx), nil
		})
}
