package app

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Cerothen/themis/server/internal/ca"
	"github.com/Cerothen/themis/server/internal/config"
)

type client struct {
	t     *testing.T
	base  string
	http  *http.Client
	token string
}

func (c *client) do(method, path string, body any, want int, out any) http.Header {
	c.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, c.base+path, rd)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Request-Nonce", "n-"+path)
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if res.StatusCode != want {
		c.t.Fatalf("%s %s: status %d, want %d: %s", method, path, res.StatusCode, want, raw)
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			c.t.Fatalf("%s %s: %v: %s", method, path, err, raw)
		}
	}
	res.Header.Set("X-Body", string(raw))
	return res.Header
}

type obj = map[string]any

func meta(name string) obj { return obj{"name": name} }

func with(m obj, kv ...any) obj {
	for i := 0; i+1 < len(kv); i += 2 {
		m[kv[i].(string)] = kv[i+1]
	}
	return m
}

func TestSmokeEveryEntityAndDeviceFlow(t *testing.T) {
	cfg := config.Defaults()
	cfg.DataDir = t.TempDir()
	cfg.PublicURL = "https://themis.example"
	cfg.Security.AllowPrivateFetch = true // the test webhook is on localhost
	a, err := Open(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	srv := httptest.NewServer(a.Handler)
	defer srv.Close()
	jar, _ := cookiejar.New(nil)
	c := &client{t: t, base: srv.URL, http: &http.Client{Jar: jar}}

	var conf obj
	c.do("GET", "/api/v1/auth/config", nil, 200, &conf)
	if conf["firstRun"] != true {
		t.Fatal("expected first run")
	}
	c.do("GET", "/api/v1/me", nil, 401, nil)
	c.do("POST", "/api/v1/auth/first-run", obj{"username": "admin", "name": "Admin", "password": "correct horse"}, 200, nil)
	var me obj
	c.do("GET", "/api/v1/me", nil, 200, &me)
	if me["isAdmin"] != true {
		t.Fatal("first user is not an administrator")
	}

	create := func(path string, body obj) string {
		var out obj
		c.do("POST", "/api/v1/"+path, body, 201, &out)
		return out["id"].(string)
	}
	sw := create("software-groups", with(meta("Games"), "os", "android", "packages", []obj{{"packageName": "com.example.game"}}))
	hw := create("hardware-groups", with(meta("No camera"), "os", "android", "features", []obj{{"featureId": "camera", "action": "block"}}))
	wf := create("wifi-groups", with(meta("Home"), "networks", []obj{{"ssid": "HomeNet", "action": "add", "security": "wpa2", "hidden": false, "autoJoin": true, "password": "secret123"}}))
	hol := create("holidays", with(meta("Winter break"), "startDate", "2026-12-24", "endDate", "2027-01-02", "behavior", "as_day", "weekday", 6))
	earn := create("earnings", with(meta("Math"), "secondsPerCorrect", 60, "maxMinutesPerWindow", 30, "skips", 3, "skipWindowMinutes", 60, "repeatPenaltyPct", 10, "repeatForgetAfter", 15, "minSeconds", 3,
		"bankable", true, "timeMultiplierPct", 100, "arcadeToLearning", false, "items", []obj{}))
	sched := create("schedules", with(meta("School days"), "windows", []obj{{"daysMask": 31, "start": "15:00", "end": "20:00", "mode": "time_limited", "limitMinutes": 60,
		"earningAllowed": true, "earningId": earn, "allowBank": true, "lockStatusBar": false}}, "holidays", []obj{{"holidayId": hol}}))
	dom := create("domain-groups", with(meta("Blocked"), "sourceUrl", "", "sourceFormat", "plain", "refreshHours", 24, "domains", []obj{{"domain": "Example.COM."}}))
	ph := create("phone-groups", with(meta("Family"), "numbers", []obj{{"number": "+1 555 0100", "label": "Mum"}}))
	place := create("places", with(meta("School"), "address", "", "lat", 43.6, "lon", -79.4, "radiusM", 150))
	var games []obj
	c.do("GET", "/api/v1/games", nil, 200, &games)
	if len(games) == 0 {
		t.Fatal("no seeded games")
	}
	gg := create("game-groups", with(meta("Fun"), "games", []obj{{"gameId": games[0]["id"]}}))
	child := create("children", with(meta("Sam"), "grade", "3", "avatarKind", "symbol", "avatarSymbol", "star", "reducedMotion", false, "colorblindMode", false,
		"highContrast", false, "arcade", []obj{{"gameGroupId": gg}}))
	// A game's own values go before its group's; what it leaves out comes from the group.
	mix := []obj{{"gameGroupId": gg, "weight": 5, "gradeOffset": 1}, {"gameId": games[0]["id"], "timeMultiplierPct": 200}}
	var mixed []obj
	c.do("POST", "/api/v1/earnings/mix", obj{"items": mix}, 200, &mixed)
	if len(mixed) != 1 || mixed[0]["weight"].(obj)["gameGroupId"] != gg || mixed[0]["gradeOffset"].(obj)["value"] != 1.0 || mixed[0]["timeMultiplierPct"].(obj)["value"] != 200.0 || mixed[0]["timeMultiplierPct"].(obj)["source"] != "game" {
		t.Fatalf("mix: %v", mixed)
	}
	var mathProfile obj
	c.do("GET", "/api/v1/earnings/"+earn, nil, 200, &mathProfile)
	c.do("POST", "/api/v1/locks", obj{"kind": "earning", "id": earn}, 200, nil)
	mathProfile["items"] = mix
	for _, k := range []string{"id", "usedBy", "createdAt", "updatedAt", "createdBy", "updatedBy"} {
		delete(mathProfile, k)
	}
	c.do("PUT", "/api/v1/earnings/"+earn, mathProfile, 200, nil)
	c.do("DELETE", "/api/v1/locks/earning/"+earn, nil, 204, nil)
	c.do("GET", "/api/v1/earnings/"+earn, nil, 200, &mathProfile)
	if items := mathProfile["items"].([]any); items[0].(obj)["weight"] != 5.0 || items[1].(obj)["weight"] != nil || items[1].(obj)["timeMultiplierPct"] != 200.0 {
		t.Fatalf("saved mix: %v", items)
	}
	create("chores", with(meta("Dishes"), "rewardSeconds", 600, "days", 127, "kind", "repeat", "children", []obj{{"childId": child}}))
	create("groups", with(meta("Parents"), "idpClaim", "parents", "rules", []obj{{"permission": "children.view", "effect": "allow"}}, "children", []obj{{"childId": child}}, "devices", []obj{}))
	cp := create("policies", with(meta("Sam weekdays"), "kind", "child", "settings", obj{"time.request_max_minutes": 30}, "items", []obj{
		{"kind": "schedule", "scheduleId": sched, "action": "", "limitMinutes": 0},
		{"kind": "software", "softwareGroupId": sw, "action": "limit", "limitMinutes": 45},
		{"kind": "domain", "domainGroupId": dom, "action": "deny", "limitMinutes": 0},
		{"kind": "phone", "phoneGroupId": ph, "action": "allow", "limitMinutes": 0},
		{"kind": "place", "placeId": place, "action": "both", "limitMinutes": 0},
		{"kind": "wifi", "wifiGroupId": wf, "action": "", "limitMinutes": 0},
	}))
	dp := create("policies", with(meta("Tablet lockdown"), "kind", "device", "os", "android", "settings", obj{}, "items", []obj{
		{"kind": "hardware", "hardwareGroupId": hw, "action": "", "limitMinutes": 0}}))
	c.do("POST", "/api/v1/policies", with(meta("Bad"), "kind", "child", "settings", obj{"no.such": true}, "items", []obj{}), 422, nil)

	// Lists carry usedBy; domains are normalised; passwords never come back.
	var sws []obj
	c.do("GET", "/api/v1/software-groups?os=android", nil, 200, &sws)
	if len(sws) != 1 || sws[0]["usedBy"].(obj)["count"].(float64) != 1 {
		t.Fatalf("usedBy: %v", sws)
	}
	var d obj
	c.do("GET", "/api/v1/domain-groups/"+dom, nil, 200, &d)
	if d["domains"].([]any)[0].(obj)["domain"] != "example.com" {
		t.Fatalf("domain not normalised: %v", d)
	}
	h := c.do("GET", "/api/v1/wifi-groups/"+wf, nil, 200, nil)
	if strings.Contains(h.Get("X-Body"), "secret123") || !strings.Contains(h.Get("X-Body"), `"hasPassword":true`) {
		t.Fatal("wifi password leaked or lost")
	}

	// Saves need the edit lock.
	upd := with(meta("Games and more"), "os", "android", "packages", []obj{{"packageName": "com.example.game"}, {"packageName": "com.example.two"}})
	c.do("PUT", "/api/v1/software-groups/"+sw, upd, 409, nil)
	c.do("POST", "/api/v1/locks", obj{"kind": "software-group", "id": sw}, 200, nil)
	c.do("PUT", "/api/v1/software-groups/"+sw, upd, 200, nil)
	c.do("DELETE", "/api/v1/locks/software-group/"+sw, nil, 204, nil)
	// Bulk edit and safe delete.
	var bulk obj
	c.do("PATCH", "/api/v1/places?ids="+place, obj{"radiusM": 300}, 200, &bulk)
	if bulk["done"].(float64) != 1 {
		t.Fatalf("bulk: %v", bulk)
	}
	var del obj
	c.do("DELETE", "/api/v1/places/"+place, nil, 200, &del)
	if len(del["removedFrom"].([]any)) != 1 {
		t.Fatalf("delete did not report the policy link: %v", del)
	}
	var defaults []obj
	c.do("GET", "/api/v1/policies?kind=device&os=android", nil, 200, &defaults)
	for _, p := range defaults {
		if p["isDefault"] == true {
			c.do("DELETE", "/api/v1/policies/"+p["id"].(string), nil, 409, nil)
		}
	}

	// Enrol a device with a CSR, then authenticate with the certificate.
	var ticket obj
	c.do("POST", "/api/v1/enrollments", obj{"os": "android"}, 201, &ticket)
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	csr, _ := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{Subject: pkix.Name{CommonName: "tablet"}}, key)
	dc := &client{t: t, base: srv.URL, http: &http.Client{}}
	var ident obj
	dc.do("POST", "/api/device/v1/enroll", obj{"token": ticket["token"], "csr": base64.StdEncoding.EncodeToString(csr),
		"info": obj{"name": "Tablet", "os": "android", "model": "Tab", "sdk": 34, "agentVersion": "d26.12.210000"}}, 200, &ident)
	devID := ident["deviceId"].(string)
	certB64 := ident["certificate"].(string)
	var sess obj
	dc.do("POST", "/api/device/v1/session", obj{"certificate": certB64, "info": obj{"os": "android"}}, 200, &sess)
	nonce := sess["nonce"].(string)
	sum := sha256.Sum256([]byte(nonce))
	sig, _ := ecdsa.SignASN1(rand.Reader, key, sum[:])
	dc.do("POST", "/api/device/v1/session", obj{"certificate": certB64, "nonce": nonce, "signature": base64.StdEncoding.EncodeToString(sig), "info": obj{"os": "android"}}, 200, &sess)
	dc.token = sess["token"].(string)
	var ci obj
	dc.do("POST", "/api/device/v1/checkin", obj{"controlTier": "device_owner", "timezone": "America/Toronto", "agentVersion": "d26.12.210000"}, 200, &ci)

	// Assign the child and link policies (needs the device's lock).
	c.do("POST", "/api/v1/locks", obj{"kind": "device", "id": devID}, 200, nil)
	c.do("PUT", "/api/v1/devices/"+devID+"/assignment", obj{"loginMode": "default_child", "defaultChildId": child, "childIds": []string{child}}, 200, nil)
	c.do("PUT", "/api/v1/devices/"+devID+"/policies", obj{"policyIds": []string{dp}}, 200, nil)
	c.do("POST", "/api/v1/locks", obj{"kind": "child", "id": child}, 200, nil)
	c.do("PUT", "/api/v1/children/"+child+"/policies", obj{"policyIds": []string{cp}}, 200, nil)
	c.do("PUT", "/api/v1/children/"+child+"/policies", obj{"policyIds": []string{dp}}, 422, nil)

	// The bundle is signed and verifies against the CA from enrolment.
	h = dc.do("GET", "/api/device/v1/bundle", nil, 200, nil)
	body := []byte(h.Get("X-Body"))
	caDER, _ := base64.StdEncoding.DecodeString(ident["ca"].(string))
	caCert, _ := x509.ParseCertificate(caDER)
	var chain [][]byte
	for _, s := range ident["serverChain"].([]any) {
		b, _ := base64.StdEncoding.DecodeString(s.(string))
		chain = append(chain, b)
	}
	at, _ := strconv.ParseInt(h.Get("X-Themis-Time"), 10, 64)
	rsig, _ := base64.StdEncoding.DecodeString(h.Get("X-Themis-Signature"))
	if err := ca.VerifyResponse(chain, caCert, "GET", "/api/device/v1/bundle", body, "n-/api/device/v1/bundle", time.Unix(at, 0), time.Now(), rsig); err != nil {
		t.Fatal("bundle signature:", err)
	}
	var bundle struct {
		Version  int `json:"version"`
		Children []struct {
			ID       string           `json:"id"`
			Settings map[string]any   `json:"settings"`
			Wifi     []map[string]any `json:"wifi"`
			Hardware map[string]any   `json:"hardware"`
		} `json:"children"`
	}
	_ = json.Unmarshal(body, &bundle)
	if bundle.Version != 2 || len(bundle.Children) != 1 || bundle.Children[0].Settings["time.request_max_minutes"] != float64(30) {
		t.Fatalf("bundle: %s", body)
	}
	if !strings.Contains(string(body), "secret123") {
		t.Fatal("wifi password should reach a device whose policy adds the network")
	}

	// Preview never carries secrets.
	h = c.do("POST", "/api/v1/preview", obj{"deviceId": devID, "childId": child, "app": "com.example.game"}, 200, nil)
	if strings.Contains(h.Get("X-Body"), "secret123") {
		t.Fatal("preview leaked a wifi password")
	}

	opsAndReports(t, c, dc, srv.URL, child)
	phase11(t, a, c, dc, srv.URL, child, devID)
	reviewed(t, a, c, dc, child, devID)
	agentAPI(t, a, c, dc, child, devID)

	// Force delete needs the PIN; the device then has to ask to reconnect.
	var pin obj
	c.do("GET", "/api/v1/devices/"+devID+"/pin", nil, 200, &pin)
	c.do("DELETE", "/api/v1/devices/"+devID+"?pin=000000x", nil, 422, nil)
	c.do("DELETE", "/api/v1/devices/"+devID+"?pin="+pin["pin"].(string), nil, 200, nil)
	now := strconv.FormatInt(time.Now().Unix(), 10)
	sum = sha256.Sum256([]byte(now))
	sig, _ = ecdsa.SignASN1(rand.Reader, key, sum[:])
	dc.token = ""
	dc.do("POST", "/api/device/v1/session", obj{"certificate": certB64, "nonce": now, "signature": base64.StdEncoding.EncodeToString(sig), "info": obj{"os": "android", "name": "Tablet"}}, 409, nil)
	var reqs []obj
	c.do("GET", "/api/v1/reconnect-requests", nil, 200, &reqs)
	if len(reqs) != 1 {
		t.Fatalf("reconnect requests: %v", reqs)
	}
	c.do("POST", "/api/v1/reconnect-requests/"+reqs[0]["id"].(string)+"/reject", nil, 200, nil)
	dc.do("POST", "/api/device/v1/session", obj{"certificate": certB64, "info": obj{"os": "android"}}, 403, nil)

	// Tokens, sessions and the activity log.
	var tok obj
	c.do("POST", "/api/v1/me/tokens", obj{"name": "script", "permissions": []string{"children.view"}}, 201, &tok)
	tc := &client{t: t, base: srv.URL, http: &http.Client{}, token: tok["token"].(string)}
	tc.do("GET", "/api/v1/children", nil, 200, nil)
	tc.do("GET", "/api/v1/users", nil, 403, nil)
	var audit []obj
	c.do("GET", "/api/v1/audit?limit=500", nil, 200, &audit)
	if len(audit) < 10 {
		t.Fatalf("activity log too short: %d", len(audit))
	}
	c.do("GET", "/healthz", nil, 200, nil)
}
