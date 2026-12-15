package app

import "testing"

func TestTimeRequests(t *testing.T) {
	srv, _ := newTestApp(t, nil)
	admin := client(t)
	if code, _ := do(t, admin, "POST", srv.URL+"/api/v1/system/setup", map[string]any{"username": "p", "password": "correct horse battery"}, nil); code != 201 {
		t.Fatal("setup")
	}
	deviceID, bearer := enroll(t, srv, admin)
	_, kid := do(t, admin, "POST", srv.URL+"/api/v1/children", map[string]any{"name": "Ada"}, nil)
	ask := map[string]any{"child_id": kid["id"], "minutes": 30, "reason": "Finishing a level"}
	code, req := do(t, client(t), "POST", srv.URL+"/api/device/v1/time-requests", ask, bearer)
	if code != 201 || req["status"] != "pending" || req["childName"] != "Ada" {
		t.Fatalf("ask: %d %v", code, req)
	}
	if _, again := do(t, client(t), "POST", srv.URL+"/api/device/v1/time-requests", ask, bearer); again["id"] != req["id"] {
		t.Fatal("second ask while pending must return the same request")
	}
	if code, _ := do(t, client(t), "POST", srv.URL+"/api/device/v1/time-requests", map[string]any{"child_id": "nope", "minutes": 30}, bearer); code != 422 {
		t.Fatalf("unknown child: %d", code)
	}
	_, list := do(t, admin, "GET", srv.URL+"/api/v1/time-requests", nil, nil)
	if len(list["items"].([]any)) != 1 {
		t.Fatalf("pending: %v", list)
	}
	url := srv.URL + "/api/v1/time-requests/" + req["id"].(string) + "/decision"
	code, dec := do(t, admin, "POST", url, map[string]any{"approve": true, "minutes": 15}, nil)
	if code != 200 || dec["status"] != "approved" || dec["grantedMinutes"].(float64) != 15 {
		t.Fatalf("decide: %d %v", code, dec)
	}
	if code, _ := do(t, admin, "POST", url, map[string]any{"approve": false}, nil); code != 409 {
		t.Fatalf("second decision: %d", code)
	}
	_, cmds := do(t, admin, "GET", srv.URL+"/api/v1/devices/"+deviceID+"/commands", nil, nil)
	found := false
	for _, c := range cmds["items"].([]any) {
		m := c.(map[string]any)
		if m["kind"] == "answer_time_request" && m["payload"].(map[string]any)["minutes"].(float64) == 15 {
			found = true
		}
	}
	if !found {
		t.Fatalf("no answer command: %v", cmds)
	}
	_, pending := do(t, admin, "GET", srv.URL+"/api/v1/time-requests", nil, nil)
	if len(pending["items"].([]any)) != 0 {
		t.Fatal("answered request still pending")
	}
}

func TestAdjustTime(t *testing.T) {
	srv, _ := newTestApp(t, nil)
	admin := client(t)
	if code, _ := do(t, admin, "POST", srv.URL+"/api/v1/system/setup", map[string]any{"username": "p", "password": "correct horse battery"}, nil); code != 201 {
		t.Fatal("setup")
	}
	deviceID, bearer := enroll(t, srv, admin)
	_, kid := do(t, admin, "POST", srv.URL+"/api/v1/children", map[string]any{"name": "Ada"}, nil)
	url := srv.URL + "/api/v1/children/" + kid["id"].(string) + "/adjust-time"
	if code, _ := do(t, admin, "POST", url, map[string]any{"minutes": 10}, nil); code != 409 {
		t.Fatalf("no tablet in use: %d", code)
	}
	if code, _ := do(t, admin, "POST", url, map[string]any{"minutes": 0.3, "deviceId": deviceID}, nil); code != 422 {
		t.Fatalf("not a quarter minute: %d", code)
	}
	do(t, client(t), "PUT", srv.URL+"/api/device/v1/now", map[string]any{"childId": kid["id"], "state": "limited", "remainingSeconds": 60}, bearer)
	code, cmd := do(t, admin, "POST", url, map[string]any{"minutes": -2.5, "note": "Chores not done"}, nil)
	if code != 201 || cmd["kind"] != "adjust_time" || cmd["deviceId"] != deviceID || cmd["payload"].(map[string]any)["seconds"].(float64) != -150 {
		t.Fatalf("adjust: %d %v", code, cmd)
	}
	// The tablet reports the penalty as a 'taken' ledger entry.
	entry := map[string]any{"kind": "taken", "seconds": 150, "ref": "w1", "child_id": kid["id"], "device_id": deviceID, "device_seq": 1, "occurred_at": "2026-12-15T12:00:00Z"}
	if code, out := do(t, client(t), "POST", srv.URL+"/api/device/v1/events", map[string]any{"ledger": []any{entry}}, bearer); code >= 300 {
		t.Fatalf("taken entry: %d %v", code, out)
	}
	_, log := do(t, admin, "GET", srv.URL+"/api/v1/audit?limit=50", nil, nil)
	seen := map[string]int{}
	for _, it := range log["items"].([]any) {
		m := it.(map[string]any)
		seen[m["action"].(string)]++
		if m["action"] == "create-child" && (m["targetName"] != "Ada" || m["actorName"] != "p") {
			// create-child logs the new child itself.
			t.Fatalf("create-child entry: %v", m)
		}
		if m["action"] == "child.adjust_time" && m["targetName"] != "Ada" {
			t.Fatalf("adjust entry: %v", m)
		}
	}
	if seen["child.adjust_time"] != 1 || seen["adjust-child-time"] != 0 || seen["create-child"] != 1 || seen["login"] != 0 {
		t.Fatalf("audit actions: %v", seen)
	}
	if code, out := do(t, admin, "GET", srv.URL+"/api/v1/audit?q=adjust", nil, nil); code != 200 || len(out["items"].([]any)) != 1 {
		t.Fatalf("filter: %d %v", code, out)
	}
}
