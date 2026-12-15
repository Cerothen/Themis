package app

import "testing"

func TestTimeBank(t *testing.T) {
	srv, _ := newTestApp(t, nil)
	admin := client(t)
	if code, _ := do(t, admin, "POST", srv.URL+"/api/v1/system/setup", map[string]any{"username": "p", "password": "correct horse battery"}, nil); code != 201 {
		t.Fatal("setup")
	}
	devID, bearer := enroll(t, srv, admin)
	_, kid := do(t, admin, "POST", srv.URL+"/api/v1/children", map[string]any{"name": "Ada"}, nil)
	kidID := kid["id"].(string)
	do(t, admin, "PUT", srv.URL+"/api/v1/devices/"+devID+"/assignment", map[string]any{"childIds": []string{kidID}, "defaultChildId": kidID, "loginMode": "default_child"}, nil)

	_, list := do(t, admin, "GET", srv.URL+"/api/v1/time-bank", nil, nil)
	items := list["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["seconds"].(float64) != 0 {
		t.Fatalf("empty bank: %v", list)
	}
	entries := []any{
		map[string]any{"kind": "banked", "seconds": 1200, "ref": "s/0/2026-12-15", "child_id": kidID, "device_id": devID, "device_seq": 1, "occurred_at": "2099-01-01T10:00:00Z"},
		map[string]any{"kind": "bank_spent", "seconds": 300, "ref": "s/0/2026-12-16", "child_id": kidID, "device_id": devID, "device_seq": 2, "occurred_at": "2099-01-01T11:00:00Z"},
		map[string]any{"kind": "expired", "seconds": 60, "child_id": kidID, "device_id": devID, "device_seq": 3, "occurred_at": "2099-01-01T12:00:00Z"},
	}
	if code, out := do(t, client(t), "POST", srv.URL+"/api/device/v1/events", map[string]any{"ledger": entries}, bearer); code >= 300 {
		t.Fatalf("upload: %d %v", code, out)
	}
	// A second tablet adds to the same bank: it is the child's, not the tablet's.
	dev2, bearer2 := enroll(t, srv, admin)
	more := []any{map[string]any{"kind": "banked", "seconds": 60, "child_id": kidID, "device_seq": 1, "occurred_at": "2099-01-01T13:00:00Z"}}
	if code, out := do(t, client(t), "POST", srv.URL+"/api/device/v1/events", map[string]any{"ledger": more}, bearer2); code >= 300 {
		t.Fatalf("upload 2: %d %v", code, out)
	}
	_ = dev2
	_, list = do(t, admin, "GET", srv.URL+"/api/v1/time-bank?child="+kidID, nil, nil)
	b := list["items"].([]any)[0].(map[string]any)
	if b["seconds"].(float64) != 900 || b["minutes"].(float64) != 15 || b["childId"] != kidID {
		t.Fatalf("balance: %v", b)
	}
	// Each device sees the other's window time, and the whole bank with its own entries up to ledger_seq.
	used := []any{map[string]any{"kind": "used", "seconds": 1200, "ref": "s/0/2099-01-01", "child_id": kidID, "device_seq": 2, "occurred_at": "2099-01-01T13:05:00Z"}}
	usage := []any{map[string]any{"day": "2099-01-01", "child_id": kidID, "package": "com.game", "seconds": 1200}}
	do(t, client(t), "POST", srv.URL+"/api/device/v1/events", map[string]any{"ledger": used, "usage": usage}, bearer2)
	_, st := do(t, client(t), "GET", srv.URL+"/api/device/v1/shared-time", nil, bearer)
	sc := st["children"].([]any)[0].(map[string]any)
	if st["ledger_seq"].(float64) != 3 || sc["bank_seconds"].(float64) != 900 {
		t.Fatalf("shared bank: %v", st)
	}
	var sawUsed bool
	for _, l := range sc["ledger"].([]any) {
		m := l.(map[string]any)
		if m["kind"] == "used" && m["ref"] == "s/0/2099-01-01" && m["seconds"].(float64) == 1200 {
			sawUsed = true
		}
		if m["ref"] == "s/0/2026-12-15" {
			t.Fatalf("own entries must not come back: %v", m)
		}
	}
	if !sawUsed || len(sc["usage"].([]any)) != 1 {
		t.Fatalf("shared ledger/usage: %v", sc)
	}
	// A window is banked once per child: a second device's banked entry for the same window is dropped.
	dupBank := []any{map[string]any{"kind": "banked", "seconds": 600, "ref": "s/0/2026-12-15", "child_id": kidID, "device_seq": 3, "occurred_at": "2099-01-01T14:00:00Z"}}
	do(t, client(t), "POST", srv.URL+"/api/device/v1/events", map[string]any{"ledger": dupBank}, bearer2)
	if _, l := do(t, admin, "GET", srv.URL+"/api/v1/time-bank", nil, nil); l["items"].([]any)[0].(map[string]any)["seconds"].(float64) != 900 {
		t.Fatalf("banked twice: %v", l)
	}
	// Overuse is logged once per window; a later report raises the amount.
	for _, sec := range []int{120, 300} {
		ov := []any{map[string]any{"child_id": kidID, "ref": "s/0/2099-01-01", "seconds": sec}}
		if code, out := do(t, client(t), "POST", srv.URL+"/api/device/v1/events", map[string]any{"ledger": []any{}, "overuse": ov}, bearer); code >= 300 {
			t.Fatalf("overuse: %d %v", code, out)
		}
	}
	_, logs := do(t, admin, "GET", srv.URL+"/api/v1/audit?q=overused", nil, nil)
	n := 0
	for _, e := range logs["items"].([]any) {
		if m := e.(map[string]any); m["action"] == "child.time_overused" {
			n++
			if m["details"].(map[string]any)["seconds"].(float64) != 300 {
				t.Fatalf("overuse amount: %v", m)
			}
		}
	}
	if n != 1 {
		t.Fatalf("overuse entries: %d %v", n, logs)
	}
	url := srv.URL + "/api/v1/children/" + kidID + "/time-bank"
	if code, _ := do(t, admin, "POST", url, map[string]any{"minutes": 0}, nil); code != 422 {
		t.Fatalf("zero: %d", code)
	}
	if code, out := do(t, admin, "POST", url, map[string]any{"minutes": -5, "note": "for the dishes"}, nil); code != 200 || out["seconds"].(float64) != 600 {
		t.Fatalf("remove: %d %v", code, out)
	}
	if code, out := do(t, admin, "POST", url, map[string]any{"minutes": -60}, nil); code != 200 || out["seconds"].(float64) != 0 {
		t.Fatalf("remove capped: %d %v", code, out)
	}
	if code, out := do(t, admin, "POST", url, map[string]any{"minutes": 2.5}, nil); code != 200 || out["seconds"].(float64) != 150 {
		t.Fatalf("add: %d %v", code, out)
	}
}
