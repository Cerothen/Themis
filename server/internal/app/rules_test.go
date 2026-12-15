package app

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Cerothen/themis/server/internal/rules"
)

// enroll registers a device and returns its id and bearer header.
func enroll(t *testing.T, srv *httptest.Server, admin *http.Client) (string, map[string]string) {
	t.Helper()
	_, enr := do(t, admin, "POST", srv.URL+"/api/v1/enrollment-tokens", map[string]any{}, nil)
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	dev := client(t)
	code, out := do(t, dev, "POST", srv.URL+"/api/device/v1/enroll", map[string]any{
		"token": enr["token"], "publicKey": base64.StdEncoding.EncodeToString(der), "name": "Tab", "platform": "android"}, nil)
	if code != 201 {
		t.Fatalf("enroll: %d %v", code, out)
	}
	id := out["deviceId"].(string)
	_, ch := do(t, dev, "POST", srv.URL+"/api/device/v1/auth/challenge", map[string]any{"deviceId": id}, nil)
	digest := sha256.Sum256([]byte(ch["nonce"].(string)))
	sig, _ := ecdsa.SignASN1(rand.Reader, key, digest[:])
	_, tok := do(t, dev, "POST", srv.URL+"/api/device/v1/auth/token", map[string]any{
		"deviceId": id, "nonce": ch["nonce"], "signature": base64.StdEncoding.EncodeToString(sig)}, nil)
	return id, map[string]string{"Authorization": "Bearer " + tok["token"].(string)}
}

func TestRulesBundle(t *testing.T) {
	srv, _ := newTestApp(t, nil)
	admin := client(t)
	if code, _ := do(t, admin, "POST", srv.URL+"/api/v1/system/setup", map[string]any{"username": "p", "password": "correct horse battery"}, nil); code != 201 {
		t.Fatal("setup")
	}
	deviceID, bearer := enroll(t, srv, admin)
	dev := client(t)
	url := srv.URL + "/api/v1"

	_, kid := do(t, admin, "POST", url+"/children", map[string]any{"name": "Ada", "grade": "3"}, nil)
	_, other := do(t, admin, "POST", url+"/children", map[string]any{"name": "Bo"}, nil)
	code, games := do(t, admin, "POST", url+"/app-groups", map[string]any{"name": "Games", "packages": []string{"com.game", " com.game ", "org.puzzle"}}, nil)
	if code != 201 || len(games["packages"].([]any)) != 2 {
		t.Fatalf("group: %d %v", code, games)
	}
	bad := map[string]any{"name": "x", "windows": []map[string]any{{"days": 31, "start": "15:00", "end": "17:00", "mode": "fixed", "scope": "group", "groupId": "nope"}}}
	if code, _ := do(t, admin, "POST", url+"/children/"+kid["id"].(string)+"/schedules", bad, nil); code != 422 {
		t.Fatalf("unknown group must fail: %d", code)
	}
	code, sc := do(t, admin, "POST", url+"/children/"+kid["id"].(string)+"/schedules", map[string]any{
		"name": "School days", "windows": []map[string]any{
			{"days": 31, "start": "15:00", "end": "17:00", "mode": "fixed", "limitMinutes": 60, "scope": "group", "groupId": games["id"]},
			{"days": 31, "start": "20:00", "end": "07:00", "mode": "no_access", "lockStatusBar": true},
		}}, nil)
	if code != 201 || sc["enabled"] != true {
		t.Fatalf("schedule: %d %v", code, sc)
	}
	do(t, admin, "PUT", url+"/always-allowed", map[string]any{"packages": []string{"com.school"}}, nil)
	do(t, admin, "PUT", url+"/children/"+kid["id"].(string)+"/always-allowed", map[string]any{"packages": []string{"com.reader"}}, nil)
	do(t, admin, "PUT", url+"/always-blocked", map[string]any{"packages": []string{"com.casino"}}, nil)
	// Exception days: every child's first, then the child's own.
	if code, _ := do(t, admin, "POST", url+"/day-exceptions", map[string]any{"name": "x", "start": "2099-01-02", "end": "2099-01-01", "kind": "unlimited"}, nil); code != 422 {
		t.Fatalf("backwards dates: %d", code)
	}
	if code, _ := do(t, admin, "POST", url+"/day-exceptions", map[string]any{"name": "x", "start": "2099-01-01", "end": "2099-01-01", "kind": "as_day"}, nil); code != 422 {
		t.Fatalf("as_day needs a weekday: %d", code)
	}
	do(t, admin, "POST", url+"/day-exceptions", map[string]any{"childId": kid["id"], "name": "Ada's day", "start": "2099-01-01", "end": "2099-01-01", "kind": "unlimited"}, nil)
	code, hol := do(t, admin, "POST", url+"/day-exceptions", map[string]any{"name": "Winter break", "start": "2099-01-01", "end": "2099-01-05", "kind": "as_day", "weekday": 6}, nil)
	if code != 201 || hol["id"] == "" {
		t.Fatalf("exception: %d %v", code, hol)
	}
	if _, l := do(t, admin, "GET", url+"/day-exceptions", nil, nil); len(l["items"].([]any)) != 2 {
		t.Fatalf("exceptions: %v", l)
	}
	if code, r := do(t, admin, "PUT", url+"/children/"+kid["id"].(string)+"/app-limits", map[string]any{"items": []map[string]any{{"package": "com.video", "minutes": 30}, {"groupId": "nope", "minutes": 5}}}, nil); code != 422 {
		t.Fatalf("unknown group: %d %v", code, r)
	}
	if code, r := do(t, admin, "PUT", url+"/children/"+kid["id"].(string)+"/app-limits", map[string]any{"items": []map[string]any{{"package": "com.video", "minutes": 30}, {"groupId": games["id"], "minutes": 45}}}, nil); code != 200 || len(r["items"].([]any)) != 2 {
		t.Fatalf("app limits: %d %v", code, r)
	}
	if code, r := do(t, admin, "PUT", url+"/children/"+kid["id"].(string)+"/always-blocked", map[string]any{"packages": []string{"com.chat", " "}}, nil); code != 200 {
		t.Fatalf("always-blocked: %d %v", code, r)
	}
	if code, a := do(t, admin, "PUT", url+"/devices/"+deviceID+"/assignment", map[string]any{
		"loginMode": "default_child", "defaultChildId": kid["id"], "childIds": []string{}}, nil); code != 200 {
		t.Fatalf("assignment: %d %v", code, a)
	}

	code, b := do(t, dev, "GET", srv.URL+"/api/device/v1/rules", nil, bearer)
	if code != 200 {
		t.Fatalf("rules: %d %v", code, b)
	}
	children := b["children"].([]any)
	if len(children) != 2 || b["default_child_id"] != kid["id"] || b["always_allowed"].([]any)[0] != "com.school" {
		t.Fatalf("bundle: %v", b)
	}
	ada := children[0].(map[string]any)
	w := ada["schedules"].([]any)[0].(map[string]any)["windows"].([]any)[0].(map[string]any)
	if w["limit_minutes"].(float64) != 60 || w["group_id"] != games["id"] || ada["always_allowed"].([]any)[0] != "com.reader" {
		t.Fatalf("bundle child: %v", ada)
	}
	if ex := ada["day_exceptions"].([]any); len(ex) != 2 || ex[0].(map[string]any)["name"] != "Winter break" || ex[1].(map[string]any)["kind"] != "unlimited" {
		t.Fatalf("bundle exceptions: %v", ada["day_exceptions"])
	}
	if fmt.Sprint(ada["app_limits"]) != fmt.Sprintf("[map[minutes:30 package:com.video] map[group_id:%s minutes:45]]", games["id"]) {
		t.Fatalf("bundle app limits: %v", ada["app_limits"])
	}
	if b["always_blocked"].([]any)[0] != "com.casino" || len(ada["always_blocked"].([]any)) != 1 || ada["always_blocked"].([]any)[0] != "com.chat" {
		t.Fatalf("always blocked: %v / %v", b["always_blocked"], ada["always_blocked"])
	}
	rev := fmt.Sprint(b["revision"])

	// Only the assigned children when the list is set.
	do(t, admin, "PUT", url+"/devices/"+deviceID+"/assignment", map[string]any{"loginMode": "ask", "childIds": []string{other["id"].(string)}}, nil)
	_, b2 := do(t, dev, "GET", srv.URL+"/api/device/v1/rules", nil, bearer)
	if len(b2["children"].([]any)) != 1 || fmt.Sprint(b2["revision"]) == rev {
		t.Fatalf("assigned bundle: %v", b2)
	}
	if code, _ := do(t, dev, "GET", srv.URL+"/api/device/v1/rules?since="+fmt.Sprint(b2["revision"]), nil, bearer); code != 304 {
		t.Fatalf("unchanged rules should be 304, got %d", code)
	}

	// The PIN shown to guardians matches the hash the device gets.
	_, pin := do(t, admin, "GET", url+"/devices/"+deviceID+"/pin", nil, nil)
	parts := strings.Split(b2["override_pin_hash"].(string), "$")
	salt, _ := base64.RawStdEncoding.DecodeString(parts[2])
	if want, _ := rules.HashPIN(pin["pin"].(string), salt, rules.PinIterations); want != b2["override_pin_hash"] {
		t.Fatalf("pin hash mismatch: %v vs %v", want, b2["override_pin_hash"])
	}
	_, rot := do(t, admin, "POST", url+"/devices/"+deviceID+"/pin/rotate", nil, nil)
	_, b3 := do(t, dev, "GET", srv.URL+"/api/device/v1/rules", nil, bearer)
	if b3["override_pin_hash"] == b2["override_pin_hash"] || len(rot["pin"].(string)) != 6 {
		t.Fatalf("rotate: %v", rot)
	}

	// A child's PIN reaches the bundle as a hash; bad PINs are refused.
	if code, _ := do(t, admin, "PUT", url+"/children/"+other["id"].(string)+"/credential", map[string]any{"kind": "pin", "secret": "12ab"}, nil); code != 422 {
		t.Fatalf("bad pin: %d", code)
	}
	if code, _ := do(t, admin, "PUT", url+"/children/"+other["id"].(string)+"/credential", map[string]any{"kind": "pin", "secret": "2468"}, nil); code != 204 {
		t.Fatalf("set pin: %d", code)
	}
	_, b4 := do(t, dev, "GET", srv.URL+"/api/device/v1/rules", nil, bearer)
	bo := b4["children"].([]any)[0].(map[string]any)
	cp := strings.Split(bo["credential_hash"].(string), "$")
	csalt, _ := base64.RawStdEncoding.DecodeString(cp[2])
	if want, _ := rules.HashPIN("2468", csalt, rules.PinIterations); bo["credential_kind"] != "pin" || want != bo["credential_hash"] {
		t.Fatalf("child credential: %v", bo)
	}

	// Ledger upload is idempotent per device_seq.
	entry := map[string]any{"kind": "used", "seconds": 90, "ref": sc["id"].(string) + "/0/2026-12-14", "child_id": kid["id"], "device_seq": 1, "occurred_at": "2026-12-14T20:00:00Z"}
	for i, want := range []float64{1, 0} {
		code, out := do(t, dev, "POST", srv.URL+"/api/device/v1/events", map[string]any{"ledger": []any{entry}}, bearer)
		if code != 200 || out["accepted"].(float64) != want {
			t.Fatalf("events %d: %d %v", i, code, out)
		}
	}

	// A group in use can't be deleted; deleting a child removes its schedules.
	if code, _ := do(t, admin, "DELETE", url+"/app-groups/"+games["id"].(string), nil, nil); code != 422 {
		t.Fatalf("group in use: %d", code)
	}
	if code, _ := do(t, admin, "DELETE", url+"/children/"+kid["id"].(string), nil, nil); code != 204 {
		t.Fatalf("delete child: %d", code)
	}
	if code, _ := do(t, admin, "GET", url+"/schedules/"+sc["id"].(string), nil, nil); code != 404 {
		t.Fatalf("schedule should be gone: %d", code)
	}
}

func TestInstalledApps(t *testing.T) {
	srv, _ := newTestApp(t, nil)
	admin := client(t)
	do(t, admin, "POST", srv.URL+"/api/v1/system/setup", map[string]any{"username": "p", "password": "correct horse battery"}, nil)
	deviceID, bearer := enroll(t, srv, admin)
	dev := client(t)
	apps := []map[string]any{
		{"package": "com.game", "label": "Game", "version": "1.2", "launchable": true},
		{"package": "com.android.settings", "label": "Settings", "system": true, "launchable": true},
		{"package": "com.android.providers", "label": "", "system": true, "launchable": false},
	}
	code, out := do(t, dev, "PUT", srv.URL+"/api/device/v1/apps", map[string]any{"apps": apps}, bearer)
	if missing := out["missingIcons"].([]any); code != 200 || len(missing) != 2 || missing[0] != "com.android.settings" {
		t.Fatalf("set apps: %d %v", code, out)
	}
	putIcon := func(pkg string, body []byte) int {
		req, _ := http.NewRequest("PUT", srv.URL+"/api/device/v1/apps/"+pkg+"/icon", bytes.NewReader(body))
		req.Header.Set("Content-Type", "image/png")
		req.Header.Set("Authorization", bearer["Authorization"])
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	png := []byte("\x89PNG\r\n\x1a\nfake")
	if putIcon("com.game", []byte("not a png")) != 422 || putIcon("com.other", png) != 404 || putIcon("com.game", png) != 204 {
		t.Fatal("icon upload checks")
	}
	res, err := admin.Get(srv.URL + "/api/v1/apps/com.game/icon")
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 200 || !bytes.Equal(got, png) {
		t.Fatalf("icon: %d %q", res.StatusCode, got)
	}
	if _, out := do(t, dev, "PUT", srv.URL+"/api/device/v1/apps", map[string]any{"apps": apps}, bearer); len(out["missingIcons"].([]any)) != 1 {
		t.Fatalf("missing after upload: %v", out)
	}
	// A second report replaces the list.
	do(t, dev, "PUT", srv.URL+"/api/device/v1/apps", map[string]any{"apps": apps[:2]}, bearer)
	_, list := do(t, admin, "GET", srv.URL+"/api/v1/devices/"+deviceID+"/apps", nil, nil)
	if items := list["items"].([]any); len(items) != 2 || items[0].(map[string]any)["package"] != "com.game" {
		t.Fatalf("device apps: %v", list)
	}
	_, cat := do(t, admin, "GET", srv.URL+"/api/v1/apps", nil, nil)
	if items := cat["items"].([]any); len(items) != 3 {
		t.Fatalf("catalog: %v", cat)
	}
}
