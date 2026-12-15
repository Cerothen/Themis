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
