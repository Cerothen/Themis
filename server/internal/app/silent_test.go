package app

import (
	"context"
	"testing"
	"time"
)

func TestSilentTablet(t *testing.T) {
	srv, a := newTestApp(t, nil)
	admin := client(t)
	if code, _ := do(t, admin, "POST", srv.URL+"/api/v1/system/setup", map[string]any{"username": "p", "password": "correct horse battery"}, nil); code != 201 {
		t.Fatal("setup")
	}
	deviceID, bearer := enroll(t, srv, admin)
	do(t, client(t), "POST", srv.URL+"/api/device/v1/checkin", map[string]any{"controlTier": "device_owner", "battery": 7}, bearer)
	ctx := context.Background()
	if err := a.SweepSilent(ctx); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-2 * time.Hour).UTC().Format("2006-01-02T15:04:05.000Z")
	a.DB.Exec(`UPDATE device SET last_seen_at = ? WHERE id = ?`, old, deviceID)
	a.SweepSilent(ctx)
	a.SweepSilent(ctx) // told once only
	_, dev := do(t, admin, "GET", srv.URL+"/api/v1/devices/"+deviceID, nil, nil)
	if dev["silentSince"] == nil {
		t.Fatalf("not marked silent: %v", dev)
	}
	do(t, client(t), "POST", srv.URL+"/api/device/v1/checkin", map[string]any{"controlTier": "device_owner", "battery": 80}, bearer)
	a.SweepSilent(ctx)
	_, dev = do(t, admin, "GET", srv.URL+"/api/v1/devices/"+deviceID, nil, nil)
	if dev["silentSince"] != nil {
		t.Fatalf("still silent after check-in: %v", dev)
	}
	_, log := do(t, admin, "GET", srv.URL+"/api/v1/audit?q=device.", nil, nil)
	n := map[string]int{}
	for _, it := range log["items"].([]any) {
		n[it.(map[string]any)["action"].(string)]++
	}
	if n["device.silent"] != 1 || n["device.back"] != 1 {
		t.Fatalf("audit: %v", n)
	}
}
