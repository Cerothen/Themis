package core

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Cerothen/themis/agents/windows/api"
	"github.com/Cerothen/themis/agents/windows/rules"
)

func split3(k string) (a, b, c string) {
	p := strings.SplitN(k, "|", 3)
	return p[0], p[1], p[2]
}

// tell shows a notice to whoever sits here, in their language.
func (a *Agent) tell(title, body string, args ...int64) {
	a.mu.Lock()
	seat := a.seat
	a.mu.Unlock()
	if !seat.Active() {
		return
	}
	a.os.Notify(seat, a.pages.text(seat.Lang, title, args...), a.pages.text(seat.Lang, body, args...))
}

// --- Domain lists and pictures --------------------------------------------------------------------

func hex64(s string) bool { return len(s) == 64 && strings.Trim(s, "0123456789abcdef") == "" }

func (a *Agent) syncLists(ctx context.Context, r *rules.Bundle) error {
	want := map[string]bool{}
	all := append([]rules.Child{r.NoChild}, r.Children...)
	for _, c := range all {
		for _, v := range c.Variants {
			all = append(all, c.During(v.Active))
		}
	}
	for _, c := range all {
		for _, d := range c.Domains {
			for _, h := range d.Lists {
				if hex64(h) {
					want[h] = true
				}
			}
		}
	}
	var errs []error
	for h := range want {
		path := a.path("lists", h)
		if _, err := os.Stat(path); err == nil {
			continue
		}
		var b strings.Builder
		if err := a.Client.List(ctx, h, &b); err != nil {
			errs = append(errs, err)
			continue
		}
		if err := writeFile(path, []byte(b.String())); err != nil {
			errs = append(errs, err)
		}
		a.mu.Lock()
		a.filter = nil
		a.mu.Unlock()
	}
	a.sweep("lists", want)
	return errors.Join(errs...)
}

// sweep deletes files nothing refers to any more.
func (a *Agent) sweep(dir string, keep map[string]bool) {
	entries, _ := os.ReadDir(a.path(dir))
	for _, e := range entries {
		if !keep[e.Name()] {
			_ = os.RemoveAll(a.path(dir, e.Name()))
		}
	}
}

func (a *Agent) list(hash string) []string {
	f, err := os.Open(a.path("lists", hash))
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []string
	for s := bufio.NewScanner(f); s.Scan(); {
		if t := strings.TrimSpace(s.Text()); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// syncAvatars keeps the pictures of children, games and the server's look, each named by its hash.
func (a *Agent) syncAvatars(ctx context.Context, r *rules.Bundle) error {
	want := map[string]bool{}
	var errs []error
	keep := func(hash string, get func() ([]byte, error)) {
		if !hex64(hash) {
			return
		}
		want[hash] = true
		if _, err := os.Stat(a.path("avatars", hash)); err == nil {
			return
		}
		png, err := get()
		if err == nil {
			err = writeFile(a.path("avatars", hash), png)
		}
		if err != nil && !api.IsCode(err, 404) {
			errs = append(errs, err)
		}
	}
	for _, c := range r.Children {
		keep(c.Avatar, func() ([]byte, error) { return a.Client.Avatar(ctx, c.ID) })
	}
	for _, g := range r.CustomGames {
		keep(g.Preview, func() ([]byte, error) { return a.Client.GamePreview(ctx, g.ID) })
	}
	if b := r.Device.Branding; b != nil {
		keep(b.Logo, func() ([]byte, error) { return a.Client.Logo(ctx) })
		keep(b.Wordmark, func() ([]byte, error) { return a.Client.BrandPicture(ctx, "wordmark") })
		keep(b.Picture, func() ([]byte, error) { return a.Client.BrandPicture(ctx, "background") })
	}
	a.sweep("avatars", want)
	return errors.Join(errs...)
}

// --- Apps ----------------------------------------------------------------------------------------

// stateOf is why an app doesn't open here now, or "".
func (a *Agent) stateOf(x App) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	p := a.policy()
	if !a.pausedNow(p) {
		for id := range a.s.Suspended {
			if x.Matches(id) {
				return "suspended"
			}
		}
	}
	if p != nil && !p.Paused && a.blocks(p, x.App) != "" {
		return "blocked"
	}
	return ""
}

// reportApps sends the list of installed apps when it changed.
func (a *Agent) reportApps(ctx context.Context) error {
	apps, err := a.os.Apps()
	if err != nil {
		return err
	}
	byID := map[string]App{}
	for _, x := range apps {
		if _, ok := byID[x.ID()]; !ok || x.Launchable {
			byID[x.ID()] = x
		}
	}
	list := []api.InstalledApp{}
	for id, x := range byID {
		list = append(list, api.InstalledApp{Package: id, Label: cut(x.Label, 200), Version: cut(x.Version, 100), System: x.System || x.Essential, Launchable: x.Launchable, State: a.stateOf(x)})
	}
	slices.SortFunc(list, func(a, b api.InstalledApp) int { return strings.Compare(a.Package, b.Package) })
	hash := api.SHA256([]byte(fmt.Sprint(list)))
	a.mu.Lock()
	a.apps = byID
	same := a.s.AppsHash == hash
	a.mu.Unlock()
	if same {
		return nil
	}
	missing, err := a.Client.PutApps(ctx, list)
	if err != nil {
		return err
	}
	for _, id := range missing[:min(len(missing), 300)] {
		if png := a.os.Icon(id); len(png) > 0 && len(png) <= 64<<10 {
			if err := a.Client.PutIcon(ctx, id, png); err != nil {
				a.log.Debug("icon not sent", "app", id, "err", err)
			}
		}
	}
	a.mu.Lock()
	a.s.AppsHash, a.dirty = hash, true
	a.mu.Unlock()
	return nil
}

func cut(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// --- Updates --------------------------------------------------------------------------------------

var updating sync.Mutex

// bare is a version without its letter: builds from before Windows had one of its own start with a d.
func bare(v string) string { return strings.TrimLeft(v, "dwim") }

// update installs the version the server offers when it is newer, or with force also when a parent
// asked for exactly this one.
func (a *Agent) update(ctx context.Context, force bool) (string, error) {
	if !updating.TryLock() {
		return "An update is being installed already", nil
	}
	defer updating.Unlock()
	r, err := a.Client.Latest(ctx)
	if err != nil {
		return "", err
	}
	if r == nil {
		if force {
			return "", errors.New("the server has no Windows app to install")
		}
		return "", nil
	}
	if r.Version == Version || !force && bare(r.Version) < bare(Version) {
		return "Already up to date (" + Version + ")", nil
	}
	path := a.path("update.exe")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o700)
	if err != nil {
		return "", err
	}
	err = a.Client.Package(ctx, f)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return "", err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if api.SHA256(b) != r.SHA256 {
		_ = os.Remove(path)
		return "", errors.New("the download is damaged")
	}
	a.log.Info("installing an update", "version", r.Version)
	a.save(true)
	// The new version starts a moment later, so the answer to the server still gets out.
	go func() {
		time.Sleep(3 * time.Second)
		if err := a.os.Update(path, r); err != nil {
			a.log.Error("the update failed", "err", err)
		}
	}()
	return "Installing " + r.Version, nil
}
