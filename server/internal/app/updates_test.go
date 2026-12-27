package app

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Cerothen/themis/server/internal/release"
	"github.com/Cerothen/themis/server/internal/version"
)

func TestUpdates(t *testing.T) {
	old := version.Version
	version.Version = "s26.12.010000"
	defer func() { version.Version = old }()
	a, c := startWithAdmin(t)
	releases := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`[{"tag_name":"s26.12.020000","prerelease":true,"body":"New things"}]`))
	}))
	defer releases.Close()
	a.Deps.Updates.List = releases.URL

	var u struct {
		Current   string
		Available bool
		Latest    *struct{ Version, Notes string }
		Settings  struct {
			Mode          string
			Previews      bool
			IntervalHours int
		}
		Releases []obj
	}
	c.do("GET", "/api/v1/updates", nil, 200, &u)
	if u.Current != version.Version || u.Available || u.Settings.Mode != "notify" || u.Settings.IntervalHours != 24 {
		t.Fatalf("%+v", u)
	}
	c.do("POST", "/api/v1/updates/check", nil, 200, &u)
	a.notify.Wait()
	if !u.Available || u.Latest.Version != "s26.12.020000" || len(u.Releases) != 1 || count(t, a, `SELECT count(*) FROM audit_log WHERE action = 'server.update_found'`) != 1 {
		t.Fatalf("%+v", u)
	}
	c.do("PUT", "/api/v1/updates/settings", obj{"mode": "auto", "previews": false, "intervalHours": 12}, 200, &u)
	u.Latest = nil
	c.do("GET", "/api/v1/updates", nil, 200, &u)
	if u.Available || u.Settings.Mode != "auto" || u.Settings.IntervalHours != 12 {
		t.Errorf("without previews nothing is newer: %+v", u)
	}
	c.do("PUT", "/api/v1/updates/settings", obj{"mode": "sometimes", "previews": false, "intervalHours": 12}, 422, nil)
	var p struct{ Detail string }
	c.do("POST", "/api/v1/updates/install", obj{}, 409, &p)
	if !strings.Contains(p.Detail, "_") {
		t.Errorf("no code: %q", p.Detail)
	}
	if err := a.Deps.BeforeUpdate(t.Context()); err != nil || count(t, a, `SELECT count(*) FROM backup_run WHERE ok = 1`) != 1 {
		t.Error("a backup comes first", err)
	}
}

// A release's apps end up signed under Settings, Agents.
func TestLatestAgents(t *testing.T) {
	apk, err := os.ReadFile("testdata/agent.apk")
	if err != nil {
		t.Fatal(err)
	}
	info, err := release.Inspect("testdata/agent.apk")
	if err != nil {
		t.Fatal(err)
	}
	old := version.Version
	version.Version = "s" + strings.TrimLeft(info.VersionName, "d")
	defer func() { version.Version = old }()
	a, c := startWithAdmin(t)
	name := "themis-agent-" + version.Version + ".apk"
	mux := http.NewServeMux()
	releases := httptest.NewServer(mux)
	defer releases.Close()
	mux.HandleFunc("/list", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintf(w, `[{"tag_name":%q,"assets":[{"name":%q,"browser_download_url":"%s/app"},{"name":"checksums.txt","browser_download_url":"%[3]s/sums"}]}]`, version.Version, name, releases.URL)
	})
	mux.HandleFunc("/app", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(apk) })
	mux.HandleFunc("/sums", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintf(w, "%x  %s\n", sha256.Sum256(apk), name)
	})
	a.Deps.Updates.List = releases.URL + "/list"

	var u struct {
		Available bool
		Agents    struct {
			Version, Error     string
			Systems            []string
			Available, Running bool
		}
	}
	c.do("POST", "/api/v1/updates/agents", nil, 409, nil)
	c.do("POST", "/api/v1/updates/check", nil, 200, &u)
	if u.Available || !u.Agents.Available || len(u.Agents.Systems) != 1 || u.Agents.Systems[0] != "android" {
		t.Fatalf("%+v", u)
	}
	c.do("POST", "/api/v1/updates/agents", nil, 202, &u)
	for i := 0; u.Agents.Running && i < 200; i++ {
		time.Sleep(20 * time.Millisecond)
		c.do("GET", "/api/v1/updates", nil, 200, &u)
	}
	var list []obj
	c.do("GET", "/api/v1/agents", nil, 200, &list)
	if u.Agents.Available || u.Agents.Error != "" || len(list) != 1 || list[0]["isDefault"] != true || list[0]["signedBy"] == "" {
		t.Errorf("%+v %v", u.Agents, list)
	}
	if a.Deps.AgentsWanted(t.Context()) {
		t.Error("nothing was asked for")
	}
	a.Deps.WantAgents(t.Context(), true)
	if !a.Deps.AgentsWanted(t.Context()) {
		t.Error("forgotten")
	}
}
