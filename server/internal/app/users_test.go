package app

import (
	"strings"
	"testing"
)

// User accounts of a device: reported at check-in, linked to a child and an app list, and with
// the app in another account enrolled below its device.
func TestDeviceUsers(t *testing.T) {
	_, c := startWithAdmin(t)
	sam, ana := newChild(c, "Sam"), newChild(c, "Ana")
	apps := createdID(c, "/api/v1/software-groups", obj{"name": "School", "os": "android", "packages": []obj{{"packageName": "org.school"}}})
	main := obj{"key": "0", "name": "Main", "kind": "main", "managed": true}
	second := obj{"key": "10", "name": "Sam", "kind": "user", "managed": true}
	d := enrolTablet(t, c, "users", []obj{main})

	// The app in the new account enrols with a ticket its device asked for, before it is reported.
	var ticket obj
	d.do("POST", "/api/device/v1/users/ticket", nil, 200, &ticket)
	u := enrolWith(t, c, ticket["token"], obj{"userKey": "10", "userName": "Sam"})
	u.do("POST", "/api/device/v1/users/ticket", nil, 403, nil)
	var dev obj
	c.do("GET", "/api/v1/devices/"+u.id, nil, 200, &dev)
	if dev["name"] != "Tablet · Sam" || dev["parentId"] != d.id {
		t.Fatalf("the account's device: %v", dev)
	}
	report := func(users ...obj) {
		t.Helper()
		d.do("POST", "/api/device/v1/checkin", obj{"controlTier": "device_owner", "users": users}, 200, nil)
	}
	report(main)
	report(main, second)

	c.do("POST", "/api/v1/locks", obj{"kind": "device", "id": d.id}, 200, nil)
	assignment := obj{"loginMode": "default_child", "defaultChildId": ana, "childIds": []string{}, "users": []obj{{"key": "0", "softwareGroupId": nil}, {"key": "10", "childId": sam, "softwareGroupId": apps}}}
	var got obj
	c.do("PUT", "/api/v1/devices/"+d.id+"/assignment", assignment, 200, &got)
	users := got["users"].([]any)
	if len(users) != 2 || users[0].(obj)["key"] != "0" || users[1].(obj)["childId"] != sam || users[1].(obj)["deviceId"] != u.id || len(got["childIds"].([]any)) != 2 {
		t.Fatalf("assignment: %v", got)
	}

	bundle := func(x *tablet) obj {
		t.Helper()
		var b obj
		x.do("GET", "/api/device/v1/bundle", nil, 200, &b)
		return b["device"].(obj)
	}
	if b := bundle(d); b["defaultChildId"] != ana || b["onlyApps"] != nil {
		t.Errorf("main account: %v", b)
	}
	pin := bundle(d)["overridePinHash"]
	b := bundle(u)
	if b["defaultChildId"] != sam || b["loginMode"] != "default_child" || b["overridePinHash"] != pin || pin == nil {
		t.Errorf("second account: %v", b)
	}
	if only, _ := b["onlyApps"].(obj); only["name"] != "School" || only["packages"].([]any)[0] != "org.school" {
		t.Errorf("app list: %v", b["onlyApps"])
	}
	var all struct{ Children []obj }
	u.do("GET", "/api/device/v1/bundle", nil, 200, &all)
	if len(all.Children) != 2 {
		t.Errorf("the account can't be switched to the other child: %v", all.Children)
	}

	// Without a link the account does what the device does.
	assignment["users"] = []obj{{"key": "10"}}
	c.do("PUT", "/api/v1/devices/"+d.id+"/assignment", assignment, 200, nil)
	if b := bundle(u); b["loginMode"] != "default_child" || b["defaultChildId"] != ana || b["onlyApps"] != nil {
		t.Errorf("unlinked account: %v", b)
	}
	assignment["loginMode"] = "ask"
	c.do("PUT", "/api/v1/devices/"+d.id+"/assignment", assignment, 200, nil)
	if b := bundle(u); b["loginMode"] != "ask" {
		t.Errorf("unlinked account of a device that asks: %v", b)
	}

	// The two are one device in lists and on the dashboard.
	var listed []obj
	c.do("GET", "/api/v1/devices", nil, 200, &listed)
	if len(listed) != 1 || listed[0]["id"] != d.id {
		t.Errorf("devices: %v", listed)
	}
	u.do("PUT", "/api/device/v1/now", obj{"childId": sam, "state": "unlimited", "package": "org.school"}, 204, nil)
	var live struct{ Devices []obj }
	c.do("GET", "/api/v1/live", nil, 200, &live)
	if len(live.Devices) != 1 || live.Devices[0]["id"] != d.id || live.Devices[0]["name"] != "Tablet" || live.Devices[0]["now"].(obj)["childId"] != sam {
		t.Errorf("dashboard: %v", live.Devices)
	}

	// A pause and a message reach every account; a screenshot is one account's.
	for _, kind := range []string{"pause_restrictions", "message", "screenshot"} {
		c.do("POST", "/api/v1/devices/"+d.id+"/commands", obj{"kind": kind, "payload": obj{"minutes": 15}}, 201, nil)
	}
	var cmds []obj
	u.do("GET", "/api/device/v1/commands", nil, 200, &cmds)
	if len(cmds) != 2 {
		t.Errorf("commands for the account: %v", cmds)
	}
	for _, x := range cmds {
		if p, _ := x["payload"].(obj); x["kind"] == "pause_restrictions" && p["until"] == nil {
			t.Errorf("a pause without an end: %v", x)
		}
	}
	c.do("POST", "/api/v1/locks", obj{"kind": "device", "id": u.id}, 200, nil)
	c.do("PUT", "/api/v1/devices/"+u.id+"/assignment", assignment, 422, nil)

	// An account that is gone takes its device with it.
	report(main)
	c.do("GET", "/api/v1/devices/"+u.id, nil, 404, nil)
	if tok := u.raw("GET", "/api/device/v1/bundle", "", nil, 401); strings.Contains(string(tok), "children") {
		t.Error("the removed account still gets rules")
	}
}
