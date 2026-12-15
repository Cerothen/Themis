package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestWakeUnifiedPush(t *testing.T) {
	var hits atomic.Int32
	gone := atomic.Bool{}
	ps := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Encoding") != "aes128gcm" || r.Header.Get("Urgency") != "high" {
			t.Errorf("wake must be encrypted and urgent: %v", r.Header)
		}
		hits.Add(1)
		if gone.Load() {
			w.WriteHeader(http.StatusGone)
			return
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer ps.Close()

	srv, a := newTestApp(t, nil)
	a.push.Client = ps.Client()
	admin := client(t)
	do(t, admin, "POST", srv.URL+"/api/v1/system/setup", map[string]any{"username": "p", "password": "correct horse battery"}, nil)
	id, bearer := enroll(t, srv, admin)

	code, out := do(t, client(t), "POST", srv.URL+"/api/device/v1/checkin", map[string]any{"controlTier": "device_owner"}, bearer)
	w, _ := out["wake"].(map[string]any)
	if code != 200 || w["unifiedPushVapid"] == "" || w["fcm"] != nil {
		t.Fatalf("checkin should offer UnifiedPush only: %d %v", code, out)
	}
	if code, _ := do(t, admin, "POST", srv.URL+"/api/v1/devices/"+id+"/wake", nil, nil); code != 409 {
		t.Fatalf("wake without target: %d", code)
	}
	if code, _ := do(t, client(t), "PUT", srv.URL+"/api/device/v1/wake", map[string]any{"kind": "fcm", "target": "tok"}, bearer); code != 422 {
		t.Fatalf("FCM is not configured, so its token must be refused: %d", code)
	}
	target := map[string]any{"kind": "unifiedpush", "target": ps.URL + "/up/1",
		"p256dh": "BNcRdreALRFXTkOOUHK1EtK2wtaz5Ry4YfYCA_0QTpQtUbVlUls0VJXg7A8u-Ts1XbjhazAkj7I99e8QcYP7DkM", "auth": "tBHItJI5svbpez7KI4CCXg"}
	if code, out := do(t, client(t), "PUT", srv.URL+"/api/device/v1/wake", target, bearer); code != 204 {
		t.Fatalf("register: %d %v", code, out)
	}
	_, dev := do(t, admin, "GET", srv.URL+"/api/v1/devices/"+id, nil, nil)
	if dev["wake"] != "unifiedpush" || dev["connection"] != "asleep" {
		t.Fatalf("device should be wakeable and asleep (seen just now, no socket): %v %v", dev["wake"], dev["connection"])
	}
	if code, _ := do(t, admin, "POST", srv.URL+"/api/v1/devices/"+id+"/wake", nil, nil); code != 204 || hits.Load() != 1 {
		t.Fatalf("wake now: %d hits %d", code, hits.Load())
	}
	// A queued command for a tablet with no live connection wakes it.
	if code, _ := do(t, admin, "POST", srv.URL+"/api/v1/devices/"+id+"/commands", map[string]any{"kind": "ring"}, nil); code != 201 {
		t.Fatal("ring")
	}
	for i := 0; i < 50 && hits.Load() < 2; i++ {
		time.Sleep(20 * time.Millisecond)
	}
	if hits.Load() != 2 {
		t.Fatalf("command should wake the tablet: %d", hits.Load())
	}
	// Commands closer than MinGap don't wake it again.
	do(t, admin, "POST", srv.URL+"/api/v1/devices/"+id+"/commands", map[string]any{"kind": "locate"}, nil)
	time.Sleep(100 * time.Millisecond)
	if hits.Load() != 2 {
		t.Fatalf("rate limit: %d", hits.Load())
	}
	// A gone endpoint is forgotten.
	gone.Store(true)
	do(t, admin, "POST", srv.URL+"/api/v1/devices/"+id+"/wake", nil, nil)
	_, dev = do(t, admin, "GET", srv.URL+"/api/v1/devices/"+id, nil, nil)
	if dev["wake"] != nil {
		b, _ := json.Marshal(dev)
		t.Fatalf("gone endpoint should be removed: %s", b)
	}
}
