package app

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	v1 "github.com/Cerothen/themis/server/internal/api/v1"
)

func (c *client) raw(method, path, contentType string, body []byte, want int) []byte {
	c.t.Helper()
	req, _ := http.NewRequest(method, c.base+path, bytes.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if res.StatusCode != want {
		c.t.Fatalf("%s %s: %d, want %d: %.300s", method, path, res.StatusCode, want, b)
	}
	return b
}

// agentAPI covers what the agent uploads and what parents see of it.
func agentAPI(t *testing.T, a *App, c, dc *client, child, dev string) {
	t.Helper()
	const d, v = "/api/device/v1", "/api/v1"
	ctx := context.Background()
	at := time.Now().UTC().Format(time.RFC3339)
	child0 := func() obj {
		var s obj
		dc.do("GET", d+"/shared", nil, 200, &s)
		return s["children"].([]any)[0].(obj)
	}
	before := child0()["bankSeconds"].(float64)

	// The ledger is idempotent by seq and feeds the bank.
	led := obj{"entries": []obj{{"seq": 1, "childId": child, "kind": "earned", "seconds": 300, "ref": "s/0/2026-12-21", "at": at},
		{"seq": 2, "childId": child, "kind": "bank_spent", "seconds": 100, "ref": "s/0/2026-12-21", "at": at}, {"seq": 3, "childId": "other", "kind": "used", "seconds": 5, "at": at}}}
	var res obj
	dc.do("POST", d+"/ledger", led, 200, &res)
	if res["accepted"].(float64) != 2 || res["rejected"].(float64) != 1 {
		t.Fatalf("ledger: %v", res)
	}
	dc.do("POST", d+"/ledger", led, 200, nil)
	if got := child0()["bankSeconds"].(float64); got != before+200 {
		t.Fatalf("bank = %v, want %v", got, before+200)
	}
	c.do("POST", v+"/children/"+child+"/time", obj{"seconds": -80000, "target": "bank"}, 204, nil)
	var ct obj
	c.do("GET", v+"/children/"+child+"/time", nil, 200, &ct)
	if ct["bankSeconds"].(float64) != 0 {
		t.Fatalf("bank after taking everything: %v", ct)
	}
	// Late in the day the request approved before has opened a window of its own.
	if _, err := a.DB.Exec(`DELETE FROM temp_window`); err != nil {
		t.Fatal(err)
	}
	// In a limited window a grant names the window, so every device counts it once.
	dc.do("PUT", d+"/temp-windows", obj{"id": "local-temp-1", "childId": child, "mode": "time_limited", "limitMinutes": 10, "startsAt": time.Now().Add(-time.Minute).UTC().Format(time.RFC3339),
		"endsAt": time.Now().Add(time.Hour).UTC().Format(time.RFC3339)}, 204, nil)
	c.do("POST", v+"/children/"+child+"/time", obj{"seconds": 120, "target": "now"}, 204, nil)
	found := false
	for _, l := range child0()["ledger"].([]any) {
		found = found || (l.(obj)["ref"] == "temp/local-temp-1" && l.(obj)["kind"] == "granted" && l.(obj)["seconds"].(float64) == 120)
	}
	if !found {
		t.Fatal("grant missing from the shared state")
	}
	// A new temporary window replaces the one that runs, on the dashboard too.
	when := func(d time.Duration) string { return time.Now().Add(d).UTC().Format(time.RFC3339) }
	var later obj
	c.do("POST", v+"/children/"+child+"/temp-windows", obj{"mode": "no_access", "limitMinutes": 0, "earningAllowed": false, "allowBank": false, "startsAt": when(-time.Second), "endsAt": when(5 * time.Minute)}, 201, &later)
	var seg obj
	c.do("GET", v+"/children/"+child+"/time", nil, 200, &seg)
	var live struct{ Children []obj }
	c.do("GET", v+"/live", nil, 200, &live)
	if i := slices.IndexFunc(live.Children, func(x obj) bool { return x["id"] == child }); seg["mode"] != "no_access" || i < 0 || live.Children[i]["tempMode"] != "no_access" {
		t.Errorf("the window started last must win: %v, %v", seg, live.Children)
	}
	windows := func(want ...string) []obj {
		t.Helper()
		var list []obj
		c.do("GET", v+"/children/"+child+"/temp-windows", nil, 200, &list)
		var got []string
		for _, w := range list {
			got = append(got, w["mode"].(string))
		}
		if !slices.Equal(got, want) {
			t.Errorf("temporary windows: %v, want %v", got, want)
		}
		return list
	}
	windows("no_access")
	// One a device started before it, but tells only now, was replaced too.
	dc.do("PUT", d+"/temp-windows", obj{"id": "local-temp-2", "childId": child, "mode": "pause", "startsAt": when(-time.Minute), "endsAt": when(time.Hour)}, 204, nil)
	windows("no_access")
	// Extra time takes its place. Less of it doesn't shorten what is open already, more does more.
	give := func(seconds int) {
		c.do("POST", v+"/children/"+child+"/time", obj{"seconds": seconds, "target": "now"}, 204, nil)
	}
	give(600)
	first := windows("unlimited")
	give(60)
	if again := windows("unlimited"); again[0]["endsAt"] != first[0]["endsAt"] {
		t.Errorf("shortened: %v, %v", first, again)
	}
	give(1200)
	longer := windows("unlimited")
	if longer[0]["endsAt"].(string) <= first[0]["endsAt"].(string) {
		t.Errorf("not longer: %v, %v", first, longer)
	}
	// One planned for later leaves the time before it alone.
	c.do("POST", v+"/children/"+child+"/temp-windows", obj{"mode": "no_access", "limitMinutes": 0, "earningAllowed": false, "allowBank": false, "startsAt": when(10 * time.Minute), "endsAt": when(time.Hour)}, 201, &later)
	windows("unlimited", "no_access")
	// One started on a device replaces all it overlaps that began before.
	dc.do("PUT", d+"/temp-windows", obj{"id": "local-temp-3", "childId": child, "mode": "pause", "startsAt": when(time.Second), "endsAt": when(5 * time.Minute)}, 204, nil)
	windows("pause", "no_access")
	c.do("DELETE", v+"/children/"+child+"/temp-windows/"+later["id"].(string), nil, 204, nil)
	dc.do("DELETE", d+"/temp-windows/local-temp-3", nil, 204, nil)
	windows()
	// Nothing is allowed outside windows for this.
	var had, closed string
	if err := a.DB.QueryRow(`SELECT policy_id FROM policy_link WHERE child_id = ?`, child).Scan(&had); err != nil {
		t.Fatal(err)
	}
	closed = createdID(c, v+"/policies", obj{"name": "Closed", "kind": "child", "settings": obj{"time.outside_windows": "no_access"}, "items": []obj{}})
	c.do("PUT", v+"/children/"+child+"/policies", obj{"policyIds": []string{closed}}, 200, nil)
	// Time granted in a limited window goes on after its end, and more of it makes that longer.
	c.do("POST", v+"/children/"+child+"/temp-windows", obj{"mode": "time_limited", "limitMinutes": 5, "earningAllowed": false, "allowBank": false, "startsAt": when(-10 * time.Minute), "endsAt": when(2 * time.Second)}, 201, &later)
	c.do("POST", v+"/children/"+child+"/time", obj{"seconds": 600, "target": "now"}, 204, nil)
	time.Sleep(2100 * time.Millisecond)
	c.do("GET", v+"/children/"+child+"/time", nil, 200, &seg)
	if seg["mode"] != "time_limited" {
		t.Errorf("granted time must outlast its window: %v", seg)
	}
	left := func(want ...string) {
		t.Helper()
		b := c.raw("GET", v+"/live", "", nil, 200)
		for _, w := range want {
			if !bytes.Contains(b, []byte(w)) {
				t.Errorf("the dashboard lacks %s: %s", w, b)
			}
		}
	}
	left(`"access":"time_limited","leftSeconds":600,"usedSeconds":0`)
	c.do("POST", v+"/children/"+child+"/time", obj{"seconds": 60, "target": "now"}, 204, nil)
	var n int
	if err := a.DB.QueryRow(`SELECT sum(seconds) FROM time_ledger WHERE window_ref = ? AND kind = 'granted'`, "temp/"+later["id"].(string)).Scan(&n); err != nil || n != 660 {
		t.Errorf("more time while granted time runs: %d %v", n, err)
	}
	c.do("DELETE", v+"/children/"+child+"/temp-windows/"+later["id"].(string), nil, 204, nil)
	left(`"access":"no_access"`)
	c.do("PUT", v+"/children/"+child+"/policies", obj{"policyIds": []string{had}}, 200, nil)

	// Now, apps, icons.
	dc.do("PUT", d+"/now", obj{"childId": child, "state": "limited", "remainingSeconds": 60, "bankedSeconds": 40, "usedSeconds": 90, "volumeMax": 40, "headphones": true, "package": "com.example.game"}, 204, nil)
	if b := c.raw("GET", v+"/live", "", nil, 200); !bytes.Contains(b, []byte(`"bankedSeconds":40,"usedSeconds":90`)) || !bytes.Contains(b, []byte(`"volumeMax":40,"headphones":true`)) || !bytes.Contains(b, []byte(`"usualSeconds":0`)) {
		t.Errorf("the dashboard doesn't know about banked and used time: %s", b)
	}
	// A locked computer doesn't tell its volume: the last one stays.
	dc.do("PUT", d+"/now", obj{"state": "screen_off"}, 204, nil)
	if b := c.raw("GET", v+"/live", "", nil, 200); !bytes.Contains(b, []byte(`"volumeMax":40,"headphones":true`)) {
		t.Errorf("the limit of the volume was forgotten: %s", b)
	}
	// What is usual is the average of the days with any use, without today and what is long ago.
	today := time.Now()
	for days, n := range map[int]int{0: 9000, 1: 600, 3: 1200, 9: 9000} {
		if _, err := a.DB.Exec(`INSERT INTO usage_daily (device_id, child_id, day, package_name, seconds) VALUES (?, ?, ?, 'com.example.usual', ?)`, dev, child, today.AddDate(0, 0, -days).Format(time.DateOnly), n); err != nil {
			t.Fatal(err)
		}
	}
	if b := c.raw("GET", v+"/live", "", nil, 200); !bytes.Contains(b, []byte(`"usualSeconds":900`)) {
		t.Errorf("the usual day should be 900 s: %s", b)
	}
	if _, err := a.DB.Exec(`DELETE FROM usage_daily WHERE package_name = 'com.example.usual'`); err != nil {
		t.Fatal(err)
	}
	var apps obj
	dc.do("PUT", d+"/apps", obj{"apps": []obj{{"package": "com.example.game", "label": "Game", "launchable": true}}}, 200, &apps)
	if len(apps["missingIcons"].([]any)) != 1 {
		t.Fatalf("missing icons: %v", apps)
	}
	var pic bytes.Buffer
	_ = png.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 96, 96)))
	dc.raw("PUT", d+"/apps/com.example.game/icon", "image/png", pic.Bytes(), 204)
	c.raw("GET", v+"/apps/com.example.game/icon", "", nil, 200)
	c.do("GET", v+"/devices/"+dev+"/apps", nil, 200, nil)
	c.do("GET", v+"/apps", nil, 200, nil)

	// Picture, sign-in, tunnel.
	c.raw("PUT", v+"/children/"+child+"/avatar", "application/octet-stream", pic.Bytes(), 204)
	dc.raw("GET", d+"/children/"+child+"/avatar", "", nil, 200)
	dc.raw("GET", d+"/children/nobody/avatar", "", nil, 404)
	dc.do("PUT", d+"/children/"+child+"/credential", obj{"kind": "pin", "hash": "1234"}, 422, nil)
	dc.do("PUT", d+"/children/"+child+"/credential", obj{"kind": "pin", "hash": "pbkdf2-sha256$1000$aaaa$bbbb"}, 204, nil)
	// A device whose copy is old asks the server, five wrong tries a minute.
	hash, _ := v1.HashCredential("2580")
	dc.do("PUT", d+"/children/"+child+"/credential", obj{"kind": "pin", "hash": hash}, 204, nil)
	try := func(kid, secret string, code int, ok any) {
		t.Helper()
		var out obj
		dc.do("POST", d+"/sign-in/check", obj{"childId": kid, "secret": secret}, code, &out)
		if out["ok"] != ok {
			t.Fatalf("%q of %q: %v", secret, kid, out)
		}
	}
	try("nobody", "2580", 404, nil)
	for range 6 {
		try(child, "2580", 200, true) // right ones don't count
	}
	for range 4 {
		try(child, "1111", 200, false)
	}
	try("", "2580", 200, false) // the device PIN is another one
	try(child, "2580", 429, nil)
	c.do("PUT", v+"/devices/"+dev+"/wireguard", obj{"config": "nonsense"}, 422, nil)
	c.do("PUT", v+"/devices/"+dev+"/wireguard", obj{"config": "[Interface]\nPrivateKey = x\n[Peer]\nPublicKey = y"}, 200, nil)
	var b obj
	dc.do("GET", d+"/bundle", nil, 200, &b)
	bc := b["children"].([]any)[0].(obj)
	if b["device"].(obj)["wireguard"] == nil || b["device"].(obj)["retention"].(obj)["screenshots"].(float64) != 30 || bc["avatar"] == nil ||
		bc["credential"].(obj)["kind"] != "pin" {
		t.Fatalf("bundle lacks device extras: %v", b["device"])
	}

	// Screenshot and live screen.
	var shot obj
	if err := jsonInto(dc.raw("POST", d+"/screenshots", "image/png", pic.Bytes(), 201), &shot); err != nil {
		t.Fatal(err)
	}
	c.raw("GET", v+"/screenshots/"+shot["id"].(string), "", nil, 200)
	c.do("DELETE", v+"/screenshots/"+shot["id"].(string), nil, 204, nil)
	c.raw("GET", v+"/devices/"+dev+"/live", "", nil, 404)
	dc.raw("POST", d+"/live/frame", "image/jpeg", []byte("jpeg"), 200)
	c.raw("GET", v+"/devices/"+dev+"/live", "", nil, 200)
	c.do("POST", v+"/devices/"+dev+"/live/input", obj{"kind": "tap", "x": 0.5, "y": 0.5}, 409, nil) // not connected
	dc.do("DELETE", d+"/live/frame", nil, 204, nil)

	// A custom game becomes a mini-game and travels in the bundle once a child can play it.
	c.raw("POST", v+"/custom-games", "application/octet-stream", tarDir(t, "../../../docs/examples/custom-game/hop"), 201)
	var gl []obj
	c.do("GET", v+"/custom-games", nil, 200, &gl)
	gl = slices.DeleteFunc(gl, func(g obj) bool { return g["builtin"].(bool) })
	id := gl[0]["id"].(string)
	ver := gl[0]["versions"].([]any)[0].(obj)["version"].(string)
	var kind string
	if err := a.DB.QueryRowContext(ctx, `SELECT type FROM game WHERE key = ?`, "custom:"+id).Scan(&kind); err != nil || kind != "custom" {
		t.Fatal("no game row for the upload", err)
	}
	dc.raw("GET", d+"/custom-games/"+id+"/versions/"+ver+"/package", "", nil, 200)
	var none, states = obj{}, []obj{}
	dc.do("GET", d+"/custom-games/"+id+"/state?childId="+child, nil, 200, &none) // nothing yet is no error: apps ask for every game
	if none["state"] != "{}" || none["updatedAt"] != "1970-01-01T00:00:00.000Z" {
		t.Errorf("no saved state: %v", none)
	}
	dc.do("PUT", d+"/custom-games/"+id+"/state?childId="+child, obj{"state": "{}", "updatedAt": at}, 204, nil)
	if dc.do("GET", d+"/custom-games/states?childId="+child, nil, 200, &states); len(states) != 1 || states[0]["gameId"] != id || states[0]["state"] != "{}" {
		t.Errorf("saved states: %v", states)
	}
	var link obj
	c.do("POST", v+"/custom-games/"+id+"/versions/"+ver+"/replay-url", nil, 200, &link)
	c.raw("GET", link["url"].(string), "", nil, 200)
	c.do("DELETE", v+"/custom-games/"+id+"/versions/"+ver, nil, 204, nil)
}

func tarDir(t *testing.T, dir string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := tar.NewWriter(&buf)
	err := filepath.WalkDir(dir, func(p string, e os.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		if err := w.WriteHeader(&tar.Header{Name: filepath.ToSlash(rel), Mode: 0o644, Size: int64(len(b))}); err != nil {
			return err
		}
		_, err = w.Write(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	w.Close()
	return buf.Bytes()
}

func jsonInto(b []byte, v any) error { return json.Unmarshal(b, v) }
