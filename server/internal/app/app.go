// Package app wires configuration, storage, auth, the API and the web UI
// into one HTTP server.
package app

import (
	"context"
	"crypto/tls"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/Cerothen/themis/server/internal/agents"
	"github.com/Cerothen/themis/server/internal/api"
	"github.com/Cerothen/themis/server/internal/api/device"
	v1 "github.com/Cerothen/themis/server/internal/api/v1"
	"github.com/Cerothen/themis/server/internal/appid"
	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/ca"
	"github.com/Cerothen/themis/server/internal/capabilities"
	"github.com/Cerothen/themis/server/internal/config"
	"github.com/Cerothen/themis/server/internal/devices"
	"github.com/Cerothen/themis/server/internal/entity"
	"github.com/Cerothen/themis/server/internal/games"
	"github.com/Cerothen/themis/server/internal/guard"
	"github.com/Cerothen/themis/server/internal/hub"
	"github.com/Cerothen/themis/server/internal/ids"
	"github.com/Cerothen/themis/server/internal/live"
	"github.com/Cerothen/themis/server/internal/notify"
	"github.com/Cerothen/themis/server/internal/policyspec"
	"github.com/Cerothen/themis/server/internal/push"
	"github.com/Cerothen/themis/server/internal/seal"
	"github.com/Cerothen/themis/server/internal/signing"
	"github.com/Cerothen/themis/server/internal/store"
	"github.com/Cerothen/themis/server/internal/tlsutil"
	"github.com/Cerothen/themis/server/internal/updater"
	"github.com/Cerothen/themis/server/internal/wake"
	"github.com/Cerothen/themis/server/internal/webui"
)

// App is a configured server.
type App struct {
	Cfg     config.Config
	DB      *sql.DB
	Auth    *auth.Service
	Deps    *v1.Deps
	Handler http.Handler
	tls     *tls.Config
	push    *push.Service
	hub     *hub.Hub
	devices *devices.Service
	wake    *wake.Service
	notify  *notify.Service
	restart chan struct{}
}

// ErrRestart is what Serve returns when a new version was put in place.
var ErrRestart = errors.New("restart")

// Open prepares the data directory, database and services.
func Open(ctx context.Context, cfg config.Config) (*App, error) {
	if err := os.MkdirAll(cfg.DataDir, 0o750); err != nil {
		return nil, fmt.Errorf("data dir: %w", err)
	}
	d, err := store.Open(ctx, cfg.DataDir)
	if err != nil {
		return nil, err
	}
	a := &App{Cfg: cfg, DB: d, restart: make(chan struct{}, 1)}
	fail := func(err error) (*App, error) {
		d.Close()
		return nil, err
	}
	spec, err := policyspec.Load()
	if err != nil {
		return fail(err)
	}
	sealer, err := seal.Load(cfg.DataDir)
	if err != nil {
		return fail(err)
	}
	authority, err := ca.LoadOrCreate(cfg.DataDir, "Themis", sealer, time.Now())
	if err != nil {
		return fail(fmt.Errorf("certificate authority: %w", err))
	}

	devSvc := &devices.Service{DB: d}
	h := hub.New(devSvc)
	if p, err := url.Parse(cfg.PublicURL); err == nil && p.Host != "" {
		h.OriginPatterns = []string{p.Host}
	}
	a.hub, a.devices = h, devSvc
	if err := devSvc.SyncAllUsers(ctx); err != nil {
		return fail(err)
	}
	if a.push, err = push.New(cfg.DataDir, cfg.PublicURL); err != nil {
		return fail(err)
	}
	// Devices name the push service that wakes them (UnifiedPush), and at home it often has a
	// private address, but never this machine's own: a device couldn't reach that. Browsers' push
	// services get the stricter client of the notifications.
	a.push.Client = guard.NewClient(guard.Options{AllowPrivate: true, NoLocal: true, Timeout: 15 * time.Second})
	if a.wake, err = wake.New(ctx, d, a.push, cfg.Wake); err != nil {
		return fail(err)
	}
	h.Waker = a.wake
	a.wake.Online = h.Online
	a.wake.Result = func(id string) { h.EventDevice("device.status", map[string]any{"id": id}, id) }

	tlsFingerprint := ""
	switch cfg.Listen.TLS {
	case config.TLSSelfSigned:
		ss, err := tlsutil.EnsureSelfSigned(filepath.Join(cfg.DataDir, "tls"), selfSignedHosts(cfg))
		if err != nil {
			return fail(fmt.Errorf("self-signed TLS: %w", err))
		}
		a.tls = &tls.Config{Certificates: []tls.Certificate{ss.Certificate}, MinVersion: tls.VersionTLS12}
		tlsFingerprint = ss.CAFingerprint
		slog.Info("self-signed TLS ready", "caFingerprint", ss.CAFingerprint)
	case config.TLSFiles:
		cert, err := tls.LoadX509KeyPair(cfg.Listen.CertFile, cfg.Listen.KeyFile)
		if err != nil {
			return fail(fmt.Errorf("TLS files: %w", err))
		}
		a.tls = &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}
	}

	secure := cfg.Listen.TLS != config.TLSProxy || isHTTPS(cfg.PublicURL)
	if a.Auth, err = auth.New(d, cfg, secure); err != nil {
		return fail(err)
	}
	a.Auth.Sealer = sealer
	// Only administrators name the identity provider, and at home it often has a private address.
	a.Auth.Client = guard.NewClient(guard.Options{AllowPrivate: true, Timeout: 15 * time.Second})
	a.notify = &notify.Service{DB: d, Spec: spec, Sealer: sealer, Push: a.push, AllowPrivate: cfg.Security.AllowPrivateFetch,
		Client: guard.NewClient(guard.Options{AllowPrivate: cfg.Security.AllowPrivateFetch, Timeout: 20 * time.Second})}
	gameStore, err := games.New(d, filepath.Join(cfg.DataDir, "games"))
	if err != nil {
		return fail(err)
	}
	a.notify.Origin = func(ctx context.Context) string { return a.Deps.WebOrigin(ctx) }
	a.Deps = &v1.Deps{DB: d, Cfg: cfg, Spec: spec, Matrix: capabilities.Get(), Sealer: sealer, Auth: a.Auth, CA: authority, Hub: h, Devices: devSvc, Notify: a.notify,
		Agents: &agents.Store{DB: d, DataDir: cfg.DataDir, Signing: signing.New(cfg.DataDir, "Themis", sealer, time.Now), Names: appid.New(cfg.DataDir, cfg.Branding.AppPrefix, time.Now)}, Games: gameStore, Wake: a.wake, Live: &live.Frames{}, Rooms: &live.Rooms{}, LiveRecheck: 10 * time.Second, TLSFingerprint: tlsFingerprint, ListsDue: make(chan struct{}, 1), Now: time.Now}
	a.Deps.Rooms.Lost = a.Deps.LiveLost
	if cfg.Updates.ReleasesURL != "" {
		m := updater.New(cfg.Updates.ReleasesURL, updater.Executable(), updateClient())
		m.Settings, m.Found, m.Before = a.Deps.UpdateSettings, a.Deps.UpdateFound, a.Deps.BeforeUpdate
		m.Apps, m.AgentsFound, m.Want, m.Wanted = v1.ReleasedApps{Deps: a.Deps}, a.Deps.AgentsFound, a.Deps.WantAgents, a.Deps.AgentsWanted
		m.Restart = func() { a.restart <- struct{}{} }
		a.Deps.Updates = m
	}
	if err := a.Deps.LoadSignIn(ctx); err != nil {
		slog.Warn("sign-in settings could not be used", "error", err)
	}
	if err := a.Deps.Agents.Resign(ctx); err != nil {
		slog.Warn("apps could not be signed", "error", err)
	}
	if err := a.Deps.Agents.FindDebug(ctx); err != nil {
		slog.Warn("apps could not be checked for debug builds", "error", err)
	}
	gameStore.Changed = func(ctx context.Context) { a.Deps.Changed(ctx, "game", "") }
	if err := gameStore.InstallBuiltin(ctx); err != nil {
		return fail(fmt.Errorf("built-in games: %w", err))
	}
	a.Handler = Router(a.Deps)
	return a, nil
}

// updateClient fetches releases. The address comes from the configuration file, so it may be at home.
func updateClient() *http.Client {
	return guard.NewClient(guard.Options{AllowPrivate: true, Timeout: 10 * time.Minute})
}

// Router builds the HTTP routes.
func Router(d *v1.Deps) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Use(securityHeaders(d.Cfg))
	r.Use(v1.RequestMiddleware)
	r.Use(device.Middleware(d))
	if d.Auth != nil {
		r.Use(func(next http.Handler) http.Handler {
			withAuth := d.Auth.Middleware(next)
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasPrefix(r.URL.Path, device.Prefix+"/") {
					next.ServeHTTP(w, r)
					return
				}
				withAuth.ServeHTTP(w, r)
			})
		})
	}
	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := d.DB.PingContext(r.Context()); err != nil {
			http.Error(w, "database unavailable", http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("ok\n"))
	})
	api.New(r, d)
	if d.Agents != nil {
		// Public: a new device has no credentials yet.
		r.Get("/app", func(w http.ResponseWriter, r *http.Request) { d.Agents.Download(osFromAgent(r.UserAgent()), w, r) })
		r.Get("/app/{os}", func(w http.ResponseWriter, r *http.Request) { d.Agents.Download(chi.URLParam(r, "os"), w, r) })
	}
	if d.Games != nil {
		// Signed links: the sandboxed frame that plays a game has no cookies.
		r.Get(games.ReplayPrefix+"*", func(w http.ResponseWriter, r *http.Request) {
			d.Games.ServeReplay(w, r, auth.Origin(d.Cfg.PublicURL, r))
		})
	}
	if d.Hub != nil {
		r.Get(device.Prefix+"/ws", func(w http.ResponseWriter, r *http.Request) {
			id := device.FromContext(r.Context())
			if id == "" {
				http.Error(w, "device token required", http.StatusUnauthorized)
				return
			}
			d.Hub.ServeDevice(w, r, id)
		})
		r.Get(v1.Prefix+"/ws", func(w http.ResponseWriter, r *http.Request) {
			d.Hub.ServeGuardian(w, r, func() *auth.Principal {
				p, err := d.Auth.Resolve(r)
				if err != nil {
					return nil
				}
				return p
			})
		})
		r.Get(v1.Prefix+"/devices/{id}/live/ws", func(w http.ResponseWriter, r *http.Request) { d.ServeLive(w, r, chi.URLParam(r, "id")) })
	}
	r.Get("/manifest.webmanifest", d.WebManifest)
	r.Get("/app-icon", d.AppIcon)
	r.Handle("/*", webui.Handler())
	return r
}

// osFromAgent picks the package for the browser asking; Android is the default.
func osFromAgent(ua string) string {
	switch {
	case strings.Contains(ua, "Android"):
	case strings.Contains(ua, "Windows"):
		return "windows"
	case strings.Contains(ua, "iPhone"), strings.Contains(ua, "iPad"):
		return "ios"
	case strings.Contains(ua, "Mac OS X"):
		return "macos"
	}
	return "android"
}

// Serve listens until ctx is cancelled.
func (a *App) Serve(ctx context.Context) error {
	srv := &http.Server{
		Addr:              a.Cfg.Listen.Address,
		Handler:           a.Handler,
		TLSConfig:         a.tls,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    64 << 10,
	}
	ln, err := net.Listen("tcp", a.Cfg.Listen.Address)
	if err != nil {
		return err
	}
	go a.housekeeping(ctx)
	go a.watchSilent(ctx)
	go a.settleBanks(ctx)
	go a.noteRules(ctx)
	go a.refreshLists(ctx)
	if a.Deps.Updates != nil {
		go a.Deps.Updates.Run(ctx)
	}
	errc := make(chan error, 1)
	go func() {
		if a.tls != nil {
			errc <- srv.ServeTLS(ln, "", "")
		} else {
			errc <- srv.Serve(ln)
		}
	}()
	slog.Info("listening", "address", ln.Addr().String(), "tls", a.Cfg.Listen.TLS, "dataDir", a.Cfg.DataDir)
	stop := func() error {
		sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(sctx)
	}
	select {
	case <-ctx.Done():
		return stop()
	case <-a.restart:
		// A page that waits for news must not hold up the restart.
		if err := stop(); err != nil {
			_ = srv.Close()
		}
		return ErrRestart
	case err := <-errc:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}

// housekeeping prunes data past its retention period and expired locks, hourly.
func (a *App) housekeeping(ctx context.Context) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		now := time.Now()
		if n, err := entity.Prune(ctx, a.DB, now); err != nil {
			slog.Warn("pruning old data", "err", err)
		} else {
			slog.Debug("pruned old data", "rows", n)
		}
		if _, err := a.devices.PruneScreenshots(ctx, a.Cfg.DataDir, int64(a.Cfg.Storage.MaxGB)<<30); err != nil {
			slog.Warn("pruning screenshot files", "err", err)
		}
		if err := entity.PurgeExpiredLocks(ctx, a.DB, now); err != nil {
			slog.Warn("purging edit locks", "err", err)
		}
		if err := a.Deps.ExpireTransfers(ctx); err != nil {
			slog.Warn("removing expired transfers", "err", err)
		}
		if err := a.Deps.WarnLockout(ctx); err != nil {
			slog.Warn("checking anti-lockout expiry", "err", err)
		}
		if err := a.Deps.BackupIfDue(ctx); err != nil {
			slog.Warn("scheduled backup", "err", err)
		}
		a.Deps.InstallRequired(ctx, "")
		if err := a.Deps.WeeklySummary(ctx); err != nil {
			slog.Warn("weekly summary", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// refreshLists fetches domain lists that are due: hourly, and right after a
// group's source changed. It has its own loop because a source can be slow.
func (a *App) refreshLists(ctx context.Context) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		if err := a.Deps.RefreshLists(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("refreshing domain lists", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-a.Deps.ListsDue:
		}
	}
}

// watchSilent checks every minute for tablets that went quiet or came back.
func (a *App) watchSilent(ctx context.Context) {
	if a.Cfg.Alerts.SilentMinutes <= 0 {
		return
	}
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := a.SweepSilent(ctx); err != nil {
				slog.Warn("checking for silent tablets", "err", err)
			}
		}
	}
}

// settleBanks returns withdrawn time that nobody uses to the bank, every minute.
func (a *App) settleBanks(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		if err := a.Deps.SettleBanks(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("returning banked time", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// noteRules writes down which policies and windows apply where, within a minute of a change.
func (a *App) noteRules(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	var seen string
	for {
		var err error
		if seen, err = a.Deps.NoteAllRules(ctx, seen); err != nil && ctx.Err() == nil {
			slog.Warn("noting the rules in force", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// SweepSilent tells admins (event, Web Push, activity log) about tablets that have not been
// heard from for alerts.silentMinutes, and again when one comes back.
func (a *App) SweepSilent(ctx context.Context) error {
	after := time.Duration(a.Cfg.Alerts.SilentMinutes) * time.Minute
	silent, back, err := a.devices.SilentSweep(ctx, after, a.hub.Online)
	if err != nil {
		return err
	}
	tell := func(q devices.Quiet, action string) {
		_, _ = a.DB.ExecContext(ctx, `INSERT INTO audit_log (id, actor_kind, actor_id, action, target, details_json) VALUES (?, 'device', ?, ?, ?, json_object('lastSeen', ?))`,
			ids.New(), q.ID, action, q.ID, q.LastSeen)
		if action == "device.silent" {
			m := notify.Message{Event: "device.quiet", DeviceID: q.ID, Args: notify.Args{"device": q.Name, "ago": ago(q.LastSeen)}, URL: "/devices?open=device:" + q.ID,
				Actions: []notify.Action{{Word: "wake", Path: "/api/v1/devices/" + q.ID + "/wake", Done: "waking"}}}
			if q.Battery != nil {
				m.Text, m.Args["battery"] = "device.quiet_battery", *q.Battery
			}
			a.notify.Notify(m)
		}
		a.hub.EventDevice(action, map[string]any{"id": q.ID, "name": q.Name, "lastSeenAt": q.LastSeen}, q.ID)
	}
	for _, q := range silent {
		tell(q, "device.silent")
	}
	for _, q := range back {
		tell(q, "device.back")
	}
	return nil
}

// ago says how long ago an RFC 3339 time was, in minutes or hours.
func ago(at string) any {
	t, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		return notify.Word("a_while")
	}
	d := time.Since(t)
	if d < 2*time.Hour {
		return notify.Count{N: int(d.Minutes()), Unit: "minutes"}
	}
	return notify.Count{N: int(d.Hours()), Unit: "hours"}
}

// Close releases resources.
func (a *App) Close() error {
	a.notify.Wait()
	return a.DB.Close()
}

func isHTTPS(u string) bool {
	p, err := url.Parse(u)
	return err == nil && p.Scheme == "https"
}

func selfSignedHosts(cfg config.Config) []string {
	hosts := []string{"localhost", "127.0.0.1"}
	if p, err := url.Parse(cfg.PublicURL); err == nil && p.Hostname() != "" {
		hosts = append([]string{p.Hostname()}, hosts...)
	}
	if host, _, err := net.SplitHostPort(cfg.Listen.Address); err == nil && host != "" && host != "0.0.0.0" && host != "::" {
		hosts = append(hosts, host)
	}
	return hosts
}
