package app

import "testing"

func TestGuardianScope(t *testing.T) {
	srv, _ := newTestApp(t, nil)
	admin := client(t)
	do(t, admin, "POST", srv.URL+"/api/v1/system/setup", map[string]any{"username": "p", "password": "correct horse battery"}, nil)
	deviceID, bearer := enroll(t, srv, admin)
	_, ada := do(t, admin, "POST", srv.URL+"/api/v1/children", map[string]any{"name": "Ada", "color": "#ff8800"}, nil)
	_, ben := do(t, admin, "POST", srv.URL+"/api/v1/children", map[string]any{"name": "Ben"}, nil)
	adaID, benID := ada["id"].(string), ben["id"].(string)
	if ada["color"] != "#ff8800" {
		t.Fatalf("color: %v", ada)
	}
	if code, _ := do(t, admin, "POST", srv.URL+"/api/v1/children", map[string]any{"name": "X", "color": "red"}, nil); code != 422 {
		t.Fatal("bad colour must fail")
	}
	// A shared schedule for both children.
	code, sch := do(t, admin, "POST", srv.URL+"/api/v1/schedules", map[string]any{"name": "Both", "childIds": []string{adaID, benID},
		"windows": []map[string]any{{"days": 127, "start": "08:00", "end": "20:00", "mode": "fixed", "limitMinutes": 60}}}, nil)
	if code != 201 || len(sch["childIds"].([]any)) != 2 {
		t.Fatalf("shared schedule: %d %v", code, sch)
	}
	_, onlyBen := do(t, admin, "POST", srv.URL+"/api/v1/schedules", map[string]any{"name": "Ben only", "childIds": []string{benID}, "windows": []any{}}, nil)
	_, b := do(t, client(t), "GET", srv.URL+"/api/device/v1/rules", nil, bearer)
	for _, c := range b["children"].([]any) {
		if n := len(c.(map[string]any)["schedules"].([]any)); (c.(map[string]any)["id"] == adaID && n != 1) || (c.(map[string]any)["id"] == benID && n != 2) {
			t.Fatalf("bundle schedules: %v", c)
		}
	}
	do(t, admin, "PUT", srv.URL+"/api/v1/devices/"+deviceID+"/assignment", map[string]any{"loginMode": "default_child", "defaultChildId": benID, "childIds": []string{benID}}, nil)

	_, g := do(t, admin, "POST", srv.URL+"/api/v1/guardians", map[string]any{"username": "gran", "password": "correct horse battery", "role": "approver"}, nil)
	if code, out := do(t, admin, "PUT", srv.URL+"/api/v1/guardians/"+g["id"].(string)+"/children", map[string]any{"childIds": []string{adaID}}, nil); code != 200 || len(out["childIds"].([]any)) != 1 {
		t.Fatalf("link: %d %v", code, out)
	}
	gran := client(t)
	if code, _ := do(t, gran, "POST", srv.URL+"/api/v1/auth/login", map[string]any{"username": "gran", "password": "correct horse battery"}, nil); code != 200 {
		t.Fatal("login")
	}
	_, me := do(t, gran, "GET", srv.URL+"/api/v1/me", nil, nil)
	if len(me["childIds"].([]any)) != 1 {
		t.Fatalf("me: %v", me)
	}
	_, kids := do(t, gran, "GET", srv.URL+"/api/v1/children", nil, nil)
	if items := kids["items"].([]any); len(items) != 1 || items[0].(map[string]any)["id"] != adaID {
		t.Fatalf("children: %v", kids)
	}
	if code, _ := do(t, gran, "GET", srv.URL+"/api/v1/children/"+benID, nil, nil); code != 404 {
		t.Fatalf("other child: %d", code)
	}
	if code, _ := do(t, gran, "GET", srv.URL+"/api/v1/reports/usage?child="+benID, nil, nil); code != 404 {
		t.Fatalf("other child's report: %d", code)
	}
	_, all := do(t, gran, "GET", srv.URL+"/api/v1/schedules", nil, nil)
	if items := all["items"].([]any); len(items) != 1 {
		t.Fatalf("schedules: %v", all)
	}
	if code, _ := do(t, gran, "GET", srv.URL+"/api/v1/schedules/"+onlyBen["id"].(string), nil, nil); code != 404 {
		t.Fatalf("other schedule: %d", code)
	}
	_, devs := do(t, gran, "GET", srv.URL+"/api/v1/devices", nil, nil)
	if len(devs["items"].([]any)) != 0 {
		t.Fatalf("devices: %v", devs)
	}
	if code, _ := do(t, gran, "POST", srv.URL+"/api/v1/devices/"+deviceID+"/commands", map[string]any{"kind": "lock"}, nil); code != 404 {
		t.Fatalf("command on other child's tablet: %d", code)
	}
	// Removing Ben from the shared schedule keeps it; removing the last child deletes it.
	sid := sch["id"].(string)
	do(t, admin, "PUT", srv.URL+"/api/v1/schedules/"+sid, map[string]any{"name": "Both", "childIds": []string{adaID}, "windows": []any{}}, nil)
	do(t, admin, "DELETE", srv.URL+"/api/v1/children/"+adaID, nil, nil)
	if code, _ := do(t, admin, "GET", srv.URL+"/api/v1/schedules/"+sid, nil, nil); code != 404 {
		t.Fatalf("orphan schedule kept: %d", code)
	}
}
