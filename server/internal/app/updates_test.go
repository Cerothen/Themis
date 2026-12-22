package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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
