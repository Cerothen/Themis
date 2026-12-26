package app

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"os"
	"testing"
	"time"
)

// tablet is an enrolled device: its client carries the device's session.
type tablet struct {
	*client
	id, cert string
	key      *ecdsa.PrivateKey
}

// enrolTablet enrols a device the way the app does: ticket, CSR, signed challenge, first check-in.
func enrolTablet(t *testing.T, c *client, checkin ...any) *tablet {
	t.Helper()
	return enrolWith(t, c, ticket(c), obj{"name": "Tablet"}, checkin...)
}

// ticket is a new enrolment ticket for an Android device; more goes into the request for it.
func ticket(c *client, more ...any) any {
	c.t.Helper()
	var out obj
	c.do("POST", "/api/v1/enrollments", with(obj{"os": "android"}, more...), 201, &out)
	return out["token"]
}

func enrolWith(t *testing.T, c *client, token any, info obj, checkin ...any) *tablet {
	t.Helper()
	var ident, ci obj
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	csr, _ := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{Subject: pkix.Name{CommonName: "tablet"}}, key)
	d := &tablet{client: &client{t: t, base: c.base, http: &http.Client{Transport: c.http.Transport}}, key: key}
	system := "android"
	if s, ok := info["os"].(string); ok {
		system = s
	}
	d.do("POST", "/api/device/v1/enroll", obj{"token": token, "csr": base64.StdEncoding.EncodeToString(csr),
		"info": with(info, "os", system, "model", "Tab", "sdk", 34, "agentVersion", "d26.12.210000")}, 200, &ident)
	d.id, d.cert = ident["deviceId"].(string), ident["certificate"].(string)
	d.token = d.session(200)
	d.do("POST", "/api/device/v1/checkin", with(obj{"controlTier": "device_owner", "timezone": "America/Toronto", "agentVersion": "d26.12.210000"}, checkin...), 200, &ci)
	return d
}

// session proves the key for a new session; want is the status of the last step.
func (d *tablet) session(want int) string {
	d.t.Helper()
	var s obj
	d.do("POST", "/api/device/v1/session", obj{"certificate": d.cert, "info": obj{"os": "android"}}, 200, &s)
	sum := sha256.Sum256([]byte(s["nonce"].(string)))
	sig, _ := ecdsa.SignASN1(rand.Reader, d.key, sum[:])
	d.do("POST", "/api/device/v1/session", obj{"certificate": d.cert, "nonce": s["nonce"], "signature": base64.StdEncoding.EncodeToString(sig), "info": obj{"os": "android"}}, want, &s)
	tok, _ := s["token"].(string)
	return tok
}

// assign makes one child the device's default.
func (d *tablet) assign(c *client, child string) {
	d.t.Helper()
	c.do("POST", "/api/v1/locks", obj{"kind": "device", "id": d.id}, 200, nil)
	c.do("PUT", "/api/v1/devices/"+d.id+"/assignment", obj{"loginMode": "default_child", "defaultChildId": child, "childIds": []string{child}}, 200, nil)
}

// Offboarding and erasing end with the device's own answer: the server must accept it, revoke the
// certificate and forget the device. A refused answer would leave the device locked down for good.
func TestOffboardAndEraseForgetTheDevice(t *testing.T) {
	_, c := startWithAdmin(t)
	for _, kind := range []string{"offboard", "wipe"} {
		d := enrolTablet(t, c)
		var cmd obj
		c.do("POST", "/api/v1/devices/"+d.id+"/commands", obj{"kind": kind, "payload": obj{}}, 201, &cmd)
		d.do("POST", "/api/device/v1/commands/"+cmd["id"].(string)+"/result", obj{"ok": false, "result": obj{"error": "not now"}}, 204, nil)
		c.do("GET", "/api/v1/devices/"+d.id, nil, 200, nil)
		c.do("POST", "/api/v1/devices/"+d.id+"/commands", obj{"kind": kind, "payload": obj{}}, 201, &cmd)
		d.do("POST", "/api/device/v1/commands/"+cmd["id"].(string)+"/result", obj{"ok": true, "result": obj{}}, 204, nil)
		c.do("GET", "/api/v1/devices/"+d.id, nil, 404, nil)
	}
}

func newChild(c *client, name string) string {
	c.t.Helper()
	return createdID(c, "/api/v1/children", obj{"name": name, "grade": "3", "avatarKind": "symbol", "avatarSymbol": "star",
		"reducedMotion": false, "colorblindMode": false, "highContrast": false, "arcade": []obj{}})
}

// A device that is set up again under its own record, as after a change of the app's name: the app
// lets go but the device stays, and the new app carries on with its settings, PIN and history.
func TestSetUpAgain(t *testing.T) {
	a, c := startWithAdmin(t)
	sam := newChild(c, "Sam")
	d := enrolTablet(t, c, "packageName", "io.github.cerothen.themis")
	d.assign(c, sam)
	visit := func(d *tablet, url string) {
		t.Helper()
		var res obj
		d.do("POST", "/api/device/v1/events", obj{"events": []obj{{"type": "web", "seq": 1, "childId": sam, "url": url, "at": time.Now()}}}, 200, &res)
	}
	visit(d, "https://example.org/old")
	var account obj
	d.do("POST", "/api/device/v1/users/ticket", nil, 200, &account)
	enrolWith(t, c, account["token"], obj{"userKey": "10", "userName": "Second"})
	var pin obj
	c.do("GET", "/api/v1/devices/"+d.id+"/pin", nil, 200, &pin)

	var cmd obj
	c.do("POST", "/api/v1/devices/"+d.id+"/commands", obj{"kind": "offboard", "payload": obj{"keepRecord": true}}, 201, &cmd)
	d.do("POST", "/api/device/v1/commands/"+cmd["id"].(string)+"/result", obj{"ok": true, "result": obj{}}, 204, nil)
	var st obj
	c.do("GET", "/api/v1/devices/"+d.id+"/status", nil, 200, &st)
	if st["releasedAt"] == nil || st["controlTier"] != "notify" {
		t.Fatalf("after letting go: %v", st)
	}
	if n := count(t, a, `SELECT count(*) FROM device`); n != 1 {
		t.Fatalf("%d devices left, want the device without its account", n)
	}
	d.do("POST", "/api/device/v1/checkin", obj{"controlTier": "device_owner"}, 401, nil)
	d.do("POST", "/api/device/v1/session", obj{"certificate": d.cert, "info": obj{"os": "android"}}, 403, nil)

	token := ticket(c, "deviceId", d.id)
	again := enrolWith(t, c, token, obj{"name": "Factory name"}, "packageName", "app.themis.uid1")
	if again.id != d.id {
		t.Fatal("set up as another device")
	}
	visit(again, "https://example.org/new")
	if n := count(t, a, `SELECT count(*) FROM web_visit WHERE device_id = ?`, d.id); n != 2 {
		t.Errorf("%d visits, want the old and the new one", n)
	}
	st = nil
	c.do("GET", "/api/v1/devices/"+d.id+"/status", nil, 200, &st)
	if st["name"] != "Tablet" || st["releasedAt"] != nil || st["packageName"] != "app.themis.uid1" {
		t.Errorf("after setting up: %v", st)
	}
	var now, assigned obj
	c.do("GET", "/api/v1/devices/"+d.id+"/pin", nil, 200, &now)
	c.do("GET", "/api/v1/devices/"+d.id+"/assignment", nil, 200, &assigned)
	if now["pin"] != pin["pin"] || assigned["defaultChildId"] != sam {
		t.Errorf("PIN %v, was %v; assignment %v", now["pin"], pin["pin"], assigned)
	}

	// Without letting go first, as when the old app was offline: its certificate ends all the same.
	last := enrolWith(t, c, ticket(c, "deviceId", d.id), obj{})
	if last.id != d.id {
		t.Fatal("set up as another device")
	}
	again.do("POST", "/api/device/v1/session", obj{"certificate": again.cert, "info": obj{"os": "android"}}, 403, nil)

	c.do("POST", "/api/v1/enrollments", obj{"os": "windows", "deviceId": d.id}, 422, nil)
	c.do("POST", "/api/v1/enrollments", obj{"os": "android", "deviceId": "none"}, 404, nil)
}

// What a device reports about its own app is passed on, once.
func TestAppTroubles(t *testing.T) {
	a, c := startWithAdmin(t)
	d := enrolTablet(t, c)
	report := obj{"controlTier": "device_owner", "updateProblem": obj{"version": "d26.12.270000", "reason": "verification", "adb": "not_paired", "message": "refused"},
		"otherAgents": []obj{{"package": "app.themis.uid2", "label": "Other", "off": true}}}
	for range 2 {
		d.do("POST", "/api/device/v1/checkin", report, 200, nil)
	}
	var st obj
	c.do("GET", "/api/v1/devices/"+d.id+"/status", nil, 200, &st)
	if p, _ := st["updateProblem"].(obj); p["adb"] != "not_paired" || len(st["otherAgents"].([]any)) != 1 {
		t.Errorf("status: %v", st)
	}
	if n := count(t, a, `SELECT count(*) FROM audit_log WHERE action IN ('device.update_blocked', 'device.other_agent')`); n != 2 {
		t.Errorf("told %d times, want each once", n)
	}
	d.do("POST", "/api/device/v1/checkin", obj{"controlTier": "device_owner"}, 200, nil)
	st = nil
	c.do("GET", "/api/v1/devices/"+d.id+"/status", nil, 200, &st)
	if st["updateProblem"] != nil || st["otherAgents"] != nil {
		t.Errorf("solved, but still shown: %v", st)
	}
}

// The app gets this server's own name. After a change devices keep theirs, and get updates under it.
func TestAppName(t *testing.T) {
	_, c := startWithAdmin(t)
	apk, _ := os.ReadFile("testdata/agent.apk")
	app := upload(t, c, "android", "", apk, 201)
	var id obj
	c.do("GET", "/api/v1/app-id", nil, 200, &id)
	if app["packageName"] != id["packageName"] || app["signedBy"] != id["fingerprint"] || id["confirm"] != "password" {
		t.Fatalf("app %v, id %v", app, id)
	}
	d := enrolTablet(t, c, "packageName", id["packageName"])
	enrolTablet(t, c, "packageName", "io.github.cerothen.themis")

	c.do("POST", "/api/v1/app-id", obj{"uuid": id["uuid"]}, 403, nil)
	c.do("POST", "/api/v1/me/confirm", obj{"password": "correct horse"}, 204, nil)
	c.do("POST", "/api/v1/app-id", obj{"uuid": "nearly"}, 422, nil)
	var next obj
	c.do("POST", "/api/v1/app-id", obj{"uuid": id["uuid"]}, 200, &next)
	if next["packageName"] == id["packageName"] || len(next["former"].([]any)) != 1 || next["devices"] != 0.0 || next["onFormer"] != 1.0 || next["foreign"] != 1.0 {
		t.Fatalf("changed: %v", next)
	}
	var stored []obj
	c.do("GET", "/api/v1/agents", nil, 200, &stored)
	if stored[0]["packageName"] != next["packageName"] {
		t.Errorf("the stored app kept its name: %v", stored)
	}
	var latest obj
	d.do("GET", "/api/device/v1/app/latest", nil, 200, &latest)
	b := d.raw("GET", "/api/device/v1/app/package", "", nil, 200)
	sum := sha256.Sum256(b)
	if latest["packageName"] != id["packageName"] || latest["sha256"] != hex.EncodeToString(sum[:]) {
		t.Errorf("a device that was set up before gets %v", latest)
	}
	var back obj
	c.do("POST", "/api/v1/app-id", obj{"uuid": next["uuid"], "back": id["uuid"]}, 200, &back)
	if back["packageName"] != id["packageName"] || back["devices"] != 1.0 {
		t.Errorf("back: %v", back)
	}
}
