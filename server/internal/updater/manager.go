package updater

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/Cerothen/themis/server/internal/version"
)

// Settings are what an administrator chose.
type Settings struct {
	Mode          string `json:"mode" enum:"off,notify,auto" doc:"off: only when asked; notify: check and tell administrators; auto: also install"`
	Previews      bool   `json:"previews" doc:"Also releases marked as a preview"`
	IntervalHours int    `json:"intervalHours" minimum:"1" maximum:"720"`
	Agents        bool   `json:"agents,omitempty" doc:"Also get the apps for devices from the release: by itself in the mode auto, and with an installation unless it says otherwise"`
}

// Defaults look once a day and tell. Every beta release is marked as a preview, so those count.
func Defaults() Settings { return Settings{Mode: "notify", Previews: true, IntervalHours: 24} }

// State is what is known about updates.
type State struct {
	Current      string     `json:"current"`
	Latest       *Release   `json:"latest,omitempty" doc:"The newest release of the chosen kind"`
	Available    bool       `json:"available" doc:"latest is newer than this server"`
	CheckedAt    *time.Time `json:"checkedAt,omitempty"`
	CheckError   string     `json:"checkError,omitempty"`
	Installing   string     `json:"installing,omitempty" doc:"The version being installed; the server restarts when it is done"`
	InstallError string     `json:"installError,omitempty"`
	Install      Install    `json:"install"`
}

// Manager checks for releases on a schedule and installs them.
type Manager struct {
	List     string // address of the release list
	Client   *http.Client
	Settings func(context.Context) Settings
	// Found is told once of each newer release, before an automatic install.
	Found func(context.Context, Release)
	// Before runs once a release may be installed; an error stops it.
	Before func(context.Context) error
	// Apps keeps the apps for devices.
	Apps Apps
	// AgentsFound is told once of a release whose apps are newer than those kept, where
	// administrators want to know.
	AgentsFound func(context.Context, string)
	// Want remembers, also over the restart, that the apps are to follow an update; Wanted asks.
	Want   func(context.Context, bool)
	Wanted func(context.Context) bool
	// Restart ends this program and starts the one now in place.
	Restart func()

	Spool, Status string
	Patience      time.Duration // how long the helper may take

	mu      sync.Mutex
	st      State
	rels    []Release
	found   string
	tried   string // by the schedule; one that fails is not tried again and again
	started time.Time

	fetching    bool // the apps for devices
	agentError  string
	triedAgents string
}

// New returns a manager for the program at exe.
func New(list, exe string, c *http.Client) *Manager {
	return &Manager{List: list, Client: c, Spool: Spool, Status: Status, Patience: 10 * time.Minute, started: time.Now(),
		st: State{Current: version.Version, Install: Detect(exe, Spool)}}
}

// State returns what is known now.
func (m *Manager) State() State {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.st
}

// Check reads the release list.
func (m *Manager) Check(ctx context.Context) State {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	rels, err := Fetch(ctx, m.Client, m.List)
	now, s := time.Now(), m.Settings(ctx)
	m.mu.Lock()
	m.st.CheckedAt, m.st.CheckError = &now, ""
	if err != nil {
		m.st.CheckError = err.Error() // what the last good check found stays
	} else {
		m.rels = rels
		m.choose(s)
	}
	st := m.st
	tell := st.Available && m.found != st.Latest.Version
	if tell {
		m.found = st.Latest.Version
	}
	m.mu.Unlock()
	if tell && m.Found != nil && s.Mode != "off" {
		m.Found(context.WithoutCancel(ctx), *st.Latest)
	}
	return st
}

// choose picks the newest release for the settings. The caller holds the lock.
func (m *Manager) choose(s Settings) {
	m.st.Latest = Newest(m.rels, s.Previews)
	m.st.Available = m.st.Latest != nil && valid(m.st.Current) && newer(m.st.Latest.Version, m.st.Current)
}

// SettingsChanged applies new settings to what the last check found.
func (m *Manager) SettingsChanged(s Settings) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.choose(s)
}

// Releases are those of the last check, newest first.
func (m *Manager) Releases() []Release {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.rels
}

// Start begins to install a version in the background, "" for the newest. With agents, the
// new server gets the apps for devices once it runs.
func (m *Manager) Start(ctx context.Context, v string, agents bool) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.st.Installing != "" || m.fetching {
		return "", ErrBusy
	}
	if m.st.Install.How == ByHand {
		return "", errors.New("update_by_hand: this server can't update itself (" + m.st.Install.Reason + ")")
	}
	rel := m.st.Latest
	if v != "" {
		rel = nil
		for i := range m.rels {
			if m.rels[i].Version == v {
				rel = &m.rels[i]
			}
		}
	}
	switch {
	case rel == nil || rel.Version == m.st.Current:
		return "", ErrNewest
	case !newer(rel.Version, m.st.Current):
		return "", ErrOlder
	}
	m.st.Installing, m.st.InstallError = rel.Version, ""
	go func(rel Release) {
		ctx := context.WithoutCancel(ctx)
		m.want(ctx, agents)
		err := m.install(ctx, &rel)
		if err != nil {
			m.want(ctx, false)
			slog.Error("update failed", "version", rel.Version, "err", err)
		}
		m.mu.Lock()
		defer m.mu.Unlock()
		if err != nil {
			m.st.Installing, m.st.InstallError = "", err.Error()
		}
	}(*rel)
	return rel.Version, nil
}

func (m *Manager) want(ctx context.Context, on bool) {
	if m.Want != nil {
		m.Want(ctx, on)
	}
}

func (m *Manager) install(ctx context.Context, rel *Release) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Minute)
	defer cancel()
	if m.Before != nil {
		if err := m.Before(ctx); err != nil {
			return fmt.Errorf("backup before the update: %w", err)
		}
	}
	slog.Info("installing an update", "from", m.st.Current, "to", rel.Version)
	if m.st.Install.How == ByHelper {
		return m.wait(ctx, rel)
	}
	if err := replace(ctx, m.Client, rel, m.st.Install.Exe); err != nil {
		return err
	}
	m.Restart()
	return nil
}

// wait asks the helper. When it succeeds it restarts the service, so this only ends with an error.
func (m *Manager) wait(ctx context.Context, rel *Release) error {
	asked := time.Now()
	if err := ask(m.Spool, rel.Version); err != nil {
		return err
	}
	for end := time.After(m.Patience); ; {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-end:
			return errors.New("the update helper did not finish; `journalctl -u themis-update` on the server says why")
		case <-time.After(min(2*time.Second, m.Patience/20)):
			if o, err := readOutcome(m.Status); err == nil && !o.At.Before(asked) && o.Error != "" {
				return errors.New(o.Error)
			}
		}
	}
}

// Run keeps to the schedule until ctx ends.
func (m *Manager) Run(ctx context.Context) {
	Cleanup(m.st.Install.Exe)
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			m.Tick(ctx, now)
		}
	}
}

// Tick checks when that is due and installs what was found, if it should. The first
// minutes after a start are left alone.
func (m *Manager) Tick(ctx context.Context, now time.Time) {
	s := m.Settings(ctx)
	st := m.State()
	if !valid(version.Version) || st.Installing != "" {
		return
	}
	wanted := m.Wanted != nil && m.Wanted(ctx)
	if !wanted && (s.Mode == "off" || now.Sub(m.started) < 2*time.Minute) {
		return
	}
	if st.CheckedAt == nil || now.Sub(*st.CheckedAt) >= time.Duration(s.IntervalHours)*time.Hour {
		if st = m.Check(ctx); st.CheckError != "" {
			slog.Debug("checking for updates", "err", st.CheckError)
		}
	}
	if s.Mode != "auto" || !st.Available || st.Install.How == ByHand || m.tried == st.Latest.Version {
		m.tickAgents(ctx, s, wanted)
		return
	}
	m.tried = st.Latest.Version
	if _, err := m.Start(ctx, "", s.Agents || wanted); err != nil {
		slog.Warn("automatic update", "err", err)
	}
}
