package app

import (
	"archive/zip"
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// opsAndReports covers notifications, uploads from a device, reports, agent
// packages, backups, health and a child's data.
func opsAndReports(t *testing.T, c, dc *client, base, child string) {
	t.Helper()
	hooks := make(chan string, 10)
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		hooks <- string(b)
	}))
	t.Cleanup(hook.Close)
	var target obj
	c.do("POST", "/api/v1/notify/targets", obj{"name": "Hook", "service": "http", "config": obj{"url": hook.URL, "headers": "Authorization: s3cret"},
		"events": []string{"time.requested"}, "enabled": true, "minUrgency": "low"}, 201, &target)
	h := c.do("GET", "/api/v1/notify/targets", nil, 200, nil)
	if strings.Contains(h.Get("X-Body"), "s3cret") {
		t.Fatal("notification secret returned")
	}
	c.do("POST", "/api/v1/notify/targets/"+target["id"].(string)+"/test", nil, 204, nil)
	<-hooks

	today := time.Now().UTC().Format(time.DateOnly)
	var res obj
	dc.do("POST", "/api/device/v1/events", obj{"events": []obj{
		{"type": "usage", "childId": child, "day": today, "package": "com.example.game", "seconds": 120},
		{"type": "web", "childId": child, "seq": 1, "url": "https://example.org/a"},
		{"type": "time_request", "childId": child, "minutes": 15},
		{"type": "usage", "childId": "someone-else", "day": today, "package": "x", "seconds": 1},
	}}, 200, &res)
	if res["accepted"] != float64(3) || res["rejected"] != float64(1) {
		t.Fatalf("events: %v", res)
	}
	select {
	case body := <-hooks:
		if !strings.Contains(body, "message") {
			t.Fatalf("webhook: %s", body)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("time request was not notified")
	}

	dc.do("PUT", "/api/device/v1/apps", obj{"apps": []obj{{"package": "com.example.game", "label": "Blocks", "launchable": true, "category": "game"}}}, 200, nil)
	for path, want := range map[string]string{"usage": `{"package":"com.example.game","label":"Blocks","category":"game","system":false,"seconds":120}`, "activity": "example.org", "learning": `"rounds":[]`} {
		h = c.do("GET", "/api/v1/reports/"+path+"?childId="+child, nil, 200, nil)
		if !strings.Contains(h.Get("X-Body"), want) {
			t.Fatalf("%s report: %s", path, h.Get("X-Body"))
		}
	}

	// The home screen counts apart, a preinstalled app with an icon doesn't; several children add up.
	second := newChild(c, "Second")
	dc.do("PUT", "/api/device/v1/apps", obj{"apps": []obj{
		{"package": "com.example.game", "label": "Blocks", "launchable": true, "category": "game"},
		{"package": "com.example.home", "label": "Home", "launchable": false, "system": true},
		{"package": "com.example.browser", "label": "Browser", "launchable": true, "system": true},
	}}, 200, nil)
	dc.do("POST", "/api/device/v1/events", obj{"events": []obj{
		{"type": "usage", "childId": child, "day": today, "package": "com.example.home", "seconds": 30},
		{"type": "usage", "childId": child, "day": today, "package": "com.example.browser", "seconds": 50},
	}}, 200, nil)
	type usage struct {
		Days []struct{ Seconds, SystemSeconds int64 }
		Apps []struct {
			Package string
			System  bool
		}
	}
	for _, query := range []string{"?childId=" + child, "?childId=" + child + "&childId=" + second} {
		var r usage
		c.do("GET", "/api/v1/reports/usage"+query, nil, 200, &r)
		if len(r.Days) != 1 || r.Days[0].Seconds != 200 || r.Days[0].SystemSeconds != 30 || len(r.Apps) != 3 {
			t.Fatalf("usage %s: %+v", query, r)
		}
		for _, a := range r.Apps {
			if a.System != (a.Package == "com.example.home") {
				t.Fatalf("system apps: %+v", r.Apps)
			}
		}
	}
	c.do("GET", "/api/v1/reports/usage", nil, 422, nil)
	c.do("DELETE", "/api/v1/children/"+second, nil, 200, nil)

	var buf bytes.Buffer
	m := multipart.NewWriter(&buf)
	_ = m.WriteField("os", "macos")
	_ = m.WriteField("version", "1.0")
	f, _ := m.CreateFormFile("file", "agent.pkg")
	_, _ = f.Write([]byte("installer"))
	_ = m.Close()
	req, _ := http.NewRequest("POST", base+"/api/v1/agents", &buf)
	req.Header.Set("Content-Type", m.FormDataContentType())
	up, err := c.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer up.Body.Close()
	if up.StatusCode != 201 {
		b, _ := io.ReadAll(up.Body)
		t.Fatalf("agent upload: %d %s", up.StatusCode, b)
	}
	anon := &client{t: t, base: base, http: &http.Client{}}
	h = anon.do("GET", "/app/macos", nil, 200, nil)
	if h.Get("X-Body") != "installer" {
		t.Fatal("wrong package served")
	}
	anon.do("GET", "/app/android", nil, 404, nil)

	c.do("PUT", "/api/v1/backups/settings", obj{"enabled": true, "frequency": "daily", "keep": 2, "includeMedia": false, "passphrase": "open sesame"}, 204, nil)
	var run obj
	c.do("POST", "/api/v1/backups/run", nil, 200, &run)
	if run["ok"] != true || !strings.HasSuffix(run["file"].(string), ".age") {
		t.Fatalf("backup: %v", run)
	}
	h = c.do("GET", "/api/v1/backups/"+run["id"].(string)+"/download", nil, 200, nil)
	if !strings.HasPrefix(h.Get("X-Body"), "age-encryption.org/") {
		t.Fatal("backup is not encrypted")
	}
	var extra, list obj
	c.do("POST", "/api/v1/backups/run", nil, 200, &extra)
	c.do("DELETE", "/api/v1/backups/"+extra["id"].(string), nil, 204, nil)
	c.do("DELETE", "/api/v1/backups/"+extra["id"].(string), nil, 404, nil)
	c.do("GET", "/api/v1/backups", nil, 200, &list)
	if runs := list["runs"].([]any); len(runs) != 1 || runs[0].(obj)["id"] != run["id"] {
		t.Fatalf("after deleting: %v", runs)
	}
	var health obj
	c.do("GET", "/api/v1/health", nil, 200, &health)
	if health["backupOverdue"] != false || health["children"] != float64(1) {
		t.Fatalf("health: %v", health)
	}

	h = c.do("GET", "/api/v1/children/"+child+"/export", nil, 200, nil)
	raw := h.Get("X-Body")
	if _, err := zip.NewReader(strings.NewReader(raw), int64(len(raw))); err != nil {
		t.Fatal("export:", err)
	}
	c.do("DELETE", "/api/v1/children/"+child+"/data", nil, 204, nil)
	h = c.do("GET", "/api/v1/reports/usage?childId="+child, nil, 200, nil)
	if strings.Contains(h.Get("X-Body"), "com.example.game") {
		t.Fatal("child data was not deleted")
	}
}
