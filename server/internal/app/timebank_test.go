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
	_, list = do(t, admin, "GET", srv.URL+"/api/v1/time-bank?child="+kidID, nil, nil)
	b := list["items"].([]any)[0].(map[string]any)
	if b["seconds"].(float64) != 840 || b["minutes"].(float64) != 14 || b["deviceId"] != devID {
		t.Fatalf("balance: %v", b)
	}
	url := srv.URL + "/api/v1/children/" + kidID + "/time-bank"
	if code, _ := do(t, admin, "POST", url, map[string]any{"minutes": 0}, nil); code != 422 {
		t.Fatalf("zero: %d", code)
	}
	code, cmd := do(t, admin, "POST", url, map[string]any{"minutes": -5, "deviceId": devID}, nil)
	if code != 201 || cmd["kind"] != "adjust_bank" {
		t.Fatalf("adjust: %d %v", code, cmd)
	}
}
