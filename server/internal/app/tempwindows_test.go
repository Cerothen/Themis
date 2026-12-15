package app

import (
	"testing"
	"time"
)

func TestTempWindows(t *testing.T) {
	srv, _ := newTestApp(t, nil)
	admin := client(t)
	if code, _ := do(t, admin, "POST", srv.URL+"/api/v1/system/setup", map[string]any{"username": "p", "password": "correct horse battery"}, nil); code != 201 {
		t.Fatal("setup")
	}
	_, bearer := enroll(t, srv, admin)
	_, kid := do(t, admin, "POST", srv.URL+"/api/v1/children", map[string]any{"name": "Ada"}, nil)
	kidID := kid["id"].(string)
	start := srv.URL + "/api/v1/children/" + kidID + "/temp-windows"
	if code, _ := do(t, admin, "POST", start, map[string]any{"mode": "fixed", "minutes": 60}, nil); code != 422 {
		t.Fatalf("fixed without a limit: %d", code)
	}
	code, w := do(t, admin, "POST", start, map[string]any{"mode": "unlimited", "minutes": 360}, nil)
	if code != 201 || w["mode"] != "unlimited" {
		t.Fatalf("start: %d %v", code, w)
	}
	_, bundle := do(t, client(t), "GET", srv.URL+"/api/device/v1/rules", nil, bearer)
	tw := bundle["children"].([]any)[0].(map[string]any)["temp_windows"].([]any)
	if len(tw) != 1 || tw[0].(map[string]any)["id"] != w["id"] {
		t.Fatalf("bundle: %v", tw)
	}

	// A window started on the tablet replaces the running one and is kept once.
	now := time.Now().UTC()
	dev := map[string]any{"id": "tablet-1", "child_id": kidID, "mode": "pause", "limit_minutes": 0,
		"starts_at": now.Format(time.RFC3339Nano), "ends_at": now.Add(30 * time.Minute).Format(time.RFC3339Nano)}
	for i := 0; i < 2; i++ {
		if code, out := do(t, client(t), "POST", srv.URL+"/api/device/v1/events", map[string]any{"ledger": []any{}, "temp_windows": []any{dev}}, bearer); code >= 300 {
			t.Fatalf("upload: %d %v", code, out)
		}
	}
	_, list := do(t, admin, "GET", srv.URL+"/api/v1/temp-windows?hours=0", nil, nil)
	items := list["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["id"] != "tablet-1" || items[0].(map[string]any)["source"] != "device" {
		t.Fatalf("running after tablet window: %v", items)
	}

	// End it now.
	if code, out := do(t, admin, "PATCH", srv.URL+"/api/v1/temp-windows/tablet-1", map[string]any{"endsAt": now.Add(-time.Minute).Format(time.RFC3339)}, nil); code != 200 {
		t.Fatalf("end: %d %v", code, out)
	}
	_, list = do(t, admin, "GET", srv.URL+"/api/v1/temp-windows?hours=0", nil, nil)
	if n := len(list["items"].([]any)); n != 0 {
		t.Fatalf("still running: %v", list)
	}
	if code, _ := do(t, admin, "PATCH", srv.URL+"/api/v1/temp-windows/tablet-1", map[string]any{"endsAt": now.Add(time.Hour).Format(time.RFC3339)}, nil); code != 422 {
		t.Fatalf("moving an ended window: %d", code)
	}
}
