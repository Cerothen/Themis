//go:build !windows

package updater

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Cerothen/themis/server/internal/version"
)

const (
	older   = "s26.11.302359"
	current = "s26.12.010000"
	next    = "s26.12.020000"
	preview = "s26.12.030000"
)

// github is a pretended release page. Each release's program is a script that says its version.
type github struct {
	*httptest.Server
	files  map[string][]byte
	status int
}

func program26(says string) []byte {
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	tw := tar.NewWriter(gz)
	script := "#!/bin/sh\necho '" + says + " (commit x)'\n"
	_ = tw.WriteHeader(&tar.Header{Name: "./themis", Mode: 0o755, Size: int64(len(script)), Typeflag: tar.TypeReg})
	_, _ = tw.Write([]byte(script))
	_ = tw.Close()
	_ = gz.Close()
	return b.Bytes()
}

func pretend(t *testing.T) *github {
	t.Helper()
	old := version.Version
	version.Version, owner = current, uint32(os.Getuid())
	g := &github{files: map[string][]byte{}, status: 200}
	t.Cleanup(func() { version.Version, owner = old, 0 })
	mux := http.NewServeMux()
	mux.HandleFunc("/releases", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(g.status)
		var list []map[string]any
		for _, v := range []string{older, preview, current, next, "v1.0", "d26.12.040000"} {
			var assets []map[string]any
			for _, n := range []string{archiveName(v, runtime.GOOS, runtime.GOARCH), sumsName, agentName(v, ".apk"), agentName(v, ".exe")} {
				assets = append(assets, map[string]any{"name": n, "browser_download_url": g.URL + "/" + v + "/" + n})
			}
			list = append(list, map[string]any{"tag_name": v, "prerelease": v == preview, "assets": assets, "body": "Notes of " + v})
		}
		_ = json.NewEncoder(w).Encode(list)
	})
	mux.HandleFunc("/{version}/{file}", func(w http.ResponseWriter, r *http.Request) {
		b, ok := g.files[r.PathValue("version")+"/"+r.PathValue("file")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(b)
	})
	g.Server = httptest.NewServer(mux)
	t.Cleanup(g.Close)
	for _, v := range []string{older, current, next, preview} {
		g.put(v, program26(v))
	}
	return g
}

func (g *github) put(v string, b []byte) {
	n := archiveName(v, runtime.GOOS, runtime.GOARCH)
	g.files[v+"/"+n] = b
	g.files[v+"/"+sumsName] = []byte(fmt.Sprintf("%x  other.zip\n%x  %s\n", sha256.Sum256(nil), sha256.Sum256(b), n))
}

func manager(t *testing.T, g *github, s *Settings) (*Manager, chan bool) {
	t.Helper()
	exe := filepath.Join(t.TempDir(), "themis")
	if err := os.WriteFile(exe, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	restarted := make(chan bool, 1)
	m := New(g.URL+"/releases", exe, g.Client())
	m.st.Install = Install{How: BySelf, Exe: exe} // tests may run in a container
	m.Settings = func(context.Context) Settings { return *s }
	m.Restart = func() { restarted <- true }
	return m, restarted
}

func settled(t *testing.T, m *Manager) State {
	t.Helper()
	for range 500 {
		if st := m.State(); st.Installing == "" {
			return st
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("still installing")
	return State{}
}

func TestFindsAndInstalls(t *testing.T) {
	g := pretend(t)
	s := Settings{Mode: "notify", IntervalHours: 24}
	m, restarted := manager(t, g, &s)
	var told []string
	m.Found = func(_ context.Context, r Release) { told = append(told, r.Version) }
	st := m.Check(t.Context())
	if !st.Available || st.Latest.Version != next || st.Latest.Notes != "Notes of "+next || len(m.Releases()) != 4 {
		t.Fatalf("%+v", st)
	}
	m.Check(t.Context())
	s.Previews = true
	m.SettingsChanged(s)
	if v := m.State().Latest.Version; v != preview {
		t.Error("with previews:", v)
	}
	m.Check(t.Context())
	if strings.Join(told, " ") != next+" "+preview {
		t.Error("told", told)
	}

	backups := 0
	m.Before = func(context.Context) error { backups++; return nil }
	for v, want := range map[string]error{older: ErrOlder, current: ErrNewest, "s99.01.010000": ErrNewest} {
		if _, err := m.Start(t.Context(), v, false); !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", v, err, want)
		}
	}
	if v, err := m.Start(t.Context(), next, false); err != nil || v != next {
		t.Fatal(v, err)
	}
	if _, err := m.Start(t.Context(), "", false); !errors.Is(err, ErrBusy) {
		t.Error("two at once:", err)
	}
	<-restarted
	exe := m.State().Install.Exe
	if b, _ := os.ReadFile(exe); !strings.Contains(string(b), next) || backups != 1 {
		t.Errorf("%s, %d backups", b, backups)
	}
	if b, _ := os.ReadFile(exe + ".old"); string(b) != "old" {
		t.Error("the old program must stay until the next start")
	}
	Cleanup(exe)
	if exists(exe + ".old") {
		t.Error("left over")
	}
}

func TestRefusesBadDownloads(t *testing.T) {
	g := pretend(t)
	s := Settings{Mode: "notify", IntervalHours: 24}
	m, _ := manager(t, g, &s)
	m.Check(t.Context())
	name := next + "/" + archiveName(next, runtime.GOOS, runtime.GOARCH)
	for want, spoil := range map[string]func(){
		"checksum":     func() { g.files[name] = program26(preview) },
		"not " + next:  func() { g.put(next, program26(preview)) },
		"backup":       func() { m.Before = func(context.Context) error { return errors.New("disk full") } },
		"doesn't run":  func() { g.put(next, bytes.Clone(broken())) },
		"no checksum ": func() { g.files[next+"/"+sumsName] = nil },
	} {
		m.Before = nil
		g.put(next, program26(next))
		spoil()
		if _, err := m.Start(t.Context(), "", false); err != nil {
			t.Fatal(err)
		}
		if st := settled(t, m); !strings.Contains(st.InstallError, want) {
			t.Errorf("want %q, got %q", want, st.InstallError)
		}
		if b, _ := os.ReadFile(m.State().Install.Exe); string(b) != "old" {
			t.Errorf("%s: the program was touched", want)
		}
	}
	g.status = 404
	if st := m.Check(t.Context()); !strings.HasPrefix(st.CheckError, "no_releases") || !st.Available {
		t.Errorf("private repository: %+v", st)
	}
	if _, err := get(t.Context(), g.Client(), "http://example.com/x", 1); err == nil || !strings.Contains(err.Error(), "https") {
		t.Error("plain http:", err)
	}
}

func broken() []byte {
	b := program26("x")
	var out bytes.Buffer
	gz := gzip.NewWriter(&out)
	tw := tar.NewWriter(gz)
	_ = tw.WriteHeader(&tar.Header{Name: "themis", Mode: 0o755, Size: int64(len(b)), Typeflag: tar.TypeReg})
	_, _ = tw.Write(b)
	_ = tw.Close()
	_ = gz.Close()
	return out.Bytes()
}

func TestSchedule(t *testing.T) {
	g := pretend(t)
	s := Settings{Mode: "off", IntervalHours: 2}
	m, restarted := manager(t, g, &s)
	at := func(d time.Duration) State { m.Tick(t.Context(), m.started.Add(d)); return m.State() }
	if at(time.Hour).CheckedAt != nil {
		t.Error("off means off")
	}
	s.Mode = "auto"
	if at(time.Minute).CheckedAt != nil {
		t.Error("too early")
	}
	g.put(next, []byte("rubbish"))
	at(time.Hour)
	if st := settled(t, m); st.CheckedAt == nil || st.InstallError == "" {
		t.Fatalf("%+v", st)
	}
	first := *m.State().CheckedAt
	g.put(next, program26(next))
	if st := at(90 * time.Minute); st.Installing != "" || !st.CheckedAt.Equal(first) {
		t.Error("a failed version must not be tried again by itself, nor the list read too soon")
	}
	if at(3 * time.Hour).CheckedAt.Equal(first) {
		t.Error("the next check is due")
	}
	s.Previews = true
	m.SettingsChanged(s)
	at(3*time.Hour + time.Minute)
	<-restarted
}

func TestHelper(t *testing.T) {
	g := pretend(t)
	s := Settings{Mode: "notify", IntervalHours: 24}
	m, _ := manager(t, g, &s)
	m.Spool, m.Status, m.Patience = t.TempDir(), filepath.Join(t.TempDir(), "status"), 2*time.Second
	if err := os.Chmod(m.Spool, 0o770); err != nil {
		t.Fatal(err)
	}
	m.st.Install.How = ByHelper
	m.Check(t.Context())
	start := func() {
		t.Helper()
		if _, err := m.Start(t.Context(), "", false); err != nil {
			t.Fatal(err)
		}
	}
	take := func() (v string) {
		for range 100 {
			var err error
			if v, err = Requested(m.Spool); err != nil || v != "" {
				return v
			}
			time.Sleep(10 * time.Millisecond)
		}
		return ""
	}
	start()
	if v := take(); v != next {
		t.Fatalf("asked for %q", v)
	}
	if err := Report(m.Status, Outcome{Version: next, Error: "no space", At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if st := settled(t, m); st.InstallError != "no space" {
		t.Errorf("%+v", st)
	}
	start()
	if take(); !strings.Contains(settled(t, m).InstallError, "did not finish") {
		t.Errorf("%+v", m.State())
	}

	// The folder is writable by the service, so whatever lies there is suspect.
	p := filepath.Join(m.Spool, requestFile)
	secret := filepath.Join(t.TempDir(), "secret")
	_ = os.WriteFile(secret, []byte(next), 0o600)
	for name, lay := range map[string]func() error{
		"link":    func() error { return os.Symlink(secret, p) },
		"folder":  func() error { return os.Mkdir(p, 0o755) },
		"command": func() error { return os.WriteFile(p, []byte("s26; rm -rf /"), 0o600) },
		"long":    func() error { return os.WriteFile(p, []byte(next+strings.Repeat(" ", 100)+"x"), 0o600) },
	} {
		if err := lay(); err != nil {
			t.Fatal(err)
		}
		v, err := Requested(m.Spool)
		if name != "long" && (err == nil || v != "") {
			t.Errorf("%s: accepted %q", name, v)
		}
		if _, err := os.Lstat(p); err == nil {
			t.Errorf("%s: still there", name)
		}
	}
	if !exists(secret) {
		t.Error("followed the link")
	}
	if err := os.Chmod(m.Spool, 0o777); err != nil {
		t.Fatal(err)
	}
	if _, err := Requested(m.Spool); err == nil || helperReady(m.Spool) {
		t.Error("a folder everyone can write to is not trusted")
	}
}

// shelf keeps the apps for devices in a test.
type shelf struct {
	have, got map[string]string
	fail      error
}

func (s *shelf) Newest(_ context.Context, system string) (string, error) { return s.have[system], nil }

func (s *shelf) Take(_ context.Context, system string, app []byte) error {
	if s.fail != nil {
		return s.fail
	}
	s.got[system] = string(app)
	s.have[system] = "x" + strings.TrimPrefix(string(app), "app s")
	return nil
}

func TestAgents(t *testing.T) {
	g := pretend(t)
	s := Settings{Mode: "auto", IntervalHours: 24}
	m, restarted := manager(t, g, &s)
	store := &shelf{have: map[string]string{"android": "d26.11.010000", "windows": "w" + current[1:]}, got: map[string]string{}}
	wanted := false
	m.Apps, m.Want, m.Wanted = store, func(_ context.Context, on bool) { wanted = on }, func(context.Context) bool { return wanted }
	for _, v := range []string{current, next} {
		for _, ext := range []string{".apk", ".exe"} {
			b := []byte("app " + v)
			g.files[v+"/"+agentName(v, ext)] = b
			g.files[v+"/"+sumsName] = fmt.Appendf(g.files[v+"/"+sumsName], "%x  %s\n", sha256.Sum256(b), agentName(v, ext))
		}
	}
	idle := func() AgentState {
		t.Helper()
		for range 500 {
			if a := m.Agents(t.Context()); !a.Running {
				return a
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("still fetching")
		return AgentState{}
	}
	at := func(d time.Duration) { m.Tick(t.Context(), m.started.Add(d)) }

	// Only the Android app is older than this server's release; a newer server isn't needed for it.
	if err := m.GetAgents(t.Context()); !errors.Is(err, ErrNewest) {
		t.Error("before a check:", err)
	}
	m.Check(t.Context())
	if a := idle(); !a.Available || a.Version != current || strings.Join(a.Systems, " ") != "android" {
		t.Fatalf("%+v", a)
	}
	store.fail = errors.New("disk full")
	if err := m.GetAgents(t.Context()); err != nil {
		t.Fatal(err)
	}
	if a := idle(); !strings.Contains(a.Error, "disk full") || !a.Available {
		t.Errorf("%+v", a)
	}
	store.fail = nil

	// The update comes first, and the apps of the new version follow it.
	s.Agents = true
	at(time.Hour)
	<-restarted
	if !wanted || len(store.got) != 0 {
		t.Fatal("the apps must wait for the new server", wanted, store.got)
	}
	version.Version = next
	m, _ = manager(t, g, &s)
	m.Apps, m.Want, m.Wanted = store, func(_ context.Context, on bool) { wanted = on }, func(context.Context) bool { return wanted }
	s.Mode, s.Agents = "off", false // asked for with the update, so the settings don't matter
	at(time.Minute)
	if a := idle(); a.Available || a.Error != "" || wanted || store.got["android"] != "app "+next || store.got["windows"] != "app "+next {
		t.Errorf("%+v %v %v", a, wanted, store.got)
	}

	// Only the agents are newer: told once, or fetched by itself.
	store.have["windows"], store.got = "w26.11.010000", map[string]string{}
	told := 0
	m.AgentsFound = func(context.Context, string) { told++ }
	s.Mode = "notify"
	at(time.Hour)
	if told != 0 {
		t.Error("nobody asked for agents")
	}
	s.Agents, m.triedAgents = true, ""
	at(time.Hour)
	at(2 * time.Hour)
	if told != 1 || len(store.got) != 0 {
		t.Error("told", told, store.got)
	}
	s.Mode, m.triedAgents = "auto", ""
	at(3 * time.Hour)
	if a := idle(); a.Available || store.got["windows"] != "app "+next {
		t.Errorf("%+v %v", a, store.got)
	}

	// Without a release that has them there is nothing to offer.
	version.Version = "s26.01.010000"
	m, _ = manager(t, g, &s)
	m.Apps = store
	m.Check(t.Context())
	if a := idle(); a.Available || a.Version != "" {
		t.Errorf("%+v", a)
	}
}
