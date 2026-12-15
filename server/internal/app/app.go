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
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/Cerothen/themis/server/internal/api"
	"github.com/Cerothen/themis/server/internal/auth"
	"github.com/Cerothen/themis/server/internal/config"
	"github.com/Cerothen/themis/server/internal/db"
	"github.com/Cerothen/themis/server/internal/devices"
	"github.com/Cerothen/themis/server/internal/games"
	"github.com/Cerothen/themis/server/internal/hub"
	"github.com/Cerothen/themis/server/internal/ids"
	"github.com/Cerothen/themis/server/internal/push"
	"github.com/Cerothen/themis/server/internal/rules"
	"github.com/Cerothen/themis/server/internal/tlsutil"
	"github.com/Cerothen/themis/server/internal/wake"
	"github.com/Cerothen/themis/server/internal/webui"
)

// App is a configured server.
type App struct {
	Cfg     config.Config
	DB      *sql.DB
	Auth    *auth.Service
	Handler http.Handler
	tls     *tls.Config
	rules   *rules.Service
	push    *push.Service
	hub     *hub.Hub
	devices *devices.Service
	wake    *wake.Service
}

// Open prepares the data directory, database and services.
func Open(ctx context.Context, cfg config.Config) (*App, error) {
	for _, dir := range []string{cfg.DataDir, filepath.Join(cfg.DataDir, "apk")} {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return nil, fmt.Errorf("data dir: %w", err)
		}
	}
	d, err := db.Open(cfg.DataDir)
	if err != nil {
		return nil, err
	}
	if err := db.Migrate(ctx, d); err != nil {
		d.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	a := &App{Cfg: cfg, DB: d}

	devSvc := &devices.Service{DB: d}
	h := hub.New(devSvc)
	if p, err := url.Parse(cfg.PublicURL); err == nil && p.Host != "" {
		h.OriginPatterns = []string{p.Host}
	}
	rulesSvc, err := rules.New(d, cfg.DataDir)
	if err != nil {
		d.Close()
		return nil, err
	}
	rulesSvc.Changed = func() { h.NotifyDevices("rules.changed") }
	a.rules = rulesSvc
	a.hub, a.devices = h, devSvc
	pushSvc, err := push.New(d, cfg.DataDir, cfg.PublicURL)
	a.push = pushSvc
	if err != nil {
		d.Close()
		return nil, err
	}
	wakeSvc, err := wake.New(ctx, d, pushSvc, cfg.Wake)
	if err != nil {
		d.Close()
		return nil, err
	}
	h.Waker = wakeSvc
	gameStore, err := games.New(d, filepath.Join(cfg.DataDir, "games"))
	if err != nil {
		d.Close()
		return nil, err
	}
	gameStore.Changed = func(ctx context.Context) { _ = rulesSvc.Bump(ctx) }
	rulesSvc.Games = gameStore
	a.wake = wakeSvc
	deps := api.Deps{DB: d, TLSMode: cfg.Listen.TLS, ProductName: "Themis", PublicURL: cfg.PublicURL, DataDir: cfg.DataDir, Devices: devSvc, Hub: h, Rules: rulesSvc, Push: pushSvc, Wake: wakeSvc, Games: gameStore}
	switch cfg.Listen.TLS {
	case config.TLSSelfSigned:
		ss, err := tlsutil.EnsureSelfSigned(filepath.Join(cfg.DataDir, "tls"), selfSignedHosts(cfg))
		if err != nil {
			return nil, fmt.Errorf("self-signed TLS: %w", err)
		}
		a.tls = &tls.Config{Certificates: []tls.Certificate{ss.Certificate}, MinVersion: tls.VersionTLS12}
		deps.CAFingerprint = ss.CAFingerprint
		slog.Info("self-signed TLS ready", "caFingerprint", ss.CAFingerprint)
	case config.TLSFiles:
		cert, err := tls.LoadX509KeyPair(cfg.Listen.CertFile, cfg.Listen.KeyFile)
		if err != nil {
			return nil, fmt.Errorf("TLS files: %w", err)
		}
		a.tls = &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}
	}

	secure := cfg.Listen.TLS != config.TLSProxy || isHTTPS(cfg.PublicURL)
	a.Auth, err = auth.New(d, cfg, secure)
	if err != nil {
		return nil, err
	}
	if cfg.Auth.OIDC.Enabled {
		o := cfg.Auth.OIDC
		a.Auth.OIDC, err = auth.NewOIDC(ctx, o.Issuer, o.ClientID, o.ClientSecret, cfg.PublicURL, o.Scopes, o.GroupsClaim)
		if err != nil {
			return nil, err
		}
	}
	deps.Auth = a.Auth
	a.Handler = Router(deps, a.Auth)
	return a, nil
}

// Router builds the HTTP routes. authSvc may be nil (OpenAPI generation only).
func Router(deps api.Deps, authSvc *auth.Service) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(api.RequestMiddleware)
	r.Use(api.DeviceMiddleware(deps.Devices))
	if authSvc != nil {
		r.Use(authSvc.Middleware)
	}
	api.New(r, deps)
	if deps.Games != nil {
		r.Get(games.ReplayPrefix+"*", func(w http.ResponseWriter, r *http.Request) {
			deps.Games.ServeReplay(w, r, consoleOrigin(deps.PublicURL, r))
		})
	}
	if deps.Hub != nil {
		r.Get("/api/device/v1/ws", func(w http.ResponseWriter, r *http.Request) {
			id := api.DeviceFromContext(r.Context())
			if id == "" {
				http.Error(w, "device token required", http.StatusUnauthorized)
				return
			}
			deps.Hub.ServeDevice(w, r, id)
		})
		r.Get("/api/v1/ws", func(w http.ResponseWriter, r *http.Request) {
			p := auth.FromContext(r.Context())
			if p == nil || !auth.AtLeast(p.Role, auth.RoleViewer) {
				http.Error(w, "sign in required", http.StatusUnauthorized)
				return
			}
			var sees func(string) bool
			if p.Role != auth.RoleAdmin {
				linked := map[string]bool{}
				if rows, err := deps.DB.QueryContext(r.Context(), `SELECT child_id FROM guardian_child WHERE guardian_id = ?`, p.GuardianID); err == nil {
					for rows.Next() {
						var id string
						if rows.Scan(&id) == nil {
							linked[id] = true
						}
					}
					rows.Close()
				}
				sees = func(id string) bool { return linked[id] }
			}
			deps.Hub.ServeGuardian(w, r, sees)
		})
	}
	r.Handle("/*", webui.Handler())
	return r
}

// Serve listens until ctx is cancelled.
func (a *App) Serve(ctx context.Context) error {
	srv := &http.Server{
		Addr:              a.Cfg.Listen.Address,
		Handler:           a.Handler,
		TLSConfig:         a.tls,
		ReadHeaderTimeout: 10 * time.Second,
	}
	ln, err := net.Listen("tcp", a.Cfg.Listen.Address)
	if err != nil {
		return err
	}
	go a.housekeeping(ctx)
	go a.watchSilent(ctx)
	errc := make(chan error, 1)
	go func() {
		if a.tls != nil {
			errc <- srv.ServeTLS(ln, "", "")
		} else {
			errc <- srv.Serve(ln)
		}
	}()
	slog.Info("listening", "address", ln.Addr().String(), "tls", a.Cfg.Listen.TLS, "dataDir", a.Cfg.DataDir)
	select {
	case <-ctx.Done():
		sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(sctx)
	case err := <-errc:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}

// housekeeping prunes data past its retention period, hourly.
func (a *App) housekeeping(ctx context.Context) {
	svc := &devices.Service{DB: a.DB}
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		if n, err := svc.PruneScreenshots(ctx, a.Cfg.DataDir); err != nil {
			slog.Warn("pruning screenshots", "err", err)
		} else if n > 0 {
			slog.Info("pruned screenshots", "count", n)
		}
		if _, err := a.rules.PruneUsage(ctx, devices.Retention); err != nil {
			slog.Warn("pruning usage", "err", err)
		}
		if _, err := a.rules.PruneDNS(ctx, devices.Retention); err != nil {
			slog.Warn("pruning dns lookups", "err", err)
		}
		if _, err := a.rules.PruneCalls(ctx, devices.Retention); err != nil {
			slog.Warn("pruning call log", "err", err)
		}
		if _, err := a.rules.PruneWebVisits(ctx, devices.Retention); err != nil {
			slog.Warn("pruning web history", "err", err)
		}
		if n, err := a.rules.PruneAttempts(ctx, devices.Retention); err != nil {
			slog.Warn("pruning question attempts", "err", err)
		} else if n > 0 {
			slog.Info("pruned question attempts", "count", n)
		}
		cutoff := time.Now().Add(-api.AuditRetention).UTC().Format("2006-01-02T15:04:05.000Z")
		if _, err := a.DB.ExecContext(ctx, `DELETE FROM audit_log WHERE at < ?`, cutoff); err != nil {
			slog.Warn("pruning activity log", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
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

// SweepSilent tells admins (event, Web Push, activity log) about tablets that have not been
// heard from for alerts.silentMinutes, and again when one comes back.
func (a *App) SweepSilent(ctx context.Context) error {
	after := time.Duration(a.Cfg.Alerts.SilentMinutes) * time.Minute
	silent, back, err := a.devices.SilentSweep(ctx, after, a.hub.Online)
	if err != nil {
		return err
	}
	tell := func(q devices.Quiet, action, title, body string) {
		_, _ = a.DB.ExecContext(ctx, `INSERT INTO audit_log (id, actor_kind, actor_id, action, target, details_json) VALUES (?, 'device', ?, ?, ?, json_object('lastSeen', ?))`,
			ids.New(), q.ID, action, q.ID, q.LastSeen)
		a.hub.Event(action, map[string]any{"id": q.ID, "name": q.Name, "lastSeenAt": q.LastSeen})
		if a.push != nil {
			go a.push.SendToRoles(context.WithoutCancel(ctx), push.Message{Title: title, Body: body, URL: "/devices", Tag: "silent-" + q.ID}, auth.RoleAdmin)
		}
	}
	for _, q := range silent {
		body := "Not heard from for " + ago(q.LastSeen) + ". It may be off, out of battery, offline, or the app was stopped."
		if q.Battery != nil {
			body += " Battery was " + strconv.Itoa(*q.Battery) + "%."
		}
		tell(q, "device.silent", q.Name+" has gone quiet", body)
	}
	for _, q := range back {
		tell(q, "device.back", q.Name+" is back", "It checked in again.")
	}
	return nil
}

// ago says how long ago an RFC 3339 time was, in minutes or hours.
func ago(at string) string {
	t, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		return "a while"
	}
	d := time.Since(t)
	if d < 2*time.Hour {
		return strconv.Itoa(int(d.Minutes())) + " minutes"
	}
	return strconv.Itoa(int(d.Hours())) + " hours"
}

// Close releases resources.
func (a *App) Close() error { return a.DB.Close() }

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

// consoleOrigin is scheme://host of the web console as the browser sees it.
func consoleOrigin(publicURL string, r *http.Request) string {
	if u, err := url.Parse(publicURL); err == nil && u.Scheme != "" && u.Host != "" {
		return u.Scheme + "://" + u.Host
	}
	scheme := "http"
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}
