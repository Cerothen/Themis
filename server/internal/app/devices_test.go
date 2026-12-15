package app

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

func TestDeviceEnrollmentAndCommands(t *testing.T) {
	srv, _ := newTestApp(t, nil)
	admin := client(t)
	if code, _ := do(t, admin, "POST", srv.URL+"/api/v1/system/setup", map[string]any{"username": "p", "password": "correct horse battery"}, nil); code != 201 {
		t.Fatal("setup")
	}

	// Guardian creates an enrollment token.
	code, enr := do(t, admin, "POST", srv.URL+"/api/v1/enrollment-tokens", map[string]any{"preset": map[string]any{"child": "abc"}}, nil)
	if code != 201 {
		t.Fatalf("enrollment: %d %v", code, enr)
	}
	var qr map[string]any
	_ = json.Unmarshal([]byte(enr["qrText"].(string)), &qr)
	if qr["token"] != enr["token"] || !strings.HasPrefix(qr["url"].(string), "http://127.0.0.1") {
		t.Fatalf("qr payload: %v", qr)
	}

	// Device enrolls with a P-256 key.
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	dev := client(t)
	code, out := do(t, dev, "POST", srv.URL+"/api/device/v1/enroll", map[string]any{
		"token": enr["token"], "publicKey": base64.StdEncoding.EncodeToString(der),
		"name": "Kid tablet", "platform": "android", "model": "Tab", "sdk": 34,
	}, nil)
	if code != 201 || out["preset"].(map[string]any)["child"] != "abc" {
		t.Fatalf("enroll: %d %v", code, out)
	}
	deviceID := out["deviceId"].(string)
	if code, _ := do(t, dev, "POST", srv.URL+"/api/device/v1/enroll", map[string]any{
		"token": enr["token"], "publicKey": base64.StdEncoding.EncodeToString(der), "name": "again", "platform": "android",
	}, nil); code != 401 {
		t.Fatalf("token reuse must fail: %d", code)
	}

	// Challenge, sign, token.
	_, ch := do(t, dev, "POST", srv.URL+"/api/device/v1/auth/challenge", map[string]any{"deviceId": deviceID}, nil)
	nonce := ch["nonce"].(string)
	digest := sha256.Sum256([]byte(nonce))
	sig, _ := ecdsa.SignASN1(rand.Reader, key, digest[:])
	code, tok := do(t, dev, "POST", srv.URL+"/api/device/v1/auth/token", map[string]any{
		"deviceId": deviceID, "nonce": nonce, "signature": base64.StdEncoding.EncodeToString(sig)}, nil)
	if code != 200 {
		t.Fatalf("token: %d %v", code, tok)
	}
	bearer := map[string]string{"Authorization": "Bearer " + tok["token"].(string)}
	if code, _ := do(t, dev, "POST", srv.URL+"/api/device/v1/auth/token", map[string]any{
		"deviceId": deviceID, "nonce": nonce, "signature": base64.StdEncoding.EncodeToString(sig)}, nil); code != 401 {
		t.Fatalf("nonce reuse must fail: %d", code)
	}

	// Check-in with capabilities.
	code, ci := do(t, dev, "POST", srv.URL+"/api/device/v1/checkin", map[string]any{
		"controlTier": "device_owner", "timezone": "America/Toronto", "battery": 80,
		"capabilities": []map[string]any{{"feature": "screen.snapshot", "available": true}},
	}, bearer)
	if code != 200 || ci["checkinScreenOffSec"].(float64) != 1200 {
		t.Fatalf("checkin: %d %v", code, ci)
	}
	if code, _ := do(t, dev, "POST", srv.URL+"/api/device/v1/checkin", map[string]any{"controlTier": "notify"}, nil); code != 401 {
		t.Fatalf("checkin without token: %d", code)
	}
	_, d := do(t, admin, "GET", srv.URL+"/api/v1/devices/"+deviceID, nil, nil)
	if d["controlTier"] != "device_owner" || len(d["capabilities"].([]any)) != 1 {
		t.Fatalf("device view: %v", d)
	}

	// Command queued while offline, delivered on connect, acked over the socket.
	code, cmd := do(t, admin, "POST", srv.URL+"/api/v1/devices/"+deviceID+"/commands", map[string]any{"kind": "lock"}, nil)
	if code != 201 || cmd["status"] != "queued" {
		t.Fatalf("enqueue: %d %v", code, cmd)
	}
	if code, _ := do(t, admin, "POST", srv.URL+"/api/v1/devices/"+deviceID+"/commands", map[string]any{"kind": "explode"}, nil); code != 422 {
		t.Fatalf("bad kind: %d", code)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")

	// Guardian event stream (session cookie).
	cookies := admin.Jar.Cookies(mustURL(srv.URL))
	hdr := http.Header{}
	for _, c := range cookies {
		hdr.Add("Cookie", c.Name+"="+c.Value)
	}
	hdr.Set("Origin", srv.URL)
	gws, _, err := websocket.Dial(ctx, wsURL+"/api/v1/ws", &websocket.DialOptions{HTTPHeader: hdr})
	if err != nil {
		t.Fatalf("guardian ws: %v", err)
	}
	defer gws.CloseNow()

	dws, _, err := websocket.Dial(ctx, wsURL+"/api/device/v1/ws", &websocket.DialOptions{HTTPHeader: http.Header{"Authorization": {bearer["Authorization"]}}})
	if err != nil {
		t.Fatalf("device ws: %v", err)
	}
	defer dws.CloseNow()
	var m struct {
		Type string          `json:"type"`
		ID   string          `json:"id"`
		Data json.RawMessage `json:"data"`
	}
	if err := wsjson.Read(ctx, dws, &m); err != nil || m.Type != "command" || m.ID != cmd["id"] {
		t.Fatalf("expected queued command, got %+v %v", m, err)
	}
	if err := wsjson.Write(ctx, dws, map[string]any{"type": "ack", "id": m.ID, "data": map[string]any{"ok": true}}); err != nil {
		t.Fatal(err)
	}

	// Guardian sees online, delivered and done events.
	seen := map[string]bool{}
	for !(seen["online"] && seen["done"]) {
		var ev struct {
			Type string         `json:"type"`
			Data map[string]any `json:"data"`
		}
		if err := wsjson.Read(ctx, gws, &ev); err != nil {
			t.Fatalf("guardian events: %v (seen %v)", err, seen)
		}
		if ev.Type == "device.status" && ev.Data["online"] == true {
			seen["online"] = true
		}
		if ev.Type == "command.updated" && ev.Data["status"] == "done" {
			seen["done"] = true
		}
	}
	_, list := do(t, admin, "GET", srv.URL+"/api/v1/devices", nil, nil)
	if list["items"].([]any)[0].(map[string]any)["online"] != true {
		t.Fatalf("device should be online: %v", list)
	}
}

func mustURL(s string) *url.URL { u, _ := url.Parse(s); return u }

func TestOffboardForgetsDevice(t *testing.T) {
	srv, _ := newTestApp(t, nil)
	admin := client(t)
	if code, _ := do(t, admin, "POST", srv.URL+"/api/v1/system/setup", map[string]any{"username": "p", "password": "correct horse battery"}, nil); code != 201 {
		t.Fatal("setup")
	}
	deviceID, bearer := enroll(t, srv, admin)
	_, cmd := do(t, admin, "POST", srv.URL+"/api/v1/devices/"+deviceID+"/commands", map[string]any{"kind": "offboard"}, nil)
	// A failed offboard keeps the device.
	_, c2 := do(t, admin, "POST", srv.URL+"/api/v1/devices/"+deviceID+"/commands", map[string]any{"kind": "offboard"}, nil)
	if code, _ := do(t, client(t), "POST", srv.URL+"/api/device/v1/commands/"+c2["id"].(string)+"/ack", map[string]any{"ok": false}, bearer); code != 200 {
		t.Fatalf("failed ack: %d", code)
	}
	if code, _ := do(t, admin, "GET", srv.URL+"/api/v1/devices/"+deviceID, nil, nil); code != 200 {
		t.Fatalf("device gone after failed offboard: %d", code)
	}
	if code, out := do(t, client(t), "POST", srv.URL+"/api/device/v1/commands/"+cmd["id"].(string)+"/ack", map[string]any{"ok": true}, bearer); code != 200 {
		t.Fatalf("ack: %d %v", code, out)
	}
	if code, _ := do(t, admin, "GET", srv.URL+"/api/v1/devices/"+deviceID, nil, nil); code != 404 {
		t.Fatalf("device kept after offboard: %d", code)
	}
}
