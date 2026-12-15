package app

import "testing"

func TestCalls(t *testing.T) {
	srv, _ := newTestApp(t, nil)
	admin := client(t)
	if code, _ := do(t, admin, "POST", srv.URL+"/api/v1/system/setup", map[string]any{"username": "p", "password": "correct horse battery"}, nil); code != 201 {
		t.Fatal("setup")
	}
	devID, bearer := enroll(t, srv, admin)
	_, kid := do(t, admin, "POST", srv.URL+"/api/v1/children", map[string]any{"name": "Ada"}, nil)
	kidID := kid["id"].(string)
	do(t, admin, "PUT", srv.URL+"/api/v1/devices/"+devID+"/assignment", map[string]any{"childIds": []string{kidID}, "defaultChildId": kidID, "loginMode": "default_child"}, nil)

	every := map[string]any{"restrictIncoming": true, "restrictOutgoing": false, "allCalls": "none", "unknownCalls": "none",
		"numbers": []any{map[string]any{"number": "(416) 555-0100", "label": "Mom", "allow": "both"}, map[string]any{"number": "416-555-0199", "allow": "incoming"}}}
	if code, out := do(t, admin, "PUT", srv.URL+"/api/v1/everyone/calls", every, nil); code != 200 || out["numbers"].([]any)[1].(map[string]any)["number"] != "4165550100" {
		t.Fatalf("everyone: %d %v", code, out)
	}
	if code, _ := do(t, admin, "PUT", srv.URL+"/api/v1/everyone/calls", map[string]any{"allCalls": "both", "unknownCalls": "both", "numbers": []any{map[string]any{"number": "abc", "allow": "both"}}}, nil); code != 422 {
		t.Fatalf("bad number: %d", code)
	}
	childURL := srv.URL + "/api/v1/children/" + kidID + "/calls"
	_, c := do(t, admin, "GET", childURL, nil, nil)
	if c["useEveryone"] != true || c["allCalls"] != "none" || len(c["everyoneNumbers"].([]any)) != 2 {
		t.Fatalf("inherited: %v", c)
	}
	// The child keeps everyone's settings but overrides one number.
	if code, out := do(t, admin, "PUT", childURL, map[string]any{"useEveryone": true, "restrictIncoming": false, "restrictOutgoing": false, "allCalls": "both", "unknownCalls": "both",
		"numbers": []any{map[string]any{"number": "4165550199", "allow": "none"}}}, nil); code != 200 || out["useEveryone"] != true {
		t.Fatalf("child: %d %v", code, out)
	}
	_, bundle := do(t, client(t), "GET", srv.URL+"/api/device/v1/rules", nil, bearer)
	calls := bundle["children"].([]any)[0].(map[string]any)["calls"].(map[string]any)
	nums := map[string]string{}
	for _, n := range calls["numbers"].([]any) {
		nums[n.(map[string]any)["number"].(string)] = n.(map[string]any)["allow"].(string)
	}
	if calls["restrict_incoming"] != true || calls["all"] != "none" || nums["4165550199"] != "none" || nums["4165550100"] != "both" {
		t.Fatalf("bundle calls: %v", calls)
	}

	phone := "+14165550123"
	do(t, client(t), "POST", srv.URL+"/api/device/v1/checkin", map[string]any{"controlTier": "device_owner", "phoneNumber": phone}, bearer)
	_, dev := do(t, admin, "GET", srv.URL+"/api/v1/devices/"+devID, nil, nil)
	if dev["phoneNumber"] != phone {
		t.Fatalf("phone number: %v", dev["phoneNumber"])
	}
	up := map[string]any{"ledger": []any{}, "calls": []any{
		map[string]any{"id": 7, "child_id": kidID, "number": "4165550100", "direction": "incoming", "started_at": "2099-01-01T10:00:00Z", "duration_s": 61},
		map[string]any{"id": 8, "child_id": kidID, "number": "911", "direction": "outgoing", "started_at": "2099-01-01T11:00:00Z", "duration_s": 5, "emergency": true},
	}}
	for i := 0; i < 2; i++ {
		if code, out := do(t, client(t), "POST", srv.URL+"/api/device/v1/events", up, bearer); code >= 300 {
			t.Fatalf("upload: %d %v", code, out)
		}
	}
	_, rep := do(t, admin, "GET", srv.URL+"/api/v1/reports/calls?child="+kidID, nil, nil)
	items := rep["items"].([]any)
	if len(items) != 2 || items[0].(map[string]any)["emergency"] != true || items[1].(map[string]any)["label"] != "Mom" {
		t.Fatalf("report: %v", items)
	}
}

func TestLiveInputNeedsSharing(t *testing.T) {
	srv, _ := newTestApp(t, nil)
	admin := client(t)
	do(t, admin, "POST", srv.URL+"/api/v1/system/setup", map[string]any{"username": "p", "password": "correct horse battery"}, nil)
	devID, _ := enroll(t, srv, admin)
	if code, _ := do(t, admin, "POST", srv.URL+"/api/v1/devices/"+devID+"/live/input", map[string]any{"kind": "tap", "x": 0.5, "y": 0.5}, nil); code != 409 {
		t.Fatalf("input without sharing: %d", code)
	}
	if code, _ := do(t, admin, "POST", srv.URL+"/api/v1/devices/"+devID+"/live/input", map[string]any{"kind": "tap", "x": 2}, nil); code != 422 {
		t.Fatalf("out of range: %d", code)
	}
}
