package updater

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"time"
)

// Apps is where the server keeps the apps for devices.
type Apps interface {
	// Newest is the version of the newest app kept for a system, "" for none.
	Newest(ctx context.Context, system string) (string, error)
	// Take keeps an app from a release. Devices get it from then on, unless theirs is newer.
	Take(ctx context.Context, system string, app []byte) error
}

// systems are those a release has an app for, by the end of the file's name.
var systems = []struct{ name, ext string }{{"android", ".apk"}, {"windows", ".exe"}}

// AgentState is what is known about the apps for devices.
type AgentState struct {
	Version   string   `json:"version,omitempty" doc:"The release the apps would come from: the newest one this server isn't too old for"`
	Systems   []string `json:"systems" doc:"The systems it has a newer app for than this server keeps"`
	Available bool     `json:"available" doc:"There is at least one"`
	Running   bool     `json:"running" doc:"They are being fetched, or will be as soon as the new server runs"`
	Error     string   `json:"error,omitempty"`
}

func agentName(v, ext string) string { return program + "-agent-" + v + ext }

// agentRelease is the newest release whose apps this server can serve: an app may need a
// server as new as itself. The caller holds the lock.
func (m *Manager) agentRelease(s Settings) *Release {
	for i := range m.rels {
		r := &m.rels[i]
		if (s.Previews || !r.Prerelease) && valid(m.st.Current) && !newer(r.Version, m.st.Current) {
			return r
		}
	}
	return nil
}

// Agents compares the apps of the last check's releases with those this server keeps.
func (m *Manager) Agents(ctx context.Context) AgentState {
	s := m.Settings(ctx)
	wanted := m.Wanted != nil && m.Wanted(ctx)
	m.mu.Lock()
	rel := m.agentRelease(s)
	out := AgentState{Systems: []string{}, Running: m.fetching || wanted, Error: m.agentError}
	m.mu.Unlock()
	if rel == nil || m.Apps == nil {
		return out
	}
	out.Version = rel.Version
	for _, sys := range systems {
		if rel.assets[agentName(rel.Version, sys.ext)] == "" {
			continue
		}
		have, err := m.Apps.Newest(ctx, sys.name)
		if err != nil {
			out.Error = err.Error()
			continue
		}
		if have == "" || newer(rel.Version, have) {
			out.Systems = append(out.Systems, sys.name)
		}
	}
	out.Available = len(out.Systems) > 0
	return out
}

// GetAgents begins to fetch the newer apps in the background.
func (m *Manager) GetAgents(ctx context.Context) error {
	a := m.Agents(ctx)
	if !a.Available {
		return ErrNewest
	}
	s := m.Settings(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	rel := m.agentRelease(s)
	if m.fetching || m.st.Installing != "" {
		return ErrBusy
	}
	if rel == nil || rel.Version != a.Version {
		return ErrNewest
	}
	m.fetching, m.agentError = true, ""
	go func(rel Release) {
		err := m.fetch(context.WithoutCancel(ctx), &rel, a.Systems)
		m.mu.Lock()
		defer m.mu.Unlock()
		m.fetching = false
		if err != nil {
			slog.Error("getting the apps for devices failed", "version", rel.Version, "err", err)
			m.agentError = err.Error()
		}
	}(*rel)
	return nil
}

func (m *Manager) fetch(ctx context.Context, rel *Release, want []string) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Minute)
	defer cancel()
	var errs []error
	for _, sys := range systems {
		if !slices.Contains(want, sys.name) {
			continue
		}
		slog.Info("getting an app for devices", "system", sys.name, "version", rel.Version)
		b, err := rel.download(ctx, m.Client, agentName(rel.Version, sys.ext))
		if err == nil {
			err = m.Apps.Take(ctx, sys.name, b)
		}
		errs = append(errs, err) // one that fails doesn't keep the other from coming
	}
	return errors.Join(errs...)
}

// tickAgents gets newer apps where that was asked for with an update or is done by itself, and
// tells about them where administrators only want to know.
func (m *Manager) tickAgents(ctx context.Context, s Settings, wanted bool) {
	a := m.Agents(ctx)
	if wanted {
		m.Want(ctx, false)
	}
	if !a.Available || !wanted && (!s.Agents || m.triedAgents == a.Version) {
		return
	}
	m.triedAgents = a.Version
	if !wanted && s.Mode != "auto" {
		if m.AgentsFound != nil {
			m.AgentsFound(ctx, a.Version)
		}
		return
	}
	if err := m.GetAgents(ctx); err != nil {
		slog.Warn("getting the apps for devices", "err", err)
	}
}
