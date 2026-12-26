package app

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Cerothen/themis/server/internal/config"
	"github.com/Cerothen/themis/server/internal/entity"
)

func (a *App) mustExec(t *testing.T, q string, args ...any) {
	t.Helper()
	if _, err := a.DB.Exec(q, args...); err != nil {
		t.Fatal(err)
	}
}

func count(t *testing.T, a *App, q string, args ...any) (n int) {
	t.Helper()
	if err := a.DB.QueryRow(q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// Data past its retention goes, together with the files that belong to it, and nothing else.
func TestUpkeepRemovesOldData(t *testing.T) {
	a, c := startWithAdmin(t)
	ctx := t.Context()
	d := enrolTablet(t, c)
	now := time.Now()
	old, fresh := entity.Timestamp(now.AddDate(0, 0, -400)), entity.Timestamp(now)
	media := func(kind, id string) string { return filepath.Join(a.Cfg.DataDir, "media", kind, id) }
	for id, at := range map[string]string{"old": old, "new": fresh, "newer": entity.Timestamp(now.Add(time.Minute))} {
		a.mustExec(t, `INSERT INTO screenshot (id, device_id, taken_at, content_type, size) VALUES (?, ?, ?, 'image/png', 1)`, id, d.id, at)
		writeFile(t, media("screenshots", id))
		a.mustExec(t, `INSERT INTO location_point (id, device_id, lat, lon, accuracy_m, at) VALUES (?, ?, 1, 1, 1, ?)`, id, d.id, at)
	}
	if _, err := entity.Prune(ctx, a.DB, now); err != nil {
		t.Fatal(err)
	}
	if n := count(t, a, `SELECT count(*) FROM location_point`); n != 2 {
		t.Errorf("%d points left, want 2", n)
	}
	exists := func(p string) bool { _, err := os.Stat(p); return err == nil }
	if _, err := a.devices.PruneScreenshots(ctx, a.Cfg.DataDir, 0); err != nil || exists(media("screenshots", "old")) || !exists(media("screenshots", "new")) {
		t.Error("the picture of a pruned row must go, the others stay", err)
	}
	// Over the storage limit the oldest goes first.
	if n, err := a.devices.PruneScreenshots(ctx, a.Cfg.DataDir, 1); err != nil || n != 1 || !exists(media("screenshots", "newer")) || exists(media("screenshots", "new")) {
		t.Error("storage limit", n, err)
	}

	for id, expires := range map[string]string{"due": old, "kept": entity.Timestamp(now.Add(time.Hour))} {
		a.mustExec(t, `INSERT INTO file_transfer (id, device_id, direction, path, status, expires_at) VALUES (?, ?, 'download', '/x', 'done', ?)`, id, d.id, expires)
	}
	for _, id := range []string{"due", "kept", "orphan", "arriving"} {
		writeFile(t, media("transfers", id))
		if id != "arriving" {
			_ = os.Chtimes(media("transfers", id), now.Add(-2*time.Hour), now.Add(-2*time.Hour))
		}
	}
	if err := a.Deps.ExpireTransfers(ctx); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]bool{"due": false, "kept": true, "orphan": false, "arriving": true} {
		if exists(media("transfers", id)) != want {
			t.Errorf("transfer %s: exists = %v", id, !want)
		}
	}
}

// The scheduled backup runs when it is due and keeps as many files as asked for.
func TestScheduledBackup(t *testing.T) {
	a, c := startWithAdmin(t)
	runs := func() int { return count(t, a, `SELECT count(*) FROM backup_run WHERE scheduled = 1 AND ok = 1`) }
	due := func(at time.Time) {
		t.Helper()
		a.Deps.Now = func() time.Time { return at }
		if err := a.Deps.BackupIfDue(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	start := time.Now()
	due(start)
	if runs() != 0 {
		t.Fatal("a backup ran although the schedule is off")
	}
	c.do("PUT", "/api/v1/backups/settings", obj{"enabled": true, "frequency": "daily", "keep": 2, "includeMedia": false, "passphrase": "correct horse battery"}, 204, nil)
	for i, want := range []int{1, 1, 2, 3} {
		due(start.Add([]time.Duration{0, 5 * time.Hour, 24 * time.Hour, 48 * time.Hour}[i]))
		if runs() != want {
			t.Errorf("step %d: %d runs, want %d", i, runs(), want)
		}
	}
	files, _ := filepath.Glob(filepath.Join(a.Cfg.DataDir, "backups", "*"))
	if len(files) != 2 {
		t.Errorf("files kept: %v", files)
	}
}

// The weekly summary goes out once, on Sunday evening, in the reader's language.
func TestWeeklySummary(t *testing.T) {
	a, c := openWith(t, func(*config.Config) {})
	in := newInbox(t, c, "fr")
	a.mustExec(t, `UPDATE notify_target SET events_json = '["summary.weekly"]'`)
	child := newChild(c, "Sam")
	d := enrolTablet(t, c)
	sunday := time.Date(2026, 12, 20, 18, 30, 0, 0, time.Local)
	a.mustExec(t, `INSERT INTO usage_daily (device_id, child_id, day, package_name, seconds) VALUES (?, ?, '2026-12-18', 'org.example', 5400)`, d.id, child)
	for i, x := range []struct {
		at   time.Time
		want int
	}{{sunday.Add(-time.Hour), 0}, {sunday, 1}, {sunday.Add(time.Hour), 0}, {sunday.AddDate(0, 0, 7), 1}} {
		a.Deps.Now = func() time.Time { return x.at }
		if err := a.Deps.WeeklySummary(t.Context()); err != nil {
			t.Fatal(err)
		}
		got := in.take(a)
		if len(got) != x.want || i == 1 && (!strings.Contains(got[0], "Sam") || !strings.Contains(got[0], "1 heure 30 minutes")) {
			t.Errorf("%s: %q", x.at, got)
		}
	}
}

func upload(t *testing.T, c *client, os, version string, file []byte, want int) (out obj) {
	t.Helper()
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	if os != "" { // else the server reads it from the file
		_ = w.WriteField("os", os)
	}
	_ = w.WriteField("version", version)
	f, _ := w.CreateFormFile("file", "app")
	_, _ = f.Write(file)
	w.Close()
	_ = json.Unmarshal(c.raw("POST", "/api/v1/agents", w.FormDataContentType(), b.Bytes(), want), &out)
	return out
}

// Every app carries the signature of the server's key or of one a parent provides.
func TestSigningKey(t *testing.T) {
	_, c := startWithAdmin(t)
	d := enrolTablet(t, c)
	apk, _ := os.ReadFile("testdata/agent.apk")
	app := upload(t, c, "android", "", apk, 201)
	var key obj
	c.do("GET", "/api/v1/signing-key", nil, 200, &key)
	if key["provided"] != false || app["signedBy"] != key["fingerprint"] {
		t.Fatalf("key %v, app %v", key, app)
	}
	d.do("POST", "/api/device/v1/checkin", obj{"controlTier": "device_owner", "signedBy": key["fingerprint"], "packageName": app["packageName"]}, 200, nil)
	old := enrolWith(t, c, ticket(c), obj{"name": "Android 8", "sdk": 26}, "sdk", 26, "signedBy", key["fingerprint"], "packageName", app["packageName"])
	c.do("GET", "/api/v1/signing-key", nil, 200, &key)
	if key["devices"] != 2.0 || key["others"] != 0.0 || key["former"] != 0.0 {
		t.Errorf("devices on the key: %v", key)
	}

	provide := func(password string, want int) (out obj) {
		store, _ := os.ReadFile("../signing/testdata/studio.p12")
		var b bytes.Buffer
		w := multipart.NewWriter(&b)
		_ = w.WriteField("password", password)
		f, _ := w.CreateFormFile("file", "studio.p12")
		_, _ = f.Write(store)
		w.Close()
		_ = json.Unmarshal(c.raw("PUT", "/api/v1/signing-key", w.FormDataContentType(), b.Bytes(), want), &out)
		return out
	}
	provide("wrong", 422)
	own := provide("secret1", 200)
	// The first key vouches for the new one, so every device goes on.
	if own["provided"] != true || own["devices"] != 2.0 || own["others"] != 0.0 || own["former"] != 1.0 || own["fingerprint"] == key["fingerprint"] {
		t.Errorf("own key: %v", own)
	}
	var latest obj
	d.do("GET", "/api/device/v1/app/latest", nil, 200, &latest)
	if latest["signedBy"] != own["fingerprint"] || latest["sha256"] == app["sha256"] {
		t.Errorf("the stored app was not signed again: %v", latest)
	}
	if got := latest["signers"].([]any); len(got) != 2 || got[0] != key["fingerprint"] || got[1] != own["fingerprint"] {
		t.Errorf("accepted: %v", got)
	}
	latest = nil
	old.do("GET", "/api/device/v1/app/latest", nil, 200, &latest)
	if got := latest["signers"].([]any); len(got) != 1 || got[0] != key["fingerprint"] {
		t.Errorf("Android 8 only knows the first key: %v", got)
	}
	if crt := c.raw("GET", "/api/v1/signing-key/certificate", "", nil, 200); !strings.Contains(string(crt), "BEGIN CERTIFICATE") {
		t.Errorf("certificate: %s", crt)
	}
	c.do("POST", "/api/v1/signing-key/new", nil, 200, &key)
	if key["provided"] != false || key["fingerprint"] == own["fingerprint"] {
		t.Errorf("new key: %v", key)
	}
}

// App packages: read on upload, one default per system, offered to devices and at /app.
func TestAgentPackages(t *testing.T) {
	_, c := startWithAdmin(t)
	d := enrolTablet(t, c)
	stranger := &client{t: t, base: c.base, http: &http.Client{Transport: c.http.Transport}}
	d.do("GET", "/api/device/v1/app/latest", nil, 404, nil)
	stranger.do("GET", "/app", nil, 404, nil)

	apk, err := os.ReadFile("testdata/agent.apk")
	if err != nil {
		t.Fatal(err)
	}
	upload(t, c, "android", "", []byte("not an apk"), 422)
	first := upload(t, c, "android", "", apk, 201)
	win := upload(t, c, "macos", "m26.12.210000", []byte("MZ installer"), 201)
	small, _ := os.ReadFile("testdata/small.apk")
	upload(t, c, "android", "", small, 422) // an app, but not one that manages devices
	if !strings.HasPrefix(first["packageName"].(string), "app.themis.uid") || first["isDefault"] != true || win["isDefault"] != true {
		t.Fatalf("read from the package: %v", first)
	}
	d.do("GET", "/api/device/v1/app/latest", nil, 404, nil) // it runs an app from somewhere else
	d.do("POST", "/api/device/v1/checkin", obj{"controlTier": "device_owner", "packageName": first["packageName"]}, 200, nil)
	var latest obj
	d.do("GET", "/api/device/v1/app/latest", nil, 200, &latest)
	if latest["id"] != first["id"] || float64(len(d.raw("GET", "/api/device/v1/app/package", "", nil, 200))) != latest["size"] {
		t.Errorf("offered to the device: %v", latest)
	}
	if got := stranger.raw("GET", "/app/macos", "", nil, 200); string(got) != "MZ installer" {
		t.Errorf("/app/macos: %q", got)
	}
	for ua, os := range map[string]string{"Mozilla/5.0 (Linux; Android 14)": "android", "Mozilla/5.0 (Windows NT 10.0)": "windows", "Mozilla/5.0 (iPhone; CPU iPhone OS 18 like Mac OS X)": "ios", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15)": "macos", "curl/8": "android"} {
		if got := osFromAgent(ua); got != os {
			t.Errorf("%s gets the %s app", ua, got)
		}
	}
	// A second one waits until it is made the default; the default can't go while others exist.
	second := upload(t, c, "macos", "m26.12.220000", []byte("MZ newer"), 201)
	if second["isDefault"] == true && win["id"] != second["id"] {
		c.do("PUT", "/api/v1/agents/"+win["id"].(string)+"/default", nil, 204, nil)
	}
	c.do("DELETE", "/api/v1/agents/"+win["id"].(string), nil, 422, nil)
	c.do("PUT", "/api/v1/agents/"+second["id"].(string)+"/default", nil, 204, nil)
	c.do("DELETE", "/api/v1/agents/"+win["id"].(string), nil, 204, nil)
	if got := stranger.raw("GET", "/app/macos", "", nil, 200); string(got) != "MZ newer" {
		t.Errorf("after the change: %q", got)
	}
}

// Rounds of a custom game: stored once, only for the device's own children and a known package.
func TestCustomGameRounds(t *testing.T) {
	_, c := startWithAdmin(t)
	sam, other := newChild(c, "Sam"), newChild(c, "Alex")
	d := enrolTablet(t, c)
	d.assign(c, sam)
	c.raw("POST", "/api/v1/custom-games", "application/octet-stream", tarDir(t, "../../../docs/examples/custom-game/hop"), 201)
	var list []obj
	c.do("GET", "/api/v1/custom-games", nil, 200, &list)
	mine := list[slices.IndexFunc(list, func(g obj) bool { return g["builtin"] == false })]
	game, v := mine["id"].(string), mine["versions"].([]any)[0].(obj)
	round := func(id, child, hash string) obj {
		return obj{"id": id, "childId": child, "gameId": game, "version": v["version"], "packageHash": hash, "grade": "G1", "seed": "18446744073709551615",
			"settings": obj{"speed": 1}, "replayStateJson": "{}", "passed": true, "awardedSeconds": 60, "playedAt": "2026-12-21T10:00:00Z", "telemetry": obj{"jumps": 3}}
	}
	hash := v["packageHash"].(string)
	var res struct{ Accepted, Rejected int }
	body := obj{"sessions": []obj{round("a", sam, hash), round("b", other, hash), round("c", sam, "other")}}
	d.do("POST", "/api/device/v1/custom-games/sessions", body, 200, &res)
	if res.Accepted != 1 || res.Rejected != 2 {
		t.Errorf("got %+v", res)
	}
	d.do("POST", "/api/device/v1/custom-games/sessions", body, 200, &res)
	var got []obj
	c.do("GET", "/api/v1/custom-games/sessions", nil, 200, &got)
	if len(got) != 1 || got[0]["seed"] != "18446744073709551615" || got[0]["telemetry"].(obj)["jumps"] != 3.0 {
		t.Errorf("stored: %v", got)
	}
	d.do("PUT", "/api/device/v1/custom-games/"+game+"/state?childId="+sam, obj{"state": `{"level":2}`, "updatedAt": "2026-12-21T10:00:00Z"}, 204, nil)
	d.do("PUT", "/api/device/v1/custom-games/"+game+"/state?childId="+sam, obj{"state": `{"level":1}`, "updatedAt": "2026-12-20T10:00:00Z"}, 204, nil)
	var st obj
	d.do("GET", "/api/device/v1/custom-games/"+game+"/state?childId="+sam, nil, 200, &st)
	if st["state"] != `{"level":2}` {
		t.Errorf("an older save replaced a newer one: %v", st)
	}
	d.do("PUT", "/api/device/v1/custom-games/"+game+"/state?childId="+other, obj{"state": `{}`, "updatedAt": "2026-12-21T10:00:00Z"}, 404, nil)
	c.do("DELETE", "/api/v1/children/"+sam+"/custom-games/"+game+"/state", nil, 204, nil)
	if d.do("GET", "/api/device/v1/custom-games/"+game+"/state?childId="+sam, nil, 200, &st); st["state"] != "{}" {
		t.Errorf("after the reset: %v", st)
	}

	// The version that was played goes only when asked for with its rounds, and not as the last one.
	at := "/api/v1/custom-games/" + game + "/versions/" + v["version"].(string)
	c.do("DELETE", at+"?played=true", nil, 409, nil)
	next := t.TempDir()
	if err := os.CopyFS(next, os.DirFS("../../../docs/examples/custom-game/hop")); err != nil {
		t.Fatal(err)
	}
	m, err := os.ReadFile(filepath.Join(next, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	m = bytes.Replace(m, []byte(`"version": "`+v["version"].(string)+`"`), []byte(`"version": "next"`), 1)
	if err := os.WriteFile(filepath.Join(next, "manifest.json"), m, 0o600); err != nil {
		t.Fatal(err)
	}
	c.raw("POST", "/api/v1/custom-games", "application/octet-stream", tarDir(t, next), 201)
	c.do("DELETE", at, nil, 409, nil)
	c.do("DELETE", at+"?played=true", nil, 204, nil)
	c.do("POST", at+"/replay-url", nil, 404, nil)
	d.do("POST", "/api/device/v1/custom-games/sessions", obj{"sessions": []obj{round("late", sam, hash)}}, 200, &res)
	if c.do("GET", "/api/v1/custom-games/sessions", nil, 200, &got); len(got) != 2 {
		t.Errorf("rounds after deleting their version: %v", got)
	}
}

// Files both ways: what the device reports ends up on the transfer.
func TestTransferResults(t *testing.T) {
	a, c := startWithAdmin(t)
	d := enrolTablet(t, c)
	b, kind := form()
	run := func(ok bool, result obj) obj {
		c.raw("POST", "/api/v1/devices/"+d.id+"/uploads", kind, b, 201)
		var cmds, list []obj
		d.do("GET", "/api/device/v1/commands", nil, 200, &cmds)
		d.do("POST", "/api/device/v1/commands/"+cmds[0]["id"].(string)+"/result", obj{"ok": ok, "result": result}, 204, nil)
		c.do("GET", "/api/v1/devices/"+d.id+"/transfers", nil, 200, &list)
		return list[0]
	}
	if got := run(false, obj{"error": "no space"}); got["status"] != "failed" || got["error"] != "no space" {
		t.Errorf("failed: %v", got)
	}
	a.mustExec(t, `DELETE FROM file_transfer`)
	if got := run(true, obj{}); got["status"] != "done" || got["received"] != 1.0 {
		t.Errorf("done: %v", got)
	}
}

// Passwords: only administrators set other people's, and the old sessions end.
func TestPasswordsAndLocks(t *testing.T) {
	_, c := startWithAdmin(t)
	person := func(password string, want int) *client {
		p := &client{t: t, base: c.base, http: &http.Client{Transport: c.http.Transport}}
		p.http.Jar, _ = cookiejar.New(nil)
		p.do("POST", "/api/v1/auth/login", obj{"username": "other", "password": password}, want, nil)
		return p
	}
	var u obj
	c.do("POST", "/api/v1/users/builtin", obj{"username": "other", "name": "Other", "email": "", "password": "first password", "isAdmin": true, "groups": []string{}}, 201, &u)
	first := person("first password", 200)
	child := newChild(c, "Sam")
	c.do("POST", "/api/v1/locks", obj{"kind": "child", "id": child}, 200, nil)
	first.do("POST", "/api/v1/locks", obj{"kind": "child", "id": child}, 409, nil)
	first.do("DELETE", "/api/v1/children/"+child, nil, 409, nil)
	first.do("POST", "/api/v1/locks", obj{"kind": "child", "id": child, "takeOver": true}, 200, nil)
	c.do("PUT", "/api/v1/users/"+u["id"].(string)+"/password", obj{"password": "second password"}, 204, nil)
	first.do("GET", "/api/v1/me", nil, 401, nil)
	person("first password", 401)
	person("second password", 200)
}

// The screen lock password that a parent sets is readable by nobody once the device has it.
func TestLockPasswordIsNotKept(t *testing.T) {
	a, c := startWithAdmin(t)
	d := enrolTablet(t, c)
	c.do("POST", "/api/v1/devices/"+d.id+"/commands", obj{"kind": "set_lock_password", "payload": obj{"password": "7391"}}, 201, nil)
	if h := c.do("GET", "/api/v1/devices/"+d.id+"/commands", nil, 200, nil); strings.Contains(h.Get("X-Body"), "7391") {
		t.Error("shown in the command list")
	}
	var cmds []obj
	d.do("GET", "/api/device/v1/commands", nil, 200, &cmds)
	if cmds[0]["payload"].(obj)["password"] != "7391" {
		t.Fatalf("the device needs it: %v", cmds)
	}
	d.do("POST", "/api/device/v1/commands/"+cmds[0]["id"].(string)+"/result", obj{"ok": true, "result": obj{}}, 204, nil)
	if n := count(t, a, `SELECT count(*) FROM device_command WHERE payload_json LIKE '%7391%'`); n != 0 {
		t.Error("still in the database")
	}
	if n := count(t, a, `SELECT count(*) FROM audit_log WHERE details_json LIKE '%7391%' OR details_json LIKE ?`, "%"+base64.StdEncoding.EncodeToString([]byte("7391"))+"%"); n != 0 {
		t.Error("in the activity log")
	}
}
